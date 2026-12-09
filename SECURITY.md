# Security Policy

## Threat model

maku is designed to run **inside a trusted home network (LAN) or behind a VPN**, for a household or a small group of people who know each other. It is **not** designed or supported as a service exposed directly to the Internet.

What maku protects against:

- People on the network **without an account**: every route requires a session (except `/healthz`, `/login`, static assets, signed external-player links and the webhook with its token). Logins are rate-limited and passwords are hashed with bcrypt.
- **Accounts acting beyond their permissions**: permissions (`administrar`, `solicitar`, `auto_aprobar`, account management for the `admin` role) are enforced on the server.
- **Access outside the library**: file paths are resolved and checked against the configured library roots.
- **Disabled accounts**: their sessions are closed and their signed external-player links stop working immediately.
- **Cross-site requests**: every state-changing request (any method other than GET, HEAD or OPTIONS) is rejected when its `Origin` or `Sec-Fetch-Site` header shows another site.

Out of scope / known limitations:

- **No built-in HTTPS.** Traffic is plain HTTP; use a VPN, or a reverse proxy with TLS if you need encryption. Behind a TLS-terminating proxy the session cookie is not marked `Secure`. The proxy must pass the original `Host` header through (nginx: `proxy_set_header Host $host;`; Caddy does this by default): maku compares the `Origin` of every state-changing request with `Host` and ignores `X-Forwarded-Host`, so a proxy that rewrites `Host` makes every form, sign-in included, fail with 403.
- **No Content-Security-Policy** header yet (`X-Content-Type-Options`, `X-Frame-Options` and `Referrer-Policy` are set).
- Signed external-player links (for mpv/VLC) are bearer URLs valid for up to 12 hours: anyone who obtains one can download that file while the account stays active.
- Anyone with shell access to the server, or with read access to its data directory (database, HMAC key) or configuration file (API keys), is fully trusted.
- maku contacts TMDB (over HTTPS) and the Radarr/Sonarr instances you configure; their security is outside this project.

If you expose maku to the Internet anyway, you do so at your own risk.

## Supported versions

Only the latest release (or `main` before the first release) receives security fixes.

## Reporting a vulnerability

**Do not open a public issue.** Report it privately through GitHub: **Security → Report a vulnerability** in this repository (private vulnerability reporting). Include:

- the affected version or commit,
- steps to reproduce (a minimal proof of concept if possible),
- the impact you expect.

Please verify AI-generated findings yourself before sending them; unverified reports will be closed.

You should get an acknowledgement within 7 days. This is a personal, best-effort project with no bug bounty. Please give the maintainer reasonable time to release a fix before disclosing details publicly.
