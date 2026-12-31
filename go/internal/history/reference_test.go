package history

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestReferenceCacheTTLThrottleAndExactNearestDistance(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	if err = s.AuthorizeRead("spansh", "station", now); err != nil {
		t.Fatal(err)
	}
	if s.AuthorizeRead("spansh", "system", now.Add(time.Second)) == nil {
		t.Fatal("cross-kind throttle bypass")
	}
	if err = s.SaveReference(ctx, "spansh", "system/9007199254740993", json.RawMessage(`{"facts":[]}`), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if raw, err := s.CachedReference("spansh", "system/9007199254740993", now.Add(2*time.Hour)); err != nil || raw != nil {
		t.Fatal("expired reference served")
	}
	s.writer.Exec("INSERT INTO systems VALUES('9007199254740993','Fixture',0,0,0)")
	station := StationReference{Provider: "spansh", MarketID: "18446744073709551615", SystemAddress: "9007199254740994", SystemName: "Fixture other", Name: "Fixture port", Coordinates: [3]float64{3, 4, 0}, Services: map[string]bool{"repair": true}, Fetched: now.Format(time.RFC3339Nano), Expires: now.Add(time.Hour).Format(time.RFC3339Nano)}
	if err = s.SaveStation(station); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Nearest(ctx, "9007199254740993", "repair", 10, now)
	if err != nil || len(rows) != 1 || rows[0].DistanceLY != 5 || rows[0].MarketID != "18446744073709551615" || rows[0].ArrivalLS != nil {
		t.Fatalf("nearest: %+v %v", rows, err)
	}
	rows, err = s.Nearest(ctx, "9007199254740993", "shipyard", 10, now)
	if err != nil || len(rows) != 0 {
		t.Fatal("unknown service fabricated")
	}
}

// The time of a dispatch replaces that of its admission, on its own budget
// and forward only.
func TestDispatchMovesOnlyItsOwnAdmissionForward(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	next := func(budget string) time.Duration {
		t.Helper()
		at, _, err := s.ReadAvailabilityEvery(budget, "", now, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return at.Sub(now)
	}
	if s.RecordDispatch("edsm", now) == nil {
		t.Error("a request that was never admitted was recorded")
	}
	for _, budget := range []string{"edsm", "edsm-astronomy"} {
		if err := s.AuthorizeReadEvery(budget, "", "system", now, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ sent, next time.Duration }{{-time.Hour, time.Minute}, {0, time.Minute}, {1500 * time.Millisecond, 61500 * time.Millisecond}, {time.Second, 61500 * time.Millisecond}} {
		if err := s.RecordDispatch("edsm", now.Add(c.sent)); err != nil {
			t.Fatal(err)
		}
		if got := next("edsm"); got != c.next {
			t.Errorf("sent after %v: the next slot is in %v, not %v", c.sent, got, c.next)
		}
	}
	if next("edsm-astronomy") != time.Minute {
		t.Error("another budget moved")
	}
}

// Between its admission and its sending a request keeps its budget, however
// long that takes: a second one would otherwise be sent right beside it.
func TestAnAdmittedRequestKeepsItsBudgetUntilItIsSent(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	release, err := s.AuthorizeDispatch("edsm", "", "system", now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if _, err := s.AuthorizeDispatch("edsm", "", "system", now, time.Minute); err != ErrProviderCooldown {
		t.Errorf("a second request was admitted before the first was sent: %v", err)
	}
	if err := s.AuthorizeRead("edsm", "system", now); err != ErrProviderCooldown {
		t.Errorf("a request of another kind was admitted before the first was sent: %v", err)
	}
	if at, reason, err := s.ReadAvailability("edsm", now); err != nil || !at.Equal(now.Add(time.Minute)) || reason != WaitLocalSpacing {
		t.Errorf("the slot is shown as open at %v (%s, %v)", at, reason, err)
	}
	if err := s.RecordNestedRead("edsm", "bodies", now); err != nil {
		t.Errorf("a nested request was refused: %v", err)
	}
	if err := s.AuthorizeReadEvery("edsm-astronomy", "edsm", "system", now, time.Second); err != nil {
		t.Errorf("another budget was held: %v", err)
	}
	// Given up or sent: the time decides again. Releasing twice, late, does
	// not end the hold of the next request.
	release()
	now = now.Add(time.Minute)
	next, err := s.AuthorizeDispatch("edsm", "", "system", now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	release()
	now = now.Add(time.Hour)
	if err := s.AuthorizeRead("edsm", "system", now); err != ErrProviderCooldown {
		t.Errorf("an old release ended the hold of a later request: %v", err)
	}
	next()
	if err := s.AuthorizeRead("edsm", "system", now); err != nil {
		t.Error(err)
	}
}
