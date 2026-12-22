const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const Module = require('node:module')
const React = require('react')
const { renderToStaticMarkup } = require('react-dom/server')
const { transformSync } = require('next/dist/compiled/babel/core')

function load (snapshot, fetch, pairing = null) {
  const filename = path.resolve(__dirname, '../../src/client/components/remote-displays.js')
  const code = transformSync(fs.readFileSync(filename, 'utf8'), { babelrc: false, configFile: false, presets: [[require('next/dist/compiled/babel/preset-react'), { runtime: 'automatic' }]], plugins: [require('next/dist/compiled/babel/plugin-transform-modules-commonjs')] }).code
  const mod = new Module(filename, module)
  mod.filename = filename; mod.paths = module.paths
  let call = 0
  mod.require = name => name === 'react' ? { ...React, useState: initial => { const index = call++; return [index === 0 ? snapshot : index === 2 ? pairing : initial, () => {}] }, useEffect: () => {} } : require(name)
  mod._compile(`module.exports = function (window) { const module = { exports: {} }; const exports = module.exports; ${code}; return module.exports }`, filename)
  return mod.exports({ fetch })
}

test('owner remote settings explain TLS trust and expose only safe device controls', () => {
  const mod = load({ enabled: true, url: 'https://192.168.1.10:3443', ca: 'PUBLIC CERTIFICATE', fingerprint: 'fixture-fingerprint', devices: [{ id: 'fixture', name: '<tablet>', expires: '2026-11-12' }] })
  const html = renderToStaticMarkup(React.createElement(mod.default))
  assert.match(html, /Disable remote displays/)
  assert.match(html, /Create pairing code/)
  assert.match(html, /Rename/)
  assert.match(html, /Revoke/)
  assert.match(html, /Refresh devices/)
  assert.match(html, /certificate/i)
  assert.match(html, /fixture-fingerprint/)
  assert.match(html, /&lt;tablet&gt;/)
  assert.match(html, /https:\/\/192.168.1.10:3443/)
  assert.doesNotMatch(html, /PRIVATE KEY|Skip verification/)
})

test('owner action uses same-origin authenticated POST and sanitized failures', async () => {
  let captured
  const mod = load({}, async (url, options) => { captured = { url, options }; return { ok: true, json: async () => ({ enabled: false }) } })
  assert.deepEqual(await mod.remoteAction('disable'), { enabled: false })
  assert.equal(captured.url, '/owner/remote')
  assert.equal(captured.options.method, 'POST')
  assert.equal(captured.options.credentials, 'same-origin')
  assert.deepEqual(JSON.parse(captured.options.body), { action: 'disable' })
  const denied = load({}, async () => ({ ok: false, text: async () => 'PRIVATE KEY leaked by fixture' }))
  await assert.rejects(denied.remoteAction('enable'), error => !error.message.includes('PRIVATE KEY') && /failed/i.test(error.message))
})

test('recovery warning remains visible without opening settings and prevents unsafe enable', () => {
  const mod = load({ enabled: false, recoveryRequired: true, notice: 'Remote displays disabled. Local desktop available; back up and repair the Go profile.', devices: [] })
  const html = renderToStaticMarkup(React.createElement(mod.default))
  assert.match(html, /role="alert"/)
  assert.ok(html.indexOf('back up and repair') < html.indexOf('<details'), 'recovery warning hidden in collapsed settings')
  assert.doesNotMatch(html, /Enable HTTPS remote displays/)
})

test('owner shows a prominent six-character code with a clear five-minute deadline', () => {
  const mod = load({ enabled: true, devices: [], ca: '', fingerprint: '', url: 'https://192.168.1.10:3443' }, null, { code: '7K4M9P', expires: '2026-11-12T19:05:00Z' })
  const html = renderToStaticMarkup(React.createElement(mod.default))
  assert.match(html, /<output[^>]*aria-label="One-time pairing code"[^>]*>7K4M9P<\/output>/)
  assert.match(html, /font-size:2rem/)
  assert.match(html, /5 minutes/)
  assert.match(html, /2026-11-12T19:05:00Z/)
})

