# Building ERIDION

ERIDION is a Go program (`go/cmd/daedalus`, the name of its folder is historical) with a static interface that is built from `src/client` and from a pinned commit of DAEDALUS Terminal, and embedded.

## You need

- Git with the full history, or at least the pinned commit: `git fetch origin 06a69635623c5bfacff51785a33fbb5f09948c9d`
- [Go](https://go.dev/dl/) 1.27.5 and a C compiler (SQLite): GCC on Linux, for example MinGW-w64 on Windows
- [Node.js](https://nodejs.org/) 24
- Linux: `libgtk-4-dev` and `libwebkitgtk-6.0-dev`
- To run it: WebView2 on Windows; on Linux a graphical session, and an unlocked Secret Service with `secret-tool` if sign-ins are to be stored
- For the Windows installer: [NSIS](https://nsis.sourceforge.io/) 3.10 or later

## The interface

```sh
npm ci --ignore-scripts
npm run build:go-assets
```

This writes `go/internal/frontend/dist`. Repeat it after a change in `src/client` or `scripts/build`.

## The program

```sh
cd go
go build -o bin/eridion ./cmd/daedalus
```

Such a build has no version and says so. On Windows add `-ldflags "-H windowsgui"`, or a console window opens beside it. Try it without touching your own data: `bin/eridion --data-dir /an/empty/folder`; `--journal-dir` names another journal folder.

`bin/eridion --smoke-test` checks the service without a window and `--desktop-smoke-test` opens a window for a moment. Neither says anything about the real game.

If Ubuntu 24.04 stops the window with a `bwrap` or user namespace error, give this one program an AppArmor profile ([how](docs/testing/g1a-windows-linux-smoke.md)). Keep the sandbox of WebKit switched on.

## Checks

```sh
npm test                    # interface and inherited service
npm run test:go-assets      # build and release tools
npm run lint:security && npm run lint:go-assets
cd go && go vet ./... && go test ./...
```

The tests use made-up data and contact no service. The picture suites in `scripts/testing` need Chromium and run in CI.

## Releases

Installers, packages and the download site are made by `scripts/release`, normally in the workflow *Release candidate*: [docs/release](docs/release/README.md).

## The inherited application

`src/service` (Node service) and `src/app` (Windows shell) are DAEDALUS Terminal's. They are kept with their tests and are not part of ERIDION's packages. CI tests the service on both systems and builds and starts the Windows shell.

```sh
npm ci --ignore-scripts
npm run dev                                          # http://localhost:3300
npm run dev -- --save-game-dir "C:\path\to\journals"  # another journal folder
```

[`.env-example`](.env-example) belongs to this service only. The generators of its icon font and data are in `scripts/assets`, with tools that no build installs.

**Its installer is no longer built here.** The scripts that packed it, and the manual workflow `release.yml` that ran them, are complete in commit [`722e1f58`](https://github.com/Jakoczig/eridion/tree/722e1f588e2948c1a567cb6db779fe5318cc0ffc), the last state of `main` before ERIDION 1.0.0. Build it from there if it is ever needed.
