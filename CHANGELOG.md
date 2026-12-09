# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-09

First public release. maku is a self-hosted web media player for a home library of movies and series, built for low-resource Linux servers: a single static Go binary with a server-rendered web UI (English and Spanish), SQLite, and external ffmpeg/ffprobe. The server never decodes video live.

### Added

- Playback without live video transcoding: direct byte-range streaming, HLS (fMP4) remux with `-c:v copy`, audio-only transcoding, background H.264 preparation, and signed links for mpv/VLC.
- Subtitles never burned in: ASS/SSA (JASSUB), PGS (libpgs), VobSub, and external `.srt`/`.ass`.
- Incremental library scanner (ffprobe), filename parser for movies, series and anime, TMDB metadata and posters, manual identification.
- Accounts with several profiles each, per-profile progress and "My list", per-account permissions, and the `maku cuenta` / `maku passwd` commands.
- Radarr/Sonarr requests with an approval queue, and a scan webhook.
- Admin panel (scan, requests, users, connection status) and five UI themes.
- `maku version` / `maku --version` print the release version.
- Release workflow: pushing a `v*` tag runs the tests and publishes static Linux binaries (amd64, arm64) with `SHA256SUMS`.
- Startup check that the configured `ffmpeg` and `ffprobe` exist and are executable; maku exits with a clear message otherwise.
- `X-Content-Type-Options`, `X-Frame-Options` and `Referrer-Policy` response headers.
- Origin / `Sec-Fetch-Site` check on every state-changing request (previously only on some endpoints, e.g. not on `POST /api/progreso`).

### Changed

- Playback-plan reason tags are English at the source (`DIRECT`, `COPY`) and are translated through the i18n layer.
- Without a TMDB key, the "Request" pages explain that requests are not enabled instead of showing an error.
- Anime with absolute numbering is stored as season 1 instead of season 0.
- Role label is shown as "user" in English; channel counts and track flags are pluralised/translated correctly.
- Comments, SQL migration comments and vendored-library notes are in English.

### Fixed

- A scan no longer reports zero errors when files could not be probed.
- A malformed YAML list is reported as a syntax error instead of an "unknown key".
- Running `maku` without `--config` and without library roots now points at `--config`.
- The scanner error message `recorrer` is now in English.

### Documentation

- `SECURITY.md` states that a reverse proxy must preserve the `Host` header, which the Origin check relies on.
- README install section: download a release or build from source.

[Unreleased]: https://github.com/PMolina00/maku/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/PMolina00/maku/releases/tag/v0.1.0