test('ambiguous legacy grants remain visible with explicit re-pairing instructions', () => {
  const mod = load({ enabled: true, devices: [{ id: 'legacy', name: 'Old laptop', expires: '2026-11-19', active: false, requiresPairing: true }] })
  const html = renderToStaticMarkup(React.createElement(mod.default))
  assert.match(html, /Inactive legacy grant/)
  assert.match(html, /generate a new pairing code/)
  assert.match(html, /Revoke/)
  assert.doesNotMatch(html, /Session expires/)
})

// 21 December (clean-installation physical test): the gaming PC listed vEthernet
// (Default Switch) 172.28.64.1 first and the launcher preselected it. The
// adapters are now named, the host's preselection (Wi-Fi with the default
// gateway) is used, refresh is offered and the bound address is shown.
const gamingPC = {
  lan: true,
  enabled: false,
  devices: [],
  interfaces: [
    { name: 'Wi-Fi', address: '192.168.1.203', kind: 'wifi', gateway: true, recommended: true },
    { name: 'vEthernet (Default Switch)', address: '172.28.64.1', kind: 'virtual', gateway: false, recommended: false }
  ],
  selected: { name: 'Wi-Fi', address: '192.168.1.203' },
  port: 3443
}

test('LAN adapters are listed by name with the recommended adapter preselected', () => {
  const mod = load(gamingPC)
  const html = renderToStaticMarkup(React.createElement(mod.default))
  assert.match(html, /<option selected="" value="Wi-Fi\n192.168.1.203">Wi-Fi — 192.168.1.203 \(Wi-Fi, default gateway, recommended\)<\/option>/)
  assert.match(html, /vEthernet \(Default Switch\) — 172.28.64.1 \(virtual\)/)
  assert.match(html, /Refresh network adapters/)
  assert.match(html, /<button>Enable Remote Display Server<\/button>/)
})

test('without a recommended adapter nothing is preselected and enabling waits for a choice', () => {
  const mod = load({ ...gamingPC, interfaces: [gamingPC.interfaces[1]], selected: null, selectionNotice: 'No connected physical network adapter with a default gateway was found. Choose the adapter your displays are connected to.' })
  const html = renderToStaticMarkup(React.createElement(mod.default))
  assert.match(html, /<option selected="" value="">Choose the adapter/)
  assert.match(html, /<button disabled="">Enable Remote Display Server<\/button>/)
  assert.match(html, /No connected physical network adapter/)
  assert.equal(mod.preselect({ interfaces: gamingPC.interfaces, selected: null }, 'vEthernet (Default Switch)\n172.28.64.1'), 'vEthernet (Default Switch)\n172.28.64.1', 'an explicit choice is kept across refresh')
  assert.equal(mod.preselect({ interfaces: [gamingPC.interfaces[0]], selected: gamingPC.selected }, 'Ethernet\n192.168.1.10'), 'Wi-Fi\n192.168.1.203', 'a vanished choice falls back to the host preselection')
})

test('bind errors and the bound address are shown', async () => {
  const failed = renderToStaticMarkup(React.createElement(load({ ...gamingPC, bindError: 'Port 3443 is already in use on 192.168.1.203. Choose another port.' }).default))
  assert.match(failed, /role="alert">Port 3443 is already in use on 192.168.1.203/)
  const bound = renderToStaticMarkup(React.createElement(load({ ...gamingPC, enabled: true, url: 'http://192.168.1.203:3443', bound: { interface: 'Wi-Fi', address: '192.168.1.203', port: 3443, subnet: '192.168.1.0/24' } }).default))
  assert.match(bound, /Listening only on Wi-Fi at 192.168.1.203, port 3443; displays in 192.168.1.0\/24 can connect/)
  assert.match(bound, /Windows Defender Firewall/)
  const mod = load({}, async () => ({ ok: false, status: 400, headers: { get: () => 'application/json' }, json: async () => ({ error: 'Port 3443 is already in use on 192.168.1.203.' }) }))
  await assert.rejects(mod.remoteAction('enable'), /already in use on 192.168.1.203/)
  const plain = load({}, async () => ({ ok: false, status: 400, headers: { get: () => 'text/plain' }, text: async () => 'internal detail' }))
  await assert.rejects(plain.remoteAction('enable'), error => !error.message.includes('internal detail'))
})
