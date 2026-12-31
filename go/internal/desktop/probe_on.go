//go:build nativeprobe

package desktop

import (
	"os"
	"runtime"
	"strconv"
)

// The test build that CI makes for scripts/testing/g4i-native-first-launch.cjs
// and g5d-settings-restart.cjs lets those tests work in the real window's
// pages. The distributed program is built without this file.
func probePort() string {
	port := os.Getenv("ERIDION_NATIVE_PROBE_PORT")
	if n, err := strconv.Atoi(port); err != nil || n < 1024 || n > 65535 {
		return ""
	}
	return port
}

// browserArgs opens the debugging port of the Windows web view.
func browserArgs() []string {
	if port := probePort(); port != "" {
		return []string{"--remote-debugging-port=" + port, "--remote-allow-origins=*"}
	}
	return nil
}

// windowScript: WebKitGTK has no such port, so each page of the window
// connects to the test and evaluates what it is sent. Wails runs it after
// every load, on Linux only.
func windowScript(window string) string {
	port := probePort()
	if port == "" || runtime.GOOS != "linux" {
		return ""
	}
	return `(() => {
  if (window.__probe) return
  const socket = window.__probe = new WebSocket('ws://127.0.0.1:` + port + `')
  const answer = value => socket.send(JSON.stringify(value))
  socket.onopen = () => answer({ window: '` + window + `' })
  socket.onmessage = async event => {
    const { id, expression } = JSON.parse(event.data)
    try { answer({ id, value: await (0, eval)(expression) }) } catch (error) { answer({ id, error: String(error) }) }
  }
})()`
}
