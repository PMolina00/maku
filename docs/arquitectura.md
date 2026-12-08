# maku — arquitectura

Reproductor web de biblioteca multimedia (tipo Netflix) para servidores de pocos recursos.
Objetivo: reproducir cualquier archivo con una experiencia lo más cercana posible a abrirlo con
mpv (pistas de audio, subtítulos internos ASS/PGS/VobSub y externos, sin quemar, sin pérdida),
sin transcodificar vídeo en tiempo real.

## 0. Contexto y restricciones
- Ejecución: servidor Linux modesto (el diseño se dimensionó para un x86_64 de 2 núcleos a 1,4 GHz
  con 3,4 GB de RAM compartidos con otros servicios y GPU sin codificador). Biblioteca en disco local
  o por red (NFS/SMB); caché en disco local.
- Desarrollo y tests: Linux (la suite usa APIs de Linux). El binario se compila con
  `CGO_ENABLED=0 GOOS=linux GOARCH=<arch>`.
- Clientes: navegador de escritorio (Chrome/Edge/Firefox) y Android (Chrome); Android TV con el
  navegador o con mpv/VLC como reproductor externo. **Sin iOS** (no hay MSE en iPhone).
- Biblioteca de referencia usada para diseñar (82 archivos): mkv, mp4 y avi; vídeo H.264, AV1 10 bits,
  MPEG-4 Part 2, HEVC; audio Opus, MP3, AAC, E-AC3, FLAC, AC3, TrueHD, a menudo con varias pistas;
  subtítulos ASS con fuentes adjuntas, SRT, PGS, VobSub y .srt externos.
- Stack: Go, un solo binario, SQLite puro Go (`modernc.org/sqlite`, WAL), ffmpeg/ffprobe como
  procesos externos (ruta configurable), UI renderizada en servidor con templ (formularios HTML
  normales, sin htmx), systemd. Memoria objetivo < 80 MB en reposo.
- UI estilo **DENNŌ** (terminal retro: monoespaciada, marcos y esquinas, paleta oscura con acentos,
  5 temas). **Sin caracteres japoneses en la UI.** Presupuesto: < 60 KiB gzip de JS+CSS propio en la
  primera carga; las librerías de reproducción (hls.js, JASSUB+wasm, libpgs) solo en la página de
  reproducción, vendorizadas y servidas desde el binario. Fuentes embebidas (ver THIRD-PARTY-LICENSES).
- Acceso: **cuentas con usuario y contraseña** (hash bcrypt en la tabla `cuenta`) + cookie de
  sesión. Cada cuenta tiene uno o varios perfiles ("¿Quién mira?"; sin PIN ni perfil infantil):
  los permisos van en la cuenta; el progreso y Mi lista, en el perfil. Rol `admin` o `usuario`, más
  tres permisos: `administrar` (Administración: escaneo, identificar, aprobar solicitudes, preparar
  versiones compatibles), `solicitar` (pedir contenido) y `auto_aprobar` (sus solicitudes se envían
  sin esperar). El rol `admin` tiene siempre los tres y es el único que gestiona cuentas. La primera
  cuenta se crea con `maku cuenta crear <usuario> --admin` (o, si la base no tiene cuentas, a partir de
  `auth.password_hash`). Escucha solo en las IP configuradas (LAN/VPN; nunca 0.0.0.0 por defecto).
- Enlaces para reproductores externos (mpv/VLC), que no envían la cookie: `/file/{id}?c={cuenta}&t={token}`,
  con token HMAC-SHA256 sobre archivo + cuenta + caducidad (12 h). `/file` comprueba además que la cuenta
  siga existiendo y activa, así que desactivarla invalida sus enlaces al momento.

## 1. Principio
El servidor nunca decodifica vídeo en vivo. Solo: servir bytes (Range), remux `-c:v copy` a HLS
fMP4, y transcodificar **solo audio**. Lo que no encaja: pre-transcodificación nocturna (SD) o
reproductor externo.

## 2. Vías de reproducción (elige `playplan`, la primera que aplique)
| Vía | Cuándo | Coste |
|---|---|---|
| A Directo (Range) | MP4 con vídeo+audio soportados y 1 pista de audio | ~0 |
| B HLS fMP4 v-copy + a-copy | MKV/AVI o varias pistas; códecs soportados | E/S + mux |
| C HLS fMP4 v-copy + audio transcodificado | vídeo soportado, audio no (E-AC3/AC3 sin soporte, TrueHD) | 1 núcleo parcial |
| D Optimizado pregenerado | vídeo no soportado y SD (Xvid/MPEG-4 Part 2) | fuera de línea, nice 19 |
| E Reproductor externo | vídeo no soportado y no SD (p. ej. HEVC sin hardware) | ~0 |

