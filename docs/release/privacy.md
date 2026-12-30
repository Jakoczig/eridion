# Privacy notice

One text, two places: `src/client/data/privacy-notice.json` is shown in the launcher (Settings › Privacy, also without a connection) and written as the website's page by `scripts/release/privacy.cjs`.

**Approved on 30 December 2026 by the maintainer**, as it is. No word of the text changed for the approval; only its date and state did. The approval belongs to this text: `title`, `summary` and `sections` have the SHA-256 `d02ab542cab258ec1bb45d642c72638e66052fa11d86210fe0339d6d45cffaac`, and a test compares it. Whoever changes a word sets `status` back to `draft` and asks the maintainer again. While `status` is not `approved`, or a point is left under `open`, a stable version cannot be built and the website's helper refuses the page.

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

## The decision about an address

The notice names a person, an e-mail address and a GitHub account, but no postal address. **Maintainer decision, 30 December 2026: no home or postal address is published, and the question is closed.** It is closed as a decision, not answered as a question of law:

- Article 13(1)(a) [GDPR](https://gdpr-info.eu/art-13-gdpr/) asks for "the identity and the contact details of the controller". It does not name a postal address.
- Section 4 of the Hungarian [Act CVIII of 2001](https://njt.jog.gov.hu/jogszabaly/2001-108-00-00) on electronic commerce asks a provider to publish, easily accessible and at all times, among others the name, the **seat or premises or, without these, the home address** (b), and a regularly used e-mail address (c). It applies to services "normally provided for remuneration" (section 2, point 11).

(Both read on 26 December 2026.) Whether a free program's website that asks for voluntary donations is such a service was not decided by a lawyer, an authority or anybody here. **No legal exemption is claimed**, here or in the notice. If it is such a service, the page lacks an address that the law asks for. The voluntary donations stay as they are.

If a lawyer or the authority says otherwise, or an address exists that may be public, it goes into the section *Who is responsible*, with a new approval.

## What the approval includes

These sentences were not in the confirmed facts of 26 December. The maintainer approved them with the rest of the text:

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

`node scripts/release/privacy.cjs --out privacy.html` writes the page that replaces `/privacy.html` of the existing site, with its frame, style sheet and link targets. It must print `approved; open: nothing`. The page in `eridion-website` #3 was made this way from the approved text. On the release day it is made once more from the released commit and has to be the same ([release-day.md](release-day.md#d-github-release-website-and-readme)).
