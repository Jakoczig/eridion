package webapp

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Prerelease diagnostics (19 December, maintainer request). The export adds
// the context a tester's report needs, without anything that identifies the
// player or opens an account:
//
//   - no keys, tokens, session or pairing credentials, authorization headers
//     or credential-store contents (only "stored: yes/no");
//   - no commander, ship names or identifiers, no file paths (home-directory
//     account names are redacted in every line), no raw journal lines;
//   - only counts, states, times and ERIDION's own messages;
//   - it stays on the computer (owner-only export, nothing is uploaded).
//
// Every value says which kind of answer it is: a real value (also a real
// zero or empty), "missing" (no evidence yet), "unsupported", "unavailable",
// "failed: …", "sign-in needed" or "stale (age)". Lists are bounded.

const prereleaseMaxRows = 24

// liveEvents counts the journal event types read live in this run (bounded
// to 128 types; names only), so a report shows which events arrived.
var liveEvents = &eventCounter{counts: map[string]int{}}

type eventCounter struct {
	mu     sync.Mutex
	counts map[string]int
	other  int
}

func (c *eventCounter) observe(kind string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.counts[kind]; !ok && (len(c.counts) >= 128 || len(kind) > 48) {
		c.other++
		return
	}
	c.counts[kind]++
}

func (c *eventCounter) summary(limit int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.counts) == 0 {
		return "none in this run"
	}
	kinds := make([]string, 0, len(c.counts))
	total := c.other
	for k, n := range c.counts {
		kinds = append(kinds, k)
		total += n
	}
	sort.Slice(kinds, func(i, j int) bool {
		return c.counts[kinds[i]] > c.counts[kinds[j]] || c.counts[kinds[i]] == c.counts[kinds[j]] && kinds[i] < kinds[j]
	})
	parts := []string{}
	for i, k := range kinds {
		if i == limit {
			parts = append(parts, fmt.Sprintf("%d more types", len(kinds)-limit))
			break
		}
		parts = append(parts, fmt.Sprintf("%s %d", k, c.counts[k]))
	}
	return fmt.Sprintf("%d (%s)", total, strings.Join(parts, ", "))
}

// evidence renders an optional number: a real value (zero included) or
// "missing".
func evidence(v *float64, unit string) string {
	if v == nil {
		return "missing"
	}
	return fmt.Sprintf("%.2f%s", *v, unit)
}

func age(at string, now time.Time) string {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return "missing"
	}
	d := now.Sub(t).Round(time.Second)
	if d < 0 {
		d = 0
	}
	return d.String() + " ago"
}

