# Signing keys

**No production key exists.** This is the procedure for creating them. It needs the maintainer's decisions in [blockers.md](blockers.md) first (who holds the three root keys, where they are kept).

Never in GitHub, in the source, in a program, on the web server, in a chat or in a cloud drive: a key file or a passphrase.

## Roles

| Role | Keys | Signs | Valid | Kept |
| --- | --- | --- | --- | --- |
| `root` | 3, any 2 sign | The list of all keys | 1 year | Offline, three places, ideally three people |
| `targets` | 1 (or more) | Which releases exist | 180 days | Offline, taken out to approve a release |
| `snapshot` | 1 | Which targets list is current | 35 days | Maintainer's computer |
| `timestamp` | 1 | That it is still current | 14 days | Maintainer's computer |

No key serves two roles. `CheckProductionRoot` and a test enforce these rules for the embedded root. Keys are Ed25519; key files are encrypted with the passphrase (scrypt, XSalsa20-Poly1305).

## Creating them

On a computer without a network, started from a trusted medium, with `eridion-release` built from a reviewed commit:

1. For each key, at its holder's hands: `eridion-release key-new --role root --out root-1.key`. It prints the public key. Use a separate passphrase of at least 12 characters (better six random words) for each.
2. Copy each key file to two media. Try to open every copy: `eridion-release sign` on a trial file. Store medium and passphrase separately.
3. Make the first root and have two holders sign it:

   ```sh
   eridion-release root-new --repository updates \
     --role root=PUB1,PUB2,PUB3:2 --role targets=PUB4:1 --role snapshot=PUB5:1 --role timestamp=PUB6:1
   eridion-release sign --repository updates --file 1.root.json --key root-1.key
   eridion-release sign --repository updates --file 1.root.json --key root-3.key
   eridion-release root-check --file updates/metadata/1.root.json
   ```
4. Compare the printed SHA-256 on two computers. Commit `1.root.json` as `go/internal/update/trust/root.json` through a reviewed pull request that contains nothing else. It holds public keys only.
5. Write down date, participants, fingerprint and storage places, without passphrases.

Only programs built after step 4 can update themselves.

## Yearly, or when a holder changes

`root-renew` (same keys) or `root-new` (other keys) writes the next root. Two keys **of the previous root** must sign it, and two of the new one. Publish it with the next refresh. Installations follow the chain, also over several missed years; the last root must be in date. Embed the newest root in the next release.

## If a key is lost or stolen

| Key | Lost | Stolen |
| --- | --- | --- |
| `timestamp`, `snapshot` | New root with a new key, refresh | The same, soon. The thief cannot offer other files, only keep old information alive until the new root is seen. |
| `targets` | The same, and sign the targets list again | **At once:** new root with a new key, sign the list again after checking every entry, refresh, publish. Until an installation sees the new root, a thief who *also* controls the web server could offer it a malicious release. Take the update folder offline until the new root is published, and tell players. |
| One `root` | New root without it, signed by the other two | The same, soon. One key signs nothing. |
| Two `root` | **No way back.** Installations accept no new root. Publish a new installer with a new embedded root, and ask players to install it. Settings and data are kept. | The same, at once |

Rehearse the `targets` row once a year on a copy of the repository. `TestRootRotationAndRevocation` and `release-e2e.cjs` run the same steps with synthetic keys.
