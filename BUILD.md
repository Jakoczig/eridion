# Building ERIDION

ERIDION is a Go program (`go/cmd/daedalus`, the name of its folder is historical) with a static interface that is built from `src/client` and from a pinned commit of DAEDALUS Terminal, and embedded.

## You need

- Git with the full history, or at least the pinned commit: `git fetch origin 06a69635623c5bfacff51785a33fbb5f09948c9d`
- [Go](https://go.dev/dl/) 1.27.5 and a C compiler (SQLite): GCC on Linux, for example MinGW-w64 on Windows
- [Node.js](https://nodejs.org/) 24
- Linux: `libgtk-4-dev` and `libwebkitgtk-6.0-dev`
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

Such a build has no version and says so. On Windows add `-ldflags "-H windowsgui"`, or a console window opens beside it. Try it without touching your own data: `bin/eridion --data-dir /an/empty/folder`.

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

## The inherited service

`src/service` and `src/app` are DAEDALUS Terminal's Node service and Windows shell. They are kept with their tests as a reference and are not part of ERIDION. `npm run dev` starts the service. The scripts that packed it into Windows programs were removed; they are in the Git history before 23 December 2026. The generators of its icon font and data are in `scripts/assets`, with tools that no build installs.