func (s *Server) prereleaseSummary() string {
	now := time.Now().UTC()
	var b strings.Builder
	line := func(format string, args ...any) {
		b.WriteString(diaglog.RedactText(fmt.Sprintf(format, args...)) + "\n")
	}
	b.WriteString("\nPrerelease context\n")

	// Journal, Status and the game session.
	if s.game != nil {
		sum := s.game.Snapshot()
		line("- journal: state=%s cached=%v importing=%v eventsRead=%d lastEvent=%s (%s)", orMissing(sum.SourceState), sum.Cached, sum.ImportInProgress, sum.EventsRead, orMissing(sum.LastEventType), age(sum.LastEventAt, now))
		line("- live journal events: %s", liveEvents.summary(prereleaseMaxRows))
		details := s.game.Details()
		directory := "missing"
		if details.Directory != "" {
			directory = "found" // the path itself is not exported
		}
		line("- journal folder: %s override=%v readers=%d error=%s", directory, details.Override != "", details.ActiveReaders, orNone(details.Error))
		if s.providers != nil {
			version, build, odyssey := s.providers.GameVersion()
			line("- game: version=%s build=%s odyssey=%v", orMissing(version), orMissing(build), odyssey)
		}
		action := s.game.GameActionSnapshot()
		session := "running"
		if action.Blocked != "" {
			session = "not running (" + action.Blocked + ")"
		}
		line("- game session: %s", session)
		parity := s.game.Workspace().Parity
		st := parity.Status
		line("- Status.json: state=%s observed=%s fuelMain=%s reservoir=%s cargo=%s", orMissing(st.State), age(st.ObservedAt, now), evidence(st.FuelMainT, " t"), evidence(st.FuelReservoirT, " t"), evidence(st.CargoT, " t"))
		// 21 December (clean installation): a stale file (left by a closed game) is not a clock
		// difference; the difference is measured at the file's write time.
		if c := s.game.StatusClock(); !c.Known {
			line("- Status.json clock: no accepted Status yet")
		} else if c.Stale {
			line("- Status.json clock: stale, written %s (the game is probably not running; no clock comparison)", age(c.Written.UTC().Format(time.RFC3339), now))
		} else {
			line("- Status.json clock: written %s, game clock minus PC clock %+d s", age(c.Written.UTC().Format(time.RFC3339), now), c.SkewSec)
		}
		ship := parity.Ship
		line("- ship: type=%s loadout=%s modules=%d (%s) mainTankCapacity=%s", orMissing(ship.ShipType), age(ship.LoadoutAt, now), len(parity.Modules), orMissing(parity.ModulesState), evidence(ship.FuelCapacityT, " t"))
	} else {
		line("- journal: unavailable (journal service off)")
	}

	// First-run setup and the publication identity (21 December, clean installation).
	if s.profile != "" {
		st := s.setupStatus()
		line("- first-run setup: completed=%v at=%s profile=%v step=%s notice=%s", st["completed"], orMissing(fmt.Sprint(orBlank(st["completedAt"]))), st["profile"], orNone(fmt.Sprint(st["step"])), orNone(fmt.Sprint(orBlank(st["notice"]))))
		checks, _ := st["checks"].(map[string]any)
		s.discovery.mu.Lock()
		started := s.discovery.started
		s.discovery.mu.Unlock()
		if started {
			line("  - checks: game=%v source=%s journal=%v commanders=%v", checks["game"], orNone(fmt.Sprint(checks["gameSource"])), checks["journal"], checks["commanders"])
		} else {
			line("  - checks: not run in this session; commanders=%v", checks["commanders"])
		}
	}
	if s.providers != nil {
		reason, at := s.providers.LastIdentityRefusal()
		refusal := "none in this run"
		if reason != "" {
			refusal = identityText(reason) + " at " + at
		}
		line("- publication identity: %s; last refused upload permission: %s", identityText(s.providers.PublicationIdentity()), refusal)
	}
	if s.remote != nil && s.remote.lan {
		for i, text := range s.remote.lanDiagnostics() {
			if i == 0 {
				line("- LAN display server: %s", text)
			} else {
				line("  - %s", text)
			}
		}
	}

	// Live telemetry and the fuel notifications.
	if s.telemetry != nil {
		t, _ := s.telemetry.current()
		note := ""
		if t.CurrentJumpRangeNote != "" {
			note = " (" + t.CurrentJumpRangeNote + ")"
		}
		if t.JumpCharge != "" {
			note += fmt.Sprintf(" charge=%s x%g without=%s", t.JumpCharge, t.JumpChargeMultiplier, evidence(t.OrdinaryJumpRange, " LY"))
		}
		line("- telemetry: state=%s onBoard=%v fuel=%s reservoir=%s cargo=%s jumpRange=%s%s", t.State, t.OnBoard, evidence(t.FuelLevel, " t"), evidence(t.FuelReservoir, " t"), evidence(t.CargoT, " t"), evidence(t.CurrentJumpRange, " LY"), note)
	}
	if s.fuel != nil {
		f, _ := s.fuel.current()
		reserve := "none active"
		if f.Reserve != nil {
			reserve = fmt.Sprintf("%.1f%% (low=%v critical=%v)", f.Reserve.Percent, f.Reserve.LowEpisode != "", f.Reserve.CriticalEpisode != "")
		}
		line("- fuel notifications: insufficientFuel=%s reserve=%s", f.State, reserve)
	}

	// Spansh targeting: the setup state (no preset names) and timings.
	if s.gameControls != nil {
		v := s.targetingView("")
		line("- targeting setup: supported=%v ready=%v setUp=%v changes=%d restore=%v migrate=%v note=%s", v.Supported, v.Ready, v.SetUp, v.Changes, v.Restore, v.Migrate, orNone(v.Note))
	}

	// Galaxy Map configuration, map data and downloads.
	galaxy, detailed := s.galaxySwitches()
	line("- galaxy map: enabled=%v detailedLocalAtlas=%v autoInstall=%v awaitingChoice=%v connection=%s", galaxy, detailed, s.autoInstallMaps, s.mapsAwaitChoice(), s.connectionCost())
	if s.atlas != nil {
		a := s.atlas.Status()
		line("- galaxy atlas: installed=%v busy=%v updateAvailable=%v checkAtStartup=%v meteredPause=%v paused=%v disk=%.2f MiB downloaded=%.2f MiB lastCheck=%s error=%s", a.Installed != "", a.Busy, a.UpdateAvailable, a.Automatic, a.Metered, a.Paused, mibF(a.CacheBytes), mibF(a.Downloaded), checkedAt(a.LastCheck), orNone(a.Error))
	}
	if s.spatial != nil {
		p := s.spatial.Status()
		line("- spatial atlas: installed=%v bubble=%v busy=%v updateAvailable=%v regional=%.2f/%.0f MiB checkAtStartup=%v meteredPause=%v paused=%v downloaded=%.2f MiB error=%s", p.Installed != "", p.BubbleInstalled, p.Busy, p.UpdateAvailable, mibF(p.CacheBytes), mibF(p.CacheBudget), p.Automatic, p.Metered, p.Paused, mibF(p.Downloaded), orNone(p.Error))
		line("- offline atlas: wanted=%v complete=%v running=%v stored=%.2f/%.2f MiB roots=%d/%d error=%s", p.OfflineWanted, p.OfflineComplete, p.OfflineRunning, mibF(p.OfflineBytes), mibF(p.OfflineTotal), p.OfflineRootsDone, p.OfflineRoots, orNone(p.OfflineError))
	}
	if s.community != nil {
		if u, err := s.community.CacheUsage(context.Background()); err == nil {
			line("- system information cache: systems=%d used=%.2f MiB limit=%s", u.Systems, mibF(u.UsedBytes), limitText(u.MaxBytes))
		} else {
			line("- system information cache: unavailable (%s)", err.Error())
		}
	}

	// Provider health as the launcher shows it.
	round := s.serviceRoundView()
	line("- service round: %s", round.State)
	for i, it := range round.Services {
		if i >= prereleaseMaxRows {
			line("  - … %d more", len(round.Services)-i)
			break
		}
		line("  - %s: %s%s%s", it.ID, roundLabel(it.State), when(" at ", it.At), when(" · ", it.Reason))
	}
	if s.providers != nil && s.game != nil {
		line("- community goals: %s", s.providers.CommunityGoalsState(s.game.FieldCommander()))
	}

	// Trade, Mining and Missions: the latest errors of their requests.
	stats := RPCStatistics()
	requests, _ := stats["requests"].(map[string]rpcStat)
	names := make([]string, 0, len(requests))
	for name := range requests {
		lower := strings.ToLower(name)
		if strings.Contains(lower, "trade") || strings.Contains(lower, "market") || strings.Contains(lower, "mining") || strings.Contains(lower, "mission") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	reported := 0
	for _, name := range names {
		st := requests[name]
		if st.Errors == 0 {
			continue
		}
		if reported >= prereleaseMaxRows {
			line("  - … more requests with errors")
			break
		}
		if reported == 0 {
			b.WriteString("- trade, mining and missions errors:\n")
		}
		reported++
		line("  - %s: errors=%d of %d, last %s: %s", name, st.Errors, st.Count, orMissing(st.LastErrorAt), orNone(st.LastError))
	}
	if reported == 0 {
		b.WriteString("- trade, mining and missions errors: none in this run\n")
	}
	return b.String()
}

func orBlank(v any) any {
	if v == nil {
		return ""
	}
	return v
}

// identityText explains a publication identity state.
func identityText(state string) string {
	switch state {
	case providers.IdentityMatching:
		return "matching (the selected commander is in game)"
	case providers.IdentityNoLive:
		return "no live commander (game closed or no commander loaded; permissions can be set, uploads wait)"
	case providers.IdentityMismatch:
		return "mismatch (another commander is in game)"
	case providers.IdentityNoSelected:
		return "no selected commander"
	}
	return orMissing(state)
}

func orMissing(v string) string {
	if v == "" {
		return "missing"
	}
	return v
}

func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

func when(prefix, v string) string {
	if v == "" {
		return ""
	}
	return prefix + v
}

func checkedAt(t time.Time) string {
	if t.IsZero() || t.Year() < 2000 {
		return "never"
	}
	return t.UTC().Format(time.RFC3339)
}

func mibF(n int64) float64 { return float64(n) / (1 << 20) }

func limitText(n int64) string {
	if n <= 0 {
		return "unlimited"
	}
	return fmt.Sprintf("%.0f MB", float64(n)/1e6)
}

func roundLabel(state string) string {
	switch state {
	case "authentication_required":
		return "sign-in needed"
	case "not_connected":
		return "account details or sign-in missing"
	case "unavailable":
		return "unavailable"
	case "disabled":
		return "disabled"
	}
	return strings.ReplaceAll(state, "_", " ")
}
