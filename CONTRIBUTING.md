# Contributing / Contribuir

Thanks for your interest in maku! / ¡Gracias por tu interés en maku!

- **Full technical rules (mandatory):** [`rules.md`](rules.md)
- **Rules for AI agents:** [`AGENTS.md`](AGENTS.md)
- **Report vulnerabilities (privately):** [`SECURITY.md`](SECURITY.md)
- **Code of conduct:** [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)

## In short

1. **Open an issue before large changes** and wait for agreement on the approach.
2. **Everything goes through a pull request approved by the owner** (`@PMolina00`). Nobody pushes to `main`, the owner included.
3. **One PR = one change**, with tests and the PR template filled in completely.
4. **AI is allowed, if you declare it.** State in the PR template whether you used AI (None / Assisted / Generated), which tool and model, and for which parts.
5. **You answer for your change.** Whoever opens the PR is responsible for every line, whoever or whatever wrote it: you must understand it, be able to explain it in review, and have run it and tested it yourself.
6. **Sign off every commit** with `git commit -s` ([Developer Certificate of Origin](https://developercertificate.org/)). The sign-off is personal: an AI cannot sign it for you. CI rejects commits without `Signed-off-by:`.
7. **All checks must pass** (on Linux, with ffmpeg installed):
   `gofmt -l .` (no output), `go vet ./...`, `go test -count=1 ./cmd/... ./internal/...`, `templ generate -path internal/web/ui` with no diff, `govulncheck ./...`.

By contributing you agree that your contribution is licensed under the project's [MIT License](LICENSE).

## En resumen (español)

1. Abrí un issue antes de cambios grandes y esperá a acordar el enfoque.
2. Todo entra por un pull request aprobado por el dueño (`@PMolina00`); nadie hace push directo a `main`.
3. Un PR = un cambio, con tests y la plantilla completa.
4. Se permite usar IA si se declara en la plantilla (nivel, herramienta, modelo y qué partes).
5. Quien envía el PR responde del cambio: lo entiende, sabe explicarlo y lo ha ejecutado y probado.
6. Cada commit lleva `Signed-off-by:` (`git commit -s`, DCO); la firma es personal, no la puede poner una IA.
7. Deben pasar todas las comprobaciones de arriba.
