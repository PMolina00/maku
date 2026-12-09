# maku

**Reproductor web autoalojado para tu biblioteca multimedia, pensado para servidores de pocos recursos.**

[Read in English](README.md)

[![CI](https://github.com/PMolina00/maku/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/PMolina00/maku/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/PMolina00/maku)](https://github.com/PMolina00/maku/releases/latest)
[![License: MIT](https://img.shields.io/github/license/PMolina00/maku)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/PMolina00/maku)](go.mod)

![Página de inicio con una biblioteca de demostración](docs/screenshots/home.png)

maku convierte una carpeta de películas y series en un «Netflix» privado para tu casa. Es un único binario de Go con interfaz web renderizada en el servidor, SQLite, y ffmpeg/ffprobe como herramientas externas. Se diseñó para un equipo Linux modesto (2 núcleos, ~3 GB de RAM compartidos con otros servicios), así que su regla principal es: **el servidor nunca decodifica vídeo en vivo.**

- **Reproducción sin transcodificar vídeo en vivo:** envío directo por rangos de bytes cuando el navegador soporta el archivo, remux a HLS (fMP4) con `-c:v copy` si no, transcodificación solo del audio (a FLAC/AAC) cuando hace falta, y una versión H.264 preparada en segundo plano para el vídeo que el navegador no decodifica. Un enlace firmado permite abrir cualquier archivo en mpv o VLC.
- **Subtítulos, nunca quemados:** ASS/SSA con sus fuentes (JASSUB), PGS (libpgs), VobSub (decodificado en Go) y `.srt`/`.ass` externos junto al vídeo.
- **Biblioteca:** escáner incremental (ffprobe), parser de nombres para películas, series y anime, metadatos y pósters de TMDB, identificación manual.
- **Cuentas y perfiles:** cuentas con usuario y contraseña, varios perfiles por cuenta, progreso y «Mi lista» por perfil, permisos por cuenta (`administrar`, `solicitar`, `auto_aprobar`).
- **Solicitudes:** búsqueda en TMDB y solicitud de películas (Radarr) o series por temporadas (Sonarr), con cola de aprobación.
- **Administración:** escaneo, solicitudes, usuarios y estado de las conexiones. Cinco temas.
- **Idiomas:** la interfaz web está en inglés por defecto y también en español. Sigue el idioma del navegador (`Accept-Language`) y se puede cambiar desde el menú de usuario o la pantalla de inicio de sesión; la elección se guarda en una cookie.

## Capturas

| Inicio | Ficha |
|---|---|
| ![Página de inicio con una biblioteca de demostración](docs/screenshots/home.png) | ![Ficha de un título](docs/screenshots/title.png) |
| **Administración** | **Inicio de sesión** |
| ![Panel de administración](docs/screenshots/admin.png) | ![Pantalla de inicio de sesión](docs/screenshots/login.png) |

Las capturas (en inglés) muestran una biblioteca de demostración con archivos ficticios que llevan el nombre de películas abiertas de la Blender Foundation, sin TMDB (las portadas son las propias de maku); las lecturas del equipo en el panel de administración (disco, CPU, memoria, red) están tapadas. Se regeneran con [`scripts/screenshots/capture.sh`](scripts/screenshots/capture.sh).

## Requisitos

- **Servidor:** Linux con systemd (probado en Debian y Ubuntu; compila para amd64 y arm64). maku compila en otros sistemas, pero solo Linux está soportado y probado.
- **ffmpeg y ffprobe** instalados (no se incluyen). Se recomienda 6.x o posterior; usado con 6.1 y 7.1. maku comprueba al arrancar que ambos existen y son ejecutables, y se niega a arrancar si no.
- **Go 1.26.11 o posterior** para compilar (las versiones 1.26.x anteriores descargan la toolchain necesaria automáticamente).
- **Navegadores:** Chrome, Edge o Firefox de escritorio; Chrome en Android. Sin soporte para iOS (el iPhone no tiene Media Source Extensions).
- Opcional: una **clave de la API de TMDB** (la tuya, ver abajo) para metadatos y solicitudes; **Radarr** y/o **Sonarr** para las solicitudes.

## Instalación

### Opción 1: descargar una versión

Cada [versión](https://github.com/PMolina00/maku/releases/latest) incluye binarios estáticos para Linux (amd64 y arm64) y un fichero `SHA256SUMS`. Cambia `0.1.0` por la versión que quieras y `amd64` por `arm64` en servidores ARM:

```bash
curl -fLO https://github.com/PMolina00/maku/releases/download/v0.1.0/maku_0.1.0_linux_amd64.tar.gz
curl -fLO https://github.com/PMolina00/maku/releases/download/v0.1.0/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
tar xzf maku_0.1.0_linux_amd64.tar.gz
cd maku_0.1.0_linux_amd64
./maku --version
```

El archivo contiene `maku`, `maku.service`, `maku.example.yaml`, `LICENSE`, `README.md` y `THIRD-PARTY-LICENSES`. Continúa con la configuración de abajo (usa `./maku` en lugar de `./dist/maku`).

### Opción 2: compilar desde el código

1. **Compilar** (los estáticos de la web, las fuentes y las librerías del reproductor van dentro del binario):

   ```bash
   git clone https://github.com/PMolina00/maku.git
   cd maku
   CGO_ENABLED=0 go build -trimpath -o dist/maku ./cmd/maku
   # o para otro servidor:
   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o dist/maku-arm64 ./cmd/maku
   ```

### Configurar y crear la primera cuenta

1. **Configurar:** copia [`deploy/maku.example.yaml`](deploy/maku.example.yaml) a `maku.yaml` y ajústalo. Claves principales:

   | Clave | Significado |
   |---|---|
   | `raices` | Carpetas de la biblioteca (deben existir al arrancar). |
   | `escuchar` | Direcciones de escucha, p. ej. `["192.0.2.10:8097"]` (la IP de tu LAN). Por defecto `127.0.0.1:8097`. Usa la IP de tu LAN/VPN; nunca expongas maku directamente a Internet. |
   | `ffmpeg`, `ffprobe` | Rutas de los binarios (por defecto, los del `PATH`). |
   | `dir_datos`, `dir_cache` | Base de datos/claves y caché (por defecto `/var/lib/maku`, `/var/cache/maku`). |
   | `tmdb.api_key`, `tmdb.idioma` | Clave de TMDB (v3) e idioma de los metadatos. Vacía = desactivado. |
   | `radarr.*`, `sonarr.*` | `url`, `api_key` y opcionales `perfil_calidad`, `carpeta_raiz`. Vacío = desactivado. |
   | `scan.token` | Token del webhook de Radarr/Sonarr (`POST /api/scan`). |

   Las claves desconocidas impiden arrancar. Para una prueba local rápida, apunta `dir_datos` y `dir_cache` a carpetas en las que tu usuario pueda escribir.

2. **Crear la primera cuenta** (pide la contraseña dos veces; con `--stdin` la lee de la entrada estándar):

   ```bash
   ./dist/maku cuenta crear admin --admin --config maku.yaml
   ```

Para instalar maku como servicio systemd (usuario de sistema, unidad con límites de memoria y CPU, directorios, webhook), sigue [`docs/deployment.md`](docs/deployment.md) (en inglés). Las actualizaciones se pueden automatizar por SSH con [`deploy/desplegar.sh`](deploy/desplegar.sh), configurado con `MAKU_DESTINO`, `MAKU_SALUD` y `MAKU_ARCH` (ver [`deploy/desplegar.env.example`](deploy/desplegar.env.example)); guarda el binario y la base anteriores y vuelve atrás si `/healthz` no responde.

## Uso

```bash
./dist/maku --config maku.yaml
# y abre http://127.0.0.1:8097 (o la dirección de "escuchar")
```

- La biblioteca se escanea al arrancar y después cada 6 horas (`scan.intervalo`; `0` lo desactiva); los administradores también pueden escanear desde el panel, y Radarr/Sonarr pueden lanzar un escaneo con el webhook.
- `/healthz` responde sin sesión.
- Para cambiar una contraseña: `maku cuenta clave <usuario> --config maku.yaml`.

## TMDB

This product uses the TMDB API but is not endorsed or certified by TMDB. (Este producto usa la API de TMDB, pero TMDB no lo avala ni lo certifica.)

maku puede usar [The Movie Database (TMDB)](https://www.themoviedb.org/) para metadatos, imágenes y la búsqueda de solicitudes. **maku no incluye ninguna clave: cada instalación necesita la suya** ([se pide aquí](https://www.themoviedb.org/settings/api)) y debe cumplir los [términos de uso de la API de TMDB](https://www.themoviedb.org/api-terms-of-use). La atribución aparece también en el pie de todas las páginas.

## Estado del proyecto

maku es un proyecto joven que mantiene una sola persona. Limitaciones conocidas:

- La integración con Radarr/Sonarr solo se ha probado contra dobles de test, no contra instancias reales.
- Falta validarlo con una biblioteca real amplia para PGS, VobSub y H.264 de 10 bits, y en móvil.
- Sin HTTPS propio ni cabecera Content-Security-Policy (ver `SECURITY.md`).
- Las interfaces públicas y los datos almacenados conservan nombres en español: identificadores del código y nombres de paquetes Go, claves de configuración (`raices`), nombres de permisos (`administrar`, `solicitar`, `auto_aprobar`), rutas (`/solicitar`), subcomandos (`cuenta crear`), tablas y columnas de la base de datos, claves de log y campos JSON. Renombrarlos rompería las instalaciones existentes. Los comentarios, los mensajes de error y de log, la salida de la línea de comandos y la documentación están en inglés; la interfaz web está en inglés con una localización en español.
- La suite de tests solo corre en Linux.

Documentación (en inglés):

- [`docs/architecture.md`](docs/architecture.md) — diseño: vías de reproducción, streaming, subtítulos, modelo de datos, paquetes y rutas.
- [`docs/deployment.md`](docs/deployment.md) — despliegue como servicio systemd.
- [`docs/hls-segmentation-study.md`](docs/hls-segmentation-study.md) — estudio de segmentación HLS y sincronía A/V en el que se basa `internal/session`.

## Contribuir

Las contribuciones son bienvenidas. Lee antes [`CONTRIBUTING.md`](CONTRIBUTING.md) y [`rules.md`](rules.md). En resumen: abre un issue antes de cambios grandes; todo cambio entra por un pull request aprobado por el dueño; un PR por cambio, con tests; deben pasar todas las comprobaciones de la CI (`gofmt`, `go vet`, tests en Linux con ffmpeg, `templ generate` sin diferencias, `govulncheck`, `gitleaks`); cada commit lleva `Signed-off-by` (`git commit -s`, DCO). Los textos nuevos de la interfaz van en los dos idiomas. Trato respetuoso: [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md).

## Aviso legal

maku es un reproductor y organizador del contenido que **tú** aportas. No proporciona, aloja, indexa ni localiza ningún contenido. Tú eres el único responsable de los archivos que añadas a tu biblioteca y del uso que hagas de Radarr, Sonarr o cualquier otra herramienta que conectes a maku; asegúrate de cumplir las leyes de tu país y los derechos de los titulares. maku se ofrece «tal cual», sin garantías (ver [LICENSE](LICENSE)).

## Seguridad

maku está pensado para una red doméstica o una VPN; no trae HTTPS propio. Lee [`SECURITY.md`](SECURITY.md) para el modelo de amenazas y para informar de vulnerabilidades en privado.

## Política sobre IA

Se permite usar herramientas de IA, con condiciones (texto completo en [`rules.md` §6](rules.md#6-ai-assisted-development-policy)):

- **Decláralo.** La plantilla del PR pregunta si usaste IA (nada, asistida, generada), con qué herramienta y modelo, y en qué partes.
- **Respondes tú.** Quien abre el PR responde de cada línea: debe entenderla, saber explicarla y haberla ejecutado y probado.
- **La firma es personal.** El `Signed-off-by` del DCO es tuyo; una IA no puede firmarlo.
- Las contribuciones de IA sin revisar o totalmente automáticas pueden cerrarse sin revisión. Los agentes de IA que trabajen en el repositorio deben seguir [`AGENTS.md`](AGENTS.md).

## Créditos y licencia

Creado por **PMolina00**. maku se desarrolló con asistencia de IA (modelos Claude de Anthropic mediante Claude Code); el autor dirigió el diseño, revisó el trabajo y es el responsable del proyecto.

maku se publica bajo la [licencia MIT](LICENSE). Incluye componentes de terceros con sus propias licencias (hls.js, JASSUB, libpgs, fuentes bajo la SIL OFL, módulos de Go): ver [`THIRD-PARTY-LICENSES`](THIRD-PARTY-LICENSES).
