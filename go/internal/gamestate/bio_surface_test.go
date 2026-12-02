package gamestate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBioSurfaceUsesWitnessedPinsAndClearsOnDeparture(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	bioJournal(t, dir, "Bacterium")
	s, _, stop := recordingService(t, profile, dir)
	defer stop()
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress && v.EventsRead == 4 })

	stamp := func() string { return time.Now().UTC().Format(time.RFC3339Nano) }
	appendEvent(t, dir, fmt.Sprintf(`{"event":"Music","timestamp":%q,"MusicTrack":"NoTrack"}`, stamp()))
	waitState(t, s, func(v Summary) bool { return v.EventsRead == 5 && v.SourceState == "live" })
	writeStatus := func(longitude float64) {
		t.Helper()
		raw := fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":2097152,"Flags2":1,"BodyName":"Fixture Bio 1","Latitude":0,"Longitude":%g,"PlanetRadius":1000000,"Heading":90}`, stamp(), longitude)
		if err := os.WriteFile(filepath.Join(dir, "Status.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	waitSurface := func(check func(BioSurface) bool) BioSurface {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			view, _, changed := s.BioSurfaceSignal()
			if check(view) {
				return view
			}
			select {
			case <-changed:
			case <-deadline:
				t.Fatalf("surface state not reached: %+v", view)
			}
		}
	}

	writeStatus(0)
	first := waitSurface(func(v BioSurface) bool { return v.Radar != nil })
	if first.System != "9007199254740993" || first.Body != "5" || first.Radar.Player.Latitude != 0 {
		t.Fatalf("wrong surface identity or position: %+v", first)
	}
	appendEvent(t, dir, fmt.Sprintf(`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":"Log","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":"$Codex_Ent_Bacterial_06_Name;","Variant":"fixture-variant"}`, stamp()))
	log := waitSurface(func(v BioSurface) bool { return v.Radar != nil && len(v.Radar.Points) == 1 })
	writeStatus(0.04)
	moved := waitSurface(func(v BioSurface) bool { return v.Radar != nil && v.Radar.Player.Longitude == 0.04 })
	if moved.Cycle != log.Cycle || moved.Revision <= log.Revision || moved.Spacing.DistanceM == nil ||
		*moved.Spacing.DistanceM < 698 || *moved.Spacing.DistanceM > 699 {
		t.Fatalf("movement lost committed cycle or used wrong spacing: %+v", moved)
	}
	appendEvent(t, dir, fmt.Sprintf(`{"event":"LeaveBody","timestamp":%q,"SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`, stamp()))
	waitSurface(func(v BioSurface) bool { return v.Body == "" && v.Revision > moved.Revision })
	writeStatus(0.05)
	back := waitSurface(func(v BioSurface) bool { return v.Radar != nil && v.Radar.Player.Longitude == 0.05 })
	if len(back.Radar.Points) != 0 || back.Spacing.DistanceM != nil {
		t.Fatalf("a surface return reused the interrupted cycle: %+v", back)
	}
	appendEvent(t, dir, fmt.Sprintf(`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":"Sample","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":"$Codex_Ent_Bacterial_06_Name;","Variant":"fixture-variant"}`, stamp()))
	incomplete := waitSurface(func(v BioSurface) bool { return v.Radar != nil && v.Cycle > back.Cycle })
	if len(incomplete.Radar.Points) != 0 || incomplete.Spacing.DistanceM != nil {
		t.Fatalf("a later sample reattached a log across departure: %+v", incomplete)
	}
}
