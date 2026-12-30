package providers

import (
	"context"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// EDSM's account, public reference and system lookups share one request per
// minute. The minute counts from when a request was sent, however long it
// took to get there after its slot was recorded.
func TestEDSMReadsAreSpacedFromDispatch(t *testing.T) {
	for name, send := range map[string]func(*followupRig){
		"account read":          func(r *followupRig) { _, _ = r.m.Read(context.Background(), "edsm", "flightlog", "") },
		"account test":          func(r *followupRig) { r.m.TestService(context.Background(), "edsm", "Fixture CMDR") },
		"public reference test": func(r *followupRig) { r.m.TestService(context.Background(), "edsm-reference", "") },
	} {
		for _, stall := range []time.Duration{20 * time.Second, 3 * time.Minute} {
			t.Run(name+" "+stall.String(), func(t *testing.T) {
				r := newFollowupRig(t)
				account("edsm")(r.m)
				readOn("edsm-reference")(r.m)
				r.reply(edsmLogs, 200, `{"msgnum":100,"logs":[]}`)
				r.reply(edsmStations, 200, `{"id64":10477373803,"stations":[]}`)
				// The clock jumps once, when it is first read after the admission.
				admitted, stalled := r.clock(), false
				r.m.opts.Now = func() time.Time {
					if at, _, err := r.db.ReadAvailability("edsm", r.clock()); err == nil && !stalled && at.After(r.clock()) {
						stalled = true
						r.advance(stall)
						// Another lookup asks while this one is still to be sent.
						if err := r.db.AuthorizeRead("edsm", "system", r.clock()); err == nil {
							t.Error("another lookup was admitted before this one was sent")
						}
					}
					return r.clock()
				}
				send(r)
				if r.requests() != 1 || !stalled {
					t.Fatalf("%d requests, stalled %v", r.requests(), stalled)
				}
				at, reason, err := r.db.ReadAvailability("edsm", r.clock())
				if err != nil || reason != history.WaitLocalSpacing || !at.Equal(admitted.Add(stall+time.Minute)) {
					t.Errorf("the next EDSM slot is %v after the request (%s, %v), not a minute", at.Sub(admitted.Add(stall)), reason, err)
				}
			})
		}
	}
}
