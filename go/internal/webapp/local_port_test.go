package webapp

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// The web view keeps display settings per origin, and the port is part of
// the origin: a restart on another port starts with none of them (G5D).

var localPortAssets = fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}

func startForPort(t *testing.T, dir string) *Server {
	t.Helper()
	s, err := StartLocalWithStorage(context.Background(), localPortAssets, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopForPort(t, s) })
	return s
}

func stopForPort(t *testing.T, s *Server) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestLocalOriginSurvivesARestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	first := startForPort(t, dir)
	url := first.URL()
	stopForPort(t, first)
	for i := range 3 {
		s := startForPort(t, dir)
		if s.URL() != url {
			t.Fatalf("restart %d: the address changed from %s to %s", i+1, url, s.URL())
		}
		stopForPort(t, s)
	}
}

// The helper process of the next test: it serves until it is killed.
func TestLocalPortHelper(t *testing.T) {
	dir := os.Getenv("ERIDION_LOCAL_PORT_HELPER")
	if dir == "" {
		t.Skip("only as a process of TestLocalOriginSurvivesAKilledProcess")
	}
	s, err := StartLocalWithStorage(context.Background(), localPortAssets, dir)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("serving " + s.URL() + "\n")
	time.Sleep(time.Minute)
}

func TestLocalOriginSurvivesAKilledProcess(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	run := func() string {
		c := exec.Command(os.Args[0], "-test.run=^TestLocalPortHelper$", "-test.v")
		c.Env = append(os.Environ(), "ERIDION_LOCAL_PORT_HELPER="+dir)
		out, err := c.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = c.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
		for lines := bufio.NewScanner(out); lines.Scan(); {
			if _, url, ok := strings.Cut(lines.Text(), "serving "); ok {
				// An open connection, as the window has when the process dies.
				conn, err := net.Dial("tcp4", strings.TrimPrefix(url, "http://"))
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				return url
			}
		}
		t.Fatal("the service did not start")
		return ""
	}
	first := run()
	if second := run(); second != first {
		t.Fatalf("after an unexpected end the address changed from %s to %s", first, second)
	}
}

func TestLocalPortTakenByAnotherProgram(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	first := startForPort(t, dir)
	url := first.URL()
	stopForPort(t, first)

	other, err := net.Listen("tcp4", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	second := startForPort(t, dir)
	spare := second.URL()
	if spare == url {
		t.Fatal("two programs on one port")
	}
	stopForPort(t, second)
	// The other program stays: the replacement is as constant as the first.
	third := startForPort(t, dir)
	if third.URL() != spare {
		t.Fatalf("the replacement changed from %s to %s", spare, third.URL())
	}
	stopForPort(t, third)
	// It is gone: the settings made at the first address are back.
	other.Close()
	if fourth := startForPort(t, dir); fourth.URL() != url {
		t.Fatalf("the first address was not taken again: %s", fourth.URL())
	}
}

func TestLocalPortRecordIsCheckedAndBounded(t *testing.T) {
	for name, content := range map[string]string{
		"damaged": "{", "empty": "", "another version": `{"version":9,"ports":[25000]}`,
		"privileged": `{"version":1,"ports":[80]}`, "out of range": `{"version":1,"ports":[70000,-1]}`,
	} {
		dir := filepath.Join(t.TempDir(), "profile")
		if err := privatefs.Write(dir, localPortFile, []byte(content)); err != nil {
			t.Fatal(err)
		}
		s := startForPort(t, dir)
		url := s.URL()
		stopForPort(t, s)
		if again := startForPort(t, dir); again.URL() != url {
			t.Errorf("%s: the record was not repaired", name)
		}
	}
	ports := []int{}
	for p := range 10 {
		ports = rememberLocalPort(ports, 21000+p)
	}
	if len(ports) != localPortsKept || ports[0] != 21000 || ports[len(ports)-1] != 21009 {
		t.Fatalf("ports kept: %v", ports)
	}
}

// A second ERIDION on the same profile is refused; it must not replace the
// address of the running one.
func TestRefusedSecondStartKeepsTheAddress(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "profile")
	first := startForPort(t, dir)
	before, err := privatefs.Read(dir, localPortFile)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := StartLocalWithStorage(context.Background(), localPortAssets, dir); err == nil {
		stopForPort(t, s)
		t.Fatal("two services on one profile")
	}
	after, err := privatefs.Read(dir, localPortFile)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the record changed from %s to %s (%v)", before, after, err)
	}
	url := first.URL()
	stopForPort(t, first)
	if s := startForPort(t, dir); s.URL() != url {
		t.Fatal("the address changed")
	}
}

func TestLocalPortDoesNotMakeAProfileUsed(t *testing.T) {
	dir := t.TempDir()
	if err := privatefs.Write(dir, localPortFile, []byte(`{"version":1,"ports":[25000]}`)); err != nil {
		t.Fatal(err)
	}
	if !freshProfile(dir) {
		t.Fatal("an address alone is not a used profile")
	}
}

// With a constant origin a page kept by the web view would outlive an
// update: every page is asked for again.
func TestPagesAreNotKeptAcrossAnUpdate(t *testing.T) {
	s := startForPort(t, filepath.Join(t.TempDir(), "profile"))
	r, err := http.Get(s.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if got := r.Header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control: %q", got)
	}
}
