package diaglog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactionNeverStoresSecrets(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, true); err != nil {
		t.Fatal(err)
	}
	defer Close()
	secret := "0123456789abcdef0123456789abcdef01234567"
	Info("provider.request", "GET https://www.edsm.net/api-logs-v1/get-logs?commanderName=X&apiKey="+secret,
		"apiKey", secret, "Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig", "refresh_token", "rt-123456789",
		"url", "https://auth.frontierstore.net/token?code=abcdef123456&state=xyz987654", "error", errors.New("header Authorization: Bearer abcdefghijk123"),
		"endpoint", Endpoint("https://inara.cz/inapi/v1/?key=hidden"), "status", 200)
	Warn("provider.body", "request body", "body", map[string]any{"header": map[string]any{"APIkey": secret}})
	for _, check := range []func() string{
		func() string { b, _ := os.ReadFile(filepath.Join(dir, "logs", FileName)); return string(b) },
		func() string { return string(Export(context.Background(), 0)) },
	} {
		text := check()
		for _, leaked := range []string{secret, "eyJhbGciOiJIUzI1NiJ9", "rt-123456789", "abcdef123456", "xyz987654", "abcdefghijk123", "hidden"} {
			if strings.Contains(text, leaked) {
				t.Fatalf("secret %q stored: %s", leaked, text)
			}
		}
		if !strings.Contains(text, `"status":200`) || !strings.Contains(text, "https://inara.cz/inapi/v1/") {
			t.Fatalf("useful context lost: %s", text)
		}
	}
	if c := Commander("SYNTHETIC-A"); c == "" || strings.Contains(c, "SYNTHETIC") {
		t.Fatalf("commander identifier not hashed: %q", c)
	}
}

func TestVerboseGatesDebugOnly(t *testing.T) {
	if err := Init(t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	defer Close()
	Debug("journal.poll", "idle")
	Info("app.start", "started")
	Warn("provider.failure", "failed")
	if got := len(Recent(0)); got != 2 {
		t.Fatalf("debug kept while verbose off: %d records", got)
	}
	SetVerbose(true)
	Debug("journal.poll", "kept")
	recent := Recent(0)
	if recent[len(recent)-1].Event != "journal.poll" || !Verbose() {
		t.Fatalf("verbose debug not kept: %+v", recent)
	}
}

func TestRotationIsBounded(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, true); err != nil {
		t.Fatal(err)
	}
	defer Close()
	payload := strings.Repeat("x", 400)
	for i := 0; i < (MaxFileBytes/400)*6; i++ {
		Debug("load.test", payload, "i", i)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "logs", FileName+"*"))
	if len(files) != Keep+1 {
		t.Fatalf("files = %v, want %d", files, Keep+1)
	}
	var total int64
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > MaxFileBytes {
			t.Fatalf("%s is %d bytes, above %d", f, info.Size(), MaxFileBytes)
		}
		total += info.Size()
	}
	if total > MaxFileBytes*(Keep+1) {
		t.Fatalf("log uses %d bytes", total)
	}
	if exported := Export(context.Background(), 1<<20); len(exported) > 1<<20 || !strings.HasSuffix(string(exported), "\n") {
		t.Fatalf("export not bounded to whole lines: %d bytes", len(exported))
	}
}

func TestRingKeepsNewestAndChangesSuppressRepeats(t *testing.T) {
	if err := Init("", true); err != nil {
		t.Fatal(err)
	}
	defer Close()
	for i := 0; i < ringSize+10; i++ {
		Info("tick", "", "i", i)
	}
	r := Recent(5)
	if len(r) != 5 || r[4].Attrs["i"] != ringSize+9 {
		t.Fatalf("ring order: %+v", r)
	}
	var c Changes
	if !c.Changed("source", "live") || c.Changed("source", "live") || !c.Changed("source", "waiting") {
		t.Fatal("change tracking")
	}
}

// 11 December export: operation lifecycle names were hidden. They are shown;
// anything else logged as "state" (an OAuth state value) stays redacted.
func TestOperationStatesAreReadable(t *testing.T) {
	for _, state := range []string{"confirmed", "cancelled", "rejected", "waiting_focus"} {
		if got := redactValue("state", state); got != state {
			t.Errorf("%s logged as %v", state, got)
		}
	}
	for _, secret := range []string{"xyz987654", "Confirmed-0123456789", "", "running "} {
		if got := redactValue("state", secret); got != "[REDACTED]" {
			t.Errorf("state %q logged as %v", secret, got)
		}
	}
	if got := redactValue("token", "confirmed"); got != "[REDACTED]" {
		t.Errorf("a token logged as %v", got)
	}
}
