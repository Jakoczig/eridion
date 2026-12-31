package activitystate

import (
	"bytes"
	"encoding/json"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

// RestoreStartup changes snapshot fields only after the normal LoadGame reset.
// It never changes the source cursor/session clock or counts activity twice.
func (m *Model) RestoreStartup(key string, load journal.Event, batch journal.StartupBatch) {
	s := m.states[key]
	if s == nil || !s.verified || s.fid != load.FID || s.file != load.Position.FileID || s.path != load.Position.Path || s.offset != load.Position.Offset || s.sequence != load.Position.Sequence {
		return
	}
	for _, e := range batch.Events(load) {
		switch e.Type {
		case "Rank", "Progress", "Reputation", "EngineerProgress":
		default:
			continue
		}
		var d map[string]any
		decoder := json.NewDecoder(bytes.NewReader(e.Raw))
		decoder.UseNumber()
		if decoder.Decode(&d) != nil {
			return
		}
		probe := state{v: empty("journal_last_known")}
		probe.commander(e, d)
		rows, isRoster := d["Engineers"].([]any)
		if isRoster && len(rows) != len(probe.v.Commander.Engineers) {
			continue // a duplicated or unnamed row: the roster is not trusted
		}
		// 12 December (final round): within a roster whose every row names
		// one engineer, a progress or rank value the model does not
		// recognise no longer discards the whole roster; that engineer is
		// shown without it and the evidence is partial.
		if probe.v.Commander.Evidence == "partial" && !(e.Type == "EngineerProgress" && isRoster) {
			continue
		}
		s.commander(e, d)
	}
}
