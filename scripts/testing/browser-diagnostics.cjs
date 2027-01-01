// Test-only diagnostics of the browser suites (1.0.2 review, R04).
//
// A suite that fails on another computer used to leave one line: a condition
// timed out. This records what the browser and the host were doing, and prints
// it when the suite ends with an error. It changes no result: nothing is
// repeated, no wait is longer, errors reach the suite as before, and a suite
// that passes writes nothing. After a wait has failed, the host and the page
// are asked once for their state, for two seconds at most.
//
// Kept: method, path, status and times of a request, the state of a web socket,
// commands that the browser refused, and the exit status and error output of
// the host. Never kept: headers, cookies, bodies, web-socket messages, query
// strings and the text of the page. Folders, names and addresses of the
// computer and anything like a token are replaced first.
const { errorMonitor } = require('node:events')
const fs = require('node:fs')
const http = require('node:http')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')

const root = path.resolve(__dirname, '../..')
const ASK = 2000 // ms
const KEEP = { requests: 2000, refused: 40, waits: 3, shown: 40 }
const PAGE = '({ready:document.readyState,path:location.pathname,shown:document.visibilityState,age:Math.round(performance.now())})'

const escape = text => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const replacements = [[root, '<repository>'], [os.tmpdir(), '<temp>'], [os.homedir(), '<home>']]
  .filter(([folder]) => folder.length > 3)
  .map(([folder, name]) => [new RegExp(folder.split(/[\\/]+/).map(escape).join('[\\\\/]+'), 'gi'), name])
