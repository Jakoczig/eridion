// Test-only diagnostics of the browser suites (1.0.2 review, R04).
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { spawn, spawnSync } = require('node:child_process')
const { test } = require('node:test')
const { createDiagnostics, scrub } = require('../../scripts/testing/browser-diagnostics.cjs')

const root = path.join(__dirname, '../..')
const tick = ms => new Promise(resolve => setTimeout(resolve, ms))

// A browser as the suites drive it: commands out, events in.
function fakeClient (answer = () => Promise.resolve({})) {
  const listeners = []
  return { on: listener => listeners.push(listener), call: (method, params) => answer(method, params), emit: (method, params) => listeners.forEach(listener => listener({ method, params })) }
}
const sent = (requestId, url, method = 'GET', type = 'Fetch') => ({ requestId, type, request: { url, method, headers: { Cookie: 'eridion=private-cookie' }, postData: 'private-body' } })

test('nothing private is kept', () => {
  const text = scrub([
    path.join(root, 'go/bin/x'), path.join(os.homedir(), 'Saved Games'), 'someone@example.org', '192.168.7.31:3300', 'fe80::1ff:fe23:4567:890a',
    'http://127.0.0.1:4000/pair?code=314159', 'Bearer abcdefghij0123456789ABCDEFGHIJ', 'net::ERR_CONNECTION_REFUSED'
  ].join(' | '))
  for (const value of [root, os.homedir(), 'someone', 'example.org', '192.168', 'fe80', '314159', 'abcdefghij0123456789']) assert.ok(!text.includes(value), value + ' in ' + text)
  for (const value of ['<repository>', 'http://127.0.0.1:4000/pair', 'net::ERR_CONNECTION_REFUSED']) assert.ok(text.includes(value), value + ' not in ' + text)
  assert.ok(scrub('a '.repeat(5000)).length <= 301)
})

test('a request without an answer, a failed one and a refused command are told apart', async () => {
  const diagnostics = createDiagnostics()
  const client = fakeClient((method, params) => method === 'Fetch.continueRequest' && params.requestId === 'pause-2' ? Promise.reject(Error('{"code":-32602,"message":"Invalid InterceptionId."}')) : Promise.resolve({}))
  diagnostics.watchBrowser(client)
  // The order of these two events is not fixed in Chromium.
  client.emit('Fetch.requestPaused', { requestId: 'pause-1', networkId: 'a', request: { url: 'http://127.0.0.1:4000/auth/session?secret=1', method: 'POST' } })
  client.emit('Network.requestWillBeSent', sent('a', 'http://127.0.0.1:4000/auth/session?secret=1', 'POST'))
  await client.call('Fetch.continueRequest', { requestId: 'pause-1' })
  client.emit('Network.requestWillBeSent', sent('b', 'http://127.0.0.1:4000/style.css', 'GET', 'Stylesheet'))
  client.emit('Fetch.requestPaused', { requestId: 'pause-2', networkId: 'b', request: { url: 'http://127.0.0.1:4000/style.css', method: 'GET' } })
  await client.call('Fetch.continueRequest', { requestId: 'pause-2' }).catch(() => {}) // as the suites do
  client.emit('Network.requestWillBeSent', sent('c', 'http://127.0.0.1:4000/gone.js', 'GET', 'Script'))
  client.emit('Network.loadingFailed', { requestId: 'c', errorText: 'net::ERR_CONNECTION_REFUSED' })
  client.emit('Network.requestWillBeSent', sent('d', 'http://127.0.0.1:4000/launcher', 'GET', 'Document'))
  client.emit('Network.responseReceived', { requestId: 'd', response: { status: 200, headers: { 'Set-Cookie': 'private-cookie' } } })
  client.emit('Network.loadingFinished', { requestId: 'd' })
  client.emit('Network.webSocketCreated', { requestId: 'w', url: 'ws://127.0.0.1:4000/?compat=g4a' })
  client.emit('Network.webSocketHandshakeResponseReceived', { requestId: 'w', response: { status: 101 } })
  client.emit('Network.webSocketFrameReceived', { requestId: 'w', response: { payloadData: 'private-message' } })
  client.emit('Network.webSocketClosed', { requestId: 'w' })

  const [browser] = diagnostics.report().browsers
  const find = place => browser.requests.find(item => item.place.endsWith(place))
  assert.equal(find('/auth/session').state, 'open')
  assert.equal(find('/auth/session').method, 'POST')
  assert.ok(find('/auth/session').answeredAt >= find('/auth/session').pausedAt)
  assert.equal(find('/style.css').state, 'open')
  assert.equal(find('/style.css').answeredAt, undefined, 'the browser never took the answer')
  assert.equal(find('/gone.js').state, 'net::ERR_CONNECTION_REFUSED')
  assert.equal(find('/launcher').state, 'done')
  assert.equal(find('/launcher').status, 200)
  assert.deepEqual(browser.refused.map(item => [item.command, item.request]), [['Fetch.continueRequest', 'local/style.css']])
  assert.match(browser.refused[0].error, /Invalid InterceptionId/)
  assert.deepEqual([browser.sockets[0].status, browser.sockets[0].received, browser.sockets[0].state], [101, 1, 'closed'])

  const text = diagnostics.text()
  assert.match(text, /open.*POST local\/auth\/session/)
  assert.match(text, /Fetch\.continueRequest.*Invalid InterceptionId/)
  for (const output of [text, JSON.stringify(diagnostics.report())]) assert.doesNotMatch(output, /private|secret|compat|Cookie/)
})

