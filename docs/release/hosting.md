# Download site and update repository

How to install and run it: [ct111.md](ct111.md). **Prepared only.** The live website has not been changed and no metadata has been deployed.

Both are static files on the existing origin `https://eridion.org`, beside the Frontier return page (`/auth/…`) and the atlas files, which they do not touch.

```text
/releases/                       list of versions
/releases/<version>/             page, installers, portable files, sources,
                                 SHA256SUMS, provenance, release.json
/releases/assets/                style, emblem, Jura font with its licence
/updates/metadata/               N.root.json, N.targets.json, N.snapshot.json, timestamp.json
/updates/targets/releases/<version>/<sha256>.<package>
```

- **A published name never changes its content.** Only pages, the style sheet and `timestamp.json` are replaced, each by renaming a complete file into place.
- **Order.** Files first, pages next. Installations find a version only when the container's service accepts the signed list and replaces `timestamp.json`. An interrupted publication is repeated.
- The pages use no script, cookie, counter or other server.

`scripts/release/site.cjs` writes the site to a folder, and `scripts/release/publish.cjs` copies it to a target. The target's owner marks it with a file `.eridion-release-target` containing `staging` or `production`; for production the exact version must be given as well. Neither script knows an address or a password.

What a web server must do for installations, whichever it is ([`eridion-releases.conf`](../../deploy/ct111/nginx/eridion-releases.conf) does):

- HTTPS only, without a redirect to another host: installations refuse one. This also holds for the former address `eridion.fitoserver.org`, which has to serve the same files itself ([domain-migration.md](domain-migration.md)).
- `404` for a metadata number that does not exist yet, and no caching of that answer. Installations look for the next root that way; a friendly page with status 200 would break updates.
- Range requests, so that downloads can continue.
- `.gz` files as they are, without `Content-Encoding`.
- `timestamp.json` never cached.

The Release candidate workflow prepares a staging copy without signatures as the artifact `staging-pages-<commit>`.
