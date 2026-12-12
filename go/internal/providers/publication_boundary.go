package providers

// Publication boundary (G4G; option B approved 12 December, see below).
//
// Journal monitoring cannot prove that the game wrote a record. A backup
// restored progressively into the journal folder produces the same file
// observations as the game appending new events. See
// docs/integrations/publication-trust-model.md. Until the maintainer approves
// a trust model, this build submits no journal-derived data to any recipient:
// live events, station sidecars, confirmed historical selections, queued work
// and retries all stop here.
//
// Nothing else changes. Stored credentials, consent, categories and policies
// are kept, provider reads and explicitly requested planning work as before,
// and local station evidence is still recorded. Events observed while
// publication is unavailable are never queued and never become candidates,
// so restoring publication later cannot submit them.

// publicationApproved is the build decision. On 12 December the maintainer
// approved trust-model option B: journal-derived data may leave the host
// only during a game session the owner shares from the launcher, under every
// condition in publication_session.go. Without a shared session nothing is
// sent, exactly as before.
const publicationApproved = true

// publicationEnabled is the effective switch. Only tests of the existing
// upload contract change it.
var publicationEnabled = publicationApproved

// PublicationUnavailable is shown wherever a provider offers uploads.
const PublicationUnavailable = "Automatic publication is temporarily unavailable in this test build. Nothing is sent. Your credentials, consent and categories are kept, and events observed now will not be sent later."

const publicationHeld = "Not sent: automatic publication is unavailable in this test build"

// HistoricalPublicationUnavailable: journal history is never published.
const HistoricalPublicationUnavailable = "Journal history is never published. Only events the game writes during a game session you share from the launcher are sent."

// publicationAvailable reports whether journal-derived data may leave the host.
func publicationAvailable() bool { return publicationEnabled }
