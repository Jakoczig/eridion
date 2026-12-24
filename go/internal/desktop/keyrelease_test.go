package desktop

import (
	"strings"
	"testing"
	"time"
)

type sendLog struct {
	events []string
	refuse map[string]int // event -> refusals left
}

func (l *sendLog) send(i int, up bool) bool {
	name := []string{"ctrl", "v"}[i]
	if up {
		name += "-up"
	} else {
		name += "-down"
	}
	if l.refuse[name] > 0 {
		l.refuse[name]--
		l.events = append(l.events, name+"(refused)")
		return false
	}
	l.events = append(l.events, name)
	return true
}

func TestPressHeldReleasesWhatItPressedInReverseOrder(t *testing.T) {
	l := &sendLog{}
	var slept time.Duration
	if err := pressHeld(2, 40*time.Millisecond, l.send, func(d time.Duration) { slept = d }); err != nil {
		t.Fatal(err)
	}
	if strings.Join(l.events, " ") != "ctrl-down v-down v-up ctrl-up" || slept != 40*time.Millisecond {
		t.Fatalf("%v %v", l.events, slept)
	}
}

// A refused second press still releases the modifier that went down, and
// never releases the key that did not.
func TestPressHeldReleasesTheModifierWhenTheKeyFails(t *testing.T) {
	l := &sendLog{refuse: map[string]int{"v-down": 1}}
	if err := pressHeld(2, time.Millisecond, l.send, func(time.Duration) {}); err == nil {
		t.Fatal("no error")
	}
	if got := strings.Join(l.events, " "); got != "ctrl-down v-down(refused) ctrl-up" {
		t.Fatalf("%s", got)
	}
}

// A refused release is retried; a press that failed outright releases
// nothing.
func TestPressHeldRetriesReleases(t *testing.T) {
	l := &sendLog{refuse: map[string]int{"ctrl-up": 2}}
	if err := pressHeld(1, time.Millisecond, l.send, func(time.Duration) {}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(l.events, " "); got != "ctrl-down ctrl-up(refused) ctrl-up(refused) ctrl-up" {
		t.Fatalf("%s", got)
	}
	l = &sendLog{refuse: map[string]int{"ctrl-down": 1}}
	if err := pressHeld(2, time.Millisecond, l.send, func(time.Duration) {}); err == nil || strings.Join(l.events, " ") != "ctrl-down(refused)" {
		t.Fatalf("%v %v", err, l.events)
	}
	// The hold is bounded.
	var slept time.Duration
	_ = pressHeld(1, time.Hour, (&sendLog{}).send, func(d time.Duration) { slept = d })
	if slept != 250*time.Millisecond {
		t.Fatal(slept)
	}
}
