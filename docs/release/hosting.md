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
- **Order.** Everything new is copied and compared in a private folder first (`.publishing-…`, which the web server does not serve). Then packages and metadata, the version as a whole by renaming its folder, and the pages. Installations find a version only when the container's service accepts the signed list and replaces `timestamp.json`.
- **Interrupted?** Run the same command again, with the same approval; it does what is left. If a version folder is incomplete and everything in it is the same, it is replaced. If something in it differs, nothing is changed and the message names the file. When that version was ever public, keep the folder and publish a higher version; when it never was, move the folder out of the target and repeat.
- **One writer at a time.** Publications, renewals and acceptances take the same lock, the target's file `.eridion-release-target`, so that none can undo another. A publication is refused while another one or a renewal runs; a renewal waits up to five minutes for a publication and otherwise reports a failure. The system releases the lock when the program ends, however it ends (`flock`, in Debian's `util-linux`). Never delete or replace that file while something runs. If a program without the lock writes a new `timestamp.json` during a publication, the publication leaves it in place and ends with an error.
- **All versions stay listed.** In production the prepared site must contain every version the target has.
- The pages use no script, cookie, counter or other server.

`--files` must hold exactly the files of one release: the artifact `release-candidate-<commit>` as it is. Each program is compared with the record of its platform, and the source archives and both records with the artifact's `SHA256SUMS`. Anything missing, extra or changed stops it before a file is written.

`scripts/release/site.cjs` writes the site to a folder, and `scripts/release/publish.cjs` copies it to a target. The target's owner marks it with a file `.eridion-release-target` containing `staging` or `production`; for production the exact version must be given as well. `publish.cjs` makes every page again from the manifests and stops if one differs by a single character: a link, a checksum beside another file, a page too many. The page of a version that is already published stays as it is; the list of releases always has to name every version of the site. Neither script knows an address or a password.

What a web server must do for installations, whichever it is ([`eridion-releases.conf`](../../deploy/ct111/nginx/eridion-releases.conf) does):

- HTTPS only, at `eridion.org`, without a redirect to another host: installations refuse one. Only `www.eridion.org` redirects, to `eridion.org`; no installation asks it.
- `404` for a metadata number that does not exist yet, and no caching of that answer. Installations look for the next root that way; a friendly page with status 200 would break updates.
- Range requests, so that downloads can continue.
- `.gz` files as they are, without `Content-Encoding`.
- `timestamp.json` never cached.

## The same files at GitHub

The website's buttons and the README link to the release `v<version>` at GitHub, whose addresses do not expire as those of workflow artifacts do. It holds exactly the files of `/releases/<version>/` except the page: the four programs, three source archives, both provenance records, `SHA256SUMS` and `release.json`. `scripts/release/github.cjs` writes its text and the README's list from the prepared site; the maintainer creates it by hand ([release-day.md](release-day.md#d-github-release-website-and-readme)). The website's helper compares every file there with the approved checksums before a page may link to it.

Installed copies get their updates from `eridion.org/updates/` only. GitHub has no part in that, and update packages are not offered there.

The Release candidate workflow prepares a staging copy without signatures as the artifact `staging-pages-<commit>`.
