// The 1.0.1 navigation corrections in the rendered canonical terminal, on a
// main and a paired display: the system map and list with separate
// barycentres, an unscanned parent, stations as the host sends them, carrier
// arrivals and surveys without a manual refresh. The journal, the game and
// EDSM are simulated: this proves the software, not the game.
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const net = require('node:net')
const os = require('node:os')
const path = require('node:path')
const { browser, delay, fixture, pairDisplay, waitFor } = require('./g2d-visual.cjs')

const ORBIT = { StarSystem: 'Fixture Orbit', SystemAddress: '9007199254750001', StarPos: '[10,20,30]' }
const HARBOUR = { StarSystem: 'Fixture Harbour', SystemAddress: '9007199254750002', StarPos: '[12,20,30]' }
const system = n => ({ StarSystem: 'Fixture Berth ' + n, SystemAddress: String(9007199254750100n + BigInt(n)), StarPos: `[${n},0,0]` })

async function main () {
  const output = path.resolve('temp/navigation-visual')
  await fs.mkdir(output, { recursive: true })
  const report = { scope: 'Canonical assets, simulated journal, game and EDSM, main and paired browser', checks: {}, external: [], exceptions: [] }
  const origins = new Set()
  let host, owner, viewer, lan, root
  let lines = []

  const evaluate = async (display, expression) => {
    const r = await display.client.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  const wait = async (display, expression, what) => {
    try { return await waitFor(() => evaluate(display, expression), 8000) } catch (error) { throw Error(what + ': ' + error.message) }
  }
  async function visit (display, page) {
    const origin = display === viewer ? lan : host.url
    await display.client.call('Page.navigate', { url: origin + page })
    await wait(display, 'location.origin === ' + JSON.stringify(origin) + ' && location.pathname === ' + JSON.stringify(page.split('?')[0]) + ' && document.readyState === "complete" && (!document.querySelector("#loader") || Number(getComputedStyle(document.querySelector("#loader")).opacity) === 0)', 'page ' + page)
  }
  async function shot (display, name) {
    // Entry animations are over after a good second.
    await evaluate(display, 'document.fonts.ready.then(()=>true)')
    await delay(1300)
    const { data } = await display.client.call('Page.captureScreenshot', { format: 'png' })
    await fs.writeFile(path.join(output, name + '.png'), Buffer.from(data, 'base64'))
  }

  // What the two pages show, read from their own elements.
  const named = name => JSON.stringify('[data-system-object-name="' + name + '"]')
  const shown = '(document.querySelector(".navigation-panel__map .system-map__info, .navigation-panel__list thead")?.textContent || "").trim()'
  const showsSystem = (display, name) => wait(display, shown + '.toUpperCase().startsWith(' + JSON.stringify(name.toUpperCase()) + ')', 'the system shown is ' + name)
  const shows = (display, name) => wait(display, '!!document.querySelector(' + named(name) + ')', 'shows ' + name)
  const lacks = async (display, name) => assert.equal(await evaluate(display, '!document.querySelector(' + named(name) + ')'), true, 'does not show ' + name)
  const group = name => 'document.querySelector(".system-map g" + ' + named(name) + ')?.closest(".system-map__planetary-system")'
  const heading = (display, name) => evaluate(display, '(' + group(name) + ')?.querySelector(".system-map__planetary-system-star")?.textContent.replace(/\\s+/g, " ").trim()')
  const inspect = async (display, name) => {
    await evaluate(display, '(() => { const node = document.querySelector(' + named(name) + '); node.focus(); node.dispatchEvent(new FocusEvent("focusin", { bubbles: true })) })()')
    await wait(display, '(document.querySelector(".navigation-panel__inspector-heading")?.textContent || "").toUpperCase().includes(' + JSON.stringify(name.toUpperCase()) + ')', 'inspects ' + name)
  }
  const inspector = display => evaluate(display, '(document.querySelector(".navigation-panel__inspector")?.textContent || "").replace(/\\s+/g, " ")')

  const say = line => host.child.stdin.write(line + '\n')
  // Addresses are written as text: they exceed what a JavaScript number holds.
  const journal = (event, place, more = {}) => {
    const fields = { event, ...more }
    let text = JSON.stringify(fields).slice(1, -1)
    if (place) text += `,"StarSystem":"${place.StarSystem}","SystemAddress":${place.SystemAddress}` + (['CarrierJump', 'FSDJump', 'Location'].includes(event) ? `,"StarPos":${place.StarPos}` : '')
    say('journal {"timestamp":"@now",' + text + '}')
  }
  const planet = (place, BodyID, BodyName, Parents, more = {}) => journal('Scan', place, { ScanType: 'Detailed', BodyName, BodyID, Parents, DistanceFromArrivalLS: 100 * BodyID, PlanetClass: 'Rocky body', Atmosphere: '', Volcanism: '', Radius: 2500000, Landable: true, WasDiscovered: false, WasMapped: false, ...more })
  const star = (place, BodyID, BodyName) => journal('Scan', place, { ScanType: 'AutoScan', BodyName, BodyID, DistanceFromArrivalLS: 0, StarType: 'K', StellarMass: 0.7, Radius: 520000000, WasDiscovered: false, WasMapped: false })
  const mapped = (place, BodyID, BodyName) => journal('SAAScanComplete', place, { BodyName, BodyID, ProbesUsed: 4, EfficiencyTarget: 6 })
  const ask = async (question, answer) => {
    lines = []
    say(question)
    return JSON.parse(await waitFor(() => lines.join('').match(answer)?.[1]))
  }
  const community = () => ask('community report', /COMMUNITY (\{.*\})/)
  const game = () => ask('report', /PHYSICAL (\{.*\})/)
  const displays = () => [[owner, 'main'], [viewer, 'paired']]
  const both = async callback => { for (const [display] of displays()) await callback(display) }

  async function start (edsm) {
    root = await fs.mkdtemp(path.join(os.tmpdir(), 'eridion-navigation-'))
    process.env.ERIDION_VISUAL_ROOT = root
    process.env.ERIDION_VISUAL_EDSM = edsm
    host = await fixture('G2E', '', path.resolve('tests/testdata/orbital'))
    origins.add(host.url)
    host.child.stdout.on('data', data => { lines.push(String(data)) })
    await owner.client.call('Page.navigate', { url: host.url + '/ship/status' })
    await wait(owner, 'location.pathname === "/ship/status" && document.readyState === "complete"', 'main display')
    // A restored session counts as running once the game writes again.
    journal('Music', null, { MusicTrack: 'Exploration' })
    const remote = (action, data = {}) => evaluate(owner, `fetch('/owner/remote', {
      method:'POST', headers:{'Content-Type':'application/json','X-Eridion-Scope':'launcher'},
      body:JSON.stringify(${JSON.stringify({ action, ...data })})
    }).then(async r=>{if(!r.ok) throw Error('Remote setup '+r.status); return r.json()})`)
    const { addresses } = await remote('status')
    const address = Object.values(os.networkInterfaces()).flat().find(item => item && !item.internal && addresses.includes(item.address))?.address
    assert.ok(address, 'A private IPv4 interface is required for the paired display')
    const listener = net.createServer()
    await new Promise((resolve, reject) => listener.once('error', reject).listen(0, address, resolve))
    const { port } = listener.address()
    await new Promise(resolve => listener.close(resolve))
    lan = `http://${address}:${port}`
    origins.add(lan)
    assert.equal((await remote('enable', { address, port })).url, lan)
    await pairDisplay(viewer.client, lan, (await remote('pair')).code)
  }
  async function stop () {
    await host?.stop()
    host = null
    if (root) await fs.rm(root, { recursive: true, force: true }).catch(() => {})
  }

  // Every check is reported on its own; any that fails fails the suite.
  async function check (name, callback) {
    try {
      await callback()
      report.checks[name] = 'passed'
    } catch (error) {
      report.checks[name] = error.message
      for (const [display, which] of displays()) await shot(display, 'failure-' + name.replace(/\W+/g, '-').slice(0, 60) + '-' + which).catch(() => {})
    }
    console.log((report.checks[name] === 'passed' ? 'ok   ' : 'FAIL ') + name + (report.checks[name] === 'passed' ? '' : ': ' + report.checks[name]))
  }

  try {
    owner = await browser(output)
    viewer = await browser(output)
    for (const [display, which] of displays()) {
      display.client.on(event => {
        if (event.method === 'Runtime.exceptionThrown') report.exceptions.push(which + ': ' + (event.params.exceptionDetails?.exception?.description || event.params.exceptionDetails?.text))
        if (event.method !== 'Fetch.requestPaused') return
        const { requestId, request } = event.params
        const local = [...origins].some(origin => request.url.startsWith(origin + '/')) || /^(data|blob):/.test(request.url)
        if (!local) report.external.push(new URL(request.url).host)
        display.client.call(local ? 'Fetch.continueRequest' : 'Fetch.failRequest', local ? { requestId } : { requestId, errorReason: 'BlockedByClient' }).catch(() => {})
      })
      await display.client.call('Fetch.enable', { patterns: [{ urlPattern: '*' }] })
      await display.client.call('Emulation.setDeviceMetricsOverride', { width: 1366, height: 860, deviceScaleFactor: 1, mobile: false })
    }
    await start('on')

    // The main display shows the map, the paired one the list.
    await visit(owner, '/nav/map')
    await visit(viewer, '/nav/list')
    await both(display => showsSystem(display, 'Fixture Orbit'))
    await both(display => shows(display, 'Fixture Orbit A 1'))

    planet(ORBIT, 5, 'Fixture Orbit B 1', [{ Null: 12 }])
    planet(ORBIT, 6, 'Fixture Orbit C 1', [{ Null: 13 }, { Null: 14 }])
    planet(ORBIT, 7, 'Fixture Orbit A 9 a', [{ Planet: 99 }, { Star: 1 }, { Null: 0 }])
    await check('separate barycentres stay separate', async () => {
      await both(async display => { await shows(display, 'Fixture Orbit B 1'); await shows(display, 'Fixture Orbit C 1') })
      const first = await heading(owner, 'Fixture Orbit B 1')
      const second = await heading(owner, 'Fixture Orbit C 1')
      report.barycentres = [first, second]
      assert.notEqual(first, second)
      assert.match(first, /12/)
      assert.match(second, /13.*14/)
    })
    await check('a scanned moon shows before its planet is scanned', async () => {
      await both(async display => { await shows(display, 'Fixture Orbit A 9 a'); await shows(display, 'Unscanned body 99') })
      await shot(owner, 'map-unscanned-parent')
      await shot(viewer, 'list-unscanned-parent')
      await inspect(owner, 'Unscanned body 99')
      const text = await inspector(owner)
      assert.match(text, /not scanned/i)
      assert.doesNotMatch(text, /atmosphere|gravity|radius|landable|volcan/i, 'nothing is claimed about an unscanned body')
      await shot(owner, 'map-unscanned-inspector')
    })
    await check('the scanned planet takes the place of its stand-in', async () => {
      planet(ORBIT, 99, 'Fixture Orbit A 9', [{ Star: 1 }, { Null: 0 }])
      await both(async display => { await shows(display, 'Fixture Orbit A 9'); await lacks(display, 'Unscanned body 99'); await shows(display, 'Fixture Orbit A 9 a') })
      assert.equal(await heading(owner, 'Fixture Orbit A 9'), await heading(owner, 'Fixture Orbit A 1'), 'both orbit the star')
    })

    await check('barycentres beneath a star and a planet stay apart', async () => {
      const A = [{ Star: 1 }, { Null: 0 }]
      const pairs = [
        [22, [23, 'Fixture Orbit A 2'], [24, 'Fixture Orbit A 3'], A], [25, [26, 'Fixture Orbit A 4'], [27, 'Fixture Orbit A 5'], A],
        [30, [31, 'Fixture Orbit A 1 a'], [32, 'Fixture Orbit A 1 b'], [{ Planet: 2 }, ...A]], [33, [34, 'Fixture Orbit A 1 c'], [35, 'Fixture Orbit A 1 d'], [{ Planet: 2 }, ...A]]
      ]
      for (const [barycentre, ...members] of pairs) for (const [id, name] of members.slice(0, 2)) planet(ORBIT, id, name, [{ Null: barycentre }, ...members[2]])
      await both(display => shows(display, 'Fixture Orbit A 1 d'))
      const [marks, places] = await evaluate(owner, `(() => {
        const rect = node => { const { left, right, top, bottom } = node.getBoundingClientRect(); return { left, right, top, bottom } }
        const row = ${group('Fixture Orbit A 1')}
        return [
          Object.fromEntries(Array.from(row.querySelectorAll('[data-barycentre]'), mark => [mark.dataset.barycentre, { ...rect(mark.querySelector('path')), name: mark.textContent.trim() }])),
          Object.fromEntries(Array.from(row.querySelectorAll('[data-system-object-name]'), body => [body.dataset.systemObjectName, rect(body.querySelector('.system-map__planet-surface'))]))
        ]
      })()`)
      report.marks = marks
      assert.deepEqual(Object.keys(marks).sort(), ['22', '25', '30', '33'], 'each is marked once, in the row of the star')
      const rows = await evaluate(viewer, 'Array.from(document.querySelectorAll(".navigation-panel__list tbody tr"), row => row.dataset.barycentre || row.dataset.systemObjectName)')
      report.rows = rows
      for (const [barycentre, [, one], [, other], [parent]] of pairs) {
        const mark = marks[barycentre]
        assert.match(mark.name, new RegExp('^Barycentre ' + barycentre + '$', 'i'))
        const [from, to] = parent.Star ? ['left', 'right'] : ['top', 'bottom']
        const covered = Object.keys(places).filter(name => places[name][from] >= mark[from] - 1 && places[name][to] <= mark[to] + 1 && (parent.Star ? !/ [a-d]$/.test(name) : / A 1 [a-d]$/.test(name)))
        assert.deepEqual(covered, [one, other], 'the line of barycentre ' + barycentre + ' is along its own objects')
        const at = rows.indexOf(String(barycentre))
        assert.deepEqual(rows.slice(at, at + 3), [String(barycentre), one, other], 'the list')
      }
      await shot(owner, 'map-barycentres')
      await shot(viewer, 'list-barycentres')
    })

    await check('surface mapping appears without a refresh', async () => {
      await both(display => inspect(display, 'Fixture Orbit A 1'))
      await both(display => evaluate(display, 'document.querySelector(' + named('Fixture Orbit A 1') + ').keptByTheRefresh = true'))
      mapped(ORBIT, 2, 'Fixture Orbit A 1')
      await both(display => wait(display, '/surface scanned/i.test(document.querySelector(".navigation-panel__inspector")?.textContent || "")', 'surface scanned'))
      // New elements would start their entry animation at every scan.
      await both(async display => assert.equal(await evaluate(display, 'document.querySelector(' + named('Fixture Orbit A 1') + ').keptByTheRefresh === true'), true, 'the body was drawn anew'))
    })

    await check('displays follow a carrier arrival', async () => {
      const before = await game()
      journal('CarrierJump', system(1), { Docked: true, StationName: 'FXC-01F', StationType: 'FleetCarrier', Body: 'Fixture Berth 1 A', BodyID: 1, BodyType: 'Star' })
      await both(display => showsSystem(display, 'Fixture Berth 1'))
      await both(display => lacks(display, 'Fixture Orbit A 1'))
      star(system(1), 1, 'Fixture Berth 1 A')
      planet(system(1), 2, 'Fixture Berth 1 A 1', [{ Star: 1 }])
      await both(display => shows(display, 'Fixture Berth 1 A 1'))
      assert.deepEqual([await evaluate(owner, 'location.pathname'), await evaluate(viewer, 'location.pathname')], ['/nav/map', '/nav/list'], 'no display changed its page')
      const after = await game()
      assert.deepEqual([after.taps, after.copied], [before.taps, before.copied], 'nothing was sent to the game')
      await shot(owner, 'map-after-carrier-jump')
    })

    await check('scan progress and completion appear without a refresh', async () => {
      const progress = text => wait(owner, '(document.querySelector(".system-map__system-telemetry--progress, .system-map__system-telemetry--text")?.textContent || "").replace(/\\s+/g, " ").toUpperCase().includes(' + JSON.stringify(text) + ')', 'progress ' + text)
      await progress('NO SCAN')
      journal('FSSDiscoveryScan', system(1), { SystemName: 'Fixture Berth 1', Progress: 0.5, BodyCount: 4, NonBodyCount: 0 })
      await progress('SCAN 50%')
      journal('FSSAllBodiesFound', system(1), { SystemName: 'Fixture Berth 1', Count: 4 })
      await progress('SCANNED')
      await shot(owner, 'map-scanned')
    })

    await check('a quick series of arrivals ends in the last system', async () => {
      for (let n = 2; n <= 9; n++) {
        journal(n % 2 ? 'CarrierJump' : 'FSDJump', system(n), { Docked: true })
        star(system(n), 1, `Fixture Berth ${n} A`)
        planet(system(n), 2, `Fixture Berth ${n} A 1`, [{ Star: 1 }])
      }
      await both(display => shows(display, 'Fixture Berth 9 A 1'))
      await delay(1500)
      await both(display => showsSystem(display, 'Fixture Berth 9'))
    })

    await check('a system the player inspects stays', async () => {
      // The host keeps the surveys of the last eight systems.
      await visit(owner, '/nav/map?system=fixture%20berth%208')
      await visit(viewer, '/nav/list?system=fixture%20berth%208')
      await both(display => shows(display, 'Fixture Berth 8 A 1'))
      journal('CarrierJump', system(10), { Docked: true })
      star(system(10), 1, 'Fixture Berth 10 A')
      journal('FSSDiscoveryScan', system(10), { SystemName: 'Fixture Berth 10', Progress: 0.5, BodyCount: 2, NonBodyCount: 0 })
      await delay(2000)
      await both(async display => { await showsSystem(display, 'Fixture Berth 8'); await shows(display, 'Fixture Berth 8 A 1') })
      // The page's own exit control leads back to the current system.
      await both(async display => {
        await wait(display, '!!document.querySelector(".secondary-navigation__exit-button")', 'the way back')
        await evaluate(display, 'document.querySelector(".secondary-navigation__exit-button").click()')
        await showsSystem(display, 'Fixture Berth 10')
        await wait(display, '!document.querySelector(".secondary-navigation__exit-button")', 'no way back is needed')
      })
      journal('CarrierJump', system(11), { Docked: true })
      await both(display => showsSystem(display, 'Fixture Berth 11'))
    })

    await check('the page tabs keep following', async () => {
      const tab = async (name, page) => {
        await evaluate(owner, 'Array.from(document.querySelectorAll("#secondaryNavigation button")).find(button => button.textContent.trim().toUpperCase() === ' + JSON.stringify(name.toUpperCase()) + ').click()')
        await wait(owner, 'location.pathname === ' + JSON.stringify(page), 'page ' + page)
      }
      await tab('Route', '/nav/route')
      await delay(500)
      journal('CarrierJump', system(12), { Docked: true })
      await showsSystem(viewer, 'Fixture Berth 12')
      await tab('Map', '/nav/map')
      await showsSystem(owner, 'Fixture Berth 12')
    })

    // The host itself looks up the system the commander is in, once for all
    // displays. Neither a scan nor a display adds a request.
    await check('no display and no scan asks a provider', async () => {
      const { calls } = await community()
      report.lookups = calls
      assert.deepEqual(Object.entries(calls).filter(([, count]) => count > 1), [])
      assert.deepEqual(Object.keys(calls).filter(call => call.startsWith('/api-system-v1/stations')), [])
    })

    // Fixture Harbour, visited earlier, is recorded by EDSM with stations.
    await check('a populated system renders with its stations', async () => {
      const rescan = '.system-map__system-telemetry--text, .system-map__system-telemetry--progress'
      await visit(owner, '/nav/map?system=fixture%20harbour')
      await wait(owner, '!!document.querySelector(' + JSON.stringify(rescan) + ')', 'rescan control')
      await evaluate(owner, 'document.querySelector(' + JSON.stringify(rescan) + ').click()')
      await shows(owner, 'Fixture Coriolis')
      journal('FSDJump', HARBOUR)
      await both(display => showsSystem(display, 'Fixture Harbour'))
      await both(async display => { await shows(display, 'Fixture Harbour A 1'); await shows(display, 'Fixture Coriolis'); await shows(display, 'Fixture Outpost') })
      await shows(viewer, 'Fixture Settlement')
      const stations = await heading(owner, 'Fixture Coriolis')
      report.stations = stations
      assert.notEqual(stations, await heading(owner, 'Fixture Harbour A 1'), 'no orbit is claimed for a station')
      assert.match(stations, /orbit/i)
      await shot(owner, 'map-populated')
      await shot(viewer, 'list-populated')
      await both(display => inspect(display, 'Fixture Coriolis'))
      assert.doesNotMatch(await inspector(owner), /services|market|shipyard/i, 'unknown services are not listed as anything')
      await shot(owner, 'map-station-inspector')
    })

    // The unrecorded systems below are asked for by the player (rescan) while
    // EDSM knows nothing or never answers. The journal alone fills the page.
    let next = 20
    for (const mode of ['missing', 'slow']) {
      await check('local observations are enough: EDSM ' + mode, async () => {
        const place = system(next++)
        say('community ' + mode)
        journal('FSDJump', place)
        await both(display => showsSystem(display, place.StarSystem))
        await evaluate(owner, 'document.querySelector(".system-map__system-telemetry--text")?.click()')
        journal('FSSDiscoveryScan', place, { SystemName: place.StarSystem, Progress: 0.2, BodyCount: 2, NonBodyCount: 0 })
        star(place, 1, place.StarSystem + ' A')
        planet(place, 2, place.StarSystem + ' A 1', [{ Star: 1 }])
        await both(display => shows(display, place.StarSystem + ' A 1'))
        await inspect(viewer, place.StarSystem + ' A 1')
        mapped(place, 2, place.StarSystem + ' A 1')
        await wait(viewer, '/surface scanned/i.test(document.querySelector(".navigation-panel__inspector")?.textContent || "")', 'surface scanned')
      })
    }

    // A profile without any permission: nothing may be asked at all.
    await stop()
    await start('off')
    await check('EDSM off: the journal fills both pages and nothing is asked', async () => {
      await visit(owner, '/nav/map')
      await visit(viewer, '/nav/list')
      journal('CarrierJump', system(30), { Docked: true })
      star(system(30), 1, 'Fixture Berth 30 A')
      planet(system(30), 2, 'Fixture Berth 30 A 1', [{ Star: 1 }])
      await both(display => shows(display, 'Fixture Berth 30 A 1'))
      assert.deepEqual((await community()).calls, {})
    })

    await check('no page error and no outside request', async () => {
      assert.deepEqual(report.external, [])
      assert.deepEqual(report.exceptions, [])
    })
  } finally {
    await fs.writeFile(path.join(output, 'report.json'), JSON.stringify(report, null, 2))
    await Promise.allSettled([stop(), owner?.stop(), viewer?.stop()])
  }
  const failed = Object.entries(report.checks).filter(([, result]) => result !== 'passed')
  if (failed.length) throw Error(failed.length + ' of ' + Object.keys(report.checks).length + ' checks failed')
  console.log(JSON.stringify(report))
}

if (require.main === module) main().catch(error => { console.error(error); process.exitCode = 1 })
