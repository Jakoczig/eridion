import { useEffect, useState } from 'react'

export async function remoteAction (action, values = {}) {
  const response = await window.fetch('/owner/remote', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-Eridion-Scope': 'launcher' },
    body: JSON.stringify({ ...values, action })
  })
  if (!response.ok) {
    // Only ERIDION's own owner messages (JSON {error}) are shown as they are.
    if (response.status === 400 && /application\/json/.test(response.headers?.get?.('Content-Type') || '')) {
      const body = await response.json().catch(() => null)
      if (typeof body?.error === 'string' && body.error) throw new Error(body.error)
    }
    throw new Error('Remote display operation failed. Check the selected network adapter and port.')
  }
  return response.json()
}

const KIND = { ethernet: 'wired', wifi: 'Wi-Fi', virtual: 'virtual', vpn: 'VPN', other: 'network' }

// interfaceLabel names an adapter as Windows does, with its address.
export function interfaceLabel (it) {
  const details = [KIND[it.kind] || 'network']
  if (it.gateway) details.push('default gateway')
  if (it.recommended) details.push('recommended')
  return `${it.name} — ${it.address} (${details.join(', ')})`
}

const interfaceKey = it => it ? `${it.name}\n${it.address}` : ''

// preselect keeps the owner's current choice while it still exists, else
// the host's preselection (the saved or recommended adapter), else none.
export function preselect (state, current = '') {
  const list = state?.interfaces || []
  if (current && list.some(it => interfaceKey(it) === current)) return current
  const selected = state?.selected
  return selected && list.some(it => interfaceKey(it) === interfaceKey(selected)) ? interfaceKey(selected) : ''
}

