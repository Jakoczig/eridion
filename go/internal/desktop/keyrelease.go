package desktop

import (
	"errors"
	"time"
)

// pressHeld presses keys 0..n-1 in order, keeps them down for hold and then
// releases every key it pressed, in reverse order (13 December: the
// targeting operation's Ctrl+V). A key whose press was not inserted is
// never released, and keys it did not press, such as one the player holds,
// are never touched. Each release is retried; releases run even when a
// later press failed or the window lost focus meanwhile, because a release
// without effect is harmless and a stuck key is not.
func pressHeld(n int, hold time.Duration, send func(i int, up bool) bool, sleep func(time.Duration)) error {
	if hold < 0 {
		hold = 0
	}
	if hold > 250*time.Millisecond {
		hold = 250 * time.Millisecond
	}
	pressed := 0
	var failure error
	for ; pressed < n; pressed++ {
		if !send(pressed, false) {
			failure = errors.New("Windows did not insert the key press")
			break
		}
	}
	if failure == nil {
		sleep(hold)
	}
	for i := pressed - 1; i >= 0; i-- {
		released := false
		for attempt := 0; attempt < 3 && !released; attempt++ {
			released = send(i, true)
		}
		if !released && failure == nil {
			failure = errors.New("Windows did not insert the key release")
		}
	}
	return failure
}
