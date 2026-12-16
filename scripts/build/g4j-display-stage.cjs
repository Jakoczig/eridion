const fs = require('node:fs/promises')
const path = require('node:path')

// G4J (16 December): per-display preferences, Terminal Notifications with
// the insufficient-fuel warning, the status bar Notifications button as this
// display's master switch, and Visible tabs. Applied to the staged canonical
// terminal after every earlier stage; each anchor must match exactly once.

function replaceOne (source, from, to, file) {
  if (source.split(from).length !== 2) throw Error('Pinned G4J anchor changed in ' + file + ': ' + from.split('\n')[0].slice(0, 80))
  return source.replace(from, to)
}

function replaceAllOf (source, from, to, count, file) {
  if (source.split(from).length !== count + 1) throw Error('Pinned G4J anchor count changed in ' + file + ': ' + from.slice(0, 80))
  return source.replaceAll(from, to)
}

// Replaces the text from start (inclusive) to end (exclusive).
function replaceBetween (source, start, end, to, file) {
  const a = source.indexOf(start)
  const b = a < 0 ? -1 : source.indexOf(end, a)
  if (a < 0 || b < 0 || source.indexOf(start, a + 1) >= 0) throw Error('Pinned G4J region changed in ' + file + ': ' + start.slice(0, 60))
  return source.slice(0, a) + to + source.slice(b)
}

const navigationBody = `// 16 December: this display's visible tabs. The registry above is the only
// list of sections; Terminal Settings › Theme › Visible tabs hides some of
// them on this display. Hidden tabs take no space, the others keep their
// order and share the width, and the number keys and arrows count only the
// visible ones. The current page and each tab's remembered subpage are kept
// per display and survive a browser or ERIDION restart. Hiding is
// presentation only.
const isSection = path => NAV_BUTTONS.some(button => button.path === sectionOf(path))

export function visibleButtons (prefs = readPrefs()) {
  const shown = NAV_BUTTONS.filter(button => !prefs.hiddenTabs.includes(button.path))
  return shown.length ? shown : NAV_BUTTONS // an unusable saved list shows every tab
}

const pageFor = (button, prefs) => prefs.pages[button.path] || button.path

// startPath is where a display opened at the root begins: its last page if
// that section is visible, otherwise the original start page or the first
// visible tab.
export function startPath (prefs = readPrefs()) {
  const buttons = visibleButtons(prefs)
  const shown = path => buttons.some(button => button.path === sectionOf(path))
  if (prefs.lastPath && isSection(prefs.lastPath) && shown(prefs.lastPath)) return prefs.lastPath
  if (shown('/nav/map')) return '/nav/map'
  return pageFor(buttons[0], prefs)
}

let restoredStart = false

export default function PrimaryNavigation () {
  const router = useRouter()
  const currentPath = \`/\${router.pathname.split('/')[1].toLowerCase()}\`
  const [prefs, setPrefs] = useState(readPrefs)
  const previous = useRef('')
  useEffect(() => {
    const changed = event => setPrefs(event?.detail || readPrefs())
    window.addEventListener(PREFS_EVENT, changed)
    setPrefs(readPrefs())
    return () => window.removeEventListener(PREFS_EVENT, changed)
  }, [])
  const buttons = visibleButtons(prefs)
  const hidden = isSection(router.pathname) && !buttons.some(button => button.path === currentPath)

  // 17 December: a named display keeps ?display=<name> in its address
  // through every navigation (manual, automatic and redirects).
  useEffect(() => { keepNamedAddress() }, [router.asPath])

  // A freshly opened desktop terminal window (it always starts on Route)
  // returns to this display's last page.
  useEffect(() => {
    if (restoredStart) return
    restoredStart = true
    let fresh = false
    try { fresh = window.history.length === 1 && !document.referrer && performance.getEntriesByType('navigation')[0]?.type === 'navigate' } catch {}
    const last = readPrefs().lastPath
    if (fresh && router.pathname === '/nav/route' && last && last !== router.pathname && isSection(last) && !readPrefs().hiddenTabs.includes(sectionOf(last))) router.replace(last)
  }, [])

  // Remember the current page, and the sub-page for this tab.
  useEffect(() => {
    if (!router.pathname || hidden || !isSection(router.pathname)) return
    previous.current = router.pathname
    const now = readPrefs()
    if (now.lastPath === router.pathname && (router.pathname === currentPath || now.pages[currentPath] === router.pathname)) return
    updatePrefs(p => ({ ...p, lastPath: router.pathname, pages: router.pathname !== currentPath ? { ...p.pages, [currentPath]: router.pathname } : p.pages }))
  }, [router.pathname, hidden])

  // A hidden section is never shown: a page reached in it returns to the
  // page shown before; hiding the current tab opens the first visible tab.
  useEffect(() => {
    if (!hidden) return
    const back = previous.current && previous.current !== router.pathname && !prefs.hiddenTabs.includes(sectionOf(previous.current))
      ? previous.current
      : pageFor(buttons[0], prefs)
    router.replace(back)
  }, [hidden, router.pathname])

  function navigateToTab (tabPath) {
    const prefsNow = readPrefs()
    const button = NAV_BUTTONS.find(b => b.path === tabPath)
    router.push(button ? pageFor(button, prefsNow) : tabPath)
  }

  return (
    <div id='primaryNavigation' className={'button-group' + (buttons.length <= 4 ? ' g4j-nav--roomy' : '')} data-visible-tabs={buttons.length}>
      {buttons.map((button, i) =>
        <button
          key={button.name}
          data-primary-navigation={i + 1}
          data-section={button.path}
          tabIndex='1'
          disabled={button.path === currentPath}
          className={button.path === currentPath ? 'button--active' : ''}
          onClick={() => navigateToTab(button.path)}
        >
          <span className='visible-small'>{button.abbr}</span>
          <span className='hidden-small'>{button.name}</span>
        </button>
      )}
    </div>
  )
}
`

