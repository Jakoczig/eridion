package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

type g4fSpanshTransport struct {
	submitted atomic.Bool
	// 14 December: Spansh does not know the game destination (Fixture
	// Beta) once; the known system nearest it is Fixture Gamma.
	unknown atomic.Bool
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
		case r.Form.Get("to") == "Fixture Beta" && !f.unknown.Swap(true):
			status, body = http.StatusBadRequest, `{"error":"Could not find finishing system"}`
		case r.Form.Get("from") == "Fixture Alpha" && r.Form.Get("to") == "Fixture Gamma" && r.Form.Get("range") == "45" && !f.submitted.Swap(true):
			body = `{"job":"fixture-g4f-neutron","status":"queued"}`
		default:
			return nil, errors.New("unexpected synthetic Spansh submission")
		}
	case r.Method == http.MethodGet && r.URL.Path == "/api/results/fixture-g4f-neutron" && f.submitted.Load():
		body = `{"status":"ok","result":{"system_jumps":[{"system":"Fixture Alpha","id64":9007199254740993,"x":3,"y":4,"z":5,"jumps":0},{"system":"Fixture Gamma","id64":9007199254740995,"x":18,"y":15,"z":12,"jumps":1}]}}`
	case r.Method == http.MethodGet && r.URL.Path == "/api/nearest" && f.unknown.Load():
		body = `{"system":{"id64":9007199254740995,"name":"Fixture Gamma","x":18,"y":15,"z":12,"distance":9.3}}`
	default:
		return nil, errors.New("unexpected synthetic Spansh request")
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
