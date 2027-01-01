// Game update 4.5 on the main and a paired terminal: a synthetic Copperhead
// session (tests/testdata/update45). No native input, no external request.
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const { browser, fixture, pairDisplay, waitFor } = require('./g2d-visual.cjs')

async function main () {
  const output = path.resolve('temp/update45-visual')
  await fs.mkdir(output, { recursive: true })
  process.env.ERIDION_VISUAL_G4F = '1'
  process.env.ERIDION_VISUAL_G4G_LAN = '1'
  const report = { scope: 'Canonical assets, one host, a main and a paired browser, synthetic 4.5 session', external: [], exceptions: [] }
  let host, owner, viewer, lan
  const evaluate = async (display, expression) => {
    const r = await display.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = (display, expression) => waitFor(() => evaluate(display, expression))
  const text = display => evaluate(display, 'document.body.innerText')
  const has = (display, value) => wait(display, 'document.body?.innerText.toUpperCase().includes(' + JSON.stringify(value.toUpperCase()) + ')')
  async function visit (display, origin, page, query = '') {
    await display.client.call('Page.navigate', { url: origin + page + query })
    await wait(display, 'location.pathname===' + JSON.stringify(page) + ' && document.readyState === "complete" && (!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) < 0.05)')
  }
  async function shot (display, name) {
    await evaluate(display, 'document.fonts.ready.then(()=>true)')
    const { data } = await display.client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }
  const remote = (action, data = {}) => evaluate(owner, `fetch('/owner/remote', {
    method:'POST', headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},
    body:JSON.stringify(${JSON.stringify({ action, ...data })})
  }).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})`)
  try {
    host = await fixture('G2E', '', path.resolve('tests/testdata/update45'))
    owner = await browser(output)
    viewer = await browser(output)
    for (const display of [owner, viewer]) {
      display.client.on(event => {
        if (event.method === 'Runtime.exceptionThrown') report.exceptions.push(event.params.exceptionDetails?.exception?.description || event.params.exceptionDetails?.text)
        if (event.method !== 'Fetch.requestPaused') return
        const { requestId, request } = event.params
        const local = [host.url, lan].some(origin => origin && request.url.startsWith(origin + '/')) || /^(data|blob):/.test(request.url)
        if (!local) report.external.push(new URL(request.url).host)
        display.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
      })
      await display.client.call('Runtime.enable')
      await display.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
      await display.client.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
    }
    await visit(owner, host.url, '/ship/status')
    const settings = await remote('status')
    const address = Object.values(os.networkInterfaces()).flat().find(item => item && !item.internal && settings.addresses.includes(item.address))?.address
    assert.ok(address, 'A private IPv4 interface is required for the paired display')
    const listener = net.createServer()
    await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
    const { port } = listener.address()
    await new Promise(resolve => listener.close(resolve))
    lan = (await remote('enable', { address, port })).url
    await pairDisplay(viewer.client, lan, (await remote('pair')).code)

    for (const [display, origin, name] of [[owner, host.url, 'main'], [viewer, lan, 'paired']]) {
      await visit(display, origin, '/cmdr/overview')
      // 12 December redesign: crime records are in a collapsed section.
      await waitFor(() => evaluate(display, '!!Array.from(document.querySelectorAll("summary")).find(n=>n.textContent.trim()==="Crime records")'))
      await evaluate(display, 'Array.from(document.querySelectorAll("summary")).find(n=>n.textContent.trim()==="Crime records").click()')
      for (const value of ['Copperhead', 'Legal status', 'Wanted', 'Crime records', 'Fixture Syndicate', 'Confirmed', 'Fixture Power', 'Unconfirmed', 'Fixture Cooperative', 'Paid · Tier 2']) await has(display, value)
      const records = await evaluate(display, 'document.querySelector("table[aria-label=\\"Crime records\\"] tbody").innerText.toUpperCase()')
      assert.equal(records.split('FIXTURE SYNDICATE').length, 2, 'a confirmed crime is listed once')
      assert.doesNotMatch(await text(display), /PRIVATE_VICTIM|notoriety|\bClean\b/i)
      await shot(display, 'commander-' + name)
      await visit(display, origin, '/ship/status')
      await has(display, 'Copperhead')
      await shot(display, 'ship-status-' + name)
      await visit(display, origin, '/ship/modules')
      for (const value of ['FSD Destabiliser Mine Launcher', 'Manifest Scan Neutraliser', 'Scanner Scrambler', 'Emissions Sink Stabiliser', 'Mk II Cargo Rack', 'Power Plant']) await has(display, value)
      assert.doesNotMatch(await text(display), /Super Low Emissions|Heat Efficient|Rapid Plasma/i, 'Merc Gear is never guessed from a shared symbol')
      await shot(display, 'ship-modules-' + name)
      await visit(display, origin, '/nav/map')
      await has(display, 'Criminal')
      await has(display, 'Medium Criminal')
      await shot(display, 'system-' + name)
      // 1.0.2: a weapon blueprint names the engineers of every weapon type.
      await visit(display, origin, '/eng/blueprints', '?symbol=Weapon_Overcharged')
      for (const value of ['Marsha Hicks', 'Etienne Dorn', 'Cannon 1–2, Fragment Cannon 1–3, Multi-Cannon 1–5', 'Plasma Accelerator 1–5']) await has(display, value)
      // A module type stays on one line with its grades.
      const split = await evaluate(display, "(()=>{const all=[...document.querySelectorAll('[data-module-grades]>span')];return all.length?all.filter(e=>e.getClientRects().length>1).map(e=>e.textContent):['none found']})()")
      assert.deepEqual(split, [], 'module types broken across lines')
      await shot(display, 'blueprint-' + name)
    }
    // 1.0.2 review (R02): a goal goes only to an engineer who does the module
    // in its slot, each ship has its own goals, and the modules of the ship in
    // use say nothing about another ship.
    const saveGoals = goals => evaluate(owner, `(async()=>{
      const conn = new WebSocket('ws://'+location.host+'/?compat=g4a')
      await new Promise((resolve,reject)=>{conn.onopen=resolve;conn.onerror=reject})
      const call=(name,message)=>new Promise((resolve,reject)=>{
        const id='goals-'+name
        const read=event=>{const frame=JSON.parse(event.data);if(frame.requestId!==id)return;conn.removeEventListener('message',read);frame.error?reject(Error(frame.error)):resolve(frame.message)}
        conn.addEventListener('message',read);conn.send(JSON.stringify({requestId:id,name,message}))
      })
      // The page stores the ship it finds at the same time: the host refuses a
      // save of an older revision, which is then read again.
      for (let attempt=0;;attempt++) {
        const {revision,data,shipId}=await call('getEngineeringWishlist')
        data['daedalus_engineering_wishlist_'+shipId]=${JSON.stringify(goals)}
        const saved=await call('saveEngineeringWishlist',{revision,data}).then(()=>true,error=>{if(attempt===4)throw error})
        if (saved) { conn.close(); return shipId }
      }
    })()`)
    const savedGoals = ship => evaluate(owner, `new Promise((resolve,reject)=>{
      const conn = new WebSocket('ws://'+location.host+'/?compat=g4a')
      conn.onopen=()=>conn.send(JSON.stringify({requestId:'saved-goals',name:'getEngineeringWishlist'}))
      conn.onerror=reject
      conn.addEventListener('message',event=>{const frame=JSON.parse(event.data);if(frame.requestId==='saved-goals'){conn.close();resolve(frame.message.data[${JSON.stringify('daedalus_engineering_wishlist_' + ship)}])}})
    })`)
    const chooseShip = ship => evaluate(owner, `(()=>{const select=document.querySelector('select');Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set.call(select,${JSON.stringify(ship)});select.dispatchEvent(new Event('change',{bubbles:true}))})()`)
    const weapon = (slot, id) => ({ id, type: 'engineering', moduleSlot: slot, blueprintSymbol: 'Weapon_Overcharged', blueprintName: 'Overcharged Weapon', grade: 5, quantity: 1 })
    // The third goal is as the blueprint page of 1.0.1 saved it.
    const firstShip = await saveGoals([weapon('LargeHardpoint1', 'a'), weapon('LargeHardpoint2', 'b'), { id: 'c', blueprintSymbol: 'FSD_LongRange', grade: 1, quantity: 1 }])
    await visit(owner, host.url, '/eng/material-planner')
    for (const value of ['Overcharged Weapon G5 (Plasma Accelerator)', '1 MODIFICATION(S) CANNOT BE ASSIGNED TO AN ENGINEER', 'FSD Destabiliser Mine Launcher does not take this blueprint', 'Long Range FSD G1']) await has(owner, value)
    assert.doesNotMatch(await text(owner), /unconfirmed module/i)
    await shot(owner, 'planner-first-ship')
    host.child.stdin.write('second-ship\n')
    // The page notices the other ship by itself and opens that ship's list.
    await has(owner, 'Your engineering wishlist is empty')
    const secondShip = await saveGoals([weapon('LargeHardpoint1', 'd')])
    assert.notEqual(secondShip, firstShip)
    await has(owner, 'Overcharged Weapon G5 (Cannon)')
    await has(owner, 'The Sarge')
    assert.doesNotMatch(await text(owner), /Plasma Accelerator|cannot be assigned|unconfirmed module/i)
    await visit(owner, host.url, '/eng/material-planner')
    await has(owner, 'The Sarge')
    await shot(owner, 'planner-second-ship')
    // The first ship's goals in the selector: its modules are not known now.
    await chooseShip(firstShip)
    for (const value of ['not your active ship', '2 MODIFICATION(S) WITH AN UNCONFIRMED MODULE', 'The modules of this ship are not known']) await has(owner, value)
    await shot(owner, 'planner-other-ship')
    // Editing that list keeps its slot goals: they are not judged by the
    // modules of the ship in use.
    await visit(owner, host.url, '/eng/wishlist')
    await has(owner, 'Second Fixture')
    await chooseShip(firstShip)
    await has(owner, 'Long Range FSD')
    await shot(owner, 'wishlist-other-ship')
    await evaluate(owner, 'document.querySelector("button[title=\\"Remove from wishlist\\"]").click()')
    await waitFor(async () => !(await savedGoals(firstShip)).some(item => item.id === 'c'))
    assert.deepEqual((await savedGoals(firstShip)).map(item => [item.id, item.moduleSlot]), [['a', 'LargeHardpoint1'], ['b', 'LargeHardpoint2']])
    assert.deepEqual((await savedGoals(secondShip)).map(item => item.id), ['d'])
    // The service accepts four connections of one device. Pages that the
    // display has left must not hold them (24 December: a changed cache
    // header let the browser keep such pages alive).
    for (const page of ['/cmdr/overview', '/ship/status', '/ship/modules', '/nav/map', '/cmdr/overview', '/ship/status']) await visit(viewer, lan, page)
    assert.deepEqual(report.exceptions, [])
    report.passed = true
  } finally {
    const failed = report.passed ? [] : [[owner, 'main'], [viewer, 'paired']]
    for (const [display, name] of failed) {
      if (!display) continue
      report[name + 'Failure'] = await evaluate(display, 'location.pathname + "\\n" + document.body?.innerText.slice(0,1500)').catch(() => null)
      await shot(display, 'failure-' + name).catch(() => {})
    }
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([host?.stop(), owner?.stop(), viewer?.stop()])
  }
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
