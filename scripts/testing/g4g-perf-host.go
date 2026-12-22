// Build this instrumented host in a disposable copy of a revision's go/cmd tree.
// It runs the real canonical web service and points it at a synthetic journal.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Jakoczig/eridion/go/internal/frontend"
	"github.com/Jakoczig/eridion/go/internal/webapp"
)

var hopName = regexp.MustCompile(`^Perf Route Hop (\d{3})$`)

type astronomyFixture struct {
	profile string
	start   time.Time
	// faults (ERIDION_PERF_FAULTS=1, G4I workload): route hops answer as
	// unrecorded, incomplete, failed, rate limited or slowly, by index.
	faults bool
	calls  atomic.Int64
}

// Move mock time past the lookup cooldown as each mock request starts.
// The production worker schedule and cooldown stay in use.
func (f *astronomyFixture) now() time.Time {
	return f.start.Add(time.Duration(f.calls.Load()) * time.Minute)
}

func (f *astronomyFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	name := req.URL.Query().Get("systemName")
	if req.URL.Host == "www.edsm.net" && req.URL.Path == "/api-v1/systems" {
		// G4I route metadata batch: the synthetic hops are known, nothing else.
		f.calls.Add(1)
		known := []string{}
		for _, n := range req.URL.Query()["systemName[]"] {
			if match := hopName.FindStringSubmatch(n); match != nil {
				index, _ := strconv.Atoi(match[1])
				known = append(known, fmt.Sprintf(`{"name":%q,"id64":%d}`, n, 7100001+index))
			}
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("[" + strings.Join(known, ",") + "]"))}, nil
	}
	if req.URL.Host != "www.edsm.net" || req.URL.Path != "/api-system-v1/bodies" {
		return nil, fmt.Errorf("unexpected synthetic astronomy request for %s", req.URL.Host)
	}
	index := 0
	if name != "Perf Surface System" {
		match := hopName.FindStringSubmatch(name)
		if match == nil {
			// Mock time also moves for a refused system, as real time would.
			f.calls.Add(1)
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}"))}, nil
		}
		index, _ = strconv.Atoi(match[1])
	}
	f.calls.Add(1)
	if f.faults && index > 0 {
		reply := func(code int, body string, header http.Header) (*http.Response, error) {
			if header == nil {
				header = make(http.Header)
			}
			return &http.Response{StatusCode: code, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		switch {
		case index%17 == 0:
			return reply(429, "", http.Header{"Retry-After": {"30"}})
		case index%10 == 3:
			return reply(200, "{}", nil)
		case index%10 == 5:
			return reply(200, fmt.Sprintf(`{"name":%q,"id64":%d,"bodies":[]}`, name, 7100001+index), nil)
		case index%10 == 7:
			return reply(503, "", nil)
		case index%13 == 0:
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(7 * time.Second):
			}
		}
	}
	log, err := os.OpenFile(filepath.Join(f.profile, "mock-requests.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	err = json.NewEncoder(log).Encode(map[string]string{"system": name})
	if closeErr := log.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	body := fmt.Sprintf(`{"name":%q,"id64":%d,"bodyCount":1,"bodies":[{"bodyId":0,"name":%q,"type":"Star","subType":"G (White-Yellow) Star"}]}`, name, 7100001+index, name+" A")
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func main() {
	journal := flag.String("journal", "", "synthetic journal directory")
	profile := flag.String("profile", "", "disposable profile directory")
	flag.Parse()
	if *journal == "" || *profile == "" {
		panic("-journal and -profile are required")
	}
	assets, err := frontend.FS()
	if err != nil {
		panic(err)
	}
	// G4H: the diagnostic log as in the app; ERIDION_PERF_VERBOSE=1 measures
	// verbose logging, and ERIDION_PERF_LOG_STATS appends what it wrote.
	_ = diaglog.Init(*profile, os.Getenv("ERIDION_PERF_VERBOSE") == "1")
	defer func() {
		if path := os.Getenv("ERIDION_PERF_LOG_STATS"); path != "" {
			stats := diaglog.CurrentStats()
			var onDisk int64
			files, _ := filepath.Glob(filepath.Join(*profile, "logs", "*"))
			for _, f := range files {
				if info, err := os.Stat(f); err == nil {
					onDisk += info.Size()
				}
			}
			line, _ := json.Marshal(map[string]any{"verbose": stats.Verbose, "bytesWritten": stats.BytesWritten, "bytesOnDisk": onDisk, "records": len(diaglog.Recent(0))})
			if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				_, _ = f.Write(append(line, '\n'))
				f.Close()
			}
		}
		diaglog.Close()
	}()
	fixture := &astronomyFixture{profile: *profile, start: time.Now(), faults: os.Getenv("ERIDION_PERF_FAULTS") == "1"}
	clock := fixture.now
	if os.Getenv("ERIDION_PERF_REAL_CLOCK") == "1" {
		clock = nil // the production clock and spacing (G4I workload)
	}
	server, err := webapp.StartLocalWithOptions(context.Background(), assets, webapp.Options{
		StorageDir: *profile, JournalDir: *journal,
		LANRemote: true, LegacyTrial: true,
		EnableJournal: true, EnableNavigation: true, EnableDashboard: true, EnableParity: true, EnableExploration: true,
		FixtureWholeRoute: true, CommunityClient: &http.Client{Transport: fixture}, CommunityNow: clock,
	})
	if path := os.Getenv("ERIDION_PERF_STATS"); path != "" {
		// One JSON line per second: goroutines and heap (G4I workload).
		go func() {
			out, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				return
			}
			defer out.Close()
			for range time.Tick(time.Second) {
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				line, _ := json.Marshal(map[string]any{"t": time.Now().UnixMilli(), "goroutines": runtime.NumGoroutine(), "heapMiB": float64(m.HeapAlloc) / (1 << 20), "gc": m.NumGC})
				_, _ = out.Write(append(line, '\n'))
			}
		}()
	}
	if err != nil {
		panic(err)
	}
	// The stored launcher setting applies at server start; the measurement
	// switch wins afterwards.
	diaglog.SetVerbose(os.Getenv("ERIDION_PERF_VERBOSE") == "1")
	fmt.Println("PERF_HOST_URL=" + server.URL())
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() && scanner.Text() != "quit" {
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Close(ctx); err != nil {
		panic(err)
	}
}
