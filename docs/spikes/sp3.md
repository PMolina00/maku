# SP3 — Determinismo de segmentos HLS fMP4 con `-c copy` y sincronía A/V

Experimento previo al diseño del streaming; su resultado manda sobre las líneas de ffmpeg de
`internal/session`. El código del experimento (`spikes/sp3`) no forma parte de la copia publicada.
Medido el 17/11/2026 con **ffmpeg/ffprobe n4.3.1** (snap en WSL, Ubuntu 24.04) sobre
`testmedia.MKVGOP` (11 s, H.264 25 fps con B-frames + AAC 48 kHz, keyframes forzados en
0 / 2,4 / 3,6 / 7,2 / 9,0 s).

> **Riesgo:** las reglas de corte de `-hls_time`, el aterrizaje de `-ss` y el reinicio de `tfdt` son
> comportamientos de muxer que han cambiado entre versiones de ffmpeg. Los tests de `internal/session`
> cubren lo que usa maku: pasan con ffmpeg 6.1; con 7.x falta repetirlos (ver la sección de limitaciones del README).

## Resumen

| Pregunta | Resultado |
|---|---|
| El índice de keyframes (`ffprobe packet=pts_time,flags`) da la playlist esperada | Sí. Keyframes reales: 0 / 2,421 / 3,621 / 7,221 / 9,021 (+21 ms sobre lo forzado: offset de timestamps del MKV, < 1 frame) |
| `-f hls -hls_time` corta donde dice el plan "GOPs hasta >= umbral" | **No.** Corta en el primer keyframe con `pts >= n*hls_time` (objetivo acumulado). Con umbral 4 s: 3 segmentos (0 / 7,221 / 9,021) en vez de 2 |
| `-f hls` reiniciado en el segmento N reproduce los cortes del arranque desde 0 | **No** salvo que cada GOP sea un segmento. Con `-hls_time 2` y N=2 salen 1 de 2 segmentos; con 4 s y N=1, 1 de 2. Los cortes se evalúan relativos al arranque |
| `tfdt` tras reiniciar | **Siempre empieza en 0** (también con `-copyts` y `-output_ts_offset`); el `tfdt` no es absoluto |
| `-ss` de entrada en vídeo MKV | Aterriza en el último keyframe con `pts <= ss - ~0,16 s` (medido: con `ss` = keyframe+0,12 s cae en el GOP anterior; con +0,2 s acierta). Un `-ss` de salida descarta el keyframe y arranca en el siguiente |
| `-ss` de entrada en audio MKV | **Impreciso**: cae en el cue de vídeo anterior (hasta 3,4 s antes). El `-ss` de salida es exacto (error <= 1 frame AAC) |
| **Vídeo: vía ganadora** | `-f segment` con `-segment_times` explícitos: 0 segmentos de más/menos y desviación de duración 21 ms (< 1 frame) desde el principio y en N = primero / intermedio / último, con umbrales 1, 2 y 4 s |
| **Audio: vía ganadora** | `-f hls` con `-ss` de salida exacto, copy y FLAC |
| Desfase A/V tras reiniciar vídeo y audio en el mismo keyframe | copy: audio arranca **11 ms** después del keyframe (primer frame AAC >= T-10 ms); respecto a su referencia 0,3-0,5 ms. FLAC: -9,7 / -10 ms. Todos < 40 ms |
| Plan B (un ffmpeg por segmento) | Funciona: duración dentro de 21 ms (hace falta margen en `-t`), `tfdt`=0. Más costoso (un proceso por segmento); no hace falta |

## Líneas de comandos ganadoras

`T` = inicio (s) del segmento N en la playlist esperada (`Segmentar(kf, total, umbral)`, regla
"GOPs hasta >= umbral"); `c1,c2...` = inicios de los segmentos posteriores a N **menos 0,01 s**
(con 0,01 el primer keyframe `>= corte` es exactamente el keyframe del segmento).

Vídeo (N=0: omitir `-ss ... -copyts`):

```
ffmpeg -v error -y -ss <T+0.2> -copyts -i F -map 0:v:0 -c copy \
  -f segment -segment_times c1,c2,... -segment_start_number N \
  -segment_format mp4 -segment_format_options movflags=frag_keyframe+empty_moov+default_base_moof \
  DIR/s%d.mp4
```

Audio copy (N=0: omitir `-ss`; `T` = inicio del segmento N en la playlist de audio):

```
ffmpeg -v error -y -ss <T-1> -copyts -i F -map 0:a:0 -c copy -ss <T-0.01> \
  -f hls -hls_segment_type fmp4 -hls_playlist_type vod -hls_time 6 -start_number N \
  -hls_fmp4_init_filename init.mp4 -hls_segment_filename DIR/s%d.m4s DIR/p.m3u8
```

Audio FLAC: igual cambiando `-c copy` por `-c:a flac -compression_level 0 -strict experimental`
(en 4.3 `-strict experimental` es imprescindible para FLAC en MP4).

## Consecuencias para el diseño (arquitectura §3)

1. **Vídeo no puede usar `-f hls -hls_time`**: la regla de corte no es la de la playlist y cambia
   con el punto de arranque. Hay que usar el muxer `segment` con cortes explícitos. Cada
   `s<N>.mp4` es autónomo (ftyp+moov+moof+mdat); Go debe servir `moov` una sola vez como
   `EXT-X-MAP` y los segmentos sin ftyp/moov (no verificado en este spike que el `moov` sea
   idéntico entre reinicios).
2. **`tfdt` hay que reescribirlo en Go** al servir: todos los `tfdt` de cada `moof` (un segmento de
   varios GOP trae varios `moof` por `frag_keyframe`) más el inicio `T` de la playlist
   (en unidades del timescale de la pista). Esto vale para vídeo (cada archivo parte de 0) y audio
   (cada ejecución parte de 0). Sin este parche hls.js no puede alinear segmentos de procesos
   distintos. El parche no se ha implementado ni probado con un reproductor.
3. Audio: la playlist de 6 s debe construirse con la misma regla acumulada de ffmpeg o fijarse a
   la salida de una primera pasada; tras un reinicio un segmento puede diferir en **1 frame AAC**
   (21,3 ms) o FLAC (hasta 24 ms) de la ejecución de referencia. Tolerable para el desfase A/V
   (< 40 ms) pero no es determinismo bit a bit.
4. El `-ss` de vídeo depende del GOP: `T+0,2 s` exige GOP > 0,2 s; con GOP menores habría que
   usar otro método (p. ej. `-ss` de entrada en `T-1` y `-ss` de salida con margen, no probado).

## Limitaciones del spike

- Muestra de 11 s con 5 GOP: no hay 8 segmentos de >= 4 s. Se parametrizó el umbral (1, 2 y 4 s) y se
  reinicia en el primer segmento, uno intermedio y el último (p. ej. N=0, 2, 4 con umbral 1),
  no en N=0, 3 y 7. Audio con segmentos de 2 y 6 s (6 s da solo 2 segmentos).
- Un solo contenedor (MKV) y códecs (H.264 con B-frames, AAC): sin AVI, HEVC/AV1, E-AC3, ni
  cues escasos de archivos reales.
- No se probó reproducción real (hls.js/MSE) ni el parche de `tfdt`.
- No se midió SIGSTOP/SIGCONT ni el coste de CPU/E/S en el servidor de destino.
- Los 40 ms de A/V se miden sobre tiempos de inicio derivados de la duración total (alineando el
  final de la ejecución reiniciada con el de la referencia), no mirando decodificación real.
