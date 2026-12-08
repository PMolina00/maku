# Despliegue de maku

Guía para instalar maku como servicio systemd en un servidor Linux (probado en Debian; vale cualquier
distribución con systemd). Usa estas convenciones; cámbialas si tu sistema es distinto:

| Qué | Valor en esta guía |
|---|---|
| Servidor de destino (host SSH) | `usuario@mi-servidor` |
| IP de la LAN del servidor | `<ip-lan>` |
| Puerto | `8097` |
| Biblioteca | `/srv/media` (local o montada por NFS/SMB) |
| Datos / caché | `/var/lib/maku` / `/var/cache/maku` |

maku está pensado para una LAN o una VPN (ver [SECURITY.md](../SECURITY.md)): no lo expongas directamente
a Internet. Los pasos marcados «(servidor)» los ejecuta una persona con `sudo` en el destino.

## 1. Compilar (máquina de desarrollo, desde la raíz del repo)

```
bash deploy/desplegar.sh --compilar            # linux/amd64
MAKU_ARCH=arm64 bash deploy/desplegar.sh --compilar   # otra arquitectura
```

Deja `dist/maku` (estático, `CGO_ENABLED=0`). No toca ningún servidor.

## 2. Copiar al servidor

```
scp dist/maku deploy/maku.service deploy/maku.example.yaml usuario@mi-servidor:/tmp/
```

## 3. Usuario de sistema (servidor)

```
sudo useradd --system --user-group --home-dir /var/lib/maku --no-create-home --shell /usr/sbin/nologin maku
```

## 4. Binario, unidad systemd y configuración (servidor)

```
sudo install -m 0755 /tmp/maku /usr/local/bin/maku
sudo install -m 0644 /tmp/maku.service /etc/systemd/system/maku.service
sudo install -d -m 0755 /etc/maku
sudo install -m 0640 -o root -g maku /tmp/maku.example.yaml /etc/maku/maku.yaml
sudoedit /etc/maku/maku.yaml
```

Ajusta al menos `raices` y `escuchar` (la IP de la LAN y/o de la VPN de este servidor; una IP que no
es del equipo impide arrancar). Si la biblioteca llega por red, descomenta `RequiresMountsFor=` en
`/etc/systemd/system/maku.service` con la ruta del montaje.

## 5. Directorios de datos y caché (servidor)

```
sudo install -d -m 0750 -o maku -g maku /var/lib/maku /var/cache/maku
```

## 6. ffmpeg y biblioteca (servidor)

maku invoca `ffmpeg` y `ffprobe` como procesos externos (no los incluye). Se ha validado con ffmpeg 6.1
y 7.1; se recomienda 6.x o posterior.

```
sudo apt install -y ffmpeg          # o el gestor de paquetes de tu distribución
ls -l /usr/bin/ffmpeg /usr/bin/ffprobe
sudo -u maku ls /srv/media
```

El último comando debe listar la biblioteca con el usuario del servicio; si falla, revisa permisos (o el
mapeo de uid si es un montaje de red).

## 7. Primera cuenta (servidor)

El acceso es por cuenta (usuario + contraseña). Crea la primera, con permisos de administrador:

```
sudo -u maku /usr/local/bin/maku cuenta crear admin --admin --config /etc/maku/maku.yaml
```

Para cambiar más adelante la contraseña de una cuenta (también si se perdió):

```
sudo -u maku /usr/local/bin/maku cuenta clave admin --config /etc/maku/maku.yaml
```

Ejecútalos siempre con el usuario del servicio (`sudo -u maku`): abren la base en `/var/lib/maku`, y con
`sudo` a secas los `maku.db-wal`/`maku.db-shm` podrían quedar con dueño root. La contraseña no se muestra al
teclearla y se pide dos veces; para scripts sin terminal, añade `--stdin` y pásala por la entrada estándar.
`maku cuenta clave` cierra las sesiones abiertas de esa cuenta. Mínimo 8 caracteres.

`maku passwd` solo escribe `auth.password_hash`, que se usa una única vez para crear `admin` en el primer
arranque si todavía no hay cuentas.

## 8. Arrancar el servicio (servidor)

```
sudo ss -ltnp | grep 8097          # el puerto debe estar libre
sudo systemctl daemon-reload
sudo systemctl enable --now maku
systemctl status maku --no-pager
```

## 9. Comprobar

```
curl -i http://<ip-lan>:8097/healthz
sudo journalctl -u maku -n 50 --no-pager
```

`/healthz` responde 200 sin sesión. Entra en la web con la cuenta del paso 7.

## 10. TMDB, Radarr y Sonarr (opcional)

- **TMDB** (metadatos, pósters y búsqueda para solicitar): cada instalación necesita **su propia clave**
  «API Key (v3)» de [themoviedb.org](https://www.themoviedb.org/settings/api), sujeta a sus términos de uso.
  Ponla en `tmdb.api_key`. maku no trae ninguna clave.
- **Radarr / Sonarr** (solicitudes de películas y series): `radarr.url` + `radarr.api_key` y
  `sonarr.url` + `sonarr.api_key` (opcionales `*.perfil_calidad` y `*.carpeta_raiz`). Sin configurar, esa
  parte queda desactivada. maku solo habla con ellos por su API HTTP; tú respondes de cómo los usas.

Reinicia el servicio tras editar la configuración.

## 11. Webhook de Sonarr/Radarr (opcional)

`POST /api/scan` pide un reescaneo. Sin sesión solo se acepta con un token fijo de la config (el token
no abre ninguna otra ruta y no se admite en la URL).

1. Genera un token: `openssl rand -hex 24`.
2. Ponlo en `/etc/maku/maku.yaml` como `scan.token: "<token>"` (mínimo 16 caracteres) y reinicia.
3. En Sonarr/Radarr: Settings → Connect → + → Webhook. URL `http://<ip-lan>:8097/api/scan`, método
   `POST`, y en Headers añade `X-Maku-Token` con el token (también vale `Authorization: Bearer <token>`).
4. Pulsa Test: debe responder 202. Un 401 indica token ausente o incorrecto.

## 12. Actualizar una instalación existente

`deploy/desplegar.sh` automatiza la actualización por SSH. Configura el destino en el entorno o copiando
`deploy/desplegar.env.example` a `deploy/desplegar.env` (no se versiona):

```
MAKU_DESTINO=usuario@mi-servidor MAKU_SALUD=http://<ip-lan>:8097/healthz bash deploy/desplegar.sh
```

Compila, copia el binario, para el servicio, guarda el binario anterior y una copia de la base (con `-wal` y
`-shm`) en `/var/lib/maku/respaldos/<fecha>/` (conserva las 3 últimas), arranca y espera `/healthz` hasta 30 s;
si no responde, restaura la base y el binario anteriores. `--comprobar` solo compila y verifica el acceso;
`--forzar` permite desplegar con cambios sin commitear. El usuario SSH necesita `sudo` sin contraseña para
`systemctl`, `install` y `cp`.

Límites conocidos: solo se guarda una generación de binario anterior; no hay migraciones «down» (la copia de la
base es la única vuelta atrás); reiniciar corta las reproducciones y los trabajos de ffmpeg en curso.

**Orden al añadir claves nuevas de configuración:** añádelas a `maku.yaml` solo DESPUÉS de que el despliegue
responda. Una versión anterior no conoce las claves nuevas y no arranca con ellas, así que la vuelta atrás
automática dejaría el servicio caído.

Actualización manual: copia el binario (pasos 1 y 2) y en el servidor
`sudo install -m 0755 /tmp/maku /usr/local/bin/maku && sudo systemctl restart maku`.
