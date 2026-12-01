package community

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

func TestAstronomyProviderFailureMatrix(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	profile := t.TempDir()
	storeDir := t.TempDir()
	store, err := history.Open(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	next := ""
	transport := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch next {
		case "offline":
			return nil, errors.New("synthetic outage")
		case "malformed":
			body = "["
		case "missing":
			body = "{}"
		case "partial":
			body = `{"name":"Fixture Partial","id64":2,"bodies":[]}`
		case "limited":
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"120"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		default:
			body = `{"name":"Fixture Alpha","id64":1,"bodyCount":1,"bodies":[{"bodyId":0,"name":"Fixture Alpha A","type":"Star"}]}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	newManager := func(db *history.Store) *Manager {
		m := NewWithClock(profile, transport, func() time.Time { return clock })
		if err := m.AttachHistory(db); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := newManager(store)
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if view := m.Refresh(ctx, "Fixture Alpha", "1"); view.Status != "cached" || len(view.Bodies) != 1 {
		t.Fatalf("%+v", view)
	}
	clock = clock.Add(7 * time.Hour)
	next = "offline"
	if view := m.Refresh(ctx, "Fixture Alpha", "1"); view.Status != "stale" || len(view.Bodies) != 1 {
		t.Fatalf("%+v", view)
	}
	for _, test := range []struct{ next, name, id, status string }{
		{"missing", "Fixture Missing", "3", "not_recorded"},
		{"partial", "Fixture Partial", "2", "partial"},
		{"malformed", "Fixture Malformed", "4", "unavailable"},
		{"limited", "Fixture Limited", "5", "rate_limited"},
	} {
		clock = clock.Add(time.Minute)
		next = test.next
		m.Refresh(ctx, test.name, test.id)
		if current := m.AstronomyStatus(test.name, test.id); current != test.status {
			t.Fatalf("%s: %s", test.next, current)
		}
	}
	m.Close()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = history.Open(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m = newManager(store)
	defer m.Close()
	next = "offline"
	if view := m.View("Fixture Alpha", "1"); view.Status != "stale" || len(view.Bodies) != 1 {
		t.Fatalf("restart %+v", view)
	}
	if err := store.AuthorizeRead("edsm", "body", clock.Add(61*time.Second)); !errors.Is(err, history.ErrProviderCooldown) {
		t.Fatalf("backoff lost across restart: %v", err)
	}
}
