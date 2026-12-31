package gamestate

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Owner-attested sessions through real journal ingestion (12 December,
// final round). The transport is a mock that answers with a Date header and
// records uploads; nothing leaves the process. The commander ID has the
// Frontier shape but is synthetic.
const sessionFID = "F9000001"

type memoryVault struct {
	v map[string]providers.Credential
}

func (v *memoryVault) Load() (map[string]providers.Credential, error) { return v.v, nil }
func (v *memoryVault) Save(c map[string]providers.Credential) error   { v.v = c; return nil }

type sessionTransport struct {
	mu      sync.Mutex
	uploads []string
}

func (s *sessionTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	header := http.Header{"Date": {time.Now().UTC().Format(http.TimeFormat)}}
	if r.Method != "POST" {
		return &http.Response{StatusCode: 405, Header: header, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.uploads = append(s.uploads, string(body))
	s.mu.Unlock()
	return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader("OK"))}, nil
}

func (s *sessionTransport) count(text string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, u := range s.uploads {
		if strings.Contains(u, text) {
			n++
		}
	}
	return n
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func TestSharedSessionThroughJournalIngestion(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	path := filepath.Join(dir, "Journal."+now.Add(-time.Minute).Format("2006-01-02T150405")+".01.log")
	// The startup contents (history) are never published and offer nothing.
	if err := os.WriteFile(path, []byte(strings.Replace(journalHead(now.Add(-time.Minute), sessionFID), "4.1.0.0", "4.5.0.0", 1)+jump("Session History", now.Add(-time.Minute))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	outbound := &sessionTransport{}
	ctx, cancel := context.WithCancel(context.Background())
	manager := providers.New(ctx, profile, providers.Options{RequireHistory: true, Vault: &memoryVault{}, Client: &http.Client{Transport: outbound}})
	ready := make(chan error, 1)
	svc, err := NewService(Options{StorageDir: profile, Directory: dir, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		OnHistoryReady: func(db *history.Store, seed history.ProviderSeed) { ready <- manager.AttachHistory(db, seed) },
		ProviderEvent:  manager.Observe, ProviderSidecar: manager.ObserveSidecar})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- svc.Run(ctx) }()
	defer func() { manager.Close(); cancel(); <-done }()
	waitStateWithin(t, svc, 15*time.Second, func(v Summary) bool { return !v.ImportInProgress && v.SourceState == "live" })
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	manager.PinAccount(sessionFID)
	if err := manager.ActivateAccount(sessionFID, false); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetPublicationPolicy(sessionFID, "Live"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Configure("eddn", providers.Config{Upload: true, Categories: []string{"travel"}}); err != nil {
		t.Fatal(err)
	}
	if v := manager.PublicationSessionView(); v.State != "waiting" {
		t.Fatalf("startup history offered a session: %+v", v)
	}
	// The game loads a session: an appended LoadGame.
	read := svc.Snapshot().EventsRead
	appendLine(t, path, `{"event":"LoadGame","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`","FID":"`+sessionFID+`","Commander":"Fixture"}`)
	waitState(t, svc, func(v Summary) bool { return v.EventsRead > read })
	appendLine(t, path, jump("Session Before Sharing", time.Now()))
	deadline := time.Now().Add(5 * time.Second)
	var offer providers.PublicationSession
	for offer = manager.PublicationSessionView(); offer.State != "offered" && time.Now().Before(deadline); offer = manager.PublicationSessionView() {
		time.Sleep(10 * time.Millisecond)
	}
	if offer.State != "offered" {
		t.Fatalf("no session offered: %+v", offer)
	}
	manager.CheckPublicationClock(context.Background())
	if v, err := manager.AttestPublicationSession(offer.ID); err != nil || v.State != "sharing" {
		t.Fatalf("share: %+v %v", v, err)
	}
	// Records stamped in the second of the confirmation are not published.
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second + 20*time.Millisecond)))
	appendLine(t, path, jump("Session Shared", time.Now()))
	for deadline = time.Now().Add(5 * time.Second); outbound.count("Session Shared") == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	if outbound.count("Session Shared") != 1 || outbound.count("Session Before Sharing") != 0 || outbound.count("Session History") != 0 {
		t.Fatalf("uploads after sharing: %v", outbound.uploads)
	}

	// A sync client copies the live journal into another file. The copy is
	// recognised and its records, including the one already sent, are never
	// sent again.
	copied, _ := os.ReadFile(path)
	if err := os.WriteFile(filepath.Join(dir, "Journal."+now.Format("2006-01-02T150405")+".01.log"), copied, 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if outbound.count("Session Shared") != 1 {
		t.Fatalf("a copied record was sent again: %v", outbound.uploads)
	}
	// A different journal restored into the folder (records with current
	// timestamps): its contents are not appends to the shared file, so the
	// shared session ends and nothing more is sent.
	read = svc.Snapshot().EventsRead
	restored := strings.Replace(journalHead(time.Now().UTC(), sessionFID), "4.1.0.0", "4.5.0.0", 1) + jump("Restored Fresh", time.Now()) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "Journal."+now.Add(time.Second).Format("2006-01-02T150405")+".01.log"), []byte(restored), 0600); err != nil {
		t.Fatal(err)
	}
	waitState(t, svc, func(v Summary) bool { return v.EventsRead > read })
	appendLine(t, path, jump("Session After Restore", time.Now()))
	time.Sleep(time.Second)
	if outbound.count("Restored Fresh") != 0 || outbound.count("Session After Restore") != 0 {
		t.Fatalf("uploads after a restored journal: %v", outbound.uploads)
	}
	if v := manager.PublicationSessionView(); v.State == "sharing" {
		t.Fatalf("a restored journal did not end the shared session: %+v", v)
	}
}
