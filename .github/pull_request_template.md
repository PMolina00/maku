## What and why

<!-- What does this PR change and why? Link the issue: "Closes #123". -->

## Scope

- [ ] This PR does one thing and only touches what that change needs (no unrelated refactors or reformatting).
- [ ] No new dependencies, **or** each one is justified below, exists under that exact name, is maintained, has an MIT-compatible license and is listed in `THIRD-PARTY-LICENSES`.
- [ ] Docs (`README.md`, `README.es.md`, `docs/`) are updated if behavior or configuration changed; new UI strings exist in both locales (`internal/i18n/locales`).

## Tests

- [ ] I ran on Linux, with ffmpeg installed: `gofmt -l .` (no output), `go vet ./...` and `go test -count=1 ./cmd/... ./internal/...` — all green.
- [ ] New logic has tests; a bug fix has a regression test that fails without the fix.
- [ ] If I touched `.templ` files, I ran `templ generate -path internal/web/ui` and committed the result.
- [ ] I tried the change by hand (describe how below).

How I tested it:

<!-- Commands, browser/device, screenshots for UI changes. -->

## AI usage (mandatory)

- [ ] **None** — no AI tools were used.
- [ ] **Assisted** — autocomplete, suggestions, explanations, review or small snippets that I rewrote.
- [ ] **Generated** — substantial parts were produced by an AI and then reviewed and edited by me.

Tool(s) and model(s):
Parts that are AI-produced:

## Responsibility

- [ ] I understand every line of this PR and can explain it in review.
- [ ] Every commit is signed off (`git commit -s`, DCO) by me, a human.
- [ ] No secrets, real hostnames, IPs or personal data are included.
