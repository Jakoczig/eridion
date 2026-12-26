# Installers and portable files

The files of a release are at <https://eridion.org/releases/> and, the same ones, in the [releases](https://github.com/Jakoczig/eridion/releases) of this repository. Each release has four programs, `SHA256SUMS`, `release.json`, a provenance record for each system, and the source archives of ERIDION, of the upstream interface and of the libraries. Every package contains `LICENSE.txt` and `THIRD-PARTY-NOTICES.txt`.

**Check a download first.** The Windows files are not signed by a publisher, so Windows names the publisher as unknown and may warn. Do not switch any protection off.

```text
Windows (PowerShell)   Get-FileHash .\FILE
Linux                  sha256sum --check --ignore-missing SHA256SUMS
```

## Supported systems

| | Needs |
| --- | --- |
| Windows | 64-bit (AMD64) Windows 11, or a Windows 10 version that still receives updates. WebView2 Runtime. |
| Linux | x86-64, glibc 2.39, GTK 4, WebKitGTK 6.0: Ubuntu 24.04, Debian 13, Fedora 40, current Arch and openSUSE Tumbleweed, or newer |

Tested automatically: Windows Server 2025 (the CI image with the Windows 11 24H2 code base) and Ubuntu 24.04. The other systems follow from the libraries they provide and have not been tested. Windows on Arm is not supported.

## Windows: `eridion-<version>-windows-amd64-setup.exe`

NSIS (zlib licence), `resources/installer/windows/eridion.nsi`.

- Second page: what auto-routing is and that it is your decision, and whose the pictures of the game are (`resources/installer/notice.txt`; `install.sh` prints the same text before it writes anything). A silent installation does not show it; the first launch says it again where auto-routing is offered.
- For the current account, without administrator rights, in `%LOCALAPPDATA%\Programs\ERIDION`. The folder does not contain a version and does not change with updates.
- Start menu entry; a desktop shortcut is offered and not preselected; "Start ERIDION" on the last page.
- **WebView2** is looked for in the three places where Microsoft registers it. If it is missing, Microsoft's own signed installer in the package fetches it. Without the internet ERIDION is still installed, and the message says what is missing.
- **From the portable version:** close it and install. Both use the same profile, so there is nothing to move. Afterwards the portable file can be deleted. Windows may ask once more whether ERIDION may be reached from private networks, because the program has a new place.
- Again over the same version: repairs. Over an older one: upgrades. Over a newer one: asks first. Over a 2.2.0 development build: asks once and keeps everything ([version numbers](README.md#version-numbers)).
- The uninstaller (Windows Settings › Apps) removes the program and keeps settings and data. "Delete my settings and data" is not selected, asks a second time, and is never part of a silent removal.
- Silent: `/S`, `/D=folder` last. Exit codes: 0 done, 1 failed, 3 ERIDION is running, 4 a newer version is installed, 5 unsupported system. A silent installation replaces a 2.2.0 development build. (`install.sh` answers 6 for one when it cannot ask.)

## Linux: `eridion-<version>-linux-amd64-installer.tar.gz`

```sh
tar -xzf eridion-*-installer.tar.gz && cd eridion-*-installer
./install.sh --check     # looks at this system only
./install.sh
./install.sh --replace-development   # over a 2.2.0 build, without a terminal
```

- Installs to `~/.local/opt/eridion`, with a menu entry in `~/.local/share/applications` and the command `~/.local/bin/eridion`. It refuses to run as root.
- It asks the program itself which libraries are missing, and names the packages for Debian, Ubuntu, Fedora, Arch and openSUSE. It installs none and bundles no runtime.
- **Ubuntu 24.04 and later** let only programs with an AppArmor profile isolate web content. The installer recognises this and shows the three administrator commands for the profile in the package. That is a setting of the system, done once; ERIDION itself never needs administrator rights.
- Remove: `~/.local/opt/eridion/eridion-launcher --uninstall`. Settings and data in `~/.config/eridion-go` stay.

It uses the same launcher program and update mechanism as Windows.

**DEB, RPM, Flatpak** are not made. A package manager and ERIDION's own updater must not both replace the same files. A later package would install outside the home folder without `install.json`; such a copy behaves like a portable one and never updates itself.

## Portable

`…-windows-amd64-portable.zip` and `…-linux-amd64-portable.tar.gz` contain the program with its licence texts. They use the same profile, or another one with `--data-dir`. They look for updates and are replaced by hand.

## What an installation consists of

```text
ERIDION/
  ERIDION.exe (Linux: eridion-launcher)   starts, updates and recovers
  app/                                    the application
  app.previous/                           the version before the last update
  update/                                 downloads, accepted metadata, launcher.log
  install.json                            marks the folder
  uninstall.exe                           Windows only
```

The installers put `app` in place through the launcher program with the same checks and the same transaction as an update.
