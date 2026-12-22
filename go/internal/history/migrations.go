package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"path/filepath"
	"time"
)

var migrations = []string{schema, `CREATE INDEX events_commander_id ON journal_events(commander_fid,event_id);
CREATE INDEX events_commander_type_id ON journal_events(commander_fid,type,event_id);
CREATE TABLE derived_statistics(loadout_hash TEXT NOT NULL,formula_version TEXT NOT NULL,result_json TEXT NOT NULL,computed_at TEXT NOT NULL,PRIMARY KEY(loadout_hash,formula_version));
CREATE TABLE reconciliation_state(commander_fid TEXT NOT NULL,provider TEXT NOT NULL,last_attempt TEXT,last_success TEXT,outcome TEXT NOT NULL,PRIMARY KEY(commander_fid,provider));
CREATE TABLE station_reference(provider TEXT NOT NULL,market_id TEXT NOT NULL,system_address TEXT,system_name TEXT NOT NULL,name TEXT NOT NULL,station_type TEXT,arrival_ls REAL,x REAL,y REAL,z REAL,services_json TEXT NOT NULL,observed_at TEXT,fetched_at TEXT NOT NULL,expires_at TEXT NOT NULL,PRIMARY KEY(provider,market_id));
CREATE INDEX station_reference_system ON station_reference(system_address,expires_at);`, `CREATE TABLE sidecar_snapshots(id INTEGER PRIMARY KEY,source_event_id INTEGER NOT NULL REFERENCES journal_events(event_id),commander_fid TEXT NOT NULL REFERENCES commander(fid),kind TEXT NOT NULL,content_hash TEXT NOT NULL,observed_at TEXT NOT NULL,raw_json TEXT NOT NULL,UNIQUE(source_event_id,content_hash));
CREATE INDEX sidecar_commander_kind_time ON sidecar_snapshots(commander_fid,kind,observed_at);`, `CREATE INDEX provenance_current ON field_provenance(commander_fid,entity,field,source,id DESC);
CREATE INDEX requests_provider_time ON provider_requests(provider,id DESC);
CREATE INDEX station_coordinates ON station_reference(x,y,z);
CREATE INDEX external_type_entity ON external_snapshots(provider,entity_type,entity_id,id DESC);`}

func init() {
	migrations = append(migrations, fieldSchema, operationsSchema, chronologySchema, `
CREATE TABLE engineering_wishlist (
	commander_fid TEXT PRIMARY KEY REFERENCES commander(fid),
	revision INTEGER NOT NULL CHECK(revision > 0),
	data_json TEXT NOT NULL CHECK(json_valid(data_json))
); `, routeSchema, astronomySchema,
		// G4I: the Data Inventory reads a commander's newest observations; this
		// index lets SQLite stop after the bounded page instead of sorting the
		// whole history (the physical "Data Inventory not loading" report).
		`CREATE INDEX body_commander_time ON body_observations(commander_fid,observed_at DESC,source_event_id DESC);`,
		// G4I: before G4I a Nomad (lander01) Loadout was stored as an owned
		// ship and marked the main ship as last known. Remove the Nomad's
		// derived fleet rows and, for those commanders only, mark current
		// again the ship with the latest active-ship event, unless it was
		// sold or transferred afterwards. Journal events are untouched.
		nomadFleetRepair,
		// G4I, 12 December: the Data Inventory asks, per body, whether a
		// sale is linked to its observation. The links were indexed by sale
		// only, so each body scanned every link (4 to 6 seconds in a
		// physical profile).
		`CREATE INDEX IF NOT EXISTS sale_links_observation ON sale_item_links(observation_event_id,confidence);`,
		// 12 December, final round: the durable publication ledger.
		publicationLedgerSchema,
		// 13 December (maintainer): Live is the standard publication timing
		// and there is no other. Existing Never and After sale commanders
		// become Live; the old live exceptions lapse. Held candidates stay
		// held, consent and categories are untouched, and nothing is sent
		// before the owner shares a new game session (sessions are never
		// stored, so every run starts unshared).
		liveTimingMigration,
		// 13 December (maintainer): native modules are always available.
		// The activation records are removed; what was skipped while a
		// module was disabled is backfilled (nativeModulesBackfill).
		nativeModulesMigration)
}

