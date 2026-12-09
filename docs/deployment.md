# Deploying maku

Guide to installing maku as a systemd service on a Linux server (tested on Debian; any distribution
with systemd works). It uses these conventions; change them if your system differs:

| What | Value in this guide |
|---|---|
| Target server (SSH host) | `user@my-server` |
| Server LAN IP | `<lan-ip>` |
| Port | `8097` |
| Library | `/srv/media` (local or mounted over NFS/SMB) |
| Data / cache | `/var/lib/maku` / `/var/cache/maku` |

maku is meant for a LAN or a VPN (see [SECURITY.md](../SECURITY.md)): do not expose it directly to the
Internet. Steps marked "(server)" are run by someone with `sudo` on the target.

## 1. Get the binary

**Option A: download a release.** On the server (or the machine you copy from), pick the version and
architecture (`amd64` or `arm64`) and verify the checksum:

```
curl -fLO https://github.com/PMolina00/maku/releases/download/v0.1.0/maku_0.1.0_linux_amd64.tar.gz
curl -fLO https://github.com/PMolina00/maku/releases/download/v0.1.0/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
tar xzf maku_0.1.0_linux_amd64.tar.gz
```

The archive unpacks to `maku_0.1.0_linux_amd64/` with `maku`, `maku.service` and `maku.example.yaml`.
Use those files wherever the steps below say `dist/maku`, `deploy/maku.service` and
`deploy/maku.example.yaml`, and skip the build and copy steps if you are already on the server.

**Option B: build from source** (development machine, from the repo root).

```
bash deploy/desplegar.sh --compilar            # linux/amd64
MAKU_ARCH=arm64 bash deploy/desplegar.sh --compilar   # another architecture
```

This produces `dist/maku` (static, `CGO_ENABLED=0`). It does not touch any server.

## 2. Copy to the server (if you built or downloaded elsewhere)

```
scp dist/maku deploy/maku.service deploy/maku.example.yaml user@my-server:/tmp/
```

## 3. System user (server)

```
sudo useradd --system --user-group --home-dir /var/lib/maku --no-create-home --shell /usr/sbin/nologin maku
```

## 4. Binary, systemd unit and configuration (server)

```
sudo install -m 0755 /tmp/maku /usr/local/bin/maku
sudo install -m 0644 /tmp/maku.service /etc/systemd/system/maku.service
sudo install -d -m 0755 /etc/maku
sudo install -m 0640 -o root -g maku /tmp/maku.example.yaml /etc/maku/maku.yaml
sudoedit /etc/maku/maku.yaml
```

Adjust at least `raices` and `escuchar` (this server's LAN and/or VPN IP; an IP that does not belong
to the machine prevents startup). If the library arrives over the network, uncomment
`RequiresMountsFor=` in `/etc/systemd/system/maku.service` with the mount path.

## 5. Data and cache directories (server)

```
sudo install -d -m 0750 -o maku -g maku /var/lib/maku /var/cache/maku
```

## 6. ffmpeg and library (server)

maku invokes `ffmpeg` and `ffprobe` as external processes (it does not bundle them). It has been
validated with ffmpeg 6.1 and 7.1; 6.x or later is recommended.

```
sudo apt install -y ffmpeg          # or your distribution's package manager
ls -l /usr/bin/ffmpeg /usr/bin/ffprobe
sudo -u maku ls /srv/media
```

The last command must list the library as the service user; if it fails, check permissions (or the
uid mapping if it is a network mount).

## 7. First account (server)

Access is per account (username + password). Create the first one, with administrator permissions:

```
sudo -u maku /usr/local/bin/maku cuenta crear admin --admin --config /etc/maku/maku.yaml
```

To change an account's password later (also if it was lost):

```
sudo -u maku /usr/local/bin/maku cuenta clave admin --config /etc/maku/maku.yaml
```

Always run these as the service user (`sudo -u maku`): they open the database in `/var/lib/maku`, and
with plain `sudo` the `maku.db-wal`/`maku.db-shm` files could end up owned by root. The password is not
echoed while typing and is asked twice; for scripts without a terminal, add `--stdin` and pass it on
standard input. `maku cuenta clave` closes that account's open sessions. Minimum 8 characters.

`maku passwd` only writes `auth.password_hash`, which is used exactly once to create `admin` on the
first start if there are no accounts yet.

## 8. Start the service (server)

```
sudo ss -ltnp | grep 8097          # the port must be free
sudo systemctl daemon-reload
sudo systemctl enable --now maku
systemctl status maku --no-pager
```

## 9. Check

```
curl -i http://<lan-ip>:8097/healthz
sudo journalctl -u maku -n 50 --no-pager
```

`/healthz` answers 200 without a session. Log in to the web UI with the account from step 7.

## 10. TMDB, Radarr and Sonarr (optional)

- **TMDB** (metadata, posters and search for requests): each installation needs **its own**
  "API Key (v3)" from [themoviedb.org](https://www.themoviedb.org/settings/api), subject to its terms
  of use. Put it in `tmdb.api_key`. maku ships no key.
- **Radarr / Sonarr** (movie and series requests): `radarr.url` + `radarr.api_key` and
  `sonarr.url` + `sonarr.api_key` (optional `*.perfil_calidad` and `*.carpeta_raiz`). Without them,
  that part stays disabled. maku only talks to them through their HTTP API; you are responsible for
  how you use them.

Restart the service after editing the configuration.

## 11. Sonarr/Radarr webhook (optional)

`POST /api/scan` requests a rescan. Without a session it is only accepted with a fixed token from the
config (the token opens no other route and is not accepted in the URL).

1. Generate a token: `openssl rand -hex 24`.
2. Put it in `/etc/maku/maku.yaml` as `scan.token: "<token>"` (at least 16 characters) and restart.
3. In Sonarr/Radarr: Settings → Connect → + → Webhook. URL `http://<lan-ip>:8097/api/scan`, method
   `POST`, and under Headers add `X-Maku-Token` with the token (`Authorization: Bearer <token>` also works).
4. Press Test: it must answer 202. A 401 means the token is missing or wrong.

## 12. Updating an existing installation

`deploy/desplegar.sh` automates the update over SSH. Set the target in the environment or by copying
`deploy/desplegar.env.example` to `deploy/desplegar.env` (not versioned):

```
MAKU_DESTINO=user@my-server MAKU_SALUD=http://<lan-ip>:8097/healthz bash deploy/desplegar.sh
```

It builds, copies the binary, stops the service, saves the previous binary and a copy of the database
(with `-wal` and `-shm`) in `/var/lib/maku/respaldos/<date>/` (keeping the last 3), starts it and waits
up to 30 s for `/healthz`; if it does not respond, it restores the previous database and binary.
`--comprobar` only builds and verifies access; `--forzar` allows deploying with uncommitted changes.
The SSH user needs passwordless `sudo` for `systemctl`, `install` and `cp`.

Known limits: only one previous binary generation is kept; there are no "down" migrations (the database
copy is the only way back); restarting interrupts running playbacks and ffmpeg jobs.

**Order when adding new configuration keys:** add them to `maku.yaml` only AFTER the deployment
responds. An older version does not know the new keys and does not start with them, so the automatic
rollback would leave the service down.

Manual update: copy the binary (steps 1 and 2) and on the server
`sudo install -m 0755 /tmp/maku /usr/local/bin/maku && sudo systemctl restart maku`.
