# Windows publisher signatures (Authenticode)

**ERIDION has no code-signing certificate. Installers and programs are unsigned.** Windows shows an unknown publisher, and SmartScreen or an antivirus program may warn before the first start. The maintainer decided on 23 December 2026 to publish the first release that way, because a certificate is not affordable at present. The download page says so, and asks nobody to switch a protection off. Update signatures are something else and are required as before:

| | Update signature (TUF) | Authenticode |
| --- | --- | --- |
| Says | The maintainer approved this file for ERIDION's updater | Who the publisher is, confirmed by a certificate authority |
| Checked by | ERIDION | Windows, antivirus programs, people |
| Without it | Updates are refused | Installation works, with warnings |

## Prepared

- The program, the launcher program (which also installs updates), the installer and its uninstaller all have places where they are signed. The order matters: programs first, then the packages and the installer that contain them, then the installer itself, and only then the update signature.
- `ERIDION_SIGN_COMMAND` names a command in which `%1` is the file. `scripts/release/assemble.cjs` runs it for both programs and hands it to NSIS for the uninstaller and the installer. For example:

  ```bat
  set ERIDION_SIGN_COMMAND=signtool sign /fd SHA256 /tr http://timestamp.example /td SHA256 /sha1 THUMBPRINT "%1"
  ```
- On the signing computer, in a clean checkout of the candidate's commit, with both programs and `BUILD-IDENTITY.json` taken from the candidate's `.update.zip`:

  ```bat
  node scripts/release/assemble.cjs --identity BUILD-IDENTITY.json --app eridion.exe --launcher launcher\ERIDION.exe --release-tool eridion-release.exe --out signed
  ```

  This makes all Windows files again around the signed programs. It has not been tried with a real certificate. Replace the candidate's Windows files, `provenance-windows.json` and `SHA256SUMS-windows` by them, delete `SHA256SUMS` and make it again in that folder (`sha256sum -- * > SHA256SUMS`): the site is prepared only from files that agree.
- `provenance-windows.json` says `signed by the maintainer's command` or `unsigned`, and the download page follows it.
- No workflow knows the variable. A test keeps it that way: signing in ordinary CI would give the CI the publisher's authority.

## For later

- Certificate: organization or individual validation, or a cloud signing service. Since 2023 the private key must be in hardware or in such a service. The certificate shows a legal name.
- The published name. The files now say "ERIDION contributors".

Always use a timestamp server, so that signatures stay valid after the certificate has expired. Check the results on another computer with `signtool verify /pa /all FILE`.

Microsoft's WebView2 installer in `resources/installer/windows` carries Microsoft's own signature. The release build stops if it is not valid.
