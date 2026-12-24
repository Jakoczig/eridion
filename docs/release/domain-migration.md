# Change to eridion.org

24 December 2026. The canonical website is **`https://eridion.org`**. The former address, `eridion.fitoserver.org`, is no longer used by new builds and must keep working for the builds that exist.

DNS, certificate, proxy host, `www` redirect, the names accepted by the web server and the Frontier registration were changed by the maintainer beforehand. They cannot be seen from the repository and are not described here as tested.

## What the former address must keep doing

Existing builds have the former address built in, and **refuse to be sent to another host**: the galaxy atlas accepts redirects only on its own host, the spatial atlas none at all, and the updater none to another host.

| Path on `eridion.fitoserver.org` | Must | Because |
| --- | --- | --- |
| `/atlas/` | Answer itself, as now | Every development build since G2O (20 November) downloads maps there |
| `/releases/`, `/updates/` | Answer itself, with the same files, once they exist | Builds up to 1.0.0-rc.1 name them. None has a trust root, so none contacts `/updates/` today. |
| `/auth/frontier/callback`, `/auth/frontier/return.mjs` | Stay | Costs nothing. Whether Frontier still accepts the former callback is unknown. |
| Pages | Stay; a redirect is possible | Only browsers read them. The pages name `eridion.org` as canonical. |

**Do not redirect the whole former host to the new one.** Maps in all existing builds would stop updating.

## References

State of `c9749a0c` (head of draft PR #44): 29 lines in 25 files. The earlier milestone branches have the same references in older versions; they and their draft pull requests stay as they are. `go/g2n-real-data-galaxy` (draft PR #20, a side branch) has the former callback too. `main` has no reference. There is no GitHub release, so there is no published manifest or signed update artifact that could name the former domain. Signed atlas and update files contain paths, not hosts.

| Reference | Class | Now |
| --- | --- | --- |
| `go/internal/providers/types.go`: Frontier callback, for authorization and code exchange | Active | `eridion.org` |
| `go/internal/update/trust.go`: update repository | Active | `eridion.org` |
| `go/internal/desktop/authorization.go`: download page | Active | `eridion.org` |
| `go/internal/atlas/protocol.go`, `manager.go`: atlas origin and permitted redirect host | Active | `eridion.org` |
| `package.json`, `eridion.nsi`, both release read-me files | Active | `eridion.org` |
| `src/client/data/privacy-notice.json` (2), also the source of the website's privacy page | Active | `eridion.org`; still a draft |
| `deploy/ct111/nginx/eridion-releases.conf` | Active, a comment | Names the new host |
| `docs/release/ct111.md`, `hosting.md`, service contracts, Frontier return protocol, API reference (3) | Active documentation | `eridion.org`; three of them also explain the former address |
| `docs/testing/g2p-…`, `g3c-…`, `g4e-…` | History | Unchanged |
| Tests of the atlas, the providers and the atlas canvas (7) | Fixture | `eridion.org`; the former host is now among the refused addresses |

Looked for and not found: CORS rules, content security policies, trusted-origin or host lists of the application that name the website (they concern the local service only), GitHub Actions steps or variables used by a workflow, encoded or binary occurrences.

In the program the address exists once, in `go/internal/site`. `tests/build/production-domain.test.cjs` lists every file that may name the former domain and fails for any other.

## Existing installations

- **Updates.** What an installation has accepted is kept by content and version, not by address. A test moves a repository to another host: newer versions are found, older information is refused, a redirect between the hosts is not followed.
- **Maps** installed from the former address stay valid. Their identity and signature do not contain it.
- **Frontier.** Stored sign-ins are kept and are renewed without a callback address. Existing builds probably cannot start a *new* sign-in, because they send the former callback.
- Keys, client ID, trust root rules and data formats are unchanged.

## Deployment

Nothing here is deployed by a merge. In this order:

1. **Proxy, before the first sign-in: check that callback queries are not logged.** The address of a callback contains a short-lived authorization code. Nginx Proxy Manager writes an access log for every proxy host, and a new host does not inherit special settings of the old one. Compare the *Advanced* settings of both:

   ```sh
   # in the container of the proxy
   grep -ln "eridion" /data/nginx/proxy_host/*.conf | xargs grep -nE "server_name|access_log|location|proxy_cache|assets.conf|gzip"
   ```

   Both hosts need the same callback rule, no caching of `/updates/` and `/atlas/`, `Range` passed through, and answers of 70 MB and more.
2. **Both names, from outside**, each must print 200 and no other address:

   ```sh
   for h in eridion.org eridion.fitoserver.org; do for p in / /privacy.html /auth/frontier/callback /auth/frontier/return.mjs /atlas/latest.json /atlas/spatial/latest.json; do
     curl -sS -o /dev/null -w "%{http_code} %{redirect_url} $h$p\n" "https://$h$p"; done; done
   curl -sS -o /dev/null -w "%{http_code} %{redirect_url}\n" https://www.eridion.org/     # 301 or 308 to https://eridion.org/
   curl -sSI https://eridion.org/auth/frontier/callback | grep -iE "cache-control|referrer-policy|content-security-policy"
   ```
3. **CT 111, website:** separate repository `eridion-website`. Its pages and its deployment helper change; the helper is installed by hand.
4. **CT 111, downloads and updates:** nothing is installed yet ([ct111.md](ct111.md)). If `/etc/nginx/snippets/eridion-releases.conf` already exists, only a comment differs.
5. **CT 112, atlas:** no change. Its web server answers any name, and its publisher writes no address. Do not move the pinned checkouts there.
6. **Test build:** a real Frontier sign-in, an atlas check, *Open download page*. Only this proves the sign-in.

## GitHub settings by hand

- The repository's website field still says `https://eridion.fitoserver.org/`: *About* › *Website* › `https://eridion.org/`.
- The workflows use no repository variable or secret. If there are any that name the former address, nothing reads them.

## Going back

- **Program:** revert the commit, or use a build of `c9749a0c`. The former callback must then be registered with Frontier again, otherwise only new sign-ins fail. Maps and settings need nothing.
- **Website:** `eridion-web-deploy --rollback`.
- **Infrastructure:** nothing to undo, because both names stay.
