'use strict'
// The website's privacy page (/privacy.html), from the text that the launcher
// shows (src/client/data/privacy-notice.json), in the frame and style of the
// existing pages (their /assets/portal.css; a copy for the pictures is in
// tests/testdata/website). It replaces the page of the same name when the
// maintainer has approved it; nothing copies it there.
//
// Usage: node scripts/release/privacy.cjs --out FILE
const fs = require('node:fs')
const path = require('node:path')
const root = path.resolve(__dirname, '../..')
const { homepage } = require('../../package.json')

const esc = v => String(v).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
// The only addresses that the text may name become links.
const PRIVACY_CONTACT = 'privacy@eridion.org'
const LINKS = { [PRIVACY_CONTACT]: 'mailto:' + PRIVACY_CONTACT, ...Object.fromEntries(['https://github.com/Jakoczig', 'https://naih.hu/about-the-authority/how-to-make-a-complaint'].map(a => [a, a])) }
const linked = v => Object.entries(LINKS).reduce((t, [shown, to]) => t.replace(shown, `<a href="${to}">${shown}</a>`), v)
const text = v => linked(esc(v)).replace(/\[\[(.*?)\]\]/g, '<strong>[to be completed: $1]</strong>')
// Addresses that other pages already link to.
const ANCHORS = { local: ['desktop'], services: ['sharing'], displays: ['lan'], credentials: ['frontier', 'manual'], website: ['external'] }

function questions (notice) { return [...JSON.stringify(notice).matchAll(/\[\[(.*?)\]\]/g)].map(m => m[1]) }

function page (notice) {
  const body = part => part.list ? `<ul>${part.list.map(i => `<li>${text(i)}</li>`).join('')}</ul>` : `<p>${text(part)}</p>`
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="description" content="What ERIDION and its website do with information: local game data, sign-ins, services you allow, updates, maps and paired displays.">
<meta name="theme-color" content="#080b10">
<title>Privacy &amp; Frontier — ERIDION Terminal</title>
<link rel="canonical" href="${homepage}privacy.html">
<link rel="icon" type="image/svg+xml" href="/assets/eridion-logo.svg">
<link rel="stylesheet" href="/assets/portal.css">
</head>
<body>
<a class="skip" href="#main">Skip to content</a>
<header class="topbar"><div class="shell topbar-inner">
<a class="brand" href="/" aria-label="ERIDION home"><img src="/assets/eridion-logo.svg" alt="" width="58" height="58"><span>ERIDION<small>TERMINAL</small></span></a>
<nav aria-label="Main navigation">
<a href="/#features">Features</a><a href="/#downloads">Downloads</a><a href="/docs.html">Documentation</a><a href="/#support">Support</a>
<a class="button small ghost" href="https://github.com/Jakoczig/eridion">GitHub <span aria-hidden="true">↗</span></a>
</nav></div></header>
<main id="main">
<section class="page-intro shell"><p class="eyebrow">ERIDION / PRIVACY</p><h1>${esc(notice.title)}<span>.</span></h1><p class="intro">${esc(notice.summary)}</p></section>
<div class="shell doc-layout"><aside class="doc-nav"><strong class="micro">PRIVACY / INDEX</strong>${notice.sections.map(s => `<a href="#${s.id}">${esc(s.title)}</a>`).join('')}</aside>
<div class="doc-content">
${notice.status === 'approved' ? '' : `<div class="doc-callout"><strong>Draft for approval</strong><p>The operator has not approved this text yet; open points: ${questions(notice).length}. This page is not published.</p></div>\n`}${notice.sections.map(s => `<section id="${s.id}" class="doc-section">${(ANCHORS[s.id] || []).map(a => `<span id="${a}"></span>`).join('')}<h2>${esc(s.title)}</h2>${s.body.map(body).join('')}</section>`).join('\n')}
<p class="fineprint">Version of ${esc(notice.updated)}. The same text is in ERIDION under Settings › Privacy.</p>
</div></div>
</main>
<footer class="footer"><div class="shell">
<div class="footer-main"><a class="brand" href="/" aria-label="ERIDION home"><img src="/assets/eridion-logo.svg" alt="" width="58" height="58"><span>ERIDION<small>TERMINAL</small></span></a><p>Independent. Open source.<br>Built for commanders.</p><div class="footer-links"><a href="/docs.html">Documentation</a><a href="/privacy.html" aria-current="page">Privacy &amp; Frontier</a><a href="https://github.com/Jakoczig/eridion/blob/main/LICENSE">GPL-3.0-or-later</a><a href="https://github.com/Jakoczig/eridion">Source code ↗</a></div></div>
<p class="fineprint">ERIDION continues DAEDALUS Terminal by Varzeki and ICARUS Terminal by Iain Collins. Unofficial community software, not affiliated with or endorsed by Frontier Developments. ERIDION uses imagery from Elite Dangerous, which is copyright Frontier Developments plc. The GPL covers ERIDION's own code, not that imagery. Elite Dangerous and its trademarks belong to their respective owners.</p>
</div></footer>
</body>
</html>
`
}

const read = () => JSON.parse(fs.readFileSync(path.join(root, 'src/client/data/privacy-notice.json'), 'utf8'))

if (require.main === module) {
  const i = process.argv.indexOf('--out'); if (i < 0) throw new Error('--out is needed')
  const notice = read(); fs.writeFileSync(process.argv[i + 1], page(notice))
  console.log(`${notice.status}; open: ${questions(notice).join(' | ') || 'nothing'}`)
}
module.exports = { page, questions, read, PRIVACY_CONTACT }
