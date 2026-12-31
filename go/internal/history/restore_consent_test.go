package history

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

func accountKey(fid string) string {
	h := sha256.Sum256([]byte(fid))
	return hex.EncodeToString(h[:])
}

func enabledConsent(categories ...string) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"read": true, "upload": true, "paused": false, "categories": categories, "futureField": "kept"})
	return raw
}

// Restore must require renewed consent for every account namespace in the
// provider ledger, whichever account was active or pinned when backed up.
func TestAuditRestoreAllAccounts(t *testing.T) {
	a, b, pinned := accountKey("SYNTHETIC-A"), accountKey("SYNTHETIC-B"), accountKey("SYNTHETIC-C")
	for _, active := range []string{a, b, pinned} {
		t.Run(active[:8], func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.writer.Exec("INSERT INTO commander VALUES('SYNTHETIC-A','A',?),('SYNTHETIC-B','B',?)", utc(), utc()); err != nil {
				t.Fatal(err)
			}
			// The profile still has the retired After sale timing and a live
			// exception (13 December: no longer settable, written as an
			// older profile holds them).
			for _, fid := range []string{"SYNTHETIC-A", "SYNTHETIC-B"} {
				if _, err = s.writer.Exec("INSERT INTO publication_policy VALUES(?,'After sale',?) ON CONFLICT(commander_fid) DO UPDATE SET mode='After sale'", fid, utc()); err != nil {
					t.Fatal(err)
				}
				if _, err = s.writer.Exec("INSERT INTO publication_exceptions VALUES(?,'eddn','travel',1)", fid); err != nil {
					t.Fatal(err)
				}
			}
			disk := ProviderDisk{
				ActiveAccount: active,
				Providers:     map[string]json.RawMessage{"edsm": enabledConsent("travel")},
				Accounts: map[string]map[string]json.RawMessage{
					a: {"edsm": enabledConsent("travel"), "inara": enabledConsent("ranks")},
					b: {"edsm": enabledConsent("exploration")},
				},
				Ledger: map[string]int64{"edsm:dedupe": 7},
			}
			raw, _ := json.Marshal(disk)
			if err = s.SaveProviderConsent(raw); err != nil {
				t.Fatal(err)
			}
			backupDir := t.TempDir()
			privatefs.Prepare(backupDir)
			backup := filepath.Join(backupDir, "fixture.sqlite")
			if _, err = s.Backup(context.Background(), backup); err != nil {
				t.Fatal(err)
			}
			if err = s.StageRestore(context.Background(), backup); err != nil {
				t.Fatal(err)
			}
			s.Close()
			for restart := 0; restart < 2; restart++ {
				s, err = Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				loaded, err := s.LoadProviderConsent(nil)
				if err != nil {
					t.Fatal(err)
				}
				var got ProviderDisk
				if err = json.Unmarshal(loaded, &got); err != nil {
					t.Fatal(err)
				}
				check := func(scope string, cfg json.RawMessage) {
					var c map[string]any
					if err := json.Unmarshal(cfg, &c); err != nil {
						t.Fatal(err)
					}
					if c["upload"] != false || c["paused"] != true {
						t.Fatalf("%s consent revived after restore: %s", scope, cfg)
					}
					if c["futureField"] != "kept" || c["categories"] == nil {
						t.Fatalf("%s lost unrelated configuration: %s", scope, cfg)
					}
				}
				for id, cfg := range got.Providers {
					check("active/"+id, cfg)
				}
				if len(got.Accounts) != 2 {
					t.Fatalf("accounts changed: %v", got.Accounts)
				}
				for account, providers := range got.Accounts {
					for id, cfg := range providers {
						check(account[:8]+"/"+id, cfg)
					}
				}
				if got.ActiveAccount != active || got.Ledger["edsm:dedupe"] != 7 {
					t.Fatalf("ledger identity/dedupe not retained: %+v", got)
				}
				// 13 December (maintainer): the restore still requires renewed
				// consent (providers paused above) but no longer sets an
				// inaccessible Never timing; this previously expected Never.
				for _, fid := range []string{"SYNTHETIC-A", "SYNTHETIC-B"} {
					var mode string
					var exceptions int
					if err := s.reader.QueryRow("SELECT mode FROM publication_policy WHERE commander_fid=?", fid).Scan(&mode); err != nil || mode != "Live" {
						t.Fatalf("%s timing after restore: %q %v", fid, mode, err)
					}
					if err := s.reader.QueryRow("SELECT count(*) FROM publication_exceptions WHERE commander_fid=?", fid).Scan(&exceptions); err != nil || exceptions != 0 {
						t.Fatalf("%s exceptions after restore: %d %v", fid, exceptions, err)
					}
				}
				s.Close()
			}
		})
	}
}
