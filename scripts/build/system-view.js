import { useEffect, useRef, useState } from 'react'
import { eventListener, sendEvent } from 'lib/socket'

// Which system the Navigation Map and List show, and when they read it again
// (1.0.1). A display follows the commander, or inspects a system that was
// chosen, until it is left or the commander arrives there. The host says when
// its records changed; the page then reads them again. Such a read is local
// ("useCache"): only a search or a rescan may ask a provider.
function createSystemView (show) {
  let choice = {} // The inspected system's name; without one the view follows.
  let lookup = 0
  let shown
  let opened = false
  let closed = false

  function accept (system, asked) {
    // An answer for an earlier choice is not shown.
    if (closed || asked !== choice || !system) return
    if (system.currentSystem === true) choice.name = undefined
    const moved = shown !== undefined && (shown.address ?? shown.name) !== (system.address ?? system.name)
    shown = system
    show(system, { following: choice.name === undefined, moved })
  }

  const due = asked => asked.again && asked === choice && !closed

  async function read (asked) {
    await null // Notices that arrive together share one read.
    while (due(asked)) {
      asked.again = false
      try {
        accept(await sendEvent('getSystem', { name: asked.name, useCache: true }), asked)
      } catch {} // The view stays; the next notice or connection reads again.
    }
    asked.reading = null
  }

  // One read at a time: a change during a read is read afterwards, so that an
  // answer written before the change never has the last word.
  function refresh () {
    if (closed) return
    choice.again = true
    choice.reading ??= read(choice)
    return choice.reading
  }

  const choose = name => { choice = { name } }

  return {
    refresh,
    // Later connections refresh what is shown instead of opening it again.
    open ({ system, current }) {
      if (!opened && system && current !== '1') choose(system)
      opened = true
      return refresh()
    },
    follow () {
      lookup++
      choose()
      return refresh()
    },
    async search (name) {
      const mine = ++lookup
      let system
      try { system = await sendEvent('getSystem', { name }) } catch {}
      if (!system || mine !== lookup) return
      choose(system.name ?? name)
      accept(system, choice)
      return refresh()
    },
    async rescan () {
      try { await sendEvent('getSystem', { name: shown?.name, useCache: false }) } catch {}
      return refresh()
    },
    close () { closed = true }
  }
}

const findObject = (system, wanted) => wanted
  ? system.objectsInSystem?.find(({ bodyId }) => bodyId !== undefined && bodyId === wanted.bodyId) ??
    system.objectsInSystem?.find(({ name }) => name?.toLowerCase() === wanted.name?.toLowerCase()) ?? null
  : null

export function useSystemView ({ router, connected, ready }) {
  const [{ system, systemObject, following }, setView] = useState({ following: true })
  const [componentReady, setComponentReady] = useState(false)
  const [rescanInProgress, setRescanInProgress] = useState(false)
  const linked = useRef()
  const view = useRef()
  view.current ??= createSystemView((system, { following, moved }) => {
    const wanted = linked.current
    linked.current = undefined
    setView(last => ({ system, following, systemObject: moved ? null : findObject(system, wanted ?? last.systemObject) }))
  })
  const setSystemObject = systemObject => setView(last => ({ ...last, systemObject }))

  useEffect(() => {
    if (!connected || !router.isReady) return
    if (!system && router.query.selected) linked.current = { name: router.query.selected }
    view.current.open(router.query)?.then(() => setComponentReady(true))
  }, [connected, ready, router.isReady])

  useEffect(() => {
    const { refresh, close } = view.current
    const listeners = [
      eventListener('syncMessage', event => { if (['g4aSurveyChanged', 'g4cRouteEnriched'].includes(event?.name)) refresh() }),
      eventListener('g4cSystemChanged', refresh),
      eventListener('goCommunityChanged', refresh)
    ]
    return () => {
      close()
      for (const stop of listeners) stop()
    }
  }, [])

  // The address keeps the shown system for the other Navigation pages.
  // "current" tells them that it is only where the commander was.
  useEffect(() => {
    if (!router.isReady || !system) return
    const query = { ...router.query, system: system.name?.toLowerCase(), selected: systemObject?.name?.toLowerCase(), current: following ? '1' : undefined }
    for (const key of Object.keys(query)) if (query[key] === undefined) delete query[key]
    router.push({ query }, undefined, { shallow: true })
  }, [system?.name, systemObject?.name, following, router.isReady])

  return {
    system,
    systemObject,
    setSystemObject,
    componentReady,
    rescanInProgress,
    search: name => view.current.search(name),
    exit: following ? null : () => view.current.follow(),
    rescanSystem: async () => {
      setRescanInProgress(true)
      await view.current.rescan()
      setRescanInProgress(false)
    }
  }
}
