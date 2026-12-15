package gamecontrol

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// MaxKeyHold is the longest key hold the Windows input driver performs
// (desktop pressHeld caps every hold at 250 ms); a longer value would be
// silently shortened, so it is refused.
const MaxKeyHold = 250 * time.Millisecond

// TimingMillis is TargetTiming in whole milliseconds: what the launcher's
// diagnostic controls show and the host stores (15 December). Every field
// is required.
type TimingMillis struct {
	MapHold     int `json:"mapHold"`
	MapSettle   int `json:"mapSettle"`
	Press       int `json:"press"`
	Gap         int `json:"gap"`
	AfterSelect int `json:"afterSelect"`
	BeforeEnter int `json:"beforeEnter"`
	EnterHold   int `json:"enterHold"`
	AfterSearch int `json:"afterSearch"`
	Yaw         int `json:"yaw"`
	MapOpen     int `json:"mapOpen"`
	Plot        int `json:"plot"`
	MapClose    int `json:"mapClose"`
}

// TimingLimit is the accepted range of one value, in milliseconds.
type TimingLimit struct {
	Name  string `json:"name"`
	Group string `json:"group"`
	Label string `json:"label"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
}

// TimingLimits lists every value with its group, label and bounded range:
// key holds up to the driver's 250 ms; delays and confirmation timeouts
// within sensible bounds.
var TimingLimits = []TimingLimit{
	{"mapHold", "holds", "Galaxy Map key (open and close)", 10, int(MaxKeyHold / time.Millisecond)},
	{"press", "holds", "UI panel keys, Delete and Ctrl+V", 10, int(MaxKeyHold / time.Millisecond)},
	{"enterHold", "holds", "Enter (submit the search)", 10, int(MaxKeyHold / time.Millisecond)},
	{"yaw", "holds", "Galaxy camera yaw right", 10, int(MaxKeyHold / time.Millisecond)},
	{"mapSettle", "delays", "After the Galaxy Map opens", 100, 5000},
	{"gap", "delays", "After an ordinary input", 20, 2000},
	{"afterSelect", "delays", "After each UI Panel Select", 100, 5000},
	{"beforeEnter", "delays", "From releasing Ctrl+V to pressing Enter", 20, 5000},
	{"afterSearch", "delays", "After Enter, for the search result", 100, 10000},
	{"mapOpen", "timeouts", "Waiting for the Galaxy Map to open", 1000, 30000},
	{"plot", "timeouts", "Waiting for the plotted route", 1000, 30000},
	{"mapClose", "timeouts", "Waiting for the Galaxy Map to close", 1000, 30000},
}

func (m *TimingMillis) field(name string) *int {
	switch name {
	case "mapHold":
		return &m.MapHold
	case "mapSettle":
		return &m.MapSettle
	case "press":
		return &m.Press
	case "gap":
		return &m.Gap
	case "afterSelect":
		return &m.AfterSelect
	case "beforeEnter":
		return &m.BeforeEnter
	case "enterHold":
		return &m.EnterHold
	case "afterSearch":
		return &m.AfterSearch
	case "yaw":
		return &m.Yaw
	case "mapOpen":
		return &m.MapOpen
	case "plot":
		return &m.Plot
	case "mapClose":
		return &m.MapClose
	}
	return nil
}

// Timing validates every value and converts it. Nothing is clamped: a value
// out of its range is refused with its label.
func (m TimingMillis) Timing() (TargetTiming, error) {
	for _, l := range TimingLimits {
		v := *m.field(l.Name)
		if v < l.Min || v > l.Max {
			return TargetTiming{}, errors.New(l.Label + " must be a whole number from " + strconv.Itoa(l.Min) + " to " + strconv.Itoa(l.Max) + " ms")
		}
	}
	ms := func(v int) time.Duration { return time.Duration(v) * time.Millisecond }
	return TargetTiming{
		MapHold: ms(m.MapHold), MapSettle: ms(m.MapSettle), Press: ms(m.Press), Gap: ms(m.Gap),
		AfterSelect: ms(m.AfterSelect), BeforeEnter: ms(m.BeforeEnter), EnterHold: ms(m.EnterHold),
		AfterSearch: ms(m.AfterSearch), Yaw: ms(m.Yaw), MapOpen: ms(m.MapOpen), Plot: ms(m.Plot), MapClose: ms(m.MapClose),
	}, nil
}

// Millis is the timing in whole milliseconds.
func (t TargetTiming) Millis() TimingMillis {
	ms := func(d time.Duration) int { return int(d / time.Millisecond) }
	return TimingMillis{
		MapHold: ms(t.MapHold), MapSettle: ms(t.MapSettle), Press: ms(t.Press), Gap: ms(t.Gap),
		AfterSelect: ms(t.AfterSelect), BeforeEnter: ms(t.BeforeEnter), EnterHold: ms(t.EnterHold),
		AfterSearch: ms(t.AfterSearch), Yaw: ms(t.Yaw), MapOpen: ms(t.MapOpen), Plot: ms(t.Plot), MapClose: ms(t.MapClose),
	}
}

// String lists every value for the diagnostics ("mapHold=150 ...").
func (m TimingMillis) String() string {
	parts := make([]string, 0, len(TimingLimits))
	for _, l := range TimingLimits {
		parts = append(parts, l.Name+"="+strconv.Itoa(*m.field(l.Name)))
	}
	return strings.Join(parts, " ")
}

// SetTargetTiming replaces the timing for the next targeting operation; an
// operation already running keeps its snapshot.
func (s *Service) SetTargetTiming(t TargetTiming) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timing = t
}

// TargetTiming is the timing the next operation will use.
func (s *Service) TargetTiming() TargetTiming {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.timing
}