Audio: AAC copy siempre; Opus/FLAC/MP3 copy si el cliente lo declara; E-AC3/AC3 copy solo si
`isTypeSupported('audio/mp4; codecs="ec-3"')`; TrueHD siempre transcodificado. Destino:
FLAC en fMP4 conservando canales (`-c:a flac -compression_level 0 -strict experimental`);
último recurso → AAC-LC estéreo. (Diseño previsto y no implementado: Opus para clientes remotos/VPN.)

Implementación actual (`internal/playplan`): tres vías — `directo`, `hls` y `externo`. La vía D
(optimizado) la resuelve `internal/optim`: si existe la versión H.264 pregenerada, se reproduce como HLS
desde ella (el audio y los subtítulos siguen saliendo del original); si no, el reproductor ofrece
prepararla a las cuentas con permiso `administrar` y, mientras, el enlace externo.

## 3. Streaming
- HLS VOD con segmentos fMP4 (`EXT-X-MAP`), reproducido con hls.js (MSE). Las playlists las genera
  Go, no ffmpeg: master con una variante de vídeo y un `EXT-X-MEDIA TYPE=AUDIO` por pista, con
  `CODECS` exactos derivados de ffprobe (`avc1.PPCCLL`, `av01.P.LLT.BB`, `opus`, `fLaC`, `mp4a.40.2`).
- Vídeo: segmentos = grupos de GOP ≥ 4 s según el índice de keyframes. Audio: segmentos de 6 s.
- Cambio de pista de audio: renditions separadas (procesos ffmpeg distintos para vídeo y para cada
  audio activo). `hls.audioTrack = n` no corta el vídeo. Sincronía con `-copyts` y
  `baseMediaDecodeTime` coherente (spike SP3).
  - vídeo: `ffmpeg -ss T -copyts -i f -map 0:v:0 -c copy -f hls -hls_segment_type fmp4 -start_number N ...`
  - audio: igual con `-map 0:a:K` y copy o códec destino.
- Seeking: índice de keyframes por archivo (`ffprobe -select_streams v:0 -show_entries
  packet=pts_time,flags -of csv`), cacheado en SQLite, calculado en segundo plano. Segmento no
  disponible → matar y relanzar en el keyframe inicial de N con `-start_number N`. Plan B si los
  cortes no son deterministas: un ffmpeg corto por segmento (`-ss a -to b -c copy -f mp4
  -movflags frag_keyframe+empty_moov+default_base_moof`). Freno: SIGSTOP cuando va > 60 s por
  delante del último segmento pedido, SIGCONT al acercarse. AVI: `-fflags +genpts`.

> **Actualización tras SP-3 (17/11/2026):** las líneas de ffmpeg de este apartado no se usan tal cual. `-f hls
> -hls_time` no corta de forma determinista en vídeo: el vídeo se segmenta con `-f segment -segment_times` (cortes
> explícitos del índice de keyframes, `negative_cts_offsets`), el audio con `-f hls` y `-ss` de salida, y Go
> reescribe el `tfdt` de cada segmento al servirlo. Detalle y líneas exactas en `docs/spikes/sp3.md` e
> `internal/session/corredor.go`.

## 4. Subtítulos (nunca quemados)
- Texto (ASS/SRT internos y externos): una pasada extrae cada pista como .ass y las fuentes
  adjuntas (`-dump_attachment:t ""`); caché en disco. Render en cliente con **JASSUB** (libass
  WASM, versión fijada y vendorizada) con las fuentes del archivo. Respaldo: WebVTT nativo
  (conversor ASS/SRT→VTT en Go, sin estilos).
- PGS: extraer `.sup` y renderizar con **libpgs-js**. VobSub: decodificador propio en Go (idx/sub →
  PNG + cues JSON) en fase 4; hasta entonces, vía E.
- Externos: `nombre[.idioma].srt|.ass` junto al vídeo.

