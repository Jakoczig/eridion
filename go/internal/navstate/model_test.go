package navstate

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

const routeFixture = `{"timestamp":"2026-01-01T00:00:02Z","event":"NavRoute","Route":[{"StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0],"StarClass":"G"},{"StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"StarPos":[3,4,0],"StarClass":"M"}]}`

func event(t *testing.T, raw string) journal.Event {
	t.Helper()
	e, err := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: "fixture-1"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func session(t *testing.T, m *Model, key string) {
	t.Helper()
	m.ApplyEvent(key, event(t, `{"timestamp":"2026-01-01T00:00:01Z","event":"LoadGame","FID":"SYNTHETIC-`+key+`"}`))
}
func marker(t *testing.T, m *Model, key string) {
	t.Helper()
	m.ApplyEvent(key, event(t, `{"timestamp":"2026-01-01T00:00:02Z","event":"NavRoute"}`))
}
func file(raw string) sidecar.Change {
	stamp, _ := time.Parse(time.RFC3339Nano, "2026-01-01T00:00:02Z")
	return sidecar.Change{Kind: "NavRoute", Valid: true, State: "valid", Timestamp: stamp, Raw: json.RawMessage(raw)}
}
func TestRouteSidecarMarkerBeforeAndAfterWrite(t *testing.T) {
	for _, first := range []bool{true, false} {
		t.Run(fmt.Sprint(first), func(t *testing.T) {
			m := NewModel()
			session(t, m, "A")
			if first {
				marker(t, m, "A")
			} else {
				m.ApplySidecar(file(routeFixture))
			}
			if v := m.View("A"); len(v.Hops) != 0 || v.DestinationSystem != "" {
				t.Fatal("uncorrelated route actionable", v)
			}
			if first {
				m.ApplySidecar(file(routeFixture))
			} else {
				marker(t, m, "A")
			}
			v := m.View("A")
			if len(v.Hops) != 2 || v.DestinationSystem != "Fixture Beta" || v.RouteState != "verified" {
				t.Fatalf("route not correlated: %+v", v)
			}
			// Views are immutable snapshots, never aliases into shared model memory.
			v.Hops[0].Name = "tampered"
			if m.View("A").Hops[0].Name != "Fixture Alpha" {
				t.Fatal("view aliases model")
			}
		})
	}
}
func TestRouteOldCommanderCannotReuseSidecar(t *testing.T) {
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(routeFixture))
	m.ApplyEvent("B", event(t, `{"timestamp":"2026-01-01T00:00:03Z","event":"LoadGame","FID":"SYNTHETIC-B"}`))
	marker(t, m, "B")
	if v := m.View("B"); len(v.Hops) != 0 || v.DestinationSystem != "" {
		t.Fatal("old commander route reused", v)
	}
	if len(m.View("A").Hops) != 2 {
		t.Fatal("switch erased unrelated private route")
	}
	m.ApplyEvent("", event(t, `{"event":"LoadGame"}`))
	marker(t, m, "")
	if len(m.View("").Hops) != 0 {
		t.Fatal("unknown identity trusted")
	}
}
func TestRouteNavRouteClearStaysCleared(t *testing.T) {
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(routeFixture))
	m.ApplyEvent("A", event(t, `{"timestamp":"2026-01-01T00:00:03Z","event":"NavRouteClear"}`))
	m.ApplySidecar(file(routeFixture))
	marker(t, m, "A")
	if v := m.View("A"); v.RouteState != "cleared" || len(v.Hops) != 0 || v.DestinationSystem != "" {
		t.Fatal("cleared route resurrected", v)
	}
}
func TestRouteRejectsOverflowNonfiniteOrWrongTimestamp(t *testing.T) {
	tooMany := strings.Replace(routeFixture, `[{"StarSystem"`, `[{"StarSystem"`, 1)
	hop := `{"StarSystem":"Fixture Overflow","SystemAddress":123,"StarPos":[0,0,0],"StarClass":"G"}`
	tooMany = `{"event":"NavRoute","timestamp":"2026-01-01T00:00:02Z","Route":[` + strings.TrimSuffix(strings.Repeat(hop+",", 2049), ",") + `]}`
	for _, raw := range []string{tooMany, strings.Replace(routeFixture, "[3,4,0]", "[1e400,0,0]", 1), strings.Replace(routeFixture, "00:00:02Z", "00:00:04Z", 1), strings.Replace(routeFixture, `"StarClass":"G"`, `"StarClass":"NOT_A_CLASS"`, 1), strings.Replace(routeFixture, "[3,4,0]", "[999999999,0,0]", 1)} {
		m := NewModel()
		session(t, m, "A")
		marker(t, m, "A")
		m.ApplySidecar(file(raw))
		if v := m.View("A"); len(v.Hops) != 0 || v.DestinationSystem != "" {
			t.Fatal("invalid route actionable", v)
		}
	}
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(routeFixture))
	m.ApplySidecar(sidecar.Change{Kind: "NavRoute", State: "invalid"})
	if v := m.View("A"); v.RouteState != "stale" {
		t.Fatal("bad rewrite did not mark last-good stale", v)
	}
}
func TestRouteExactLargeSystemAddress(t *testing.T) {
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(routeFixture))
	// Internal identity must keep the low bit that float64 would erase.
	if got := m.sessions["A"].route.hops[0].address; got != "9007199254740993" {
		t.Fatal("rounded route address", got)
	}
	raw, err := json.Marshal(m.View("A"))
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"SystemAddress", "StarPos", "SYNTHETIC", "9007199254740993"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("private route projection", string(raw))
		}
	}
}

