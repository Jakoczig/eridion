package history

// ControlRouteStop is the next unfinished stop of an active itinerary. A
// route revision or stop change invalidates a previously armed game action.
type ControlRouteStop struct {
	RouteID, StopID, Name, Address string
	Revision                       int64
}

func (s *Store) NextControlRouteStop(fid string) (ControlRouteStop, error) {
	var stop ControlRouteStop
	err := s.reader.QueryRow(`
		SELECT p.route_uid,p.revision,st.stop_id,st.system_name,st.system_address
		FROM itineraries p
		JOIN itinerary_stops st ON st.itinerary_id=p.id AND st.ordinal=p.next_hop
		WHERE p.commander_fid=? AND p.active=1 AND p.lifecycle='in_progress'
			AND st.completed_at IS NULL AND st.completion=''`, fid).
		Scan(&stop.RouteID, &stop.Revision, &stop.StopID, &stop.Name, &stop.Address)
	return stop, err
}