## 5. Capacidades y negociación
Módulo JS (~2 KiB) en la página de reproducción: `MediaSource.isTypeSupported`, `canPlayType`,
`navigator.mediaCapabilities.decodingInfo` (smooth/powerEfficient para AV1 10-bit) sobre una lista
fija de MIME; el resultado viaja en el cuerpo de `POST /api/play/{fileID}`. `playplan` es una función
pura `(contenedor, streams, Caps) → Plan`, guiada por tablas. El reproductor muestra la vía y ofrece
"abrir en externo" (enlace firmado para mpv/VLC).

## 6. Escaneo
Recorrido incremental por (ruta, tamaño, mtime); NFS sin inotify fiable → reescaneo periódico +
`POST /api/scan` (webhook de Sonarr/Radarr). Parser de nombres puro (SxxEyy, 1x02, anime
`[Grupo] Título - 05 (1080p)`, `Serie/Season 1/`, `Título (Año)`). Cola "prepare" por archivo:
probe → keyframes → subtítulos/fuentes → póster; prioridad alta si se abre algo no preparado.
TMDB opcional (`tmdb.api_key` en config, idioma configurable): cada instalación usa su propia clave.

## 7. Datos (SQLite)
library(id, kind, root) · title(id, library_id, kind movie|show, name, year, sort, tmdb_id,
overview, poster) · season(id, title_id, number) · episode(id, season_id, number, name) ·
file(id, title_id|episode_id, path, size, mtime, duration, container, prepared_at, optimized_path) ·
stream(id, file_id, idx, type v|a|s|att, codec, profile, level, bit_depth, channels, lang, title,
default, forced, external_path) · keyframes(file_id, blob) · profile(id, cuenta_id, name, color,
audio_langs, sub_langs, sub_mode off|forced|always, quality auto|max|remote, theme) ·
progress(profile_id, file_id, position, duration, watched, updated_at) · track_choice(profile_id,
title_id, audio_lang, sub_lang) · device(id, caps_json, seen_at) · auth_session(hash, exp,
cuenta_id, perfil_id) · cuenta(id, usuario, hash, rol admin|usuario, administrar, solicitar,
auto_aprobar, activa, creada) · solicitud(id, cuenta_id, kind movie|show, tmdb_id, titulo, anio,
poster, estado pendiente|enviada|disponible|rechazada|fallida, motivo, creada, actualizada).
Migraciones: `009_cuentas.sql` (cuenta, `profile.cuenta_id`, sesiones con cuenta y perfil),
`010_mi_lista_perfil.sql` (Mi lista por perfil) y `011_solicitudes.sql` (solicitud) y `012_solicitud_temporadas.sql` (columna `solicitud.temporadas`).

## 8. Concurrencia y límites
`ffrun`: semáforos (máx. 2 sesiones de reproducción ≈ 4 procesos; 1 trabajo de fondo, pausado
con SIGSTOP mientras haya reproducción). Reproducción nice 5; fondo nice 19 + ionice -c3; audio
`-threads 1`. Sesión inactiva 60 s → kill. systemd con MemoryMax, CPUWeight/IOWeight bajos.
Caché local `/var/cache/maku`: segmentos efímeros (tope 2 GB, LRU, sin borrar los de sesiones
activas); subtítulos/fuentes/keyframes/pósters persistentes; optimizados SD con tope aparte
(defecto 10 GB). Pre-transcodificación SD: `ffmpeg -i f -c:v libx264 -preset veryfast -crf 18 -c:a copy out.mkv`.

## 9. Paquetes Go
- `cmd/maku`: main, flags, listeners, apagado ordenado y subcomandos (`cuenta crear|clave`, `passwd`).
- `internal/config`: carga y validación del YAML (claves desconocidas = error).
- `internal/store`: SQLite, migraciones embebidas (`migraciones/NNN_*.sql`) y consultas.
- `internal/auth`: contraseñas (bcrypt), cuentas, sesiones, perfiles activos, tokens firmados, límite de intentos.
- `internal/probe`: ffprobe → streams, CODECS RFC 6381. `internal/naming`: parser de nombres de archivo.
- `internal/scan`: escáner incremental, cola de preparación (probe → keyframes → subtítulos → póster).
- `internal/keyframes`: índice de keyframes. `internal/ffrun`: ejecución de ffmpeg con semáforos,
  nice/ionice y pausa (SIGSTOP/SIGCONT; específico de Linux).
