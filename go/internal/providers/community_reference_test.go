package providers

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCommunityReferencesUseDocumentedBoundedReadContracts(t *testing.T) {
	for _, c := range [][3]string{{"elitebgs", "systems", "Fixture Alpha"}, {"elitebgs", "factions", "Fixture Faction"}, {"elitebgs", "stations", "Fixture Port"}, {"canonn", "guardian", "Fixture Alpha"}, {"raven", "system", "9007199254740993"}, {"raven", "project", "00000000-0000-0000-0000-000000000001"}} {
		raw, err := communityEndpoint(c[0], c[1], c[2], 1)
		if err != nil {
			t.Fatal(c, err)
		}
		u, _ := url.Parse(raw)
		if !allowedEndpoint(u) {
			t.Fatal("documented reference denied", raw)
		}
		if c[0] == "canonn" && (raw != "https://"+canonnHost+canonnPOIPath+"?odyssey=Y&system=Fixture+Alpha" || strings.Contains(raw, "cmdr")) {
			t.Fatal("Canonn request is not the bounded per-system read", raw)
		}
	}
	// G4H follow-up: ticks are always requested for a bounded window, and an
	// unbounded or commander-bearing request is refused by the allowlist.
	ticks, _ := url.Parse(eliteBGSTicksEndpoint(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)))
	if !allowedEndpoint(ticks) || ticks.Query().Get("timeMin") != "1795737600000" || ticks.Query().Get("timeMax") != "1796428800000" {
		t.Fatal("bounded tick request", ticks)
	}
	for _, raw := range []string{"https://elitebgs.app/api/ebgs/v5/ticks", "https://elitebgs.app/api/ebgs/v5/ticks?timeMin=1&timeMax=99999999999", "https://api.canonn.tech/grsites?system.id64=1",
		"https://" + canonnHost + canonnPOIPath + "?odyssey=Y&system=Sol&cmdr=Fixture"} {
		if u, _ := url.Parse(raw); allowedEndpoint(u) {
			t.Fatal("unbounded, retired or commander-bearing request allowed", raw)
		}
	}
	if _, err := communityEndpoint("canonn", "generation", "Fixture Alpha", 1); err == nil || !strings.Contains(err.Error(), "spreadsheet") {
		t.Fatal("generation ships must be reported unavailable", err)
	}
	if _, err := communityEndpoint("raven", "project", "../../api/cmdr/private", 1); err == nil {
		t.Fatal("path injection")
	}
	if _, err := normalizeCommunity("elitebgs", "systems", "Fixture Alpha", []byte(`{"docs":[{"name":"Other"}]}`)); err == nil {
		t.Fatal("wrong BGS entity")
	}
	snapshot, err := normalizeCommunity("elitebgs", "systems", "Fixture Alpha", []byte(`{"docs":[{"name":"Fixture Alpha","system_address":"9007199254740993","updated_at":"2026-11-15T00:00:00Z"}],"page":1,"pages":1}`))
	if err != nil || len(snapshot.Facts) < 3 {
		t.Fatal(snapshot, err)
	}
	if _, err := normalizeCommunity("canonn", "guardian", "Fixture Alpha", []byte(`{"system":"Fixture Beta","codex":[]}`)); err == nil {
		t.Fatal("wrong science system")
	}
	snapshot, err = normalizeCommunity("canonn", "guardian", "Fixture Alpha", []byte(`{"system":"fixture alpha","cmdrName":"PRIVATE","odyssey":"Y","codex":[{"body":"A 3","english_name":"Guardian Codex","entryid":3200200,"hud_category":"Guardian","latitude":null,"longitude":null,"scanned":"PRIVATE"}]}`))
	if err != nil || len(snapshot.Facts) < 3 {
		t.Fatal(snapshot, err)
	}
	for _, f := range snapshot.Facts {
		if strings.Contains(f.Value, "PRIVATE") {
			t.Fatal("private contributor emitted")
		}
	}
}