func verified(t *testing.T) *Model {
	t.Helper()
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(routeFixture))
	return m
}

func assertUnverifiedRoute(t *testing.T, m *Model) {
	t.Helper()
	v := m.View("A")
	if v.RouteState != "unverified" || len(v.Hops) != 0 || v.DestinationSystem != "" || v.RemainingJumps != nil || v.TargetEvidence == "verified_route_next" {
		t.Fatalf("ambiguous route actionable: %+v", v)
	}
}

func TestRouteSameTimestampChangedContentCannotReuseOldMarker(t *testing.T) {
	for _, change := range []struct{ name, from, to string }{
		{"destination", "Fixture Beta", "Fixture Gamma"},
		{"identity", "9007199254740994", "9007199254740995"},
		{"coordinates", "[3,4,0]", "[6,8,0]"},
		{"bytes", `"event":"NavRoute"`, `"event": "NavRoute"`},
	} {
		t.Run(change.name, func(t *testing.T) {
			m := verified(t)
			m.ApplySidecar(file(strings.Replace(routeFixture, change.from, change.to, 1)))
			assertUnverifiedRoute(t, m)
			// A repeated file or indistinguishable same-second journal marker is
			// not independent evidence of which content that marker described.
			marker(t, m, "A")
			m.ApplySidecar(file(strings.Replace(routeFixture, change.from, change.to, 1)))
			assertUnverifiedRoute(t, m)
			m.ApplySidecar(file(routeFixture))
			assertUnverifiedRoute(t, m)
		})
	}
}

func TestRouteSameTimestampInvalidThenRepairedNeedsNewEvidence(t *testing.T) {
	for _, repair := range []string{routeFixture, strings.Replace(routeFixture, "Fixture Beta", "Fixture Gamma", 1)} {
		for _, invalid := range []sidecar.Change{{Kind: "NavRoute", State: "invalid"}, file(`{"broken":true}`)} {
			m := verified(t)
			m.ApplySidecar(invalid)
			if v := m.View("A"); v.RouteState != "stale" || len(v.Hops) != 0 {
				t.Fatalf("invalid route not withheld: %+v", v)
			}
			m.ApplySidecar(file(repair))
			assertUnverifiedRoute(t, m)
			marker(t, m, "A")
			assertUnverifiedRoute(t, m)
		}
	}
}

