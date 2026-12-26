# Privacy notice

One text, two places: `src/client/data/privacy-notice.json` is shown in the launcher (Settings › Privacy, also without a connection) and written as the website's page by `scripts/release/privacy.cjs`. **The text is complete and waits for the maintainer's approval.** While `status` is not `approved`, or a point is left under `open`, a stable version cannot be built and the website's helper refuses the page.

## Confirmed by the maintainer

On 26 December 2026. The infrastructure cannot be seen from this repository; these are the maintainer's findings, not tests of it.

| Point | In the notice |
| --- | --- |
| Operator: Gergő Jakóczi | Yes |
| General contact: the GitHub account `https://github.com/Jakoczig` | Yes, with the warning that issues are public |
| Private contact: `privacy@eridion.org`. Forwarding is set up and was tried. | Yes. It is the only e-mail address that the texts may contain; a test checks it, and the personal one is never published. |
| New ordinary requests to the website are not in an access log, on the web server or the proxy (Nginx Proxy Manager). A made-up request left the size of the log unchanged and was not found in it. | Yes |
| The Frontier callback is not logged, errors included | Yes |
| Rotation on the proxy: four weekly archives of earlier access logs, ten weekly archives of error logs. Web server: fourteen daily archives of its general logs. | Yes, with the sentence that this promises no date of deletion |
| Legal basis: legitimate interest in operating and securing the website and associated services | Yes, as Article 6(1)(f) GDPR |
| Supervisory authority: NAIH, Hungary | Yes, with its page about complaints |

## Open point

**An address.** The notice names a person and an e-mail address, but no postal address, because none may be published without the maintainer's authorization. Read on 26 December 2026:

- Article 13(1)(a) [GDPR](https://gdpr-info.eu/art-13-gdpr/) asks for "the identity and the contact details of the controller". It does not name a postal address.
- Section 4 of the Hungarian [Act CVIII of 2001](https://njt.jog.gov.hu/jogszabaly/2001-108-00-00) on electronic commerce asks a provider to publish, easily accessible and at all times, among others the name, the **seat or premises or, without these, the home address** (b), and a regularly used e-mail address (c). It applies to services "normally provided for remuneration" (section 2, point 11).

Whether a free program's website, which asks for voluntary donations, is such a service is a question of law that nobody has answered here. If it is, the page needs an address. Ask a Hungarian lawyer or the authority, or decide on an address that may be public, for example a post box if that is sufficient. Then add it to the section *Who is responsible* if needed, and remove the entry under `open`.

## Please read before approving

These sentences describe something that was not in the confirmed facts. Change or delete what is not true:

| Sentence | Why it is there |
| --- | --- |
| Mail to `privacy@eridion.org` "forwards to a mailbox of the operator, so the mail providers involved also process your message" | Follows from the forwarding. GDPR asks for recipients or their categories. |
| It "is used to answer you, and deleted when it is no longer needed for that" | GDPR asks for a period or a criterion. **This is a promise that you have to keep.** |
| "Backups, network equipment and providers can keep records of their own" | Nobody has looked at these. The sentence says that they are possible, not that they exist. |
| Maps: the server "could tell roughly which parts of the galaxy were viewed" | The confirmed facts are about the website. Whether the container that makes the atlas (CT 112) logs these requests was not confirmed; the notice does not say that it does not. |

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

`node scripts/release/privacy.cjs --out privacy.html` writes a page that replaces `/privacy.html` of the existing site, with its frame, style sheet and link targets. It belongs into `eridion-website` when the notice is approved. To approve it: set `updated` to the day, remove the entry under `open`, set `status` to `approved`, and generate the page again ([release-day.md](release-day.md#d-github-release-website-and-readme)).
