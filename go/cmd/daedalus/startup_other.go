//go:build !windows

package main

// Other platforms print to the terminal or the session's journal.
func useCallersConsole() {}
func showFailure(string) {}