func TestRouteSameTimestampProvenanceRecoversWithNewerEvidence(t *testing.T) {
	for _, fileFirst := range []bool{true, false} {
		t.Run(fmt.Sprint(fileFirst), func(t *testing.T) {
			m := verified(t)
			m.ApplySidecar(file(strings.Replace(routeFixture, "Fixture Beta", "Fixture Gamma", 1)))
			assertUnverifiedRoute(t, m)
			newFile := file(strings.ReplaceAll(strings.Replace(routeFixture, "Fixture Beta", "Fixture Delta", 1), "00:00:02Z", "00:00:03Z"))
			newFile.Timestamp = newFile.Timestamp.Add(time.Second)
			newMarker := event(t, `{"timestamp":"2026-01-01T00:00:03Z","event":"NavRoute"}`)
			if fileFirst {
				m.ApplySidecar(newFile)
				m.ApplyEvent("A", newMarker)
			} else {
				m.ApplyEvent("A", newMarker)
				m.ApplySidecar(newFile)
			}
			v := m.View("A")
			if v.RouteState != "verified" || v.DestinationSystem != "Fixture Delta" || len(v.Hops) != 2 {
				t.Fatalf("new independent evidence did not recover: %+v", v)
			}
			// Identical continuous re-observation retains the same claim.
			m.ApplySidecar(newFile)
			if m.View("A").RouteState != "verified" {
				t.Fatal("identical poll lost provenance")
			}
		})
	}
}

func TestRouteSameTimestampOldClaimCannotReturnAfterAnotherCandidate(t *testing.T) {
	m := verified(t)
	next := file(strings.ReplaceAll(routeFixture, "00:00:02Z", "00:00:03Z"))
	next.Timestamp = next.Timestamp.Add(time.Second)
	m.ApplySidecar(next)
	// Returning to the old timestamp must not erase the consumed claim, even
	// though the immediately previous file had a different timestamp.
	m.ApplySidecar(file(strings.Replace(routeFixture, "Fixture Beta", "Fixture Gamma", 1)))
	assertUnverifiedRoute(t, m)
}

