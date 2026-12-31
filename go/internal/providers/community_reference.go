package providers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const ravenHost = "ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net"

// Canonn (G4H follow-up). EDMC-Canonn 7.4.1 ("Removed API calls for
// api.canonn.tech") retired the CAPIv2 site collections this adapter used;
// the host no longer accepts connections. Canonn's own plugin now reads
// per-system points of interest from its cloud function query/getSystemPoi
// (system name in, codex and signal reports out). Canonn publishes no
// separate API documentation, terms or caching rules for it, so ERIDION keeps
// the existing one-hour bounded reference cache and one-minute spacing,
// sends no commander name, and treats the reply as community codex reports
// rather than curated site records.
const (
	canonnHost    = "us-central1-canonn-api-236217.cloudfunctions.net"
	canonnPOIPath = "/query/getSystemPoi"
)

// canonnCategories maps ERIDION's Canonn reads to the hud_category of
// getSystemPoi entries.
var canonnCategories = map[string]string{"guardian": "Guardian", "thargoid": "Thargoid", "biology": "Biology"}

// CanonnUnavailable lists Canonn capabilities that lost their supported
// source, with the reason shown to the owner.
var CanonnUnavailable = map[string]string{
	"generation": "Canonn retired api.canonn.tech (EDMC-Canonn 7.4.1); generation-ship records are now published only as a spreadsheet, not through a supported per-system API.",
}

// eliteBGSTickWindow bounds the /ticks request; the daily tick history for
// eight days is at most a few records.
const eliteBGSTickWindow = 8 * 24 * time.Hour

// eliteBGSTicksEndpoint asks only for ticks updated inside the window
// (timeMin/timeMax are epoch milliseconds, checked against updated_at).
func eliteBGSTicksEndpoint(now time.Time) string {
	return "https://elitebgs.app/api/ebgs/v5/ticks?" + url.Values{"timeMin": {strconv.FormatInt(now.Add(-eliteBGSTickWindow).UnixMilli(), 10)}, "timeMax": {strconv.FormatInt(now.UnixMilli(), 10)}}.Encode()
}

// referenceName accepts one bounded, owner-typed name.
func referenceName(query string) bool {
	return query != "" && len(query) <= 128 && !strings.ContainsAny(query, "\x00\r\n,;")
}