const patches = [
  ['components/primary-navigation.js', [
    ["import { useEffect } from 'react'\n", "import { useEffect, useRef, useState } from 'react'\nimport { PREFS_EVENT, keepNamedAddress, readPrefs, sectionOf, updatePrefs } from 'lib/g4j-display-prefs'\n"],
    ['const NAV_BUTTONS = [', 'export const NAV_BUTTONS = ['],
    [{ from: "const TAB_MEMORY_PREFIX = 'daedalus:lastPage:'", to: null }, navigationBody]
  ]],
  ['pages/index.js', [
    ["import { useEffect } from 'react'\n", "import { useEffect } from 'react'\nimport { startPath } from 'components/primary-navigation'\n"],
    ["router.replace('/nav/map')", 'router.replace(startPath())']
  ]],
  ['components/header.js', [
    ["import useLandingPad from 'lib/use-landing-pad'\n", "import useLandingPad from 'lib/use-landing-pad'\nimport FuelWarning from 'components/g4j-fuel-warning'\nimport { setNotification, useDisplayPrefs } from 'components/g4j-display-settings'\n"],
    ['  const [notificationsVisible, setNotificationsVisible] = useState(socketOptions.notifications)\n', '  // 16 December: this display\'s notification master switch.\n  const displayPrefs = useDisplayPrefs()\n  const notificationsVisible = displayPrefs.notifications.master\n'],
    [{ from: '  function toggleNotifications () {', to: '  function toggleAutoSwitch () {' }, `  // 16 December: the Notifications button is this display's master switch
  // for its notifications (today the insufficient-fuel warning). Off shows
  // none; on evaluates the current state again. The original notification
  // stream (arrival, departure, scans, trade, missions) stays retired.
  function toggleNotifications () {
    setNotification('master', !notificationsVisible)
    document.activeElement.blur()
  }

`],
    ['    setNotificationsVisible(socketOptions.notifications)\n', ''],
    ["<button tabIndex='1' onClick={toggleNotifications} className='button--icon' style={{ marginRight: '.5rem' }} data-tooltip='Notifications'>",
      "<button tabIndex='1' onClick={toggleNotifications} className='button--icon' style={{ marginRight: '.5rem' }} aria-label='Notifications' aria-pressed={notificationsVisible} data-tooltip='Notifications'>"],
    ['      {landingPadData && <LandingPadOverlay key={landingPadData.grantId} data={landingPadData} onDismiss={dismissLandingPad} />}\n',
      '      {landingPadData && <LandingPadOverlay key={landingPadData.grantId} data={landingPadData} onDismiss={dismissLandingPad} />}\n      <FuelWarning blocked={!!landingPadData || settingsVisible} />\n']
  ]],
  ['lib/navigation-items.js', [
    [`    {
      name: 'Theme',
      icon: 'color-picker'
    },
    {
      name: 'Navigation',
      icon: 'route'
    }
  ]`, `    {
      name: 'Theme',
      icon: 'color-picker'
    },
    {
      name: 'Notifications',
      icon: 'notifications'
    },
    {
      name: 'Navigation',
      icon: 'route'
    }
  ]`]
  ]],
  ['components/settings.js', [
    ["import { SettingsNavItems } from 'lib/navigation-items'\n", "import { SettingsNavItems } from 'lib/navigation-items'\nimport { displayStorage } from 'lib/g4j-display-prefs'\nimport { NotificationSettings, VisibleTabs } from 'components/g4j-display-settings'\n"],
    ["        {activeSettingsPanel === 'Navigation' && <NavigationSettings />}\n", "        {activeSettingsPanel === 'Notifications' && <NotificationSettings />}\n        {activeSettingsPanel === 'Navigation' && <NavigationSettings />}\n"],
    ["    if (event.key === 'color-settings') {", "    if (displayStorage.is(event.key, 'color-settings')) {"],
    ["      <h4 className='text-primary'>Sync theme across devices</h4>\n      <p>\n        Theme settings apply to all terminals on this computer / device.\n        Different devices can be configured to use different colors.\n      </p>",
      "      <VisibleTabs />\n      <h4 className='text-primary'>Sync theme across devices</h4>\n      <p>\n        Theme settings apply to this display only; each display (also another\n        window on this computer) keeps its own colours and visible tabs.\n      </p>"],
    ['        Resetting theme settings will only impact this computer / device.', '        Resetting theme settings will only impact this display.'],
    [{ all: "window.localStorage.removeItem('color-settings')", count: 2 }, "displayStorage.removeItem('color-settings')"],
    ["window.localStorage.setItem('color-settings',", "displayStorage.setItem('color-settings',"],
    ["JSON.parse(window.localStorage.getItem('color-settings'))", "JSON.parse(displayStorage.getItem('color-settings'))"]
  ]],
  ['pages/_app.js', [
    ["import { loadColorSettings, saveColorSettings } from 'components/settings'\n", "import { loadColorSettings, saveColorSettings } from 'components/settings'\nimport { displayStorage } from 'lib/g4j-display-prefs'\n"],
    ["if (event.key === 'color-settings') { loadColorSettings() }", "if (displayStorage.is(event.key, 'color-settings')) { loadColorSettings() }"]
  ]],
  ['lib/socket.js', [
    ["import { createFlightSwitch } from './g4e-flight'\n", "import { createFlightSwitch } from './g4e-flight'\nimport { displayStorage, sectionHidden } from './g4j-display-prefs'\n"],
    ["const saved = JSON.parse(window.localStorage.getItem(STORAGE_KEY) || '{}')", "const saved = JSON.parse(displayStorage.getItem(STORAGE_KEY) || '{}')"],
    ['window.localStorage.setItem(STORAGE_KEY, JSON.stringify(saved))', 'displayStorage.setItem(STORAGE_KEY, JSON.stringify(saved))'],
    ['const saved = JSON.parse(window.localStorage.getItem(STORAGE_KEY))', 'const saved = JSON.parse(displayStorage.getItem(STORAGE_KEY))'],
    ["      if (typeof saved.notifications === 'boolean') socketOptions.notifications = saved.notifications\n", ''],
    [{ from: '      // Trigger notifications for key actions', to: '      // ── Auto-switch logic ──' }, `      // 16 December: the original notification stream (arrival, departure,
      // scans, docking, trade and mission toasts) stays retired; the
      // terminal's notifications are this display's own (Terminal Settings ›
      // Notifications), evaluated by the host.

`],
    ['  lookupBio: async (system, body) => {', '  // 16 December: never opens a section this display hides.\n  visible: path => !sectionHidden(path),\n  lookupBio: async (system, body) => {']
  ]],
  // 17 December (review correction): Ship › Status shows fuel, cargo and
  // the current jump range from the host's live telemetry (lib/g4j-live-ship)
  // instead of patching the fuel from each raw Status broadcast while the
  // range stayed at its last full read.
  ['pages/ship/status.js', [
    ["import ShipModuleInspectorPanel from 'components/panels/ship/ship-module-inspector-panel'\n", "import ShipModuleInspectorPanel from 'components/panels/ship/ship-module-inspector-panel'\nimport { useLiveShip } from 'lib/g4j-live-ship'\n"],
    ['  const [ship, setShip] = useState()\n', '  const { ship, refreshShip, setPips } = useLiveShip(connected)\n'],
    ["      setShip(await sendEvent('getShipStatus'))\n      setCmdrStatus(await sendEvent('getCmdrStatus'))", "      await refreshShip()\n      setCmdrStatus(await sendEvent('getCmdrStatus'))"],
    [{ from: '      // Update fuel level inline so the fuel bar stays live without a full', to: '      // Refresh cmdrStatus so flight-mode indicators' }, `      // Fuel, cargo and the current jump range arrive together from the
      // host's live telemetry (useLiveShip); only the pips follow the raw
      // Status here.
      if (event.Status.Pips) {
        setPips({ systems: event.Status.Pips[0], engines: event.Status.Pips[1], weapons: event.Status.Pips[2] })
      }
`],
    ["        setShip(await sendEvent('getShipStatus'))\n", '        await refreshShip()\n']
  ]],
  ['css/main.css', [[{ append: true }, null]]]
]

