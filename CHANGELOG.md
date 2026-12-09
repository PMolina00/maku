# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). There has been no tagged release yet.

## [Unreleased]

### Documentation

- `SECURITY.md` states that a reverse proxy must preserve the `Host` header, which the Origin check relies on.

### Added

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

## [0.0.0] - unreleased

Initial development; see the git history.
