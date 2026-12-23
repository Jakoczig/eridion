# Privacy notice

One text, two places: `src/client/data/privacy-notice.json` is shown in the launcher (Settings › Privacy, also without a connection) and written as the website's page by `scripts/release/privacy.cjs`. **It is a draft.** While `status` is not `approved` or an open point is left, a stable version cannot be built.

## Open points

Only the operator can answer these. Six are marked `[[…]]` in the file; the web server log is a statement to confirm.

| Point | What is needed |
| --- | --- |
| Operator | The name and address the law requires where you live. Check the rules for private, non-commercial websites. |
| Contact | An address for privacy questions, for example a new mailbox of the project. |
| Proxy logs | The present page says that the website has no access log and that "infrastructure-level logging arrangements are separately managed". The answers of the site show a proxy (openresty) in front of the container. Does it keep access logs, with addresses, and for how many days? If you change anything, change the text. |
| Web server log | The notice repeats the statement of the present page that the container's web server keeps no access log. Confirm it with `nginx -T`. |
| Error and security logs | The same for error logs of nginx and the proxy, and for a firewall or intrusion tool |
| Legal basis | For example the legitimate interest in delivering and protecting the site (Article 6(1)(f) GDPR). Your decision. |
| Supervisory authority | The one responsible for the operator |

## How the statements were checked

| Statement | Source |
| --- | --- |
| What is stored, no chat messages | `go/internal/history/normalize.go` (`relevant`), the profile's files |
| Encryption of sign-ins | `go/internal/providers/vault_*.go` |
| What each service receives | [service-contracts.md](../integrations/service-contracts.md), `allowedEndpoint` in `go/internal/providers/adapters.go` |
| No permission for Galnet news; pictures of species from Canonn's storage | `galnet.go`, `go/internal/webapp/bioimages` |
| Update check: no identifier, no version | `go/internal/update/fetch.go` |
| Map checks once a day, map by region | `go/internal/atlas` |
| Displays: 180 days, what they read | `lan_remote.go`, `rpc_authority.go` |
| Log size | `go/internal/diaglog` (4 files of 4 MB) |
| Website without cookies and foreign servers | Its public pages on 22 December 2026 |

## Publishing it

`node scripts/release/privacy.cjs --out privacy.html` writes a page that replaces `/privacy.html` of the existing site, with its frame, style sheet and link targets. Copy it when the notice is approved ([ct111.md](ct111.md)).