const nomadFleetRepair = `CREATE TEMP TABLE g4i_nomad_fleet AS SELECT DISTINCT commander_fid FROM fleet_ships WHERE lower(model)='lander01';
DELETE FROM fleet_ship_events WHERE (commander_fid,ship_id) IN (SELECT commander_fid,ship_id FROM fleet_ships WHERE lower(model)='lander01');
DELETE FROM fleet_ships WHERE lower(model)='lander01';
UPDATE fleet_ships SET state='known_active' WHERE state='last_known'
 AND commander_fid IN (SELECT commander_fid FROM g4i_nomad_fleet)
 AND NOT EXISTS (SELECT 1 FROM fleet_ships a WHERE a.commander_fid=fleet_ships.commander_fid AND a.state='known_active')
 AND ship_id=(SELECT e.ship_id FROM fleet_ship_events e WHERE e.commander_fid=fleet_ships.commander_fid AND e.event_type IN ('Loadout','ShipyardSwap','ShipyardNew') ORDER BY e.observed_at DESC,e.event_id DESC LIMIT 1)
 AND NOT EXISTS (SELECT 1 FROM fleet_ship_events x WHERE x.commander_fid=fleet_ships.commander_fid AND x.ship_id=fleet_ships.ship_id AND x.event_type IN ('ShipyardSell','SellShipOnRebuy','ShipyardTransfer')
  AND x.observed_at>(SELECT max(y.observed_at) FROM fleet_ship_events y WHERE y.commander_fid=fleet_ships.commander_fid AND y.ship_id=fleet_ships.ship_id AND y.event_type IN ('Loadout','ShipyardSwap','ShipyardNew')));
DROP TABLE g4i_nomad_fleet;`

const liveTimingMigration = `UPDATE publication_policy SET mode='Live',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE mode<>'Live';
UPDATE publication_exceptions SET enabled=0;`

// nativeModulesMigration removes the persisted activation of the native
// modules. IF EXISTS keeps it idempotent when an upgrade re-applies it.
const nativeModulesMigration = `DROP TABLE IF EXISTS builtin_modules;`

// disabledNativeModules reads, before nativeModulesMigration runs, which
// modules an older profile (or a restored backup) had disabled.
func disabledNativeModules(tx *sql.Tx) (map[string]bool, error) {
	disabled := map[string]bool{}
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='builtin_modules'").Scan(&n); err != nil || n == 0 {
		return disabled, err
	}
	rows, err := tx.Query("SELECT id FROM builtin_modules WHERE enabled=0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		disabled[id] = true
	}
	return disabled, rows.Err()
}

