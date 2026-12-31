# Change to eridion.org

**Since 26 December 2026 `eridion.org` is ERIDION's only official domain (maintainer's decision).** The former address, `eridion.fitoserver.org`, is the maintainer's personal infrastructure and is separated from the project. This replaces the earlier plan to keep it working for existing builds: the maintainer confirms that no development build was given to anybody else.

- No program, installer, page, deployment helper, instruction or acceptance test uses or needs the former name. Two security tests still make sure that it is refused. `tests/build/production-domain.test.cjs` and the tests of `eridion-website` keep it that way.
- `www.eridion.org` redirects to `eridion.org`. Seen from outside on 26 December: 308 with the path kept.
- The maintainer's own builds from before 24 December (among them the accepted `36c798b`) have the former address built in. When it stops answering, they get no more map updates and cannot start a new Frontier sign-in. Installed maps, settings and history are not affected. Builds since the change of 24 December (#45), such as `74e6ba7`, use `eridion.org`; the first candidate `c9749a0` does not.

DNS, certificate, proxy host, `www` redirect, the names accepted by the web server and the Frontier registration were changed by the maintainer beforehand. They cannot be seen from the repository and are not described here as tested.

## Separating the former address

By the maintainer, whenever it suits; no release waits for it, and nothing here does it:

1. `eridion.org` passes the checks under [Deployment](#deployment).
2. Remove the former name from the proxy host, from `server_name` of the web server in CT 111 if it is there, and from the certificate.
3. Remove the former callback from the application in Frontier's developer portal, if it is still registered.
4. Galaxy Painter: run its hosting checks for `eridion.org` only. That repository was not examined here; look for the former name in it.

The Git history and the documents of earlier milestones keep the name. They are records and are not rewritten.

## References on 24 December

State of `c9749a0c` (head of draft PR #44): 29 lines in 25 files. The earlier milestone branches have the same references in older versions; they and their draft pull requests stay as they are. `go/g2n-real-data-galaxy` (draft PR #20, a side branch) has the former callback too. `main` has no reference. There is no GitHub release, so there is no published manifest or signed update artifact that could name the former domain. Signed atlas and update files contain paths, not hosts.

| Reference | Class | Now |
| --- | --- | --- |
| `go/internal/providers/types.go`: Frontier callback, for authorization and code exchange | Active | `eridion.org` |
| `go/internal/update/trust.go`: update repository | Active | `eridion.org` |
| `go/internal/desktop/authorization.go`: download page | Active | `eridion.org` |
| `go/internal/atlas/protocol.go`, `manager.go`: atlas origin and permitted redirect host | Active | `eridion.org` |
| `package.json`, `eridion.nsi`, both release read-me files | Active | `eridion.org` |
| `src/client/data/privacy-notice.json` (2), also the source of the website's privacy page | Active | `eridion.org`; approved on 30 December |
| `deploy/ct111/nginx/eridion-releases.conf` | Active, a comment | Names the new host |
| `docs/release/ct111.md`, `hosting.md`, service contracts, Frontier return protocol, API reference (3) | Active documentation | `eridion.org`; since 26 December only the protocol names the former callback, as history |
| `docs/testing/g2p-…`, `g3c-…`, `g4e-…` | History | Unchanged |
| Tests of the atlas, the providers and the atlas canvas (6) | Fixture | `eridion.org`; the former host is now among the refused addresses |

Looked for and not found: CORS rules, content security policies, trusted-origin or host lists of the application that name the website (they concern the local service only), GitHub Actions steps or variables used by a workflow, encoded or binary occurrences.

In the program the address exists once, in `go/internal/site`. `tests/build/production-domain.test.cjs` lists every file that may name the former domain and fails for any other.

## Existing installations

- **Updates.** What an installation has accepted is kept by content and version, not by address. A test moves a repository to another host: newer versions are found, older information is refused, a redirect between the hosts is not followed.
- **Maps** installed from the former address stay valid. Their identity and signature do not contain it.
- **Frontier.** Stored sign-ins are kept and are renewed without a callback address. Existing builds probably cannot start a *new* sign-in, because they send the former callback.
- Keys, client ID, trust root rules and data formats are unchanged.

## Deployment

Nothing here is deployed by a merge. In this order:

1. **Proxy, before the first sign-in: check that callback queries are not logged.** The address of a callback contains a short-lived authorization code. The maintainer has confirmed it for the present configuration ([privacy.md](privacy.md#confirmed-by-the-maintainer)). Repeat the check after every change of the proxy:

   ```sh
   # in the container of the proxy
   grep -ln "eridion" /data/nginx/proxy_host/*.conf | xargs grep -nE "server_name|access_log|location|proxy_cache|assets.conf|gzip"
   ```

   The host needs the callback rule, no caching of `/updates/` and `/atlas/`, `Range` passed through, and answers of 70 MB and more.
2. **From outside**, each must print 200 and no other address:

   ```sh
   for p in / /privacy.html /auth/frontier/callback /auth/frontier/return.mjs /atlas/latest.json /atlas/spatial/latest.json; do
     curl -sS -o /dev/null -w "%{http_code} %{redirect_url} $p\n" "https://eridion.org$p"; done
   curl -sS -o /dev/null -w "%{http_code} %{redirect_url}\n" https://www.eridion.org/     # 301 or 308 to https://eridion.org/
   curl -sSI https://eridion.org/auth/frontier/callback | grep -iE "cache-control|referrer-policy|content-security-policy"
   ```
3. **CT 111, website:** separate repository `eridion-website`. Its pages and its deployment helper change; the helper is installed by hand.
4. **CT 111, downloads and updates:** nothing is installed yet ([ct111.md](ct111.md)). If `/etc/nginx/snippets/eridion-releases.conf` already exists, only a comment differs.
5. **CT 112, atlas:** no change. Its web server answers any name, and its publisher writes no address. Do not move the pinned checkouts there.
6. **Test build:** a real Frontier sign-in, an atlas check, *Open download page*. Only this proves the sign-in.

## GitHub settings by hand

- Done: the repository's website field says `https://eridion.org/` (checked on 24 December).
- The workflows use no repository variable or secret. If there are any that name the former address, nothing reads them.

## Going back

- **Program:** revert the commit, or use a build of `c9749a0c`. The former callback must then be registered with Frontier again, otherwise only new sign-ins fail. Maps and settings need nothing.
- **Website:** `eridion-web-deploy --rollback`.
- **Infrastructure:** the former name is not a way back. A build that needs it is a development build of the maintainer.
