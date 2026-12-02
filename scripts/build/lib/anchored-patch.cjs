// Every canonical patch must find its pinned anchor exactly as often as
// expected; String.replace alone silently skips drift and patches only the
// first match (G4G audit AUD-09).
function patch (source, label, edits) {
  for (const [needle, replacement, occurrences = 1] of edits) {
    const found = source.split(needle).length - 1
    if (found !== occurrences) throw Error(`Pinned ${label} anchor found ${found} times, expected ${occurrences}: ${needle.slice(0, 80)}`)
    source = source.replace(needle, replacement)
  }
  return source
}

module.exports = { patch }