func TestRouteSameTimestampChangedBeforeMarkerIsAmbiguous(t *testing.T) {
	m := NewModel()
	session(t, m, "A")
	m.ApplySidecar(file(routeFixture))
	m.ApplySidecar(file(strings.Replace(routeFixture, "Fixture Beta", "Fixture Gamma", 1)))
	marker(t, m, "A")
	assertUnverifiedRoute(t, m)
}
func arrive(t *testing.T, m *Model, name, address string) {
	t.Helper()
	m.ApplyEvent("A", event(t, `{"event":"FSDJump","timestamp":"2026-01-01T00:00:04Z","StarSystem":"`+name+`","SystemAddress":`+address+`}`))
}
func TestRouteAdvancesOnlyOnConfirmedArrival(t *testing.T) {
	m := verified(t)
	arrive(t, m, "Fixture Alpha", "9007199254740993")
	v := m.View("A")
	if v.CurrentSystem != "Fixture Alpha" || v.RemainingJumps == nil || *v.RemainingJumps != 1 || !v.Hops[0].IsCurrent || !v.Hops[1].IsNext || v.Hops[1].DistanceFromPreviousLY == nil || *v.Hops[1].DistanceFromPreviousLY != 5 {
		t.Fatalf("bad initial progression: %+v", v)
	}
	m.ApplyEvent("A", event(t, `{"event":"StartJump","timestamp":"2026-01-01T00:00:05Z","StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"JumpType":"Hyperspace"}`))
	if v = m.View("A"); v.CurrentSystem != "Fixture Alpha" || *v.RemainingJumps != 1 {
		t.Fatal("StartJump advanced route", v)
	}
	arrive(t, m, "Fixture Beta", "9007199254740994")
	v = m.View("A")
	if v.CurrentSystem != "Fixture Beta" || *v.RemainingJumps != 0 || !v.Hops[1].IsCurrent {
		t.Fatal("arrival failed", v)
	}
}
func TestFSDTargetBeforeArrivalDoesNotMoveCurrent(t *testing.T) {
	m := verified(t)
	arrive(t, m, "Fixture Alpha", "9007199254740993")
	m.ApplyEvent("A", event(t, `{"event":"FSDTarget","timestamp":"2026-01-01T00:00:05Z","Name":"Fixture Beta","SystemAddress":9007199254740994,"RemainingJumpsInRoute":7}`))
	v := m.View("A")
	if v.TargetSystem != "Fixture Beta" || v.TargetEvidence != "journal_target" || v.CurrentSystem != "Fixture Alpha" || v.ReportedRemainingJumps == nil || *v.ReportedRemainingJumps != 7 || *v.RemainingJumps != 1 {
		t.Fatalf("target confused with position/count: %+v", v)
	}
}
func TestRouteTargetConflictMarked(t *testing.T) {
	m := verified(t)
	arrive(t, m, "Fixture Alpha", "9007199254740993")
	m.ApplyEvent("A", event(t, `{"event":"FSDTarget","timestamp":"2026-01-01T00:00:05Z","Name":"Fixture Elsewhere","SystemAddress":99}`))
	v := m.View("A")
	if v.TargetSystem != "Fixture Elsewhere" || v.TargetEvidence != "route_conflict" || v.DestinationSystem != "Fixture Beta" || v.Hops[1].IsNext {
		t.Fatal("conflict hidden", v)
	}
}
func TestRouteUnmatchedCurrentHasUnknownRemaining(t *testing.T) {
	m := verified(t)
	arrive(t, m, "Fixture Alpha", "999")
	v := m.View("A")
	if v.RemainingJumps != nil || v.TargetSystem != "" || v.Hops[0].IsCurrent {
		t.Fatal("matched by name or invented next", v)
	}
}
func TestRouteDirectJumpDoesNotFakePlottedRoute(t *testing.T) {
	m := NewModel()
	session(t, m, "A")
	arrive(t, m, "Fixture Direct", "42")
	if v := m.View("A"); v.CurrentSystem != "Fixture Direct" || v.RemainingJumps != nil || v.DestinationSystem != "" || len(v.Hops) != 0 {
		t.Fatal("invented plotted route", v)
	}
}
func TestRouteClearRemovesActiveHopsAndCannotResurrect(t *testing.T) {
	TestRouteNavRouteClearStaysCleared(t)
}
func TestRouteReplayEvidenceAndSessionReset(t *testing.T) {
	m := NewModel()
	session(t, m, "A")
	m.ApplyEventPhase("A", event(t, `{"event":"NavRoute","timestamp":"2026-01-01T00:00:02Z"}`), journal.Replay)
	m.ApplySidecar(file(routeFixture))
	if v := m.View("A"); v.RouteState != "verified_last_known" {
		t.Fatal("replayed route claimed live", v)
	}
	m.ApplyEvent("A", event(t, `{"event":"LoadGame","FID":"SYNTHETIC-A","timestamp":"2026-01-01T00:00:03Z"}`))
	marker(t, m, "A")
	if v := m.View("A"); len(v.Hops) != 0 || v.TargetSystem != "" {
		t.Fatal("same commander stale session reused", v)
	}
}

func TestRouteRejectsNullCoordinatesAndCombinedStarClass(t *testing.T) {
	for i, raw := range []string{strings.Replace(routeFixture, "[3,4,0]", "[null,4,0]", 1), strings.Replace(routeFixture, `"StarClass":"G"`, `"StarClass":"O|B"`, 1)} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			m := verified(t)
			m.ApplySidecar(file(raw))
			v := m.View("A")
			if len(v.Hops) != 0 || v.DestinationSystem != "" || v.RouteState != "stale" {
				t.Fatalf("malformed rewrite fabricated valid route: %+v", v)
			}
		})
	}
}

func TestRoutePublicPayloadHasByteBudget(t *testing.T) {
	hop := `{"StarSystem":"` + strings.Repeat("🚀", 128) + `","SystemAddress":123,"StarPos":[0,0,0],"StarClass":"G"}`
	raw := `{"event":"NavRoute","timestamp":"2026-01-01T00:00:02Z","Route":[` + strings.TrimSuffix(strings.Repeat(hop+",", 2048), ",") + `]}`
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(raw))
	v := m.View("A")
	data, _ := json.Marshal(v)
	if len(data) > publicBytes || !v.Truncated || len(v.Hops) != 0 || v.DestinationSystem != "" {
		t.Fatal("unbounded/fake partial route", len(data), len(v.Hops), v.Truncated)
	}
}

