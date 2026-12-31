package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// orbitalCommunity stands in for EDSM in the 1.0.1 navigation regressions.
// It records one populated system, and the test chooses how it answers:
//
//	known    the recorded system; any other system is not recorded
//	empty    an empty object for every system
//	missing  404 for every system
//	slow     no answer until the caller gives up
//	down     no connection
type orbitalCommunity struct {
	mu    sync.Mutex
	mode  string
	calls map[string]int // by request path and system
}

const orbitalHarbour = "Fixture Harbour"

var orbitalReplies = map[string]string{
	"/api-v1/system": `{"name":"Fixture Harbour","id":77,"id64":9007199254750002,"coords":{"x":12,"y":20,"z":30}}`,
	"/api-system-v1/bodies": `{"id":77,"id64":9007199254750002,"name":"Fixture Harbour","bodyCount":2,"bodies":[
		{"bodyId":1,"name":"Fixture Harbour A","type":"Star","subType":"G (White-Yellow) Star","solarRadius":1,"distanceToArrival":0,"parents":[{"Null":0}]},
		{"bodyId":2,"name":"Fixture Harbour A 1","type":"Planet","subType":"Earth-like world","radius":6000,"distanceToArrival":500,"parents":[{"Star":1},{"Null":0}]}]}`,
	"/api-system-v1/stations": `{"id":77,"id64":9007199254750002,"name":"Fixture Harbour","stations":[
		{"name":"Fixture Coriolis","type":"Coriolis Starport","distanceToArrival":501.5},
		{"name":"Fixture Outpost","type":"Outpost","distanceToArrival":120000},
		{"name":"Fixture Settlement","type":"Odyssey Settlement","distanceToArrival":500}]}`,
}

func (c *orbitalCommunity) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "www.edsm.net" || r.Method != http.MethodGet {
		return nil, fmt.Errorf("unexpected synthetic community request %s", r.URL.Host)
	}
	c.mu.Lock()
	if c.calls == nil {
		c.calls = map[string]int{}
	}
	c.calls[r.URL.Path+" "+r.URL.Query().Get("systemName")]++
	mode := c.mode
	c.mu.Unlock()
	answer := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	switch mode {
	case "down":
		return nil, errors.New("synthetic community host is down")
	case "slow":
		<-r.Context().Done()
		return nil, r.Context().Err()
	case "missing":
		return answer(http.StatusNotFound, `{}`)
	}
	if body := orbitalReplies[r.URL.Path]; body != "" && mode == "known" && r.URL.Query().Get("systemName") == orbitalHarbour {
		return answer(http.StatusOK, body)
	}
	return answer(http.StatusOK, `{}`)
}

// command handles "community MODE" and "community report".
func (c *orbitalCommunity) command(line string) bool {
	mode, ok := strings.CutPrefix(line, "community ")
	if !ok {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if mode == "report" {
		calls := c.calls
		if calls == nil {
			calls = map[string]int{}
		}
		raw, _ := json.Marshal(map[string]any{"mode": c.mode, "calls": calls})
		fmt.Println("COMMUNITY " + string(raw))
		return true
	}
	c.mode = mode
	return true
}
