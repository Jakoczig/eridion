//go:build !nativeprobe

package desktop

// browserArgs: ERIDION passes the web view no arguments of its own, and
// Wails ignores those of the environment and the registry.
func browserArgs() []string { return nil }

// windowScript: no page is given a script by the window.
func windowScript(string) string { return "" }
