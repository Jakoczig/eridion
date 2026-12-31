// The build ID names two generated files. Next.js would draw a random one;
// taken from the commit, the same source gives the same interface. The
// canonical build replaces INTERFACE, because both builds are merged.
const { execFileSync } = require('node:child_process')

const INTERFACE = 'reference'

module.exports = {
  generateBuildId: () => {
    try { return INTERFACE + '-' + execFileSync('git', ['rev-parse', 'HEAD'], { cwd: __dirname, encoding: 'utf8' }).trim().slice(0, 12) } catch { return null }
  }
}