for (const [value, name] of [[() => os.userInfo().username, '<user>'], [() => os.hostname(), '<computer>']]) {
  try { if (value().length > 2) replacements.push([new RegExp('\\b' + escape(value()) + '\\b', 'gi'), name]) } catch {}
}
replacements.push(
  [/[\w.+-]+@[\w-]+(\.[\w-]+)+/g, '<email>'],
  [/(\w+:\/\/[^\s"'<>?#]+)[?#][^\s"'<>]*/g, '$1'],
  [/\b(?!127\.0\.0\.1\b)\d{1,3}(\.\d{1,3}){3}\b/g, '<address>'],
  [/(?<![\w:])(?:[0-9a-f]{1,4}:){2,7}(?::?[0-9a-f]{1,4}){1,7}(?![\w:])|(?<![\w:])[0-9a-f]{1,4}::[0-9a-f:]*/gi, '<address>'],
  [/(?=[\w+=-]*\d)(?=[\w+=-]*[a-z])[\w+=-]{24,}/gi, '<token>']
)

function scrub (value, limit = 300) {
  let text = String(value ?? '')
  for (const [pattern, name] of replacements) text = text.replace(pattern, name)
  return text.length > limit ? text.slice(0, limit) + '…' : text
}

function createDiagnostics () {
  const begun = Date.now()
  const now = () => Date.now() - begun
  const hosts = []
  const browsers = []
  const waits = []
  let armed = false

  function arm () {
    if (armed) return
    armed = true
    process.on('exit', code => {
      if (!code) return
      for (const folder of new Set(browsers.map(item => item.output).filter(Boolean))) {
        try { fs.writeFileSync(path.join(folder, 'diagnostics.json'), JSON.stringify(report(), null, 2)) } catch {}
      }
      try { fs.writeSync(2, text()) } catch {}
    })
  }

  // Where a request went: a host of this suite by its number, and no query.
  function place (url) {
    if (!/^(https?|wss?):/.test(url)) return String(url).split(':')[0] + ':'
    try {
      const { host, hostname, pathname } = new URL(url)
      const known = hosts.findLastIndex(item => item.address === host)
      const local = hostname === 'localhost' || hostname === '127.0.0.1'
      const name = known >= 0 ? 'host ' + (known + 1) : local ? 'local' : net.isIP(hostname.replace(/[[\]]/g, '')) ? '<address>' : hostname
      return name + scrub(pathname, 120)
    } catch { return '<address>' }
  }

  function watchHost (child) {
    arm()
    const host = { child, startedAt: now(), readyAt: null, address: null, url: null, asked: false, exit: null, errors: '' }
    hosts.push(host)
    child.stderr?.on('data', data => { host.errors = (host.errors + data).slice(-8000) })
    // errorMonitor sees the error without handling it: it still ends the suite.
    child.on(errorMonitor, error => { host.exit = { error: scrub(error.message), at: now(), asked: host.asked } })
    child.on('exit', (code, signal) => { host.exit = { code, signal, at: now(), asked: host.asked } })
    return {
      ready (url) { host.readyAt = now(); host.url = url; host.address = new URL(url).host },
      stopping () { host.asked = true }
    }
  }

  function watchBrowser (client, child, output) {
    arm()
    const ask = client.call
    const browser = { ask: (method, params) => ask.call(client, method, params), output, startedAt: now(), closingAt: null, exit: null, requests: new Map(), sockets: new Map(), pages: [], refused: [], exceptions: [] }
    browsers.push(browser)
    child?.on('exit', (code, signal) => { browser.exit = { code, signal, at: now(), asked: browser.closingAt != null } })
    const held = new Map() // requests that wait for the suite's answer

    client.call = function (method, params) {
      const at = now()
      if (method === 'Browser.close') browser.closingAt ??= at
      if (method === 'Page.navigate') browser.pages.push({ at, place: place(params.url) })
      const request = /^Fetch\.(continue|fail|fulfill)Request$/.test(method) ? held.get(params.requestId) : undefined
      return browser.ask(method, params).then(value => {
        if (request) { request.answeredAt = now(); held.delete(params.requestId) }
        return value
      }, error => {
        browser.refused.push({ at, after: now() - at, command: method, request: request?.place, error: scrub(error?.message, 200) })
        if (browser.refused.length > KEEP.refused) browser.refused.shift()
        throw error
      })
    }

    const requestOf = (id, url) => {
      let item = browser.requests.get(id)
      if (!item) {
        item = { sentAt: now(), state: 'open', place: place(url) }
        browser.requests.set(id, item)
        if (browser.requests.size > KEEP.requests) for (const [key, old] of browser.requests) if (old.state !== 'open') { browser.requests.delete(key); break }
      }
      return item
    }
    const end = (id, state) => { const item = browser.requests.get(id); if (item) Object.assign(item, { state, endedAt: now() }) }
    const socket = (id, change) => { const item = browser.sockets.get(id); if (item) change(item) }
    client.on(({ method, params }) => {
      if (method === 'Network.requestWillBeSent') {
        if (!params.request.url.startsWith('data:')) Object.assign(requestOf(params.requestId, params.request.url), { method: params.request.method, type: params.type, place: place(params.request.url) })
      } else if (method === 'Fetch.requestPaused') {
        if (params.request.url.startsWith('data:')) return
        const item = requestOf(params.networkId ?? params.requestId, params.request.url)
        item.method ??= params.request.method
        item.pausedAt = now()
        delete item.answeredAt
        held.set(params.requestId, item)
      } else if (method === 'Network.responseReceived') {
        const item = browser.requests.get(params.requestId)
        if (item) Object.assign(item, { status: params.response.status, responseAt: now() })
      } else if (method === 'Network.loadingFinished') end(params.requestId, 'done')
      else if (method === 'Network.loadingFailed') end(params.requestId, scrub(params.blockedReason || params.errorText || 'failed', 80))
      else if (method === 'Network.webSocketCreated') browser.sockets.set(params.requestId, { createdAt: now(), place: place(params.url), state: 'connecting', sent: 0, received: 0 })
      else if (method === 'Network.webSocketHandshakeResponseReceived') socket(params.requestId, item => Object.assign(item, { status: params.response.status, state: 'open', openedAt: now() }))
      else if (method === 'Network.webSocketFrameSent') socket(params.requestId, item => { item.sent++; item.lastAt = now() })
      else if (method === 'Network.webSocketFrameReceived') socket(params.requestId, item => { item.received++; item.lastAt = now() })
      else if (method === 'Network.webSocketFrameError') socket(params.requestId, item => { item.error = scrub(params.errorMessage, 120) })
      else if (method === 'Network.webSocketClosed') socket(params.requestId, item => Object.assign(item, { state: 'closed', closedAt: now() }))
      else if (method === 'Inspector.targetCrashed') browser.exceptions.push({ at: now(), text: 'the page crashed' })
      else if (method === 'Runtime.exceptionThrown' && browser.exceptions.length < 20) browser.exceptions.push({ at: now(), text: scrub(params.exceptionDetails?.exception?.description || params.exceptionDetails?.text) })
    })
  }

  const open = browser => [...browser.requests.values()].filter(item => item.state === 'open').slice(-KEEP.shown).map(item => ({ ...item }))

  // After a wait has failed: does the host answer, and where is the page?
  async function waitFailed () {
    const wait = { at: now(), hosts: [], browsers: [] }
    waits.push(wait)
    if (waits.length > KEEP.waits) waits.shift()
    const hostStates = hosts.map((host, index) => ({ host, number: index + 1 })).filter(({ host }) => host.url && !host.exit).map(({ host, number }) => new Promise(resolve => {
      const at = Date.now()
      const done = result => resolve({ host: number, ...result, after: Date.now() - at })
      const request = http.get(host.url + '/diagnostics', { agent: false, timeout: ASK }, response => { response.resume(); done({ status: response.statusCode }) })
      request.on('timeout', () => { done({ error: 'no answer' }); request.destroy() })
      request.on('error', error => done({ error: error.code || 'failed' }))
    }))
    const pageStates = browsers.map((browser, index) => ({ browser, number: index + 1 })).filter(({ browser }) => browser.closingAt == null && !browser.exit).map(async ({ browser, number }) => {
      const state = { browser: number, open: open(browser) }
      let timer
      const late = new Promise(resolve => { timer = setTimeout(resolve, ASK, 'no answer') })
      const answer = browser.ask('Runtime.evaluate', { expression: PAGE, returnByValue: true }).then(result => result.result?.value ?? 'no value', error => scrub(error.message, 120))
      state.page = await Promise.race([answer, late])
      clearTimeout(timer)
      if (state.page?.path) state.page.path = scrub(state.page.path, 120)
      return state
    })
    wait.hosts = await Promise.all(hostStates)
    wait.browsers = await Promise.all(pageStates)
  }

  function report () {
    return {
      note: 'Test-only. Times are milliseconds since the suite began.',
      endedAt: now(),
      system: `${process.platform} ${os.release()}, ${os.availableParallelism()} processors, ${Math.round(os.freemem() / 2 ** 20)} MiB free`,
      hosts: hosts.map(({ startedAt, readyAt, exit, errors }) => ({ startedAt, readyAt, exit, errors: errors.trim().split(/\r?\n/).slice(-30).map(line => scrub(line)).join('\n') })),
      waits,
      browsers: browsers.map(({ startedAt, closingAt, exit, pages, requests, sockets, refused, exceptions }) => {
        const all = [...requests.values()]
        const notable = new Set([...all.filter(item => item.state !== 'done' || item.status >= 400 || item.endedAt - item.sentAt > 1000), ...all.slice(-KEEP.shown)])
        return { startedAt, closingAt, exit, pages: pages.slice(-KEEP.shown), requestCount: all.length, requests: all.filter(item => notable.has(item)).slice(-4 * KEEP.shown), sockets: [...sockets.values()].slice(-KEEP.shown), refused, exceptions }
      })
    }
  }

  function text () {
    const data = report()
    const s = ms => ms == null ? '?' : (ms / 1000).toFixed(2) + ' s'
    const ended = exit => exit ? `ended at ${s(exit.at)} with ${exit.error || (exit.signal ? 'signal ' + exit.signal : 'exit code ' + exit.code)}, ${exit.asked ? 'as asked' : 'on its own'}` : 'still running'
    const request = item => `${item.state === 'open' ? 'open' : item.state}: ${item.method || '?'} ${item.place}${item.type ? ' (' + item.type + ')' : ''}, sent ${s(item.sentAt)}` +
      (item.pausedAt == null ? '' : item.answeredAt == null ? ', held by the suite and not released' : `, released ${s(item.answeredAt)}`) +
      (item.status ? `, status ${item.status} at ${s(item.responseAt)}` : ', no response') + (item.endedAt == null ? '' : `, ended ${s(item.endedAt)}`)
    const lines = ['', `--- Browser diagnostics (test-only, ${data.system}) ---`]
    data.hosts.forEach((host, index) => {
      lines.push(`host ${index + 1}: started ${s(host.startedAt)}, ${host.readyAt == null ? 'never ready' : 'ready after ' + (host.readyAt - host.startedAt) + ' ms'}, ${ended(host.exit)}`)
      if (host.errors) lines.push(...host.errors.split('\n').map(line => '  error output: ' + line))
    })
    for (const wait of data.waits) {
      lines.push(`a wait failed at ${s(wait.at)}:`)
      for (const host of wait.hosts) lines.push(`  host ${host.host} ${host.status ? 'answers with ' + host.status : 'gives ' + host.error} after ${host.after} ms`)
      for (const browser of wait.browsers) {
        lines.push(`  browser ${browser.browser}, page: ${typeof browser.page === 'string' ? browser.page : JSON.stringify(browser.page)}`)
        lines.push(...browser.open.slice(-15).map(item => '    ' + request(item)))
      }
    }
    data.browsers.forEach((browser, index) => {
      lines.push(`browser ${index + 1}: started ${s(browser.startedAt)}, ${ended(browser.exit)}, ${browser.requestCount} requests`)
      lines.push(...browser.pages.slice(-5).map(item => `  page ${item.place} at ${s(item.at)}`))
      lines.push(...browser.requests.filter(item => item.state !== 'done' || item.status >= 400 || item.endedAt - item.sentAt > 1000).slice(-25).map(item => '  ' + request(item)))
      lines.push(...browser.sockets.slice(-5).map(item => `  web socket ${item.place}: ${item.state}, created ${s(item.createdAt)}, status ${item.status ?? 'none'}, ${item.sent} sent, ${item.received} received, last ${s(item.lastAt)}${item.error ? ', ' + item.error : ''}`))
      // A poll that meets a page change is refused too, and often: fewer of those.
      const answers = browser.refused.filter(item => item.command.startsWith('Fetch.')).slice(-10)
      const others = browser.refused.filter(item => !item.command.startsWith('Fetch.')).slice(-5)
      lines.push(...[...answers, ...others].map(item => `  refused: ${item.command}${item.request ? ' for ' + item.request : ''} at ${s(item.at)} after ${item.after} ms: ${item.error}`))
      lines.push(...browser.exceptions.slice(-5).map(item => `  exception at ${s(item.at)}: ${item.text}`))
    })
    return lines.join('\n') + '\n'
  }

  return { watchHost, watchBrowser, waitFailed, report, text }
}

module.exports = { createDiagnostics, scrub }