func communityEndpoint(id, kind, query string, page int) (string, error) {
	if page < 1 || page > 10 {
		return "", errors.New("Page must be between 1 and 10")
	}
	switch id {
	case "elitebgs":
		if kind != "systems" && kind != "factions" && kind != "stations" {
			// Ticks need a bounded window: eliteBGSTicksEndpoint.
			break
		}
		if !referenceName(query) {
			break
		}
		// Current state only: on the v5 systems/factions/stations routes
		// (elite-kode/elitebgs d458e6fc) `count` is "Number of history
		// records" and switches the reply to history mode, so it is never
		// sent for a current lookup (Task 17).
		return "https://elitebgs.app/api/ebgs/v5/" + kind + "?" + url.Values{"name": {query}, "page": {strconv.Itoa(page)}}.Encode(), nil
	case "canonn":
		if reason, ok := CanonnUnavailable[kind]; ok {
			return "", errors.New(reason)
		}
		// One reply per system; there are no further pages.
		if canonnCategories[kind] == "" || !referenceName(query) || page != 1 {
			break
		}
		return "https://" + canonnHost + canonnPOIPath + "?" + url.Values{"system": {query}, "odyssey": {"Y"}}.Encode(), nil
	case "raven":
		if kind == "system" && canonicalID(query) {
			return "https://" + ravenHost + "/api/system/" + query, nil
		}
		if kind == "project" || kind == "last" || kind == "stats" {
			if len(query) != 36 {
				break
			}
			for i, c := range query {
				if i == 8 || i == 13 || i == 18 || i == 23 {
					if c != '-' {
						return "", errors.New("Project UUID required")
					}
				} else if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
					return "", errors.New("Project UUID required")
				}
			}
			path := "https://" + ravenHost + "/api/project/" + query
			if kind != "project" {
				path += "/" + kind
			}
			return path, nil
		}
	}
	return "", errors.New("Choose a documented bounded reference query")
}
func communityPath(u *url.URL) bool {
	switch u.Host {
	case "elitebgs.app":
		if u.Path == "/api/ebgs/v5/ticks" {
			return boundedTicksQuery(u.Query())
		}
		return u.Path == "/api/ebgs/v5/systems" || u.Path == "/api/ebgs/v5/factions" || u.Path == "/api/ebgs/v5/stations"
	case canonnHost:
		q := u.Query()
		return u.Path == canonnPOIPath && len(q) == 2 && q.Get("odyssey") == "Y" && referenceName(q.Get("system")) && !q.Has("cmdr")
	case ravenHost:
		parts := strings.Split(u.Path, "/")
		if len(parts) == 4 && parts[1] == "api" && parts[2] == "system" && canonicalID(parts[3]) {
			return true
		}
		if (len(parts) == 4 || len(parts) == 5) && parts[1] == "api" && parts[2] == "project" {
			kind := "project"
			if len(parts) == 5 {
				kind = parts[4]
			}
			_, err := communityEndpoint("raven", kind, parts[3], 1)
			return err == nil
		}
	}
	return false
}
func normalizeCommunity(id, kind, query string, raw []byte) (*Snapshot, error) {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var root any
	if d.Decode(&root) != nil {
		return nil, errors.New("Invalid reference JSON")
	}
	snapshot := &Snapshot{Source: id + " / " + kind, Facts: []Fact{}}
	add := func(name string, value any) {
		if len(snapshot.Facts) >= 100 {
			return
		}
		var s string
		switch x := value.(type) {
		case string:
			s = text(x)
		case json.Number:
			s = string(x)
		case bool:
			s = strconv.FormatBool(x)
		default:
			return
		}
		if s != "" {
			snapshot.Facts = append(snapshot.Facts, Fact{Name: name, Value: s})
		}
	}
	switch id {
	case "elitebgs":
		if kind == "ticks" {
			ticks, err := eliteBGSTicks(raw)
			if err != nil {
				return nil, err
			}
			for i, at := range ticks {
				add(fmt.Sprintf("%d / time", i+1), at)
			}
			if len(ticks) == 0 {
				add("Ticks", "No tick recorded in the last eight days")
			}
			break
		}
		var docs []any
		{
			o, _ := root.(map[string]any)
			docs, _ = o["docs"].([]any)
			add("page", o["page"])
			add("pages", o["pages"])
			add("total", o["total"])
		}
		if docs == nil {
			return nil, errors.New("Unsupported Elite BGS page envelope")
		}
		if len(docs) > 32 {
			return nil, errors.New("Reference page exceeds limit")
		}
		for i, item := range docs {
			o, _ := item.(map[string]any)
			if !strings.EqualFold(text(o["name"]), query) {
				return nil, errors.New("Elite BGS returned a different named entity")
			}
			for _, k := range []string{"name", "system", "system_address", "market_id", "government", "allegiance", "state", "controlling_minor_faction_cased", "updated_at", "time"} {
				add(fmt.Sprintf("%d / %s", i+1, k), o[k])
			}
			if a, ok := o["faction_presence"].([]any); ok && len(a) <= 32 {
				for _, x := range a {
					f, _ := x.(map[string]any)
					add("system", f["system_name"])
					add("influence", f["influence"])
					add("presence updated", f["updated_at"])
				}
			}
		}
	case "canonn":
		entries, err := canonnEntries(root, kind, query)
		if err != nil {
			return nil, err
		}
		add("system", query)
		add("reports", json.Number(strconv.Itoa(len(entries))))
		for _, e := range entries {
			name := e.name
			if e.body != "" {
				name = e.body + " / " + e.name
			}
			value := "reported"
			switch {
			case e.count != "":
				value = e.count + " signals"
			case e.latitude != "" && e.longitude != "":
				value = e.latitude + ", " + e.longitude
			}
			add(name, value)
		}
	case "raven":
		// Raven project schemas expose commander-linked data too. Return only these
		// project progress fields, never contributor/commander lists or arbitrary JSON.
		objects := []any{}
		switch x := root.(type) {
		case []any:
			objects = x
		case map[string]any:
			objects = []any{x}
		case string:
			if kind != "last" {
				return nil, errors.New("Unsupported Raven response")
			}
			if _, err := time.Parse(time.RFC3339Nano, x); err != nil {
				return nil, errors.New("Invalid Raven last-change timestamp")
			}
			add("last change", x)
		}
		if len(objects) > 32 {
			return nil, errors.New("Project response exceeds limit")
		}
		for _, item := range objects {
			o, _ := item.(map[string]any)
			if kind != "system" && text(o["buildId"]) != query {
				return nil, errors.New("Raven project identity mismatch")
			}
			for _, k := range []string{"buildId", "systemAddress", "marketId", "systemName", "buildName", "complete", "sumNeed", "maxNeed", "timestamp", "totalCargo", "totalDeliveries", "start", "end"} {
				add(k, o[k])
			}
		}
	}
	if id == "canonn" {
		add("Source", "Canonn Research Group community codex reports (query/getSystemPoi); not a curated site record")
	} else {
		add("Evidence", "Contract-fixture adapter; live acceptance has not been established")
	}
	return snapshot, nil
}

