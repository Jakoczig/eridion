// Package netcost reports whether the operating system treats the current
// internet connection as metered (22 December, first-launch round). The
// answer is read locally and causes no network traffic. A system that does
// not say is reported as Unknown, never guessed.
package netcost

import (
	"context"
	"time"
)

// State is the connection's cost as the operating system reports it.
type State string

const (
	Unknown   State = "unknown"
	Unmetered State = "unmetered"
	Metered   State = "metered"
)

// Interval between two reads while watching: a change pauses or resumes the
// map downloads within this time.
const Interval = 10 * time.Second

// Watch reports the current state, then every change, until ctx ends. read
// is Current in the application and a fake in tests.
func Watch(ctx context.Context, interval time.Duration, read func() State, report func(State)) {
	last := read()
	report(last)
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if now := read(); now != last {
				last = now
				report(now)
			}
		}
	}
}

// NLM_CONNECTION_COST bits of the Windows Network List Manager.
const (
	costUnrestricted  = 0x1
	costFixed         = 0x2
	costVariable      = 0x4
	costOverLimit     = 0x10000
	costRoaming       = 0x40000
	costApproachLimit = 0x80000
)

// fromWindowsCost: any plan with a cost, a data limit or roaming is metered;
// only an explicit "unrestricted" is unmetered. Without a connection Windows
// reports no bits.
func fromWindowsCost(cost uint32) State {
	switch {
	case cost&(costFixed|costVariable|costOverLimit|costRoaming|costApproachLimit) != 0:
		return Metered
	case cost&costUnrestricted != 0:
		return Unmetered
	}
	return Unknown
}

// fromNetworkManager maps NMMetered: 1 yes, 2 no, 3 guessed yes, 4 guessed
// no, 0 unknown. The guesses are NetworkManager's own determination from the
// connection type (it reports ordinary Ethernet and Wi-Fi as guessed no).
func fromNetworkManager(metered uint32) State {
	switch metered {
	case 1, 3:
		return Metered
	case 2, 4:
		return Unmetered
	}
	return Unknown
}