test('a command that fails still fails for the suite', async () => {
  const diagnostics = createDiagnostics()
  const client = fakeClient(() => Promise.reject(Error('no such target')))
  diagnostics.watchBrowser(client)
  await assert.rejects(client.call('Page.navigate', { url: 'http://127.0.0.1:4000/launcher' }), /no such target/)
})

test('the host: when it was ready, how it ended and what it said', async () => {
  const diagnostics = createDiagnostics()
  const start = script => {
    const child = spawn(process.execPath, ['-e', script], { stdio: ['pipe', 'pipe', 'pipe'] })
    return { child, watched: diagnostics.watchHost(child), ended: new Promise(resolve => child.once('close', resolve)) }
  }
  const crashed = start(`console.error('panic in ' + ${JSON.stringify(path.join(os.homedir(), 'journal'))}); process.exit(3)`)
  const stopped = start('process.stdin.resume(); process.stdin.on("end", () => process.exit(0))')
  stopped.watched.ready('http://127.0.0.1:4000')
  await crashed.ended
  stopped.watched.stopping(); stopped.child.stdin.end()
  await stopped.ended
  const [first, second] = diagnostics.report().hosts
  assert.deepEqual([first.exit.code, first.exit.asked, first.readyAt], [3, false, null])
  assert.match(first.errors, /^panic in <(home|repository)>/)
  assert.deepEqual([second.exit.code, second.exit.asked], [0, true])
  assert.ok(second.readyAt >= second.startedAt)
  assert.match(diagnostics.text(), /host 1:.*never ready.*exit code 3.*on its own/)
})

test('a host that cannot start still stops the suite', () => {
  const script = `const { createDiagnostics } = require(${JSON.stringify(path.join(root, 'scripts/testing/browser-diagnostics.cjs'))});
    createDiagnostics().watchHost(require('node:child_process').spawn(${JSON.stringify(path.join(root, 'no-such-program'))}))`
  const run = spawnSync(process.execPath, ['-e', script], { encoding: 'utf8' })
  assert.notEqual(run.status, 0)
  assert.match(run.stderr, /ENOENT/)
})

test('a wait that fails records the state of that moment and is not repeated', async () => {
  const http = require('node:http')
  const server = http.createServer((request, response) => response.writeHead(404).end()).listen(0, '127.0.0.1')
  await new Promise(resolve => server.once('listening', resolve))
  const diagnostics = createDiagnostics()
  const child = spawn(process.execPath, ['-e', 'process.stdin.resume()'], { stdio: ['pipe', 'pipe', 'pipe'] })
  try {
    diagnostics.watchHost(child).ready(`http://127.0.0.1:${server.address().port}`)
    const calls = []
    const client = fakeClient(method => { calls.push(method); return Promise.resolve({ result: { value: { ready: 'complete', path: '/launcher', shown: 'visible', age: 1200 } } }) })
    diagnostics.watchBrowser(client)
    client.emit('Network.requestWillBeSent', sent('a', `http://127.0.0.1:${server.address().port}/auth/session`, 'POST'))
    await diagnostics.waitFailed()
    client.emit('Network.loadingFinished', { requestId: 'a' }) // later, while the suite closes
    const [wait] = diagnostics.report().waits
    assert.deepEqual(wait.hosts.map(item => [item.host, item.status]), [[1, 404]])
    assert.equal(wait.browsers[0].page.path, '/launcher')
    assert.deepEqual(wait.browsers[0].open.map(item => item.place), ['host 1/auth/session'])
    assert.deepEqual(calls, ['Runtime.evaluate'])
  } finally { child.kill(); server.close() }
})

test('a browser and a host that do not answer cost two seconds at most', async () => {
  const diagnostics = createDiagnostics()
  diagnostics.watchBrowser(fakeClient(() => new Promise(() => {})))
  const before = Date.now()
  await diagnostics.waitFailed()
  assert.ok(Date.now() - before < 2600)
  assert.equal(diagnostics.report().waits[0].browsers[0].page, 'no answer')
})

test('only a suite that fails writes anything', async () => {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'eridion-diagnostics-'))
  const run = code => spawnSync(process.execPath, ['-e', `const { createDiagnostics } = require(${JSON.stringify(path.join(root, 'scripts/testing/browser-diagnostics.cjs'))});
    createDiagnostics().watchBrowser({ on () {}, call: async () => ({}) }, null, ${JSON.stringify(folder)}); process.exitCode = ${code}`], { encoding: 'utf8' })
  try {
    const passed = run(0)
    assert.deepEqual([passed.status, passed.stdout, passed.stderr, fs.readdirSync(folder)], [0, '', '', []])
    const failed = run(1)
    assert.equal(failed.status, 1)
    assert.match(failed.stderr, /Browser diagnostics/)
    assert.deepEqual(fs.readdirSync(folder), ['diagnostics.json'])
    assert.equal(JSON.parse(fs.readFileSync(path.join(folder, 'diagnostics.json'), 'utf8')).browsers.length, 1)
  } finally { fs.rmSync(folder, { recursive: true }) }
})

test('the shared helpers of the suites record, and repeat nothing', async () => {
  const source = fs.readFileSync(path.join(root, 'scripts/testing/g2d-visual.cjs'), 'utf8')
  for (const part of ['diagnostics.watchHost(child)', 'diagnostics.watchBrowser(client, child, output)', 'diagnostics.waitFailed()']) assert.ok(source.includes(part), part)
  const { waitFor } = require('../../scripts/testing/g2d-visual.cjs')
  let calls = 0
  await assert.rejects(waitFor(() => { calls++; return false }, 200), /^Error: Browser fixture condition timed out$/)
  const settled = calls
  await tick(200)
  assert.equal(calls, settled)
})