// eliteBGSTicks validates a /ticks reply and returns its tick times. It
// accepts the array of tick records ({"time": ...}) the adapter has always
// read, and the V5 specification's TickTimesV5 shape (last_tick plus a
// history of {"time": ...}); anything else is a malformed reply.
func eliteBGSTicks(raw []byte) ([]string, error) {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	var root []map[string]json.RawMessage
	if len(raw) > 64<<10 || d.Decode(&root) != nil || len(root) > 32 {
		return nil, errors.New("Malformed Elite BGS tick reply")
	}
	out := []string{}
	add := func(v json.RawMessage) error {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return errors.New("Malformed Elite BGS tick time")
		}
		if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
			return errors.New("Malformed Elite BGS tick time")
		}
		if len(out) >= 32 {
			return errors.New("Elite BGS tick reply exceeds limit")
		}
		out = append(out, s)
		return nil
	}
	for _, o := range root {
		switch {
		case o["time"] != nil:
			if err := add(o["time"]); err != nil {
				return nil, err
			}
		case o["history"] != nil || o["last_tick"] != nil:
			var history []map[string]json.RawMessage
			if o["history"] != nil && json.Unmarshal(o["history"], &history) != nil {
				return nil, errors.New("Malformed Elite BGS tick history")
			}
			for _, h := range history {
				if err := add(h["time"]); err != nil {
					return nil, err
				}
			}
			if o["last_tick"] != nil && len(history) == 0 {
				if err := add(o["last_tick"]); err != nil {
					return nil, err
				}
			}
		default:
			return nil, errors.New("Malformed Elite BGS tick record")
		}
	}
	return out, nil
}

// boundedTicksQuery admits only a /ticks request with a millisecond window of
// at most 31 days.
func boundedTicksQuery(q url.Values) bool {
	if len(q) != 2 {
		return false
	}
	lo, e1 := strconv.ParseInt(q.Get("timeMin"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("timeMax"), 10, 64)
	return e1 == nil && e2 == nil && lo > 0 && hi > lo && hi-lo <= (31*24*time.Hour).Milliseconds()
}

type canonnEntry struct{ body, name, latitude, longitude, count string }

// canonnEntries returns the getSystemPoi reports of one category. The reply
// names its system only by echoing the requested name, which must match
// exactly (ignoring case). Commander-specific fields are never read.
func canonnEntries(root any, kind, query string) ([]canonnEntry, error) {
	o, ok := root.(map[string]any)
	category := canonnCategories[kind]
	if !ok || category == "" {
		return nil, errors.New("Malformed Canonn reply")
	}
	if !strings.EqualFold(text(o["system"]), query) {
		return nil, errors.New("Canonn answered for a different system")
	}
	out := []canonnEntry{}
	seen := map[string]bool{}
	for _, key := range []string{"codex", "ScanOrganic", "SAAsignals"} {
		if o[key] == nil {
			continue
		}
		items, ok := o[key].([]any)
		if !ok || len(items) > 2048 {
			return nil, errors.New("Malformed Canonn reply")
		}
		for _, item := range items {
			e, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("Malformed Canonn reply")
			}
			if text(e["hud_category"]) != category {
				continue
			}
			entry := canonnEntry{body: text(e["body"]), name: text(e["english_name"]), latitude: text(e["latitude"]), longitude: text(e["longitude"])}
			if n, ok := e["count"].(json.Number); ok {
				entry.count = string(n)
			}
			if entry.name == "" {
				continue
			}
			// ScanOrganic repeats codex species; list each body/name once.
			k := key[:1] + "|" + entry.body + "|" + entry.name
			if key == "ScanOrganic" {
				k = "c|" + entry.body + "|" + entry.name
			}
			if seen[k] || (key == "ScanOrganic" && seen["c|"+entry.body+"|"+entry.name]) {
				continue
			}
			seen[k] = true
			out = append(out, entry)
		}
	}
	return out, nil
}