// The longest accepted route with names of ordinary length is shown whole.
func TestLongestRouteFitsTheByteBudget(t *testing.T) {
	hops := make([]string, MaxHops)
	for i := range hops {
		hops[i] = fmt.Sprintf(`{"StarSystem":"Fixture Sector Name AB-C d%d-%d","SystemAddress":%d,"StarPos":[%d.03125,%d.5,-7.15625],"StarClass":"TTS"}`, i%200, i, 9007199254740993+i, i*9, i%50)
	}
	m := NewModel()
	session(t, m, "A")
	marker(t, m, "A")
	m.ApplySidecar(file(`{"event":"NavRoute","timestamp":"2026-01-01T00:00:02Z","Route":[` + strings.Join(hops, ",") + `]}`))
	v := m.View("A")
	raw, _ := json.Marshal(v)
	t.Log("bytes", len(raw))
	if v.Truncated || len(v.Hops) != MaxHops {
		t.Fatal("the longest route was cut", len(v.Hops), v.Truncated)
	}
	for i, h := range v.Hops {
		if h.Coordinates == nil || h.Coordinates[0] != float64(i*9)+0.03125 {
			t.Fatalf("system %d without its position", i+1)
		}
	}
}

func TestRouteUntimestampedClearCannotResurrectOldEvidence(t *testing.T) {
	m := verified(t)
	m.ApplyEvent("A", event(t, `{"event":"NavRouteClear"}`))
	m.ApplySidecar(file(routeFixture))
	marker(t, m, "A")
	if v := m.View("A"); v.RouteState != "cleared" || len(v.Hops) != 0 || v.DestinationSystem != "" {
		t.Fatal("untimed clear resurrected old route", v)
	}
	// An explicit dated clear re-establishes a provable barrier for a newer plot.
	m.ApplyEvent("A", event(t, `{"event":"NavRouteClear","timestamp":"2026-01-01T00:00:04Z"}`))
	m.ApplyEvent("A", event(t, `{"event":"NavRoute","timestamp":"2026-01-01T00:00:05Z"}`))
	newer := file(strings.Replace(routeFixture, "00:00:02Z", "00:00:05Z", 1))
	newer.Timestamp, _ = time.Parse(time.RFC3339Nano, "2026-01-01T00:00:05Z")
	m.ApplySidecar(newer)
	if v := m.View("A"); len(v.Hops) != 2 || v.RouteState != "verified" {
		t.Fatal("dated recovery did not restore new route", v)
	}
}
func TestRouteCoordinatesRequireActualJSONNumbers(t *testing.T) {
	m := verified(t)
	m.ApplySidecar(file(strings.Replace(routeFixture, "[3,4,0]", `["3",4,0]`, 1)))
	if v := m.View("A"); len(v.Hops) != 0 || v.RouteState != "stale" {
		t.Fatal("string coordinate presented as measured geometry", v)
	}
}
func TestRouteIncompleteArrivalClearsPreviousTarget(t *testing.T) {
	m := verified(t)
	arrive(t, m, "Fixture Alpha", "9007199254740993")
	m.ApplyEvent("A", event(t, `{"event":"FSDTarget","timestamp":"2026-01-01T00:00:05Z","Name":"Fixture Beta","SystemAddress":9007199254740994,"RemainingJumpsInRoute":1}`))
	m.ApplyEvent("A", event(t, `{"event":"FSDJump","timestamp":"2026-01-01T00:00:06Z","StarSystem":"Fixture Beta"}`))
	if v := m.View("A"); v.TargetSystem != "" || v.ReportedRemainingJumps != nil || v.TargetEvidence != "unknown" {
		t.Fatal("arrival retained pre-arrival target", v)
	}
}

