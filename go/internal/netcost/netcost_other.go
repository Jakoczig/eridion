//go:build !linux && !windows

package netcost

// Current is unknown: no supported source on this platform.
func Current() State { return Unknown }
