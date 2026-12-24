// Code generated for private durable reducer mementos; not a transport DTO.
// Regenerate deliberately when reducer state changes; CacheFormat invalidates old caches.
package activitystate

import (
	"github.com/Jakoczig/eridion/go/internal/memento"
	time "time"
)

const CacheFormat = "2fdf00fd00992f628f7c6f1e85f479ecb44dafb7f3eb342edee6f7bdd02eaccf"

type persistedstate struct {
	FInMiningRing  bool
	FMiningAddress string
	FV             View
	FVerified      bool
	FFile          string
	FPath          string
	FFid           string
	FOffset        int64
	FSequence      uint64
	FLast          time.Time
	FMissions      map[string]MissionCard
	FMissionOrder  []string
	FTerminal      map[string]bool
}

func (v state) GobEncode() ([]byte, error) {
	return memento.Encode(persistedstate{FInMiningRing: v.inMiningRing, FMiningAddress: v.miningAddress, FV: v.v, FVerified: v.verified, FFile: v.file, FPath: v.path, FFid: v.fid, FOffset: v.offset, FSequence: v.sequence, FLast: v.last, FMissions: v.missions, FMissionOrder: v.missionOrder, FTerminal: v.terminal})
}
func (v *state) GobDecode(raw []byte) error {
	var p persistedstate
	if err := memento.Decode(raw, &p); err != nil {
		return err
	}
	v.inMiningRing = p.FInMiningRing
	v.miningAddress = p.FMiningAddress
	v.v = p.FV
	v.verified = p.FVerified
	v.file = p.FFile
	v.path = p.FPath
	v.fid = p.FFid
	v.offset = p.FOffset
	v.sequence = p.FSequence
	v.last = p.FLast
	v.missions = p.FMissions
	v.missionOrder = p.FMissionOrder
	v.terminal = p.FTerminal
	return nil
}

type persistedModel struct {
	FStates map[string]*state
	FOrder  []string
	FActive string
}

func (v Model) GobEncode() ([]byte, error) {
	return memento.Encode(persistedModel{FStates: v.states, FOrder: v.order, FActive: v.active})
}
func (v *Model) GobDecode(raw []byte) error {
	var p persistedModel
	if err := memento.Decode(raw, &p); err != nil {
		return err
	}
	v.states = p.FStates
	v.order = p.FOrder
	v.active = p.FActive
	return nil
}
