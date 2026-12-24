package history

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

// PlannerJob stores only normalized input, result and local lifecycle.
type PlannerJob struct {
	ID, Family, Hash, State, Reason, ProviderJob, RouteID string
	Input, Result                                         json.RawMessage
}

func (s *Store) LatestPlannerJob(fid string) (PlannerJob, error) {
	var j PlannerJob
	var input, result string
	err := s.reader.QueryRow("SELECT p.job_id,p.family,p.input_hash,p.status,p.reason,p.provider_job,coalesce(i.route_uid,''),p.input_json,coalesce(p.result_json,'') FROM planner_jobs p LEFT JOIN itineraries i ON i.id=p.route_id WHERE p.commander_fid=? ORDER BY p.created_at DESC LIMIT 1", fid).Scan(&j.ID, &j.Family, &j.Hash, &j.State, &j.Reason, &j.ProviderJob, &j.RouteID, &input, &result)
	if err == sql.ErrNoRows {
		return j, nil
	}
	j.Input, j.Result = json.RawMessage(input), json.RawMessage(result)
	return j, err
}

// BeginPlannerJob bounds persisted previews to one per commander.
func (s *Store) BeginPlannerJob(fid string, generation uint64, j PlannerJob, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM planner_jobs WHERE commander_fid=?", fid); err != nil {
		return err
	}
	t := now.UTC().Format(time.RFC3339Nano)
	_, err = tx.Exec("INSERT INTO planner_jobs(job_id,commander_fid,account_epoch,family,input_hash,request_revision,status,input_json,created_at,updated_at) VALUES(?,?,?,?,?,1,'submitting',?,?,?)", j.ID, fid, generation, j.Family, j.Hash, string(j.Input), t, t)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) FinishPlannerStep(fid string, j PlannerJob, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.writer.Exec("UPDATE planner_jobs SET status=?,reason=?,provider_job=?,result_json=nullif(?,''),updated_at=? WHERE commander_fid=? AND job_id=? AND status IN ('submitting','queued','running')", j.State, j.Reason, j.ProviderJob, string(j.Result), now.UTC().Format(time.RFC3339Nano), fid, j.ID)
	return err
}

// ActivatePlannerRoute uses the stored preview and records its route in the
// same transaction, so repeated approvals cannot create duplicate routes. A
// calculation that was imported before, also in an earlier session, makes
// the same route active again at its saved progress. Only when that route
// was travelled to its end, or deleted, is the calculation imported anew.
func (s *Store) ActivatePlannerRoute(fid, id, name string) (Itinerary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.Begin()
	if err != nil {
		return Itinerary{}, err
	}
	defer tx.Rollback()
	var state, kind, hash, input, result string
	var route sql.NullInt64
	err = tx.QueryRow("SELECT status,family,input_hash,input_json,coalesce(result_json,''),route_id FROM planner_jobs WHERE commander_fid=? AND job_id=?", fid, id).Scan(&state, &kind, &hash, &input, &result, &route)
	if err != nil || state != "completed" {
		return Itinerary{}, errors.New("This verified planner preview is unavailable")
	}
	if route.Valid {
		p, err := readPlan(tx, fid, strconv.FormatInt(route.Int64, 10))
		if err != nil && err != sql.ErrNoRows {
			return Itinerary{}, err
		}
		if err == nil && p.Active && p.Next < len(p.Stops) {
			return p, nil
		}
		if err == nil && p.Next < len(p.Stops) {
			if err = activateRoute(tx, fid, p); err != nil {
				return Itinerary{}, err
			}
			if err = tx.Commit(); err != nil {
				return Itinerary{}, err
			}
			return readPlan(s.writer, fid, p.ID)
		}
		var copies int
		if err = tx.QueryRow("SELECT count(*) FROM itineraries WHERE commander_fid=? AND source='spansh_planner' AND source_hash=?", fid, hash).Scan(&copies); err != nil {
			return Itinerary{}, err
		}
		if copies > 0 {
			name += " (" + strconv.Itoa(copies+1) + ")"
		}
	}
	var stops []fieldops.Stop
	if !json.Valid([]byte(input)) || json.Unmarshal([]byte(result), &stops) != nil {
		return Itinerary{}, errors.New("Planner preview is invalid")
	}
	rid, err := insertRoute(tx, fid, name, kind, "spansh_planner", hash, stops, []byte(input))
	if err != nil {
		return Itinerary{}, err
	}
	if _, err = tx.Exec("UPDATE planner_jobs SET route_id=? WHERE job_id=?", rid, id); err != nil {
		return Itinerary{}, err
	}
	if err = tx.Commit(); err != nil {
		return Itinerary{}, err
	}
	return readPlan(s.writer, fid, strconv.FormatInt(rid, 10))
}