func TestJumpBoostIsConsumedByHyperspaceArrival(t *testing.T) {
	m := NewModel()
	session(t, m, "a")
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:02Z","event":"Location","StarSystem":"Fixture Alpha","SystemAddress":101}`))
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:03Z","event":"JetConeBoost","BoostValue":4.000000}`))
	if got := m.View("a").Boost; got.Kind != "neutron" || got.Multiplier != 4 {
		t.Fatalf("missing witnessed neutron charge: %+v", got)
	}
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:04Z","event":"StartJump","JumpType":"Hyperspace"}`))
	if m.View("a").Boost.Multiplier != 4 {
		t.Fatal("charge cleared before the jump completed")
	}
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:05Z","event":"FSDJump","StarSystem":"Fixture Beta","SystemAddress":102}`))
	if got := m.View("a").Boost; got != (JumpBoost{}) {
		t.Fatalf("charge survived arrival: %+v", got)
	}
}

func TestInjectionIsScopedToTheCurrentSession(t *testing.T) {
	m := NewModel()
	session(t, m, "a")
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:02Z","event":"Location","StarSystem":"Fixture","SystemAddress":101}`))
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:03Z","event":"Synthesis","Name":"FSD Injection Standard"}`))
	if got := m.View("a").Boost; got.Kind != "standard" || got.Multiplier != 1.5 {
		t.Fatalf("missing witnessed injection: %+v", got)
	}
	m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:04Z","event":"JetConeBoost","BoostValue":4}`))
	if got := m.View("a").Boost; got.Kind != "unknown" || got.Multiplier != 0 {
		t.Fatalf("overlapping charge exposed a forecast: %+v", got)
	}
	session(t, m, "a")
	if m.View("a").Boost != (JumpBoost{}) {
		t.Fatal("charge leaked into a new session")
	}
}

// Game update 4.5 keeps the plotted route when the commander returns from
// the Nomad to the mothership (official notes, issue 90685). Vessel events
// never touched ERIDION's route; a NavRouteClear still does, so an older
// game version that clears the route is followed as before.
func TestRouteSurvivesTheNomadAndFollowsAnExplicitClear(t *testing.T) {
	m := verified(t)
	arrive(t, m, "Fixture Alpha", "9007199254740993")
	for i, body := range []string{
		`"event":"LaunchVessel","VesselType":"lander01","ID":9,"PlayerControlled":true`,
		`"event":"Loadout","Ship":"lander01","ShipID":9,"Modules":[]`,
		`"event":"VehicleSwitch","To":"Mothership"`,
		`"event":"DockVessel","ID":9`,
		`"event":"Loadout","Ship":"anaconda","ShipID":5,"Modules":[]`,
	} {
		m.ApplyEvent("A", event(t, fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:%02dZ",%s}`, 10+i, body)))
		if v := m.View("A"); len(v.Hops) != 2 || v.DestinationSystem != "Fixture Beta" || v.RouteState != "verified" {
			t.Fatalf("the route was lost at %s: %+v", body, v)
		}
	}
	m.ApplyEvent("A", event(t, `{"timestamp":"2026-01-01T00:00:20Z","event":"NavRouteClear"}`))
	if v := m.View("A"); len(v.Hops) != 0 || v.RouteState != "cleared" {
		t.Fatalf("an explicit clear was ignored: %+v", v)
	}
}

// 13 December (physical journal): the Mk II SCO drive reports JetConeBoost
// 6 at neutron stars and 3 at white dwarfs; both are witnessed charges.
func TestMkIIChargesAreRecognised(t *testing.T) {
	for value, want := range map[string]JumpBoost{"6.000000": {"neutron", 6}, "3.000000": {"white_dwarf", 3}, "2.5": {Kind: "unknown"}} {
		m := NewModel()
		session(t, m, "a")
		m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:02Z","event":"Location","StarSystem":"Fixture Alpha","SystemAddress":101}`))
		m.ApplyEvent("a", event(t, `{"timestamp":"2026-01-01T00:00:03Z","event":"JetConeBoost","BoostValue":`+value+`}`))
		if got := m.View("a").Boost; got != want {
			t.Errorf("BoostValue %s: %+v", value, got)
		}
	}
}
