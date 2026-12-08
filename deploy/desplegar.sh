#!/usr/bin/env bash
# Despliega maku en un servidor Linux con systemd desde cualquier máquina con Go y acceso SSH.
#
# Uso:
#   deploy/desplegar.sh              compila, copia, instala, reinicia y comprueba /healthz
#   deploy/desplegar.sh --compilar   solo compila en dist/ (primera instalación: seguir docs/despliegue.md)
#   deploy/desplegar.sh --comprobar  solo compila y comprueba el acceso; no cambia nada en el destino
#   deploy/desplegar.sh --forzar     permite desplegar con cambios sin commitear
#
# Variables (en el entorno o en deploy/desplegar.env, que no se versiona; ver deploy/desplegar.env.example):
#   MAKU_DESTINO  host SSH de destino (obligatoria salvo con --compilar), p. ej. "usuario@servidor".
#   MAKU_SALUD    URL de /healthz vista desde el destino (por defecto http://127.0.0.1:8097/healthz).
#   MAKU_ARCH     arquitectura del destino para GOARCH (por defecto amd64).
# El destino necesita sudo sin contraseña para systemctl, install y cp (ver docs/despliegue.md).
# Antes de instalar guarda el binario anterior y una copia de la base (con el servicio parado) en
# /var/lib/maku/respaldos/<fecha>/; si /healthz no responde, restaura la base y el binario anteriores.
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
	*) echo "opción desconocida: $a" >&2; exit 2 ;;
	esac
done

if [ -z "$destino" ] && [ "$compilar" -eq 0 ]; then
	echo "falta MAKU_DESTINO (host SSH de destino); ver deploy/desplegar.env.example" >&2
	exit 2
fi

cd "$(dirname "$0")/.."
if [ "$forzar" -eq 0 ] && [ "$compilar" -eq 0 ] && [ -n "$(git status --porcelain)" ]; then
	echo "hay cambios sin commitear; hacé commit o usá --forzar" >&2
	exit 1
fi
version="$(git rev-parse --short HEAD)"

echo "== compilando $version para linux/$arch"
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags "-s -w" -o dist/maku ./cmd/maku

if [ "$compilar" -eq 1 ]; then
	echo "binario en dist/maku; no se tocó ningún servidor"
	exit 0
fi

echo "== comprobando acceso a $destino"
ssh -o BatchMode=yes -o ConnectTimeout=10 "$destino" 'sudo -n true && systemctl is-active maku'

if [ "$comprobar" -eq 1 ]; then
	echo "comprobación correcta; no se cambió nada en $destino"
	exit 0
fi

echo "== copiando el binario"
scp -q dist/maku "$destino:/tmp/maku.nuevo"

echo "== instalando y reiniciando"
ssh -o BatchMode=yes "$destino" "SALUD='$salud' bash -s" <<'REMOTO'
set -euo pipefail
datos=/var/lib/maku
respaldo="$datos/respaldos/$(date +%Y%m%d-%H%M%S)"

# esperar_salud espera hasta 30 s a que /healthz responda.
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
	echo "no existe $datos/maku.db; para una primera instalación seguí docs/despliegue.md" >&2
	exit 1
fi
# Si el script termina con el servicio parado (un paso falló a medias), que se note.
parado=0
avisar_parado() {
	if [ "$parado" -eq 1 ]; then
		echo "ATENCIÓN: el despliegue terminó con maku PARADO. Binario anterior: /usr/local/bin/maku.anterior; copia de la base: $respaldo. Arrancalo con: sudo systemctl start maku" >&2
	fi
}
trap avisar_parado EXIT
echo "parando maku"
parado=1
sudo systemctl stop maku
echo "guardando el binario actual en /usr/local/bin/maku.anterior"
sudo cp -p /usr/local/bin/maku /usr/local/bin/maku.anterior
# Copia de la base con el servicio parado, así es consistente; incluye -wal y -shm si existen.
# El binario nuevo puede traer migraciones: si hay que volver atrás, se restaura esta copia.
echo "copiando la base (con -wal y -shm si existen) a $respaldo"
if ! sudo sh -c 'set -e; mkdir -p "$1"; for f in maku.db maku.db-wal maku.db-shm; do if [ -e "$2/$f" ]; then cp -p "$2/$f" "$1/"; fi; done' _ "$respaldo" "$datos"; then
	echo "no se pudo copiar la base; se vuelve a arrancar maku sin cambiar nada" >&2
	sudo systemctl start maku
	parado=0
	exit 1
fi
# Se conservan las 3 copias más recientes.
sudo sh -c 'ls -1dt "$1"/respaldos/*/ | tail -n +4 | xargs -r rm -rf' _ "$datos"
echo "instalando el binario nuevo"
sudo install -m 0755 /tmp/maku.nuevo /usr/local/bin/maku
rm -f /tmp/maku.nuevo
sudo systemctl start maku
parado=0
if esperar_salud; then
	echo "maku responde en $SALUD"
	exit 0
fi

echo "maku no responde en $SALUD; se vuelve a la versión anterior (binario y base)" >&2
parado=1
sudo systemctl stop maku || true
# El binario viejo no debe arrancar sobre una base ya migrada por el nuevo: primero se restaura la copia.
echo "restaurando la base desde $respaldo" >&2
if ! sudo sh -c 'set -e; rm -f "$2/maku.db" "$2/maku.db-wal" "$2/maku.db-shm"; for f in "$1"/maku.db*; do cp -p "$f" "$2/"; done' _ "$respaldo" "$datos"; then
	echo "no se pudo restaurar la base: maku queda PARADO; la copia está en $respaldo y el binario anterior en /usr/local/bin/maku.anterior" >&2
	exit 1
fi
echo "restaurando el binario anterior" >&2
sudo install -m 0755 /usr/local/bin/maku.anterior /usr/local/bin/maku
sudo systemctl start maku
parado=0
if esperar_salud; then
	echo "vuelta atrás hecha: maku anterior responde con la base de antes del despliegue" >&2
else
	echo "vuelta atrás hecha, pero maku anterior tampoco responde: revisá sudo journalctl -u maku -n 50" >&2
fi
exit 1
REMOTO
echo "desplegado $version en $destino"
