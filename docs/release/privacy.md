# Privacy notice

One text, two places: `src/client/data/privacy-notice.json` is shown in the launcher (Settings › Privacy, also without a connection) and written as the website's page by `scripts/release/privacy.cjs`. **It is a draft.** While `status` is not `approved` or an open point is left, a stable version cannot be built.

## Confirmed by the maintainer

On 26 December 2026. The infrastructure cannot be seen from this repository; these are the maintainer's findings, not tests of it.

| Point | In the notice |
| --- | --- |
| Operator: Gergő Jakóczi | Yes |
| Contact: the GitHub account `https://github.com/Jakoczig`. The personal e-mail address is not published; no other address is invented. | Yes, with the warning that issues are public |
| Access logging of the website is off, on the web server and on the proxy (Nginx Proxy Manager) | Yes |
| The Frontier callback has no access log, and its error log is suppressed | Yes |
| A made-up callback query was in none of the access and error logs examined | No: evidence for the line above |
| The proxy still writes ordinary error logs | Yes; nowhere does the notice say that nothing is logged |

## Open points

Marked `[[…]]` in the file. None may be filled with a guess, and `status` stays `draft` until the maintainer approves the whole text.

| Point | What is needed |
| --- | --- |
| Address | Whether the law where you live requires a postal or other address of a private, non-commercial website's operator, and which one. A name alone may not be enough. |
| Private contact | **The GitHub account is not a private route as it is.** GitHub has no private messages; the public profile shows no other contact; on 26 December the repository had neither issues nor private vulnerability reporting. Issues would be public and unsuitable for a request about personal data. Private vulnerability reporting would be private, but it is meant for security reports and needs a GitHub account. Suggestion: a mailbox of the project that you read, for example at `eridion.org`. Try it from outside before you name it. |
| Error log of the proxy | How many days it is kept (`/etc/logrotate.d/nginx-proxy-manager` in the container of the proxy), and whether old files are really deleted |
| Other records | Error log of the web server in CT 111, a firewall, intrusion tool, the system's journal, backups that contain logs, and your internet or hosting provider: what records visits, and for how long |
| Legal basis | For example the legitimate interest in delivering and protecting the site (Article 6(1)(f) GDPR). Your decision. |
| Supervisory authority | The one responsible for the operator, with its website |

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

`node scripts/release/privacy.cjs --out privacy.html` writes a page that replaces `/privacy.html` of the existing site, with its frame, style sheet and link targets. It belongs into `eridion-website` when the notice is approved ([release-day.md](release-day.md#d-github-release-website-and-readme)).
