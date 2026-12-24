package netcost

import (
	"context"
	"testing"
	"time"
)

func TestWindowsCostBits(t *testing.T) {
	for cost, want := range map[uint32]State{
		0:                              Unknown, // no connection, or not reported
		costUnrestricted:               Unmetered,
		costFixed:                      Metered,
		costVariable:                   Metered,
		costUnrestricted | costRoaming: Metered,
		costFixed | costOverLimit:      Metered,
		costUnrestricted | 0x20000:     Unmetered, // congested, but not metered
		costFixed | costApproachLimit:  Metered,
		costUnrestricted | costFixed:   Metered, // contradictory: the careful answer
		0x20000:                        Unknown,
	} {
		if got := fromWindowsCost(cost); got != want {
			t.Errorf("cost %#x: %s, want %s", cost, got, want)
		}
	}
}

func TestNetworkManagerStates(t *testing.T) {
	for value, want := range map[uint32]State{0: Unknown, 1: Metered, 2: Unmetered, 3: Metered, 4: Unmetered, 9: Unknown} {
		if got := fromNetworkManager(value); got != want {
			t.Errorf("NMMetered %d: %s, want %s", value, got, want)
		}
	}
}

// The first state is reported at once; afterwards only changes are.
func TestWatchReportsChangesOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reads := []State{Unmetered, Unmetered, Metered, Metered, Unknown}
	i := 0
	read := func() State {
		s := reads[min(i, len(reads)-1)]
		i++
		return s
	}
	got := make(chan State, 8)
	go Watch(ctx, time.Millisecond, read, func(s State) { got <- s })
	for _, want := range []State{Unmetered, Metered, Unknown} {
		select {
		case s := <-got:
			if s != want {
				t.Fatalf("reported %s, want %s", s, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s not reported", want)
		}
	}
	select {
	case s := <-got:
		t.Fatalf("unchanged state reported: %s", s)
	case <-time.After(20 * time.Millisecond):
	}
}

// Current never blocks or fails: without a source it is Unknown.
func TestCurrentAnswers(t *testing.T) {
	switch s := Current(); s {
	case Unknown, Unmetered, Metered:
		t.Logf("this system reports %s", s)
	default:
		t.Fatalf("state %q", s)
	}
}
