// Code generated for private durable reducer mementos; not a transport DTO.
// Regenerate deliberately when reducer state changes; CacheFormat invalidates old caches.
package navcontext

import (
	"github.com/Jakoczig/eridion/go/internal/memento"
	time "time"
)

const CacheFormat = "39c022492d1e2b25643590e2d750f63b3878e92a6118f791c8087394b4489998"

type persistedstate struct {
	FVerified bool
	FArrived  bool
	FSession  time.Time
	FLast     time.Time
	FModeAt   time.Time
	FStatusAt time.Time
	FSeq      uint64
	FFile     string
	FCurrent  *Point
	FPoints   []Point
	FMode     string
	FEpisode  string
}

func (v state) GobEncode() ([]byte, error) {
	return memento.Encode(persistedstate{FVerified: v.verified, FArrived: v.arrived, FSession: v.session, FLast: v.last, FModeAt: v.modeAt, FStatusAt: v.statusAt, FSeq: v.seq, FFile: v.file, FCurrent: v.current, FPoints: v.points, FMode: v.mode, FEpisode: v.episode})
}
func (v *state) GobDecode(raw []byte) error {
	var p persistedstate
	if err := memento.Decode(raw, &p); err != nil {
		return err
	}
	v.verified = p.FVerified
	v.arrived = p.FArrived
	v.session = p.FSession
	v.last = p.FLast
	v.modeAt = p.FModeAt
	v.statusAt = p.FStatusAt
	v.seq = p.FSeq
	v.file = p.FFile
	v.current = p.FCurrent
	v.points = p.FPoints
	v.mode = p.FMode
	v.episode = p.FEpisode
	return nil
}

type persistedModel struct {
	FStates map[string]*state
	FOrder  []string
	FSerial uint64
}

func (v Model) GobEncode() ([]byte, error) {
	return memento.Encode(persistedModel{FStates: v.states, FOrder: v.order, FSerial: v.serial})
}
func (v *Model) GobDecode(raw []byte) error {
	var p persistedModel
	if err := memento.Decode(raw, &p); err != nil {
		return err
	}
	v.states = p.FStates
	v.order = p.FOrder
	v.serial = p.FSerial
	return nil
}
