// Package providers owns optional external traffic. It never owns a journal reader.
package providers

import (
	"context"
	"net/http"
	"time"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
	"github.com/Jakoczig/eridion/go/internal/site"
)

const InaraApplicationName = "ERIDION"                        // exact name approved by Inara
var FrontierClientID = "3a7cd51a-f629-4fec-b0c7-967bb7e2fa53" // public client identifier; never a shared secret

// FrontierRedirectURI is registered with Frontier character for character. It is
// sent with the authorization request and again with the code exchange.
const FrontierRedirectURI = site.Origin + "/auth/frontier/callback"
const software = "ERIDION"

// version is what services are told; it is this build's own.
var version = buildinfo.Public()

var ids = []string{"edsm", "inara", "edastro", "eddn", "frontier", "spansh", "elitebgs", "raven", "canonn", "edsm-reference"}

type Credential struct {
	JournalFID   string    `json:"journalFid,omitempty"`
	APIKey       string    `json:"apiKey,omitempty"`
	Commander    string    `json:"commander,omitempty"`
	AccessToken  string    `json:"accessToken,omitempty"`
	RefreshToken string    `json:"refreshToken,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
	// Chain identifies one Frontier authorization: a new sign-in starts a
	// new chain, a token renewal keeps it. Verification of the commander
	// belongs to its chain.
	Chain string `json:"chain,omitempty"`
}
type Vault interface {
	Load() (map[string]Credential, error)
	Save(map[string]Credential) error
}
type Options struct {
	RequireHistory                 bool
	Client                         *http.Client
	Vault                          Vault
	Now                            func() time.Time
	Manual                         bool
	InaraAppName, FrontierClientID string
}
type Config struct {
	CommunityGoals bool     `json:"communityGoals"`
	Read           bool     `json:"read"`
	Upload         bool     `json:"upload"`
	Subscribe      bool     `json:"subscribe"`
	Paused         bool     `json:"paused"`
	Categories     []string `json:"categories"`
	CommanderHash  string   `json:"-"`
}
type storedConfig struct {
	Config
	Identity string `json:"identity,omitempty"`
}
type Capability struct {
	Evidence        string   `json:"evidence"`
	Protocol        string   `json:"protocol"`
	EventTypes      []string `json:"eventTypes"`
	ID              string   `json:"id"`
	Endpoint        string   `json:"endpoint"`
	Documentation   string   `json:"documentation"`
	Read            []string `json:"read"`
	Upload          []string `json:"upload"`
	Subscribe       []string `json:"subscribe"`
	IntervalSeconds int      `json:"intervalSeconds"`
	Gate            string   `json:"gate"`
	Scopes          []string `json:"scopes"`
	// Unavailable names capabilities that lost their supported source, with
	// the reason shown to the owner.
	Unavailable map[string]string `json:"unavailable,omitempty"`
}
type Status struct {
	NoNewObservations uint64            `json:"noNewObservations"`
	Capability        Capability        `json:"capability"`
	Config            Config            `json:"config"`
	State             string            `json:"state"`
	CredentialStored  bool              `json:"credentialStored"`
	Queue             int               `json:"queue"`
	Sent              uint64            `json:"sent"`
	Dropped           uint64            `json:"dropped"`
	LastSuccess       string            `json:"lastSuccess"`
	LastError         string            `json:"lastError"`
	RetryAt           string            `json:"retryAt"`
	Counts            map[string]uint64 `json:"counts"`
	Snapshot          *Snapshot         `json:"snapshot,omitempty"`

	// PublicationAvailable is false when this build submits no uploads; the
	// notice explains it wherever the provider offers upload categories.
	PublicationAvailable bool   `json:"publicationAvailable"`
	PublicationNotice    string `json:"publicationNotice,omitempty"`
	// ConsentNotice: a one-line notice about a permission change ERIDION
	// made (the EDSM merge), shown until the owner changes it.
	ConsentNotice string `json:"consentNotice,omitempty"`
	// Authorization is the outcome of the latest Frontier sign-in in this
	// run (AuthorizationPending and the others; "" before one).
	Authorization string `json:"authorization,omitempty"`
}
type Point struct {
	SystemName  string     `json:"systemName,omitempty"`
	Name        string     `json:"name"`
	Coordinates [3]float64 `json:"coordinates"`
	Category    string     `json:"category"`
	Source      string     `json:"source"`
}
type Layers struct {
	Points    []Point `json:"points"`
	Source    string  `json:"source"`
	FetchedAt string  `json:"fetchedAt"`
	ExpiresAt string  `json:"expiresAt"`
	Truncated bool    `json:"truncated"`
}
type Fact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type Snapshot struct {
	ActiveCommander  bool `json:"activeCommander"`
	commanderHash    string
	PowerplaySystems []PowerplaySystem `json:"powerplaySystems,omitempty"`
	Source           string            `json:"source"`
	FetchedAt        string            `json:"fetchedAt"`
	ExpiresAt        string            `json:"expiresAt"`
	Facts            []Fact            `json:"facts"`
}
type queued struct {
	candidateID           string
	key, category         string
	body                  []byte
	endpoint, contentType string
	generation            uint64
	attempts              int
	session               string // the shared game session it was queued under
	// observed is the record's own game timestamp, kept so freshness is
	// checked again immediately before every send.
	observed time.Time
}
type providerState struct {
	wake                   chan struct{}
	config                 Config
	queue                  []queued
	generation             uint64
	ctx                    context.Context
	cancel                 context.CancelFunc
	next                   time.Time
	sent, dropped          uint64
	noNewObservations      uint64
	noNewLast              bool
	lastSuccess, lastError string
	// delivered: the last submission the recipient confirmed (uploads only;
	// reads never set it).
	delivered string
	// delivery is the latest submission's outcome in this run: "" (none
	// yet), delivered, failed or uncertain; deliveryAt is when.
	delivery, deliveryAt string
	counts               map[string]uint64
	snapshot             *Snapshot
	busy                 bool
	// backoff is the end of a provider rate-limit wait seen by a route
	// astronomy read (G4I), which does not use next's one-minute spacing.
	backoff time.Time
}

func capabilities() []Capability {
	return []Capability{
		{ID: "edsm-reference", Protocol: "Public sphere/station reference GETs", Endpoint: "https://www.edsm.net", Documentation: "https://www.edsm.net/en/api-system-v1", Read: []string{"nearby", "stations", "market", "shipyard", "outfitting"}, IntervalSeconds: 60, Scopes: []string{"Owner-selected system; verified locked-coordinate candidates; no fan-out; separate account/map consent"}},
		{ID: "elitebgs", Protocol: "V5 bounded named GET pages", Endpoint: "https://elitebgs.app/api/ebgs/v5", Documentation: "https://elitebgs.app/ebgs/docs/V5/paths/systems", Read: []string{"systems", "factions", "stations", "ticks"}, IntervalSeconds: 60, Scopes: []string{"Community observations; no causal attribution; no uploads"}},
		{ID: "raven", Protocol: "Documented project GET only", Endpoint: "https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net", Documentation: "https://ravencolonial100-awcbdvabgze4c5cq.canadacentral-01.azurewebsites.net/About", Read: []string{"system", "project", "last", "stats"}, IntervalSeconds: 60, Scopes: []string{"Optional read; writes unavailable pending canonical-host/authentication approval"}},
		{ID: "canonn", Protocol: "Per-system codex report GET (query/getSystemPoi)", Endpoint: "https://" + canonnHost + canonnPOIPath, Documentation: "https://github.com/canonn-science/EDMC-Canonn", Read: []string{"guardian", "thargoid", "biology"}, Unavailable: CanonnUnavailable, IntervalSeconds: 60, Scopes: []string{"Exact system-name echo; no commander name sent; community codex reports, not curated site records; public science reference; no uploads"}},
		{ID: "spansh", Protocol: "OpenAPI 3.5.0 lookups and route planners", Endpoint: "https://spansh.co.uk/api", Documentation: "https://docs.spansh.co.uk/", Read: []string{"system", "body", "station", "dump", "powerplay-nearby"}, IntervalSeconds: 60, Scopes: []string{"Public references and explicitly reviewed route calculations"}},
		{ID: "edsm", Protocol: "journal-v1 / logs-v1", EventTypes: []string{"FSDJump", "Location", "Docked", "CarrierJump", "Scan", "SAASignalsFound", "FSSDiscoveryScan", "Loadout", "Materials", "Rank", "Progress"}, Endpoint: "https://www.edsm.net/api-journal-v1", Documentation: "https://www.edsm.net/en/api-journal-v1", Read: []string{"flightlog"}, Upload: []string{"travel", "exploration", "loadout", "materials", "ranks"}, IntervalSeconds: 60, Scopes: []string{"personal API key; commander-bound"}},
		{ID: "inara", Protocol: "inapi/v1", EventTypes: []string{"getCommanderProfile", "addCommanderTravelFSDJump", "setCommanderShipLoadout", "setCommanderInventoryMaterials", "setCommanderRankPilot", "setCommanderCredits"}, Endpoint: "https://inara.cz/inapi/v1/", Documentation: "https://inara.cz/elite/inara-api-docs/", Read: []string{"profile", "communitygoals"}, Upload: []string{"travel", "loadout", "materials", "ranks", "credits"}, IntervalSeconds: 60, Gate: "application approval required", Scopes: []string{"personal API key; whitelisted application"}},
		{ID: "edastro", Protocol: "documented unversioned journal / GEC API", EventTypes: []string{"ScanOrganic", "CarrierStats", "CarrierJumpRequest"}, Endpoint: "https://edastro.com/api/journal", Documentation: "https://edastro.com/api-details.html", Read: []string{"system", "gec"}, Upload: []string{"biology", "carrier", "carrier_destination"}, IntervalSeconds: 5, Scopes: []string{"selected public events; carrier categories independently opt in"}},
		{ID: "eddn", Protocol: "journal/1 (live schema)", EventTypes: []string{"FSDJump", "Location", "CarrierJump", "Scan", "SAASignalsFound"}, Endpoint: "https://eddn.edcd.io:4430/upload/", Documentation: "https://github.com/EDCD/EDDN/tree/live", Upload: []string{"travel", "exploration", "commodities", "shipyard", "outfitting"}, IntervalSeconds: 2, Scopes: []string{"journal/1 live public observations; anonymous installation uploader"}},
		{ID: "frontier", Protocol: "OAuth2 PKCE / read-only CAPI", EventTypes: []string{"profile", "market", "shipyard", "fleetcarrier"}, Endpoint: "https://companion.orerve.net", Documentation: "https://github.com/EDCD/FDevIDs/tree/master/Frontier%20API", Read: []string{"profile", "market", "shipyard", "fleetcarrier", "communitygoals"}, IntervalSeconds: 60, Gate: "Frontier developer approval required", Scopes: []string{"auth", "capi"}},
	}
}
