package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

type g4fSpanshTransport struct {
	// submissions of Fixture Alpha → Fixture Gamma: the first calculation
	// and (16 December) the one-click recalculation to the suggested
	// destination; any further one is unexpected.
	submissions atomic.Int32
	// 14 December: Spansh does not know the game destination (Fixture
	// Beta) once; the known system nearest it is Fixture Gamma.
	unknown atomic.Bool
	// 16 December: both endpoints unknown. Spansh first names the start
	// (Fixture Alpha, whose nearest known system is Fixture Delta), then,
	// from Fixture Delta, the destination.
	unknownStart atomic.Bool
}

func (f *g4fSpanshTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "spansh.co.uk" {
		return (legacyFeedTransport{}).RoundTrip(r)
	}
	status := http.StatusOK
	var body string
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/route":
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		switch {
		case r.Form.Get("from") == "Fixture Alpha" && r.Form.Get("to") == "Fixture Beta" && r.Form.Get("range") == "45" && !f.unknownStart.Swap(true):
			status, body = http.StatusBadRequest, `{"error":"Could not find starting system"}`
		case r.Form.Get("from") == "Fixture Delta" && r.Form.Get("to") == "Fixture Beta" && r.Form.Get("range") == "45" && f.unknownStart.Load() && !f.unknown.Swap(true):
			status, body = http.StatusBadRequest, `{"error":"Could not find finishing system"}`
		case r.Form.Get("from") == "Fixture Alpha" && r.Form.Get("to") == "Fixture Gamma" && r.Form.Get("range") == "45" && f.submissions.Add(1) <= 2:
			body = `{"job":"fixture-g4f-neutron","status":"queued"}`
		case r.Form.Get("from") == "Fixture Delta" && r.Form.Get("to") == "Fixture Gamma" && r.Form.Get("range") == "45" && f.unknown.Load() && f.submissions.Add(1) <= 2:
			body = `{"job":"fixture-g4f-recalculated","status":"queued"}`
		default:
			return nil, errors.New("unexpected synthetic Spansh submission")
		}
	case r.Method == http.MethodGet && r.URL.Path == "/api/results/fixture-g4f-neutron" && f.submissions.Load() > 0:
		body = `{"status":"ok","result":{"system_jumps":[{"system":"Fixture Alpha","id64":9007199254740993,"x":3,"y":4,"z":5,"jumps":0},{"system":"Fixture Gamma","id64":9007199254740995,"x":18,"y":15,"z":12,"jumps":1}]}}`
	case r.Method == http.MethodGet && r.URL.Path == "/api/results/fixture-g4f-recalculated" && f.unknown.Load():
		body = `{"status":"ok","result":{"system_jumps":[{"system":"Fixture Delta","id64":9007199254740998,"x":4,"y":5,"z":6,"jumps":0},{"system":"Fixture Gamma","id64":9007199254740995,"x":18,"y":15,"z":12,"jumps":1}]}}`
	case r.Method == http.MethodGet && r.URL.Path == "/api/nearest" && r.URL.Query().Get("z") == "5.00000" && f.unknownStart.Load():
		body = `{"system":{"id64":9007199254740998,"name":"Fixture Delta","x":4,"y":5,"z":6,"distance":2.1}}`
	case r.Method == http.MethodGet && r.URL.Path == "/api/nearest" && r.URL.Query().Get("z") == "0.00000" && f.unknown.Load():
		body = `{"system":{"id64":9007199254740995,"name":"Fixture Gamma","x":18,"y":15,"z":12,"distance":9.3}}`
	default:
		return nil, errors.New("unexpected synthetic Spansh request")
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
