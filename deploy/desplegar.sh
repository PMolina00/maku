#!/usr/bin/env bash
# Deploys maku to a Linux server with systemd from any machine with Go and SSH access.
#
# Usage:
#   deploy/desplegar.sh              builds, copies, installs, restarts and checks /healthz
#   deploy/desplegar.sh --compilar   build only into dist/ (first install: follow docs/deployment.md)
#   deploy/desplegar.sh --comprobar  build and check access only; changes nothing on the target
#   deploy/desplegar.sh --forzar     allows deploying with uncommitted changes
#
# Variables (in the environment or in deploy/desplegar.env, which is not versioned; see deploy/desplegar.env.example):
#   MAKU_DESTINO  target SSH host (required except with --compilar), e.g. "user@server".
#   MAKU_SALUD    /healthz URL as seen from the target (default http://127.0.0.1:8097/healthz).
#   MAKU_ARCH     target architecture for GOARCH (default amd64).
# The target needs passwordless sudo for systemctl, install and cp (see docs/deployment.md).
# Before installing it saves the previous binary and a copy of the database (with the service stopped) in
# /var/lib/maku/respaldos/<date>/; if /healthz does not respond, it restores the previous database and binary.
set -euo pipefail

if [ -f "$(dirname "$0")/desplegar.env" ]; then
	# shellcheck source=/dev/null
	. "$(dirname "$0")/desplegar.env"
fi
destino="${MAKU_DESTINO:-}"
salud="${MAKU_SALUD:-http://127.0.0.1:8097/healthz}"
arch="${MAKU_ARCH:-amd64}"
compilar=0
comprobar=0
forzar=0
for a in "$@"; do
	case "$a" in
	--compilar) compilar=1 ;;
	--comprobar) comprobar=1 ;;
	--forzar) forzar=1 ;;
	*) echo "unknown option: $a" >&2; exit 2 ;;
	esac
done

if [ -z "$destino" ] && [ "$compilar" -eq 0 ]; then
	echo "MAKU_DESTINO (target SSH host) is not set; see deploy/desplegar.env.example" >&2
	exit 2
fi

cd "$(dirname "$0")/.."
if [ "$forzar" -eq 0 ] && [ "$compilar" -eq 0 ] && [ -n "$(git status --porcelain)" ]; then
	echo "there are uncommitted changes; commit them or use --forzar" >&2
	exit 1
fi
version="$(git rev-parse --short HEAD)"

echo "== building $version for linux/$arch"
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags "-s -w" -o dist/maku ./cmd/maku

if [ "$compilar" -eq 1 ]; then
	echo "binary at dist/maku; no server was touched"
	exit 0
fi

echo "== checking access to $destino"
ssh -o BatchMode=yes -o ConnectTimeout=10 "$destino" 'sudo -n true && systemctl is-active maku'

if [ "$comprobar" -eq 1 ]; then
	echo "check passed; nothing was changed on $destino"
	exit 0
fi

echo "== copying the binary"
scp -q dist/maku "$destino:/tmp/maku.nuevo"

echo "== installing and restarting"
ssh -o BatchMode=yes "$destino" "SALUD='$salud' bash -s" <<'REMOTO'
set -euo pipefail
datos=/var/lib/maku
respaldo="$datos/respaldos/$(date +%Y%m%d-%H%M%S)"

# esperar_salud waits up to 30 s for /healthz to respond.
esperar_salud() {
	for _ in $(seq 1 30); do
		if curl -fsS -o /dev/null "$SALUD"; then
			return 0
		fi
		sleep 1
	done
	return 1
}

if ! sudo test -f "$datos/maku.db"; then
	echo "$datos/maku.db does not exist; for a first install follow docs/deployment.md" >&2
	exit 1
fi
# If the script ends with the service stopped (a step failed midway), make that obvious.
parado=0
avisar_parado() {
	if [ "$parado" -eq 1 ]; then
		echo "WARNING: the deployment ended with maku STOPPED. Previous binary: /usr/local/bin/maku.anterior; database copy: $respaldo. Start it with: sudo systemctl start maku" >&2
	fi
}
trap avisar_parado EXIT
echo "stopping maku"
parado=1
sudo systemctl stop maku
echo "saving the current binary to /usr/local/bin/maku.anterior"
sudo cp -p /usr/local/bin/maku /usr/local/bin/maku.anterior
# Copy the database with the service stopped so it is consistent; includes -wal and -shm if present.
# The new binary may bring migrations: if we have to roll back, this copy is restored.
echo "copying the database (with -wal and -shm if present) to $respaldo"
if ! sudo sh -c 'set -e; mkdir -p "$1"; for f in maku.db maku.db-wal maku.db-shm; do if [ -e "$2/$f" ]; then cp -p "$2/$f" "$1/"; fi; done' _ "$respaldo" "$datos"; then
	echo "could not copy the database; restarting maku with nothing changed" >&2
	sudo systemctl start maku
	parado=0
	exit 1
fi
# Keep the 3 most recent copies.
sudo sh -c 'ls -1dt "$1"/respaldos/*/ | tail -n +4 | xargs -r rm -rf' _ "$datos"
echo "installing the new binary"
sudo install -m 0755 /tmp/maku.nuevo /usr/local/bin/maku
rm -f /tmp/maku.nuevo
sudo systemctl start maku
parado=0
if esperar_salud; then
	echo "maku responds at $SALUD"
	exit 0
fi

echo "maku does not respond at $SALUD; rolling back to the previous version (binary and database)" >&2
parado=1
sudo systemctl stop maku || true
# The old binary must not start on a database already migrated by the new one: restore the copy first.
echo "restoring the database from $respaldo" >&2
if ! sudo sh -c 'set -e; rm -f "$2/maku.db" "$2/maku.db-wal" "$2/maku.db-shm"; for f in "$1"/maku.db*; do cp -p "$f" "$2/"; done' _ "$respaldo" "$datos"; then
	echo "could not restore the database: maku stays STOPPED; the copy is in $respaldo and the previous binary in /usr/local/bin/maku.anterior" >&2
	exit 1
fi
echo "restoring the previous binary" >&2
sudo install -m 0755 /usr/local/bin/maku.anterior /usr/local/bin/maku
sudo systemctl start maku
parado=0
if esperar_salud; then
	echo "rollback done: the previous maku responds with the pre-deployment database" >&2
else
	echo "rollback done, but the previous maku does not respond either: check sudo journalctl -u maku -n 50" >&2
fi
exit 1
REMOTO
echo "deployed $version to $destino"
