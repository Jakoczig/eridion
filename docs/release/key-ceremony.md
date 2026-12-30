# Signing keys

**Carried out on 30 December 2026** (maintainer confirmed): six encrypted keys, and all twelve copies signed and were verified. The public root has the SHA-256 `6f00a35546704e0c61a2c182bed2394506c5abbca1688dc0b03187be883dfc4f`. This is the procedure, also for the next time. The maintainer carries it out; nobody else sees a key or a passphrase, and no assistant takes part in the steps that show one.

Never in GitHub, in the source, in a program, in a chat, in a log or in a cloud drive: a key file or a passphrase. The only exception is the container, which holds the two renewal keys ([ct111.md](ct111.md)).

**Rehearse first** with throwaway keys: the same commands in an empty folder, or read `scripts/testing/hosting-e2e.cjs`, which runs them. Plan two hours for the real one.

## Roles

| Role | Keys | Signs | Valid | Kept |
| --- | --- | --- | --- | --- |
| `root` | 3, any 2 sign | The list of all keys | 1 year | Offline, three places, ideally three people |
| `targets` | 1 (or more) | Which releases exist | 180 days | Offline, taken out to approve a release |
| `snapshot` | 1 | Which targets list is current | 35 days | CT 111, and a copy offline |
| `timestamp` | 1 | That it is still current | 14 days | CT 111, and a copy offline |

No key serves two roles. `CheckProductionRoot` and a test enforce these rules for the embedded root. Keys are Ed25519; key files are encrypted with the passphrase (scrypt, XSalsa20-Poly1305).

The renewal service on CT 111 uses the last two keys alone, every day. They cannot offer a program that the `targets` key has not signed, and the service refuses even to try.

**One person, three root keys.** If you hold all three, keep them in three different places (for example at home, with a trusted person in a sealed envelope, and in a bank safe). Two places must never be lost or opened together. It protects against loss and theft of one copy, not against pressure on you.

## Creating them

You need: a computer without a network, started from a trusted medium; `eridion-release` from the candidate's artifact `maintainer-tools-<commit>`, with its checksum compared; four or more new USB sticks; paper. Then:

1. For each key: `eridion-release key-new --role root --out root-1.key` (also `root-2.key`, `root-3.key`; `--role targets --out targets.key`; `--role snapshot --out snapshot.key`; `--role timestamp --out timestamp.key`). It asks for a passphrase twice, shows nothing of it, and prints the public key. Use six random words, different for every key, also for the two renewal keys.
2. Copy each key file to two media. Write the passphrases on paper and keep paper and medium in different places.
3. Make the first root and have two holders sign it:

   ```sh
   eridion-release root-new --repository updates \
     --role root=PUB1,PUB2,PUB3:2 --role targets=PUB4:1 --role snapshot=PUB5:1 --role timestamp=PUB6:1
   eridion-release sign --repository updates --file 1.root.json --key root-1.key
   eridion-release sign --repository updates --file 1.root.json --key root-3.key
   eridion-release root-check --file updates/metadata/1.root.json
   ```
4. **Try every copy**, also those of the second set: sign a trial list in another folder with each. A copy that was never opened is not a copy.
5. Compare the printed SHA-256 on two computers. Commit `1.root.json` as `go/internal/update/trust/root.json` through a reviewed pull request that contains nothing else. It holds public keys only.
6. Copy `snapshot.key`, `timestamp.key` and `1.root.json` to the container and type the passphrases of the two keys there ([ct111.md](ct111.md#3-keys)). Take nothing else there. (Done on 30 December, maintainer confirmed.)
7. Write down date, participants, fingerprint and storage places, without passphrases.

Only programs built after step 5 can update themselves, so the ceremony comes before 1.0.0 is built. The first release list is signed when 1.0.0 exists. `eridion-release` never overwrites a key file.

## Yearly, or when a holder changes

`root-renew` (same keys) or `root-new` (other keys) writes the next root. Two keys **of the previous root** must sign it, and two of the new one. Copy it to `updates/metadata` in the container; the next renewal uses it. `/etc/eridion-release/root.json` stays as it is: the service follows the chain from it. Installations follow the chain, also over several missed years; the last root must be in date. Embed the newest root in the next release.

## If a key is lost or stolen

| Key | Lost | Stolen |
| --- | --- | --- |
| `timestamp`, `snapshot` | Copy it back from the offline copy, or new root with a new key | The same, soon. The thief cannot offer other files, only keep old information alive until the new root is seen. |
| `targets` | The same, and sign the targets list again | **At once:** new root with a new key, sign the list again after checking every entry, and accept it in the container. Until an installation sees the new root, a thief who *also* controls the web server could offer it a malicious release. Take the update folder offline until the new root is published, and tell players. |
| One `root` | New root without it, signed by the other two | The same, soon. One key signs nothing. |
| Two `root` | **No way back.** Installations accept no new root. Publish a new installer with a new embedded root, and ask players to install it. Settings and data are kept. | The same, at once |

Rehearse the `targets` row once a year on a copy of the repository. `TestRootRotationAndRevocation`, `TestRenewalAfterKeyChange`, `release-e2e.cjs` and `hosting-e2e.cjs` run the same steps with synthetic keys.
