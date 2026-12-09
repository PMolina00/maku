# maku

**A self-hosted web media player for your home library, built for low-resource servers.**

[Leer en español](README.es.md)

[![CI](https://github.com/PMolina00/maku/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/PMolina00/maku/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/PMolina00/maku)](https://github.com/PMolina00/maku/releases/latest)
[![License: MIT](https://img.shields.io/github/license/PMolina00/maku)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/PMolina00/maku)](go.mod)

![Home page with a demo library](docs/screenshots/home.png)

maku turns a folder of movies and series into a private "Netflix" for your household. It is a single Go binary with a server-rendered web UI, SQLite, and ffmpeg/ffprobe as external tools. It was designed for a modest Linux box (2 cores, ~3 GB of RAM shared with other services), so its core rule is: **the server never decodes video live.**

- **Playback without live video transcoding:** direct byte-range streaming when the browser supports the file, HLS (fMP4) remux with `-c:v copy` otherwise, audio-only transcoding (to FLAC/AAC) when needed, and an H.264 version prepared in the background for video the browser cannot decode. A signed link lets you open any file in mpv or VLC.
- **Subtitles, never burned in:** ASS/SSA with embedded fonts (JASSUB), PGS (libpgs), VobSub (decoded in Go), and external `.srt`/`.ass` files next to the video.
- **Library:** incremental scanner (ffprobe), filename parser for movies, series and anime, metadata and posters from TMDB, manual identification.
- **Accounts and profiles:** user/password accounts, several profiles per account, progress and "My list" per profile, per-account permissions (`administrar`, `solicitar`, `auto_aprobar`).
- **Requests:** search TMDB and request movies (Radarr) or series by season (Sonarr), with an approval queue.
- **Admin panel:** scan, requests, users, connection status. Five UI themes.
- **Languages:** the web UI is in English by default and also in Spanish. It follows the browser language (`Accept-Language`) and can be switched from the user menu or the sign-in page; the choice is kept in a cookie.

## Screenshots

| Home | Title page |
|---|---|
| ![Home page with a demo library](docs/screenshots/home.png) | ![Title page](docs/screenshots/title.png) |
| **Admin panel** | **Sign-in** |
| ![Admin panel](docs/screenshots/admin.png) | ![Sign-in page](docs/screenshots/login.png) |

The screenshots show a demo library of dummy files named after Blender Foundation open movies, without TMDB (the covers are maku's own placeholders); the host readings of the admin panel (disk, CPU, memory, network) are masked. They are regenerated with [`scripts/screenshots/capture.sh`](scripts/screenshots/capture.sh).

## Requirements

- **Server:** Linux with systemd (tested on Debian and Ubuntu; arm64 and amd64 build). maku also compiles on other systems, but only Linux is supported and tested.
- **ffmpeg and ffprobe** installed (not bundled). Version 6.x or later recommended; used with 6.1 and 7.1. maku checks at startup that both exist and are executable and refuses to start otherwise.
- **Go 1.26.11 or later** to build from source (older 1.26.x releases download the required toolchain automatically).
- **Browsers:** desktop Chrome, Edge or Firefox; Chrome on Android. iOS is not supported (no Media Source Extensions on iPhone).
- Optional: a **TMDB API key** (your own, see below) for metadata and requests; **Radarr** and/or **Sonarr** for requests.

## Install

### Option 1: download a release

Prebuilt static Linux binaries (amd64 and arm64) are attached to each [release](https://github.com/PMolina00/maku/releases/latest) together with a `SHA256SUMS` file. Replace `0.1.0` with the version you want and `amd64` with `arm64` on ARM servers:

```bash
curl -fLO https://github.com/PMolina00/maku/releases/download/v0.1.0/maku_0.1.0_linux_amd64.tar.gz
curl -fLO https://github.com/PMolina00/maku/releases/download/v0.1.0/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
tar xzf maku_0.1.0_linux_amd64.tar.gz
cd maku_0.1.0_linux_amd64
./maku --version
```

The archive contains `maku`, `maku.service`, `maku.example.yaml`, `LICENSE`, `README.md` and `THIRD-PARTY-LICENSES`. Then continue with the configuration below (use `./maku` instead of `./dist/maku`).

### Option 2: build from source

1. **Build** (the web assets, fonts and player libraries are embedded in the binary):

   ```bash
   git clone https://github.com/PMolina00/maku.git
   cd maku
   CGO_ENABLED=0 go build -trimpath -o dist/maku ./cmd/maku
   # or cross-compile for another server:
   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/maku-arm64 ./cmd/maku
   ```

### Configure and create the first account

1. **Configure:** copy [`deploy/maku.example.yaml`](deploy/maku.example.yaml) to `maku.yaml` and adjust it. The configuration keys are in Spanish; the main ones:

   | Key | Meaning |
   |---|---|
   | `raices` | Library folders (must exist at startup). |
   | `escuchar` | Listen addresses, e.g. `["192.0.2.10:8097"]` (your LAN IP). Default `127.0.0.1:8097`. Use your LAN/VPN IP; never expose maku directly to the Internet. |
   | `ffmpeg`, `ffprobe` | Paths to the binaries (default: from `PATH`). |
   | `dir_datos`, `dir_cache` | Database/keys and cache (default `/var/lib/maku`, `/var/cache/maku`). |
   | `tmdb.api_key`, `tmdb.idioma` | TMDB key (v3) and metadata language. Empty = disabled. |
   | `radarr.*`, `sonarr.*` | `url`, `api_key`, optional `perfil_calidad`, `carpeta_raiz`. Empty = disabled. |
   | `scan.token` | Token for the Radarr/Sonarr webhook (`POST /api/scan`). |

   Unknown keys are rejected at startup. For a quick local test, point `dir_datos` and `dir_cache` to folders your user can write.

2. **Create the first account** (it asks for the password twice; `--stdin` reads it from standard input instead):

   ```bash
   ./dist/maku cuenta crear admin --admin --config maku.yaml
   ```

To run maku as a systemd service from a downloaded release or a build (system user, unit file with memory and CPU limits, directories, webhook), follow [`docs/deployment.md`](docs/deployment.md). Updates can be automated over SSH with [`deploy/desplegar.sh`](deploy/desplegar.sh), configured through `MAKU_DESTINO`, `MAKU_SALUD` and `MAKU_ARCH` (see [`deploy/desplegar.env.example`](deploy/desplegar.env.example)); it backs up the binary and the database and rolls back if `/healthz` does not answer.

## Usage

```bash
./dist/maku --config maku.yaml
# then open http://127.0.0.1:8097 (or the address in "escuchar")
```

- The library is scanned at startup and then every 6 hours (`scan.intervalo`, `0` disables it); admins can also scan from the admin panel, and Radarr/Sonarr can trigger a scan through the webhook.
- `/healthz` answers without a session.
- Change a password with `maku cuenta clave <user> --config maku.yaml`.

## TMDB

This product uses the TMDB API but is not endorsed or certified by TMDB.

maku can use [The Movie Database (TMDB)](https://www.themoviedb.org/) for metadata, images and request search. **maku does not ship an API key: every installation needs its own** ([get one here](https://www.themoviedb.org/settings/api)) and must follow the [TMDB API terms of use](https://www.themoviedb.org/api-terms-of-use). The attribution above is also shown in the footer of every page.

## Project status

maku is a young project maintained by one person. Known limitations:

- The Radarr/Sonarr integration has only been tested against test doubles, not real instances.
- Not yet validated on a large real library for PGS, VobSub, 10-bit H.264, or on mobile.
- No HTTPS of its own and no Content-Security-Policy header (see `SECURITY.md`).
- Public interfaces and stored data keep Spanish names: code identifiers and Go package names, configuration keys (`raices`), permission names (`administrar`, `solicitar`, `auto_aprobar`), routes (`/solicitar`), CLI subcommands (`cuenta crear`), database tables and columns, log keys and JSON field names. Renaming them would break existing installations. Comments, error and log messages, CLI output and docs are in English; the web UI is in English with a Spanish locale.
- The test suite runs on Linux only.

Documentation:

- [`docs/architecture.md`](docs/architecture.md) — design: playback paths, streaming, subtitles, data model, packages, routes.
- [`docs/deployment.md`](docs/deployment.md) — deployment as a systemd service.
- [`docs/hls-segmentation-study.md`](docs/hls-segmentation-study.md) — HLS segmentation and A/V sync study behind `internal/session`.

## Contributing

Contributions are welcome. Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`rules.md`](rules.md) first. In short: open an issue before large changes; every change goes through a pull request approved by the owner; one PR per change, with tests; all CI checks must pass (`gofmt`, `go vet`, tests on Linux with ffmpeg, `templ generate` with no diff, `govulncheck`, `gitleaks`); every commit is signed off (`git commit -s`, DCO). Be kind: [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md).

## Legal notice

maku is a player and organizer for media **you** provide. It does not provide, host, index or locate any content. You are solely responsible for the files you add to your library and for how you use Radarr, Sonarr or any other tool you connect to maku; make sure you comply with the laws of your country and the rights of copyright holders. maku is provided "as is", without warranty (see [LICENSE](LICENSE)).

## Security

maku is designed for a home network or a VPN; it has no built-in HTTPS. Read [`SECURITY.md`](SECURITY.md) for the threat model and how to report vulnerabilities privately.

## AI policy

AI tools are allowed, with conditions (full text in [`rules.md` §6](rules.md#6-ai-assisted-development-policy)):

- **Declare it.** The PR template asks whether you used AI (none, assisted, generated), which tool and model, and for which parts.
- **You answer for it.** The person who opens the PR is responsible for every line: you must understand it, be able to explain it, and have run and tested it yourself.
- **Signing off is personal.** The DCO `Signed-off-by` is yours; an AI cannot sign it.
- Unreviewed or fully automated AI contributions may be closed without review. AI agents working on this repository must follow [`AGENTS.md`](AGENTS.md).

## Credits and license

Created by **PMolina00**. maku was developed with AI assistance (Anthropic's Claude models through Claude Code); the author directed the design, reviewed the work and is responsible for the project.

maku is released under the [MIT License](LICENSE). It includes third-party components under their own licenses (hls.js, JASSUB, libpgs, fonts under the SIL OFL, Go modules): see [`THIRD-PARTY-LICENSES`](THIRD-PARTY-LICENSES).
