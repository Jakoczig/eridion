// Code generated for private durable reducer mementos; not a transport DTO.
// Regenerate deliberately when reducer state changes; CacheFormat invalidates old caches.
package shipstate

import (
	"github.com/Jakoczig/eridion/go/internal/memento"
)

const CacheFormat = "833f30bb0348e7a259b45f13f9d5198f52e06a8a4c015b4361471537761a3ccb"

type persistedstate struct {
	FV        View
	FVerified bool
	FFile     string
	FId       string
	FOffset   int64
	FSequence uint64
	FMemo     View
	FMemoID   string
	FVessel   *VesselView
	FDeployed string
}

func (v state) GobEncode() ([]byte, error) {
	return memento.Encode(persistedstate{FV: v.v, FVerified: v.verified, FFile: v.file, FId: v.id, FOffset: v.offset, FSequence: v.sequence, FMemo: v.memo, FMemoID: v.memoID, FVessel: v.vessel, FDeployed: v.deployed})
}
func (v *state) GobDecode(raw []byte) error {
	var p persistedstate
	if err := memento.Decode(raw, &p); err != nil {
		return err
	}
	v.v = p.FV
	v.verified = p.FVerified
	v.file = p.FFile
	v.id = p.FId
	v.offset = p.FOffset
	v.sequence = p.FSequence
	v.memo = p.FMemo
	v.memoID = p.FMemoID
	v.vessel = p.FVessel
	v.deployed = p.FDeployed
	return nil
}

type persistedModel struct {
	FStates map[string]*state
	FOrder  []string
}

func (v Model) GobEncode() ([]byte, error) {
	return memento.Encode(persistedModel{FStates: v.states, FOrder: v.order})
}
func (v *Model) GobDecode(raw []byte) error {
	var p persistedModel
	if err := memento.Decode(raw, &p); err != nil {
		return err
	}
	v.states = p.FStates
	v.order = p.FOrder
	return nil
}