export default function RemoteDisplays () {
  const [state, setState] = useState(null)
  const [error, setError] = useState('')
  const [pairing, setPairing] = useState(null)
  const [address, setAddress] = useState('')
  const [port, setPort] = useState('3443')
  const [pending, setPending] = useState(false)
  const [lanChoice, setLanChoice] = useState(null)
  useEffect(() => {
    let active = true
    remoteAction('status').then(value => {
      if (!active) return
      setState(value); setPort(String(value.port || 3443))
      if (value.lan) setLanChoice(preselect(value))
      else setAddress(value.address || value.addresses?.[0] || '')
    }).catch(() => { if (active) setError('Remote settings unavailable. Restart the host after a private-storage error.') })
    return () => { active = false }
  }, [])
  const act = async (action, values = {}) => {
    setError(''); setPending(true)
    try {
      const result = await remoteAction(action, values)
      if (action === 'pair') setPairing(result)
      else {
        setState(result)
        if (action === 'disable') setPairing(null)
        if (result.lan) setLanChoice(current => preselect(result, current))
      }
    } catch (error) {
      setError(error.message)
      // The status carries the bind error and a refreshed adapter list.
      if (action === 'enable' && state?.lan) remoteAction('status').then(value => setState(value)).catch(() => {})
    } finally { setPending(false) }
  }
  if (state?.lan) {
    const interfaces = state.interfaces || []
    const choice = lanChoice ?? preselect(state)
    const chosen = interfaces.find(it => interfaceKey(it) === choice)
    const bound = state.bound
    return (
      <section aria-label='Remote display server'>
        {state.notice && <p role='status'>{state.notice}</p>}
        {state.selectionNotice && <p role='status'>{state.selectionNotice}</p>}
        <p>Enable only on a trusted local network. Each display is paired once with a code. The connection is not encrypted: pairing keeps other devices out, but does not hide gameplay from someone watching the network.</p>
        {error && <p role='alert'>{error}</p>}
        {!state.enabled && !state.recoveryRequired && (
          <form onSubmit={event => { event.preventDefault(); if (chosen) act('enable', { interface: chosen.name, address: chosen.address, port: Number(port) }) }}>
            {state.bindError && <p role='alert'>{state.bindError}</p>}
            <label>Network adapter
              <select value={choice} required onChange={event => setLanChoice(event.target.value)}>
                <option value=''>Choose the adapter your displays are connected to</option>
                {interfaces.map(it => <option key={interfaceKey(it)} value={interfaceKey(it)}>{interfaceLabel(it)}</option>)}
              </select>
            </label>
            <button type='button' disabled={pending} onClick={() => act('status')}>Refresh network adapters</button>
            {chosen && (chosen.kind === 'virtual' || chosen.kind === 'vpn') && <p role='status'>{chosen.name} is a {KIND[chosen.kind]} adapter. Other devices on your home network usually cannot reach it; choose your Wi-Fi or wired adapter unless you know this one is right.</p>}
            <label>Port <input required type='number' min='1024' max='65535' value={port} onChange={event => setPort(event.target.value)} /></label>
            <button disabled={pending || !chosen}>Enable Remote Display Server</button>
          </form>
        )}
        {state.enabled && (
          <>
            {bound && <p>Listening only on {bound.interface} at {bound.address}, port {bound.port}; displays in {bound.subnet} can connect.</p>}
            <p>LAN address <a href={state.url} target='_blank' rel='noreferrer'>{state.url}</a></p>
            <p>If a display cannot open this address: connect it to the same network as this PC (guest Wi-Fi often keeps devices apart), set this network to Private in Windows, and allow ERIDION through Windows Defender Firewall for private networks.</p>
            <button disabled={pending} onClick={() => act('pair')}>Pair a display</button>
            <button disabled={pending} onClick={() => act('disable')}>Disable Remote Display Server</button>
            {pairing && <p>Pairing code <output aria-label='Pairing code' style={{ display: 'block', fontFamily: 'monospace', fontSize: '2rem', letterSpacing: '.25em', userSelect: 'all' }}>{pairing.code}</output>Enter it on the display within 5 minutes.</p>}
          </>
        )}
        {state.devices?.length > 0 && (
          <ul aria-label='Paired displays'>{state.devices.map(device => <LANDevice key={device.id} device={device} act={act} pending={pending} />)}</ul>
        )}
      </section>
    )
  }
  return (
    <>
      {state?.notice && <p role='alert' style={{ position: 'relative', zIndex: 20, background: 'var(--color-background, #100d12)' }}>{state.notice}</p>}
      <details style={{ position: 'relative', zIndex: 20, background: 'var(--color-background, #100d12)', maxHeight: '70vh', overflow: 'auto', padding: '.5rem' }}>
        <summary>Remote display settings (local owner)</summary>
        <p>Remote access is disabled until you enable it. Paired devices are read-only; gameplay remains offline.</p>
        <p>Use a private IPv4 address on this host, preferably with a DHCP reservation. Allow only your private network in the host firewall. Do not forward this port to the Internet.</p>
        {error && <p role='alert'>{error}</p>}
        {state && !state.enabled && !state.recoveryRequired && (
          <form onSubmit={event => { event.preventDefault(); act('enable', { address: address.trim(), port: Number(port) }) }}>
            <label>Host IPv4 address <input required list='remote-host-addresses' value={address} onChange={event => setAddress(event.target.value)} placeholder='192.168.1.10' /></label>
            <datalist id='remote-host-addresses'>{(state.addresses || []).map(ip => <option key={ip} value={ip} />)}</datalist>
            <label>HTTPS port <input required type='number' min='1024' max='65535' value={port} onChange={event => setPort(event.target.value)} /></label>
            <button disabled={pending}>Enable HTTPS remote displays</button>
          </form>
        )}
        {state?.enabled && (
          <>
            <p>Browser address: <a href={state.url} target='_blank' rel='noreferrer'>{state.url}</a></p>
            <p>Transfer the public CA certificate securely to your device and verify its SHA256 fingerprint before trusting it. Import it into that device/browser trust store; never bypass a certificate warning. Private keys stay on this host.</p>
            <p>Certificate fingerprint: <code style={{ overflowWrap: 'anywhere' }}>{state.fingerprint}</code></p>
            <a download='eridion-display-ca.crt' href={`data:application/x-pem-file;charset=utf-8,${encodeURIComponent(state.ca)}`}>Download public CA certificate</a>
            <button disabled={pending} onClick={() => act('pair')}>Create pairing code</button>
            <button disabled={pending} onClick={() => act('status')}>Refresh devices</button>
            <button disabled={pending} onClick={() => act('disable')}>Disable remote displays and revoke all devices</button>
            {pairing && <p>One-time pairing code: <output aria-label='One-time pairing code' style={{ display: 'block', fontFamily: 'monospace', fontSize: '2rem', letterSpacing: '.25em', userSelect: 'all' }}>{pairing.code}</output>Valid for 5 minutes, until <time dateTime={pairing.expires}>{pairing.expires}</time>. Creating a new code replaces this one. Enter it only at the trusted HTTPS address, then refresh devices here.</p>}
            <p>Device sessions last up to 12 hours and recover after network interruptions or a clean host restart. After expiry, revocation or an unclean host exit, pair again.</p>
            <ul>{state.devices.map(device => <Device key={device.id} device={device} act={act} pending={pending} />)}</ul>
          </>
        )}
      </details>
    </>
  )
}

function Device ({ device, act, pending }) {
  const [name, setName] = useState(device.name)
  return (
    <li>
      <label>Device name <input maxLength={80} value={name} onChange={event => setName(event.target.value)} /></label>
      <button disabled={pending} onClick={() => act('rename', { deviceId: device.id, name: name.trim() })}>Rename</button>
      <button disabled={pending} onClick={() => act('revoke', { deviceId: device.id })}>Revoke</button>
      <span>{device.requiresPairing ? 'Inactive legacy grant — generate a new pairing code for this commander, or revoke.' : device.active === false ? 'Inactive for the selected commander.' : 'Session expires ' + device.expires}</span>
    </li>
  )
}

function LANDevice ({ device, act, pending }) {
  const [name, setName] = useState(device.name)
  return (
    <li>
      <label>Display <input maxLength={80} value={name} onChange={event => setName(event.target.value)} /></label>
      <button disabled={pending || !name.trim() || name.trim() === device.name} onClick={() => act('rename', { deviceId: device.id, name: name.trim() })}>Rename</button>
      <button disabled={pending} onClick={() => act('revoke', { deviceId: device.id })}>Revoke</button>
    </li>
  )
}