function applyPatches (file, source, list, css) {
  source = source.replaceAll('\r\n', '\n')
  for (const [anchor, replacement] of list) {
    if (typeof anchor === 'string') source = replaceOne(source, anchor, replacement, file)
    else if (anchor.append) source = source + css
    else if (anchor.all) source = replaceAllOf(source, anchor.all, replacement, anchor.count, file)
    else if (anchor.to === null) {
      const at = source.indexOf(anchor.from)
      if (at < 0 || source.indexOf(anchor.from, at + 1) >= 0) throw Error('Pinned G4J region changed in ' + file)
      source = source.slice(0, at) + replacement
    } else source = replaceBetween(source, anchor.from, anchor.to, replacement, file)
  }
  return source
}

async function stageDisplay (original) {
  const client = path.join(original, 'src/client')
  const from = path.join(__dirname, 'g4j')
  await fs.copyFile(path.join(from, 'display-prefs.js'), path.join(client, 'lib/g4j-display-prefs.js'))
  await fs.copyFile(path.join(from, 'display-settings.js'), path.join(client, 'components/g4j-display-settings.js'))
  await fs.copyFile(path.join(from, 'fuel-warning.js'), path.join(client, 'components/g4j-fuel-warning.js'))
  await fs.copyFile(path.join(from, 'live-ship.js'), path.join(client, 'lib/g4j-live-ship.js'))
  await fs.copyFile(path.join(from, 'fuel-choice.js'), path.join(client, 'lib/g4j-fuel-choice.js'))
  const css = await fs.readFile(path.join(from, 'display.css'), 'utf8')
  for (const [file, list] of patches) {
    const target = path.join(client, file)
    await fs.writeFile(target, applyPatches(file, await fs.readFile(target, 'utf8'), list, css))
  }
}

module.exports = { stageDisplay, applyPatches, patches }