// nativeModulesBackfill derives, once, what ingestion skipped while a
// module was disabled. Every write is idempotent (INSERT OR IGNORE, or a
// newer-wins upsert), so nothing is duplicated and no history is deleted.
//   - BGS Tally: the field tally backfill.
//   - Fleet, carrier, economy, commander operations: the operations
//     backfill (events never normalised), then the boundary events that
//     were normalised for only one of their two modules get the other part:
//     fleet or crew rows, or the mining boundary (which only withdraws
//     attribution, never adds a claim).
//
// BioScan and LandingPad derive nothing at ingest (BioScan pins are live
// Status correlations that cannot be recreated). Itinerary progress is not
// replayed: past arrivals are not evidence for a route's current stop, and
// the route view already offers a manual waypoint correction.
func nativeModulesBackfill(tx *sql.Tx, disabled map[string]bool) error {
	if disabled["bgs"] {
		if err := backfillFieldTally(tx); err != nil {
			return err
		}
	}
	if !disabled["fleet"] && !disabled["carrier"] && !disabled["economy"] && !disabled["commander-operations"] {
		return nil
	}
	if err := backfillOperations(tx); err != nil {
		return err
	}
	if !disabled["fleet"] && !disabled["economy"] && !disabled["commander-operations"] {
		return nil
	}
	var cursor int64
	for {
		rows, err := tx.Query(`SELECT o.event_id,e.commander_fid,coalesce(e.session_id,''),e.type,coalesce(e.event_utc,''),e.raw_relevant_json FROM operation_sources o JOIN journal_events e ON e.event_id=o.event_id
			WHERE o.event_id>? AND e.type IN ('ShipyardSwap','ShipyardNew','Died','JoinACrew','QuitACrew') ORDER BY o.event_id LIMIT 256`, cursor)
		if err != nil {
			return err
		}
		type event struct {
			id                     int64
			fid, session, kind, at string
			raw                    string
		}
		batch := []event{}
		for rows.Next() {
			var x event
			if err = rows.Scan(&x.id, &x.fid, &x.session, &x.kind, &x.at, &x.raw); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, x := range batch {
			cursor = x.id
			v := object([]byte(x.raw))
			// The event's own module: fleet for ShipyardSwap, ShipyardNew and
			// Died, commander operations for JoinACrew and QuitACrew. When it
			// was off, the whole module part was skipped.
			owner, category := "fleet", operationCategory(x.kind)
			if category != "" {
				owner = "commander-operations"
			}
			if disabled[owner] {
				if err = normalizeFleet(tx, x.id, x.fid, x.kind, x.at, v); err == nil && category != "" {
					err = normalizeCommanderOperation(tx, x.id, x.fid, category, x.kind, x.at, v)
				}
			}
			if err == nil && disabled["economy"] {
				err = normalizeMining(tx, x.id, x.fid, x.session, x.kind, x.at, v)
			}
			if err != nil {
				return err
			}
		}
	}
}

func migrate(db *sql.DB, dir string) error {
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&count); err != nil {
		return err
	}
	version := 0
	if count != 0 {
		rows, err := db.Query("SELECT version,checksum FROM schema_migrations ORDER BY version")
		if err != nil {
			return err
		}
		for rows.Next() {
			var v int
			var checksum string
			if err = rows.Scan(&v, &checksum); err != nil {
				rows.Close()
				return err
			}
			if v != version+1 || v > len(migrations) || checksum != digest([]byte(migrations[v-1])) {
				rows.Close()
				return errors.New("Unsupported migration checksum/version; original database preserved")
			}
			version = v
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	} else {
		var tables int
		if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil || tables > 0 {
			return errors.New("Unrecognized database schema; original preserved")
		}
	}
	for version < len(migrations) {
		if count != 0 {
			backupDir := filepath.Join(dir, "backups")
			if err := privatefs.Prepare(backupDir); err != nil {
				return err
			}
			destination := filepath.Join(backupDir, fmt.Sprintf("pre-migration-v%d-%s.sqlite", version, time.Now().UTC().Format("20060102T150405.000000000Z")))
			holder := &Store{writer: db, dir: dir, path: filepath.Join(dir, "daedalus.sqlite")}
			if _, err := holder.Backup(context.Background(), destination); err != nil {
				return fmt.Errorf("migration backup failed: %w", err)
			}
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		var disabled map[string]bool
		if migrations[version] == nativeModulesMigration {
			if disabled, err = disabledNativeModules(tx); err != nil {
				tx.Rollback()
				return err
			}
		}
		if _, err = tx.Exec(migrations[version]); err == nil {
			if version == 4 {
				err = backfillFieldTally(tx)
			}
			if version == 5 {
				err = backfillOperations(tx)
			}
			if version == 6 {
				err = backfillChronology(tx)
			}
			if migrations[version] == nativeModulesMigration {
				err = nativeModulesBackfill(tx, disabled)
			}
		}
		if err == nil {
			_, err = tx.Exec("INSERT INTO schema_migrations VALUES(?,?,?)", version+1, digest([]byte(migrations[version])), utc())
		}
		if err != nil {
			tx.Rollback()
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		version++
	}
	return nil
}