- `internal/playplan`: decisión de vía (función pura). `internal/hls`: playlists y reescritura de `tfdt`.
- `internal/session`: sesiones de reproducción HLS (corredores de vídeo y audio, caché de segmentos).
- `internal/optim`: cola de versiones H.264 pregeneradas, con tope de caché.
- `internal/subs`: extracción de subtítulos y fuentes, externos junto al vídeo (con sufijos de idioma), VobSub.
- `internal/meta`: cliente de TMDB (búsqueda, detalle, fichas, imágenes, tendencias) e identificación manual.
- `internal/solicitud`: solicitudes (pedir, aprobar, reintentar, temporadas, cobertura, disponibles).
- `internal/arr`: clientes HTTP de Radarr y Sonarr.
- `internal/web`: router, middleware, permisos y manejadores; `internal/web/ui`: plantillas templ y
  modelos de vista; `internal/web/assets`: estáticos embebidos con hash en la URL.
- `internal/testmedia`: muestras sintéticas generadas con ffmpeg para los tests.

## 10. Rutas
Todas exigen sesión salvo `/healthz`, `/login`, `/assets/*`, `/file/{id}` con enlace firmado y
`POST /api/scan` con el token del webhook. Todo POST de formulario exige mismo origen.

- Públicas: `GET /healthz`, `GET|POST /login`, `GET /assets/*` (inmutables, con hash).
- Páginas: `GET /` (inicio), `GET /buscar`, `GET /title/{id}`, `GET /play/{id}`, `POST /title/{id}/lista`
  (Mi lista), `POST /logout`; imágenes `GET /img/{titleID}/poster.jpg`, `/img/{titleID}/fondo.jpg`,
  `/img/{titleID}/ep/{archivo}`.
- Perfiles: `GET /perfiles`, `POST /perfiles/elegir`, `GET /perfiles/administrar`, `POST /perfiles/crear`,
  `POST /perfiles/{id}/editar`, `POST /perfiles/{id}/borrar`.
- Mi cuenta: `GET /cuenta`, `POST /cuenta/clave`.
- Solicitudes (permiso `solicitar`): `GET|POST /solicitar` (`?q=` busca en TMDB; `parcial=1` devuelve solo
  los resultados, búsqueda en vivo), `GET /solicitar/{kind}/{tmdbID}` (detalle, temporadas),
  `GET /solicitar/img/{tam}/{archivo}` (proxy con caché de imágenes de TMDB), `GET /solicitudes` (las propias),
  `POST /solicitudes/{id}/reintentar`. Si TMDB no responde, 502 con aviso; si falta su clave, 503.
- Administración (permiso `administrar`): `GET /admin`, `POST /admin/escanear`, `GET /api/admin/estado`,
  `GET|POST /title/{id}/identificar`, `GET /admin/solicitudes`, `POST /admin/solicitudes/{id}/aprobar|rechazar|reintentar`,
  `GET /admin/conexiones`, `GET|POST /api/optimizar/{fileID}` (estado / encolar versión compatible).
- Cuentas (rol admin): `GET|POST /admin/usuarios`, `GET /admin/usuarios/nuevo`, `GET|POST /admin/usuarios/{id}`,
  `POST /admin/usuarios/{id}/clave`, `POST /admin/usuarios/{id}/borrar`.
- API de reproducción: `POST /api/play/{fileID}` (capacidades → plan, URL, enlace externo, pistas),
  `POST /api/progreso/{fileID}`, `POST /api/scan` (webhook, cabecera `X-Maku-Token`).
- Stream: `/stream/{sid}/master.m3u8` (`?a=` pista de audio), `/stream/{sid}/{rend}.m3u8`,
  `/stream/{sid}/{rend}/init.mp4`, `/stream/{sid}/{rend}/{n}.m4s`; `/file/{id}` (Range, sesión o enlace firmado).
- Subtítulos: `/subs/{fileID}/{archivo}` (`{idx}.ass|vtt|sup`, `fonts.json`), `/subs/{fileID}/font/{name}`.

## 11. Limitaciones conocidas
- Sin HTTPS propio ni cabecera CSP: pensado para LAN/VPN, o detrás de un proxy inverso con TLS
  (la cookie solo lleva `Secure` si la petición llega con TLS directo). Ver `SECURITY.md`.
- La integración con Radarr/Sonarr solo está probada contra dobles de test.
- Sin probar con una biblioteca real amplia: PGS, VobSub, H.264 de 10 bits; validación en móvil pendiente.
- `internal/subs` deduce la ruta de ffprobe a partir de la de ffmpeg.
