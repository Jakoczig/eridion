// Preload only in the pinned DAEDALUS benchmark. Keep its actual callers,
// request fanout, cache and retry logic, using synthetic responses in Axios.
'use strict'
const { createRequire } = require('node:module')
const { appendFileSync, existsSync } = require('node:fs')
const path = require('node:path')
const localRequire = createRequire(path.join(process.cwd(), 'package.json'))
const axios = localRequire('axios')
const profile = process.env.HOME
const available = path.join(profile, 'mock-astronomy')

axios.defaults.adapter = async config => {
  const url = new URL(config.url, config.baseURL)
  const name = url.searchParams.get('systemName') || ''
  const hop = /^Perf Route Hop (\d{3})$/.exec(name)
  const isCurrent = name === 'Perf Surface System'
  if (existsSync(available) && url.hostname === 'www.edsm.net' && (hop || isCurrent) && url.pathname === '/api-system-v1/bodies') {
    const id = 7100001 + Number(hop?.[1] || 0)
    const bodies = [{ bodyId: 0, name: name + ' A', type: 'Star', subType: 'G (White-Yellow) Star' }]
    appendFileSync(path.join(profile, 'mock-requests.jsonl'), JSON.stringify({ system: name }) + '\n')
    return { data: { name, id64: id, bodyCount: 1, bodies }, status: 200, config }
  }
  const error = Error('Synthetic provider unavailable')
  error.response = { status: 404 }
  throw error
}
