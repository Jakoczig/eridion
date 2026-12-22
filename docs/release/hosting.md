# Download site and update repository

**Prepared only.** The live website has not been changed and no metadata has been deployed.

Both are static files on the existing origin `https://eridion.fitoserver.org`, beside the Frontier return page (`/auth/…`) and the atlas files, which they do not touch.

```text
/releases/                       list of versions
/releases/<version>/             page, installers, portable files, sources,
                                 SHA256SUMS, provenance, release.json
/releases/assets/                style, emblem, Jura font with its licence
/updates/metadata/               N.root.json, N.targets.json, N.snapshot.json, timestamp.json
/updates/targets/releases/<version>/<sha256>.<package>
```

- **A published name never changes its content.** Only pages, the style sheet and `timestamp.json` are replaced, each by renaming a complete file into place.
- **Order.** Files first, pages next, `timestamp.json` last. An installation sees the old repository until that last rename and the new one after it. An interrupted publication is repeated.
- The pages use no script, cookie, counter or other server.

`scripts/release/site.cjs` writes the site to a folder, and `scripts/release/publish.cjs` copies it to a mounted target. The target's owner marks it with a file `.eridion-release-target` containing `staging` or `production`; for production the exact version must be given as well. Neither script knows an address or a password.

## Web server

For nginx, to be merged into the existing site by its administrator:

```nginx
location /releases/ {
    root /srv/eridion-site;
    index index.html;
    try_files $uri $uri/index.html =404;
    types { text/html html; text/css css; image/svg+xml svg; font/ttf ttf; application/json json; text/plain txt; application/zip zip; application/gzip gz; application/vnd.microsoft.portable-executable exe; }
    default_type text/plain;              # SHA256SUMS
    add_header Cache-Control "no-cache" always;
    add_header X-Content-Type-Options nosniff always;
    add_header Content-Security-Policy "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'" always;
}
location = /updates/metadata/timestamp.json { root /srv/eridion-site; add_header Cache-Control "no-store" always; }
location /updates/ {
    root /srv/eridion-site;
    autoindex off;
    add_header Cache-Control "public, max-age=31536000, immutable" always;
    add_header X-Content-Type-Options nosniff always;
}
```

- HTTPS only, without a redirect to another host: installations refuse one.
- `404` for a metadata number that does not exist yet. Installations look for the next root that way; a friendly page with status 200 would break updates.
- Range requests must stay possible, so that downloads can continue.
- Serve `.gz` files as they are, without `Content-Encoding`.
- Keep `.eridion-release-target` and files beginning with `.publishing-` from being served.
- **Privacy:** the server sees the IP address and time of each check. Keep access logs short or without addresses, and say so in a privacy notice.

## Staging

1. A second host name with access control, or a local server, with its own folder marked `staging`.
2. `site.cjs --staging` marks every page. `publish.cjs` refuses such pages for production.
3. Test installations use a test build and a synthetic repository. Candidates with the production root need production signatures, so stage the *files*, not another trust.

The Release candidate workflow prepares a staging copy without signatures as the artifact `staging-pages-<commit>`.

## Before the first publication

Certificate and HTTPS configuration of the host, space (about 900 MB per version with sources), a backup of the folder, monitoring for a `timestamp.json` that is about to expire, and the maintainer's approval of the pages.
