package webapp

import (
	"encoding/json"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Confirmed D1 (Task 13 / F16): every successfully paired display has the same
// trusted-display gameplay capabilities as the main display, for the account
// the host has authorized. Pairing, revocation, session validity and the
// host account boundary are enforced before any RPC is dispatched.
//
// Launcher management (settings, providers/credentials/consent, history
// maintenance, data installation, pairing, module enables and native window
// actions) is reachable only from the local launcher principal. Gameplay
// screens, main or paired, show no settings.
const launcherOnlyError = "Launcher only: change this in the ERIDION launcher"

var gameplayRPC = setOf(
	"getG4FGameControls", "runG4FGameAction",
	"getShipStatus", "getCmdrStatus", "getGoLegalStatus", "getPreferences", "getNavRoute", "getSystem", "getExplorationSystem", "getExplorationRoute",
	"getMaterials", "getEngineers", "getBlueprints", "getMaterialTraders", "getMaterialSources", "getEngineerPrerequisites", "getEngineerUnlockStations",
	"getExplorationBiologicals", "setGoBioSurface", "getInventory",
	"getEngineeringWishlist", "saveEngineeringWishlist",
	"getMiningStatus", "getMiningRings",
	"getExplorationInventory",
	"getPowerplay", "getPowerplayNearbySources",
	"getSystemMediaSession", "systemMediaTransport",
	"reportGoClientError",
	"getKeybindFiles", "getKeybinds", "getLegacyGameplayLog",
	"galnetGetArticles", "galnetRefresh",
	"getLoadingStatus", "hostInfo", "getJournalSummary", "getGoAccountGate", "setGoDemand",
	"getGoWorkspace", "getGoShip", "getGoShipName", "getGoNavigation", "getGoExploration", "getGoEngineeredStatistics",
	"getGoNavigationContext", "getGoSystem", "lookupGoSystem", "getGoGalaxyLayers", "getGoSpatialView", "getGoAtlasView",
	"getGoCommunity", "refreshGoCommunity", "refreshGoCommunityGoals", "getGoProviderGameplay",
	"getG4DExplorationLog", "getG4DLocalActivity", "exportG4FLocalActivity", "getG4DMarketQuotes", "getG4DSessionEvidence", "getG4DBindingGuide",
	"getGoCommanderOverview", "getGoOperations", "exportGoOperations",
	"getGoSpanshPlan", "startGoSpanshPlan", "findGoSpanshOrigin", "cancelGoSpanshPlan", "activateGoSpanshPlan", "setGoRouteLifecycle",
	"getGoFieldView", "getGoLandingPad", "getGoFuelWarning", "getGoShipTelemetry", "getGoBioScan", "getGoConstruction", "getGoSaleLinks", "confirmGoOrganicSale", "getGoNearest",
	"getGoItinerary", "importGoItinerary", "editGoItinerary", "deleteGoItinerary", "copyGoItineraryNext", "copyGoSystem", "clearGoPlannedRoute", "setGoAutoCopy", "exportGoItinerary",
	"getGoBGSTally", "exportGoBGSTally",
)

var launcherRPC = setOf(
	"getG4FGameSettings", "setG4FGameSettings", "cancelG4FGameAction", "getG4FTargetingSetup", "previewG4FTargeting", "setupG4FTargeting", "restoreG4FTargeting",
	"getG4FTargetTiming", "setG4FTargetTiming",
	"getGoLauncher", "setGoCompanion", "desktopAction", "getGoSetup", "checkGoSetup", "chooseGoGameFolder", "chooseGoJournalFolder", "setGoSetupStep", "setGoSetupGalaxy", "reportGoLauncherDisplay", "completeGoSetup",
	"getGoDiagnostics", "getGoServiceRound", "testGoService", "testGoServices", "setGoVerboseLogging", "exportGoDiagnostics", "copyGoDiagnostics", "openGoLogFolder",
	"getGoUpdates", "checkGoUpdates", "downloadGoUpdate", "cancelGoUpdate", "installGoUpdate", "postponeGoUpdate", "setGoUpdates", "dismissGoUpdateResult", "openGoReleasePage",
	"getGoAccounts", "setGoAccounts", "setGoAvatar", "chooseGoAvatar", "removeGoAvatar",
	"getGoPublicationSession", "shareGoPublicationSession", "stopGoPublicationSession",
	"getGoProviders", "configureGoProvider", "setGoProviderCredential", "disconnectGoProvider", "readGoProvider", "connectGoFrontier", "completeGoFrontierReturn", "setGoFrontierClient", "previewGoHistorical", "confirmGoHistorical",
	"getGoBuiltinModules", "setGoBuiltinModule", "setGoCommunityEnabled", "getG4FAstronomyCache", "setG4FAstronomyCache",
	"backfillGoOperationsSource", "getGoSourceFacts", "getGoDataStatus", "queryGoHistory", "backupGoHistory", "exportGoHistory", "stageGoRestore", "rebuildGoHistory", "reimportGoSource", "getGoPublicationPolicy",
	"getGoSpatialStatus", "configureGoSpatial", "installGoSpatial", "installGoBubble", "removeGoBubble", "rollbackGoSpatial", "retryGoSpatial",
	"checkGoSpatial", "updateGoSpatial", "startGoSpatialOffline", "pauseGoSpatialOffline", "stopGoSpatialOffline", "clearGoSpatial",
	"getGoAtlasStatus", "configureGoAtlas", "checkGoAtlas", "installGoAtlas", "updateGoAtlas", "rollbackGoAtlas", "clearGoAtlasDetails", "clearGoAtlas",
)

func setOf(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

// lanPrivateRPC stays on the local displays. G4I consolidated item 8: the
// maintainer authorized full gameplay parity for authenticated paired
// displays, so game input (gear, lights, night vision, Galaxy Map waypoint),
// the host clipboard, media transport, sale confirmation, the engineering
// wishlist, Spansh planning and itinerary management are no longer here.
// What remains writes files through a native save dialog on the gaming PC
// (exports) or reads the private BGS activity ledger, as before.
var lanPrivateRPC = setOf(
	"exportGoOperations", "exportGoItinerary", "exportGoBGSTally", "exportG4FLocalActivity",
	"getGoBGSTally",
)

// rpcAllowed reports whether principal may call name. Unknown names fall
// through to the dispatcher, which rejects them.
func rpcAllowed(principal socketPrincipal, name string) bool {
	if principal.lan {
		return gameplayRPC[name] && !lanPrivateRPC[name]
	}
	if launcherRPC[name] {
		return principal.role == "owner" && principal.scope == scopeLauncher
	}
	return true
}

// providerGameplay is the bounded provider DTO shared by every gameplay
// display: provider identity, coarse state and the cached snapshot of the
// selected commander. Configuration, credentials, queues and error text stay
// on the launcher surface.
func providerGameplay(all []providers.Status) []map[string]any {
	out := []map[string]any{}
	for _, p := range all {
		// readReady is a derived boolean; configuration and credentials stay
		// on the launcher.
		row := map[string]any{"id": p.Capability.ID, "state": p.State, "lastSuccess": p.LastSuccess, "readReady": p.Config.Read && !p.Config.Paused && p.Capability.Gate == "" && p.CredentialStored}
		// Only the selected commander's snapshot, or public goal data.
		if p.Snapshot != nil && (p.Snapshot.ActiveCommander || strings.Contains(p.Snapshot.Source, "communitygoals")) {
			row["snapshot"] = map[string]any{"activeCommander": p.Snapshot.ActiveCommander, "source": p.Snapshot.Source, "fetchedAt": p.Snapshot.FetchedAt, "expiresAt": p.Snapshot.ExpiresAt, "facts": p.Snapshot.Facts}
		}
		out = append(out, row)
	}
	return out
}

// lanOperationKinds are the operation histories the canonical gameplay pages
// read (Community Goals, Wing, Carrier, Fleet and Ship inspection), each with
// that page's own paging. The trade, market, commodity, mining-sale,
// Powerplay and module-event ledgers have no LAN gameplay page and stay on
// the local displays (G4G audit AUD-07; G4F permission matrix).
var lanOperationKinds = setOf("goals", "wing", "crew", "squadron", "carrier", "carrier-history", "fleet", "loadouts", "modules", "fleet-history")

func lanOperationAllowed(raw json.RawMessage) bool {
	var q struct {
		Kind string `json:"kind"`
	}
	return json.Unmarshal(raw, &q) == nil && lanOperationKinds[q.Kind]
}
