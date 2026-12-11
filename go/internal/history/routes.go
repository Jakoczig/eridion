package history

import (
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

// routeSchema (migration 9, G4F) extends the itinerary model with a stable
// route identity, kind, revision, lifecycle and typed stops, and adds the
// planner-job table. Existing waypoints become travel stops; stops before
// the old cursor are marked complete ("migrated_cursor").
//
//go:embed routes.sql
var routeSchema string

// Route lifecycles. A completed route stays visible as completed until it is
// explicitly ended or suspended; "active" separately marks the one route a
// commander is following.
const (
	LifecycleInProgress = "in_progress"
	LifecycleCompleted  = "completed"
	LifecycleSuspended  = "suspended"
	LifecycleEnded      = "ended"
)

// MaxRoutes per commander (existing bound, shared by imports and plans).
const MaxRoutes = 16

// Itinerary is a stored route. RouteID is the stable identifier exposed to
// displays and future game-action interfaces; ID is the local row id. Next
// is the ordinal of the first incomplete stop (len(Stops) when complete).
type Itinerary struct {
	ID        string              `json:"id"`
	RouteID   string              `json:"routeId"`
	Name      string              `json:"name"`
	Hash      string              `json:"hash"`
	Kind      string              `json:"kind"`
	Source    string              `json:"source"`
	Revision  int64               `json:"revision"`
	Lifecycle string              `json:"lifecycle"`
	State     string              `json:"state"`
	Origin    string              `json:"origin"`
	Next      int                 `json:"next"`
	Completed int                 `json:"completed"`
	Total     int                 `json:"total"`
	Active    bool                `json:"active"`
	CreatedAt string              `json:"createdAt"`
	Planner   json.RawMessage     `json:"planner,omitempty"`
	Stops     []fieldops.Stop     `json:"stops,omitempty"`
	Waypoints []fieldops.Waypoint `json:"waypoints,omitempty"`

	// From and To are the first and last stop systems, for the saved-plan
	// list (G4I final refinement).
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// ItineraryProgress is the bounded active-route summary shared with displays.
type ItineraryProgress struct {
	Plan           Itinerary
	Next, Previous *fieldops.Waypoint
	NextStop       *fieldops.Stop
}

type querier interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

const routeColumns = "cast(id AS TEXT),coalesce(route_uid,''),name,source_hash,kind,source,revision,lifecycle,state,origin,next_hop,active,created_at,planner_json"

func scanRoute(row interface{ Scan(...any) error }) (Itinerary, error) {
	var p Itinerary
	var planner string
	err := row.Scan(&p.ID, &p.RouteID, &p.Name, &p.Hash, &p.Kind, &p.Source, &p.Revision, &p.Lifecycle, &p.State, &p.Origin, &p.Next, &p.Active, &p.CreatedAt, &planner)
	if planner != "" && planner != "{}" {
		p.Planner = json.RawMessage(planner)
	}
	return p, err
}

func readStops(q querier, id string) ([]fieldops.Stop, error) {
	rows, err := q.Query("SELECT stop_id,ordinal,kind,system_name,system_address,coalesce(coordinates,''),body_name,body_id,station_name,market_id,refuel,neutron,objective_json,coalesce(completed_at,''),completion FROM itinerary_stops WHERE itinerary_id=? ORDER BY ordinal LIMIT ?", id, fieldops.MaxStops)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []fieldops.Stop{}
	for rows.Next() {
		var s fieldops.Stop
		var pos, objective string
		if err = rows.Scan(&s.StopID, &s.Ordinal, &s.Kind, &s.System, &s.Address, &pos, &s.Body, &s.BodyID, &s.Station, &s.MarketID, &s.Refuel, &s.Neutron, &objective, &s.CompletedAt, &s.Completion); err != nil {
			return nil, err
		}
		if pos != "" {
			_ = json.Unmarshal([]byte(pos), &s.Coordinates)
		}
		s.Objective = fieldops.ParseObjective(objective)
		s.Completed = s.CompletedAt != "" || s.Completion != ""
		out = append(out, s)
	}
	return out, rows.Err()
}

func finish(p *Itinerary) {
	p.Total = len(p.Stops)
	p.Completed = 0
	p.Waypoints = make([]fieldops.Waypoint, 0, len(p.Stops))
	for _, s := range p.Stops {
		if s.Completed {
			p.Completed++
		}
		p.Waypoints = append(p.Waypoints, fieldops.Waypoint{Name: s.System, Address: s.Address, Neutron: s.Neutron, Refuel: s.Refuel, Coordinates: s.Coordinates})
	}
	if n := fieldops.NextStop(p.Stops); n >= 0 {
		p.Next = n
	} else {
		p.Next = len(p.Stops)
	}
}

// readPlan reads one route of fid: the active one when id is "", else by
// local id or stable route id. Another commander's route is never returned.
func readPlan(q querier, fid, id string) (Itinerary, error) {
	p, err := scanRoute(q.QueryRow("SELECT "+routeColumns+" FROM itineraries WHERE commander_fid=? AND ((?='' AND active=1) OR cast(id AS TEXT)=? OR route_uid=?)", fid, id, id, id))
	if err != nil {
		return p, err
	}
	if p.Stops, err = readStops(q, p.ID); err != nil {
		return p, err
	}
	finish(&p)
	return p, nil
}

func (s *Store) Itinerary(fid, id string) (Itinerary, error) { return readPlan(s.reader, fid, id) }

func (s *Store) ItinerarySize(id string) (int, error) {
	var n int
	e := s.reader.QueryRow("SELECT count(*) FROM itinerary_stops WHERE itinerary_id=?", id).Scan(&n)
	return n, e
}

// ItineraryProgress returns the active route with its next and previous stop.
func (s *Store) ItineraryProgress(fid string) (ItineraryProgress, error) {
	var out ItineraryProgress
	p, err := readPlan(s.reader, fid, "")
	if err == sql.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Plan = p
	if p.Next < len(p.Stops) {
		st := p.Stops[p.Next]
		out.NextStop = &st
		w := p.Waypoints[p.Next]
		out.Next = &w
	}
	for i := p.Next - 1; i >= 0 && i < len(p.Stops); i-- {
		if p.Stops[i].Completed {
			w := p.Waypoints[i]
			out.Previous = &w
			break
		}
	}
	return out, nil
}

// Itineraries lists the commander's stored routes (headers only).
func (s *Store) Itineraries(fid string) ([]Itinerary, error) {
	rows, e := s.reader.Query("SELECT "+routeColumns+",(SELECT count(*) FROM itinerary_stops WHERE itinerary_id=itineraries.id),(SELECT count(*) FROM itinerary_stops WHERE itinerary_id=itineraries.id AND completion!=''),"+
		"coalesce((SELECT system_name FROM itinerary_stops WHERE itinerary_id=itineraries.id ORDER BY ordinal LIMIT 1),''),"+
		"coalesce((SELECT system_name FROM itinerary_stops WHERE itinerary_id=itineraries.id ORDER BY ordinal DESC LIMIT 1),'') FROM itineraries WHERE commander_fid=? ORDER BY id DESC LIMIT ?", fid, MaxRoutes)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Itinerary
	for rows.Next() {
		var p Itinerary
		var planner string
		if e = rows.Scan(&p.ID, &p.RouteID, &p.Name, &p.Hash, &p.Kind, &p.Source, &p.Revision, &p.Lifecycle, &p.State, &p.Origin, &p.Next, &p.Active, &p.CreatedAt, &planner, &p.Total, &p.Completed, &p.From, &p.To); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func newRouteUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// insertRoute stores a new route for fid and makes it the active one. Stops
// are canonicalized (stable IDs, exact identifiers) before storage. When the
// commander's last known location is the first travel stop, it is completed
// as the starting point.
func insertRoute(tx *sql.Tx, fid, name, kind, source, hash string, stops []fieldops.Stop, planner []byte) (int64, error) {
	if !fieldops.SafeName(name) || fid == "" {
		return 0, errors.New("Choose a verified commander and unique plan name")
	}
	stops, err := fieldops.Canonical(stops)
	if err != nil {
		return 0, err
	}
	if len(planner) == 0 {
		planner = []byte("{}")
	}
	if len(planner) > 64<<10 {
		return 0, errors.New("Planner metadata exceeds its bound")
	}
	var n int
	if err = tx.QueryRow("SELECT count(*) FROM itineraries WHERE commander_fid=?", fid).Scan(&n); err != nil {
		return 0, err
	}
	if n >= MaxRoutes {
		return 0, errors.New("16 saved plans: export if needed, then confirm deletion of an inactive route in Route History to make room")
	}
	if _, err = tx.Exec("UPDATE itineraries SET active=0,lifecycle=CASE WHEN lifecycle='in_progress' THEN 'suspended' ELSE lifecycle END,revision=revision+1 WHERE commander_fid=? AND active=1", fid); err != nil {
		return 0, err
	}
	uid, err := newRouteUID()
	if err != nil {
		return 0, err
	}
	r, err := tx.Exec("INSERT INTO itineraries(commander_fid,name,source_hash,created_at,active,last_event,route_uid,kind,source,revision,lifecycle,planner_json) VALUES(?,?,?,?,1,coalesce((SELECT max(event_id) FROM journal_events),0),?,?,?,1,'in_progress',?)", fid, name, hash, utc(), uid, kind, source, string(planner))
	if err != nil {
		return 0, errors.New("Plan name already exists or commander unavailable")
	}
	id, _ := r.LastInsertId()
	insert, err := tx.Prepare("INSERT INTO itinerary_stops(itinerary_id,stop_id,ordinal,kind,system_name,system_address,coordinates,body_name,body_id,station_name,market_id,refuel,neutron,objective_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
	if err != nil {
		return 0, err
	}
	defer insert.Close()
	for _, st := range stops {
		var pos any
		if st.Coordinates != nil {
			b, _ := json.Marshal(st.Coordinates)
			pos = string(b)
		}
		if _, err = insert.Exec(id, st.StopID, st.Ordinal, st.Kind, st.System, st.Address, pos, st.Body, st.BodyID, st.Station, st.MarketID, st.Refuel, st.Neutron, fieldops.ObjectiveJSON(st.Objective)); err != nil {
			return 0, err
		}
	}
	// Starting point: the last known arrival may complete the first stop.
	var arrival, address string
	var event int64
	if tx.QueryRow("SELECT event_id,raw_relevant_json,coalesce(system_address,'') FROM journal_events WHERE commander_fid=? AND type IN ('FSDJump','Location','CarrierJump') ORDER BY event_id DESC LIMIT 1", fid).Scan(&event, &arrival, &address) == nil {
		if i, how := fieldops.TravelMatch(stops, "Location", text(object([]byte(arrival))["StarSystem"]), address); i == 0 {
			if _, err = tx.Exec("UPDATE itinerary_stops SET completed_at=?,completion=?,completion_event=? WHERE itinerary_id=? AND ordinal=0", utc(), how, event, id); err != nil {
				return 0, err
			}
			if _, err = tx.Exec("UPDATE itineraries SET next_hop=1,state=?,origin='initial last-known location' WHERE id=?", how, id); err != nil {
				return 0, err
			}
		}
	}
	return id, nil
}

// ImportItinerary stores a CSV itinerary as a typed route.
func (s *Store) ImportItinerary(fid, name string, raw []byte) (Itinerary, error) {
	stops, e := fieldops.ParseRouteCSV(raw)
	if e != nil {
		return Itinerary{}, e
	}
	return s.saveRoute(fid, name, "imported", "csv_import", digest(raw), stops, nil)
}

// SavePlannedRoute stores a reviewed planner result as the active route.
func (s *Store) SavePlannedRoute(fid, name, kind string, stops []fieldops.Stop, planner []byte) (Itinerary, error) {
	h, _ := json.Marshal(stops)
	return s.saveRoute(fid, name, kind, "spansh_planner", digest(append(h, planner...)), stops, planner)
}

func (s *Store) saveRoute(fid, name, kind, source, hash string, stops []fieldops.Stop, planner []byte) (Itinerary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, e := s.writer.Begin()
	if e != nil {
		return Itinerary{}, e
	}
	defer tx.Rollback()
	id, e := insertRoute(tx, fid, name, kind, source, hash, stops, planner)
	if e != nil {
		return Itinerary{}, e
	}
	if e = tx.Commit(); e != nil {
		return Itinerary{}, e
	}
	return readPlan(s.writer, fid, strconv.FormatInt(id, 10))
}

// SetRouteLifecycle activates, suspends or ends a route of fid. Activating a
// route suspends the previously active one. Ending or suspending never
// deletes stops or their completion history.
func (s *Store) SetRouteLifecycle(fid, id, action string) (Itinerary, error) {
	return s.setRouteLifecycle(fid, id, action, 0)
}

func (s *Store) SetRouteLifecycleIfRevision(fid, id, action string, revision int64) (Itinerary, error) {
	if revision < 1 {
		return Itinerary{}, errors.New("Review the current route before changing it")
	}
	return s.setRouteLifecycle(fid, id, action, revision)
}

func (s *Store) setRouteLifecycle(fid, id, action string, revision int64) (Itinerary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := readPlan(s.writer, fid, id)
	if e != nil {
		return p, errors.New("Selected route is unavailable for this commander")
	}
	if revision > 0 && p.Revision != revision {
		return p, errors.New("The route changed since it was reviewed")
	}
	tx, e := s.writer.Begin()
	if e != nil {
		return p, e
	}
	defer tx.Rollback()
	switch action {
	case "activate":
		e = activateRoute(tx, fid, p)
	case "suspend":
		_, e = tx.Exec("UPDATE itineraries SET active=0,lifecycle='suspended',revision=revision+1 WHERE id=?", p.ID)
	case "end":
		_, e = tx.Exec("UPDATE itineraries SET active=0,lifecycle='ended',revision=revision+1 WHERE id=?", p.ID)
	default:
		return p, errors.New("Unknown route action")
	}
	if e != nil {
		return p, e
	}
	if e = tx.Commit(); e != nil {
		return p, e
	}
	return readPlan(s.writer, fid, p.ID)
}

// activateRoute makes p the followed route at its saved progress and
// suspends the previously active one.
func activateRoute(tx *sql.Tx, fid string, p Itinerary) error {
	if _, err := tx.Exec("UPDATE itineraries SET active=0,lifecycle=CASE WHEN lifecycle='in_progress' THEN 'suspended' ELSE lifecycle END,revision=revision+1 WHERE commander_fid=? AND active=1 AND id!=?", fid, p.ID); err != nil {
		return err
	}
	lifecycle := LifecycleInProgress
	if p.Next >= len(p.Stops) {
		lifecycle = LifecycleCompleted
	}
	_, err := tx.Exec("UPDATE itineraries SET active=1,lifecycle=?,revision=revision+1,last_event=max(last_event,coalesce((SELECT max(event_id) FROM journal_events),0)) WHERE id=?", lifecycle, p.ID)
	return err
}

// repairActiveRoutes corrects routes that earlier builds left active but
// suspended or ended: importing a saved plan set "active" and kept the old
// lifecycle, so the route offered no next stop and stopped advancing.
// Suspending and ending always clear "active", so the pair has no other
// meaning. Stops keep their completion evidence. What the journal recorded
// since that import is then applied under the normal rules, because a route
// never advances past a missed stop. Journal records are only read.
func repairActiveRoutes(db *sql.DB) error {
	var typed bool
	if err := db.QueryRow("SELECT count(*)>0 FROM pragma_table_info('itineraries') WHERE name='lifecycle'").Scan(&typed); err != nil || !typed {
		return err // a schema from before route lifecycles
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT cast(id AS TEXT),commander_fid,last_event FROM itineraries WHERE active=1 AND lifecycle IN ('suspended','ended')")
	if err != nil {
		return err
	}
	type route struct {
		id, fid string
		last    int64
	}
	var broken []route
	for rows.Next() {
		var r route
		if err = rows.Scan(&r.id, &r.fid, &r.last); err != nil {
			rows.Close()
			return err
		}
		broken = append(broken, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(broken) == 0 {
		return err
	}
	for _, r := range broken {
		p, err := readPlan(tx, r.fid, r.id)
		if err != nil {
			return err
		}
		lifecycle := LifecycleInProgress
		if p.Next >= len(p.Stops) {
			lifecycle = LifecycleCompleted
		}
		if _, err = tx.Exec("UPDATE itineraries SET lifecycle=?,revision=revision+1 WHERE id=?", lifecycle, r.id); err != nil {
			return err
		}
		if err = replayRouteEvidence(tx, r.fid, r.last); err != nil {
			return err
		}
		diaglog.Info("route.itinerary", "Frozen active itinerary repaired", "was", p.Lifecycle, "completedBefore", p.Completed, "stops", len(p.Stops))
	}
	return tx.Commit()
}

// replayRouteEvidence applies the stored events after an event ID to fid's
// active route, exactly as their ingestion would have.
func replayRouteEvidence(tx *sql.Tx, fid string, after int64) error {
	type entry struct {
		id                        int64
		kind, address, stamp, raw string
	}
	for {
		rows, err := tx.Query("SELECT event_id,type,coalesce(system_address,''),coalesce(event_utc,''),raw_relevant_json FROM journal_events WHERE commander_fid=? AND event_id>? AND type IN ('FSDJump','Location','CarrierJump','Scan','SAAScanComplete','ScanOrganic','MarketBuy','MarketSell') ORDER BY event_id LIMIT 256", fid, after)
		if err != nil {
			return err
		}
		var batch []entry
		for rows.Next() {
			var x entry
			if err = rows.Scan(&x.id, &x.kind, &x.address, &x.stamp, &x.raw); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil || len(batch) == 0 {
			return err
		}
		for _, x := range batch {
			after = x.id
			v := object([]byte(x.raw))
			if err = advanceRoute(tx, fid, x.id, x.kind, text(v["StarSystem"]), x.address, x.stamp, v); err != nil {
				return err
			}
		}
	}
}

// CompleteStop records an explicit manual completion (or undoes one) for a
// stop of fid's route, identified by its stable stop ID. Selecting, copying
// or viewing a stop never calls this.
func (s *Store) CompleteStop(fid, routeID, stopID string, completed, ack bool) (Itinerary, error) {
	if !ack {
		return Itinerary{}, errors.New("Confirm the manual stop completion")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := readPlan(s.writer, fid, routeID)
	if e != nil {
		return p, errors.New("Selected route is unavailable for this commander")
	}
	tx, e := s.writer.Begin()
	if e != nil {
		return p, e
	}
	defer tx.Rollback()
	var r sql.Result
	if completed {
		r, e = tx.Exec("UPDATE itinerary_stops SET completed_at=?,completion='manual',completion_event=NULL WHERE itinerary_id=? AND stop_id=? AND completion=''", utc(), p.ID, stopID)
	} else {
		r, e = tx.Exec("UPDATE itinerary_stops SET completed_at=NULL,completion='',completion_event=NULL WHERE itinerary_id=? AND stop_id=? AND completion!=''", p.ID, stopID)
	}
	if e != nil {
		return p, e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return p, errors.New("Stop unavailable or already in that state")
	}
	if e = settleRoute(tx, p.ID, "manual", "manual completion", 0); e != nil {
		return p, e
	}
	if e = tx.Commit(); e != nil {
		return p, e
	}
	return readPlan(s.writer, fid, p.ID)
}

// EditItinerary (existing manual correction) sets which stop is next: every
// earlier stop is marked manually complete and every later one incomplete,
// and activates the route. It replaces completion evidence, so following a
// saved plan again uses SetRouteLifecycle instead.
func (s *Store) EditItinerary(fid, id string, next int, ack bool) (Itinerary, error) {
	if !ack {
		return Itinerary{}, errors.New("Preview the waypoint and acknowledge this manual correction")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, e := readPlan(s.writer, fid, id)
	if e != nil {
		return p, e
	}
	if next < 0 || next > len(p.Stops) {
		return p, errors.New("Invalid waypoint")
	}
	tx, e := s.writer.Begin()
	if e != nil {
		return p, e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("UPDATE itineraries SET active=0,lifecycle=CASE WHEN lifecycle='in_progress' THEN 'suspended' ELSE lifecycle END,revision=revision+1 WHERE commander_fid=? AND active=1 AND id!=?", fid, p.ID); e != nil {
		return p, e
	}
	if _, e = tx.Exec("UPDATE itinerary_stops SET completed_at=CASE WHEN ordinal<? THEN coalesce(completed_at,?) END,completion=CASE WHEN ordinal<? THEN CASE WHEN completion='' THEN 'manual' ELSE completion END ELSE '' END,completion_event=CASE WHEN ordinal<? THEN completion_event END WHERE itinerary_id=?", next, utc(), next, next, p.ID); e != nil {
		return p, e
	}
	// An active route is never suspended or ended; settleRoute marks it
	// completed when no stop is left.
	if _, e = tx.Exec("UPDATE itineraries SET active=1,lifecycle='in_progress',state='manual',origin='owner correction',last_event=coalesce((SELECT max(event_id) FROM journal_events),0) WHERE id=?", p.ID); e != nil {
		return p, e
	}
	if e = settleRoute(tx, p.ID, "manual", "owner correction", 0); e != nil {
		return p, e
	}
	if e = tx.Commit(); e != nil {
		return p, e
	}
	return readPlan(s.writer, fid, p.ID)
}

// settleRoute recomputes the cursor and lifecycle after stop completions and
// bumps the route revision; it records an edit row for history.
func settleRoute(tx *sql.Tx, id, state, origin string, event int64) error {
	var next, total int
	if err := tx.QueryRow("SELECT coalesce((SELECT min(ordinal) FROM itinerary_stops WHERE itinerary_id=? AND completion=''),(SELECT count(*) FROM itinerary_stops WHERE itinerary_id=?)),(SELECT count(*) FROM itinerary_stops WHERE itinerary_id=?)", id, id, id).Scan(&next, &total); err != nil {
		return err
	}
	lifecycle := "CASE WHEN lifecycle IN ('in_progress','completed') THEN 'in_progress' ELSE lifecycle END"
	if next >= total {
		lifecycle = "CASE WHEN lifecycle IN ('in_progress','completed') THEN 'completed' ELSE lifecycle END"
	}
	q := "UPDATE itineraries SET next_hop=?,state=?,origin=?,revision=revision+1,lifecycle=" + lifecycle
	args := []any{next, state, origin}
	if event > 0 {
		q += ",last_event=?"
		args = append(args, event)
	}
	if _, err := tx.Exec(q+" WHERE id=?", append(args, id)...); err != nil {
		return err
	}
	var source any
	if event > 0 {
		source = event
	}
	_, err := tx.Exec("INSERT INTO itinerary_edits(itinerary_id,next_hop,origin,source_event,at) VALUES(?,?,?,?,?)", id, next, origin, source, utc())
	return err
}

// DeleteItinerary removes only the exact inactive route previewed by its
// owner. Journal history is untouched.
func (s *Store) DeleteItinerary(fid, id, hash string, acknowledge bool) error {
	if !acknowledge || fid == "" || id == "" || len(hash) != 64 {
		return errors.New("Preview an inactive route and confirm its permanent deletion")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var savedHash string
	var active bool
	if err = tx.QueryRow("SELECT source_hash,active FROM itineraries WHERE commander_fid=? AND cast(id AS TEXT)=?", fid, id).Scan(&savedHash, &active); err != nil {
		return errors.New("Selected route is unavailable for this commander")
	}
	if active {
		return errors.New("Active route is protected; select an inactive saved route")
	}
	if savedHash != hash {
		return errors.New("Route preview changed; reload before deleting")
	}
	for _, table := range []string{"itinerary_edits", "itinerary_waypoints", "itinerary_stops"} {
		if _, err = tx.Exec("DELETE FROM "+table+" WHERE itinerary_id=?", id); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DELETE FROM planner_jobs WHERE route_id=?", id); err != nil {
		return err
	}
	result, err := tx.Exec("DELETE FROM itineraries WHERE commander_fid=? AND cast(id AS TEXT)=? AND active=0 AND source_hash=?", fid, id, hash)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("Route changed; nothing was deleted")
	}
	return tx.Commit()
}

// advanceRoute applies one ingested journal event to the commander's active
// route inside the ingest transaction: matching arrivals complete the next
// travel stop and matching evidence completes objective stops. An arrival
// elsewhere is recorded as off_route for display but never freezes progress.
func advanceRoute(tx *sql.Tx, fid string, eventID int64, kind, name, address, stamp string, v map[string]any) error {
	switch kind {
	case "FSDJump", "Location", "CarrierJump", "Scan", "SAAScanComplete", "ScanOrganic", "MarketBuy", "MarketSell":
	default:
		return nil
	}
	if !moduleEnabled(tx, "itinerary") {
		return nil
	}
	p, e := readPlan(tx, fid, "")
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if p.Lifecycle != LifecycleInProgress {
		return nil
	}
	var last int64
	var created string
	if e = tx.QueryRow("SELECT last_event,coalesce((SELECT at FROM itinerary_edits WHERE itinerary_id=itineraries.id AND origin='owner correction' ORDER BY id DESC LIMIT 1),created_at) FROM itineraries WHERE id=?", p.ID).Scan(&last, &created); e != nil {
		return e
	}
	at, err := time.Parse(time.RFC3339Nano, stamp)
	imported, _ := time.Parse(time.RFC3339Nano, created)
	if err != nil || at.Before(imported.Add(-time.Second)) || at.After(time.Now().Add(5*time.Second)) || eventID <= last {
		return nil
	}
	var done []int
	how := ""
	switch kind {
	case "FSDJump", "Location", "CarrierJump":
		i, state := fieldops.TravelMatch(p.Stops, kind, name, address)
		if i < 0 {
			if state == "off_route" && p.State != "off_route" {
				_, e = tx.Exec("UPDATE itineraries SET state='off_route',origin='journal arrival',revision=revision+1 WHERE id=?", p.ID)
			}
			return e
		}
		done, how = []int{i}, state
	default:
		ev := fieldops.ObjectiveEvidence{Type: kind, Address: address, SystemName: name, BodyName: text(v["BodyName"]), BodyID: identifier(v["BodyID"]), Species: text(v["Species"]), SpeciesLocalised: text(v["Species_Localised"]), ScanType: text(v["ScanType"]), MarketID: identifier(v["MarketID"]), Commodity: strings.ToLower(text(v["Type"]))}
		if kind == "ScanOrganic" {
			ev.BodyID = identifier(v["Body"])
		}
		done, how = fieldops.ObjectiveMatch(p.Stops, ev), "objective_observed"
		if len(done) == 0 {
			return nil
		}
	}
	for _, i := range done {
		if _, e = tx.Exec("UPDATE itinerary_stops SET completed_at=?,completion=?,completion_event=? WHERE itinerary_id=? AND ordinal=? AND completion=''", stamp, how, eventID, p.ID, i); e != nil {
			return e
		}
	}
	return settleRoute(tx, p.ID, how, "journal "+strings.ToLower(kind), eventID)
}

// SystemCoordinates returns the galactic position the journal last reported
// for a system fid arrived in or was located at, by its name.
func (s *Store) SystemCoordinates(fid, name string) ([3]float64, bool) {
	var raw string
	if fid == "" || strings.TrimSpace(name) == "" {
		return [3]float64{}, false
	}
	if s.reader.QueryRow(`SELECT raw_relevant_json FROM journal_events
		WHERE commander_fid=? AND type IN ('FSDJump','Location','CarrierJump')
			AND json_valid(raw_relevant_json) AND json_extract(raw_relevant_json,'$.StarSystem')=? COLLATE NOCASE
		ORDER BY event_id DESC LIMIT 1`, fid, strings.TrimSpace(name)).Scan(&raw) != nil {
		return [3]float64{}, false
	}
	var v struct{ StarPos []float64 }
	if json.Unmarshal([]byte(raw), &v) != nil || len(v.StarPos) != 3 {
		return [3]float64{}, false
	}
	return [3]float64{v.StarPos[0], v.StarPos[1], v.StarPos[2]}, true
}
