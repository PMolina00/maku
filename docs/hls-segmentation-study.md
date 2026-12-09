# HLS fMP4 segment determinism with `-c copy` and A/V sync

A study done before designing the streaming layer; its results take precedence over the ffmpeg
command lines in `internal/session`. The experiment code is not part of the published copy.
Measured with **ffmpeg/ffprobe n4.3.1** (Ubuntu 24.04 snap) on `testmedia.MKVGOP` (11 s, H.264 25 fps
with B-frames + 48 kHz AAC, keyframes forced at 0 / 2.4 / 3.6 / 7.2 / 9.0 s).

> **Risk:** the cut rules of `-hls_time`, where `-ss` lands, and the `tfdt` reset are muxer behaviours
> that have changed between ffmpeg versions. The `internal/session` tests cover what maku uses: they
> pass with ffmpeg 6.1; they still need to be repeated with 7.x (see the limitations section of the README).

## Summary

| Question | Result |
|---|---|
| Does the keyframe index (`ffprobe packet=pts_time,flags`) give the expected playlist | Yes. Actual keyframes: 0 / 2.421 / 3.621 / 7.221 / 9.021 (+21 ms over the forced values: MKV timestamp offset, < 1 frame) |
| Does `-f hls -hls_time` cut where the "GOPs up to >= threshold" plan says | **No.** It cuts at the first keyframe with `pts >= n*hls_time` (cumulative target). With a 4 s threshold: 3 segments (0 / 7.221 / 9.021) instead of 2 |
| Does `-f hls` restarted at segment N reproduce the cuts of a run from 0 | **No**, unless every GOP is its own segment. With `-hls_time 2` and N=2 it yields 1 of 2 segments; with 4 s and N=1, 1 of 2. Cuts are evaluated relative to the start |
| `tfdt` after a restart | **Always starts at 0** (also with `-copyts` and `-output_ts_offset`); `tfdt` is not absolute |
| Input `-ss` on MKV video | Lands on the last keyframe with `pts <= ss - ~0.16 s` (measured: with `ss` = keyframe+0.12 s it falls in the previous GOP; with +0.2 s it is right). An output `-ss` discards the keyframe and starts at the next one |
| Input `-ss` on MKV audio | **Imprecise**: falls on the previous video cue (up to 3.4 s earlier). Output `-ss` is exact (error <= 1 AAC frame) |
| **Video: winning approach** | `-f segment` with explicit `-segment_times`: 0 extra/missing segments and 21 ms duration deviation (< 1 frame) from the start and at N = first / middle / last, with thresholds 1, 2 and 4 s |
| **Audio: winning approach** | `-f hls` with exact output `-ss`, copy and FLAC |
| A/V offset after restarting video and audio at the same keyframe | copy: audio starts **11 ms** after the keyframe (first AAC frame >= T-10 ms); against its own reference 0.3-0.5 ms. FLAC: -9.7 / -10 ms. All < 40 ms |
| Plan B (one ffmpeg per segment) | Works: duration within 21 ms (needs margin in `-t`), `tfdt`=0. More expensive (one process per segment); not needed |

## Winning command lines

`T` = start (s) of segment N in the expected playlist (`Segmentar(kf, total, threshold)`, rule
"GOPs up to >= threshold"); `c1,c2...` = starts of the segments after N **minus 0.01 s** (with 0.01
the first keyframe `>= cut` is exactly the segment's keyframe).

Video (N=0: omit `-ss ... -copyts`):

```
ffmpeg -v error -y -ss <T+0.2> -copyts -i F -map 0:v:0 -c copy \
  -f segment -segment_times c1,c2,... -segment_start_number N \
  -segment_format mp4 -segment_format_options movflags=frag_keyframe+empty_moov+default_base_moof \
  DIR/s%d.mp4
```

Audio copy (N=0: omit `-ss`; `T` = start of segment N in the audio playlist):

```
ffmpeg -v error -y -ss <T-1> -copyts -i F -map 0:a:0 -c copy -ss <T-0.01> \
  -f hls -hls_segment_type fmp4 -hls_playlist_type vod -hls_time 6 -start_number N \
  -hls_fmp4_init_filename init.mp4 -hls_segment_filename DIR/s%d.m4s DIR/p.m3u8
```

Audio FLAC: the same, replacing `-c copy` with `-c:a flac -compression_level 0 -strict experimental`
(in 4.3 `-strict experimental` is required for FLAC in MP4).

## Consequences for the design (architecture §3, `docs/architecture.md`)

1. **Video cannot use `-f hls -hls_time`**: its cut rule is not the playlist's and changes with the
   starting point. The `segment` muxer with explicit cuts must be used. Each `s<N>.mp4` is
   self-contained (ftyp+moov+moof+mdat); Go must serve `moov` once as `EXT-X-MAP` and the segments
   without ftyp/moov (this study did not verify that `moov` is identical across restarts).
2. **`tfdt` must be rewritten in Go** when serving: every `tfdt` of each `moof` (a multi-GOP segment
   carries several `moof` because of `frag_keyframe`) plus the playlist start `T` (in the track's
   timescale units). This applies to video (each file starts at 0) and audio (each run starts at 0).
   Without this patch hls.js cannot align segments from different processes. The patch was not
   implemented or tested with a player in this study.
3. Audio: the 6 s playlist must be built with the same cumulative rule as ffmpeg or fixed to the
   output of a first pass; after a restart a segment may differ by **1 AAC frame** (21.3 ms) or FLAC
   (up to 24 ms) from the reference run. Tolerable for A/V offset (< 40 ms) but it is not bit-for-bit
   determinism.
4. Video `-ss` depends on the GOP: `T+0.2 s` requires a GOP > 0.2 s; with smaller GOPs another method
   would be needed (e.g. input `-ss` at `T-1` and output `-ss` with margin, not tested).

## Limitations of the study

- An 11 s sample with 5 GOPs: there are no 8 segments of >= 4 s. The threshold was parametrized (1, 2
  and 4 s) and restarts were done at the first, a middle and the last segment (e.g. N=0, 2, 4 with
  threshold 1), not at N=0, 3 and 7. Audio with 2 s and 6 s segments (6 s gives only 2 segments).
- A single container (MKV) and codecs (H.264 with B-frames, AAC): no AVI, HEVC/AV1, E-AC3, nor the
  sparse cues of real files.
- Real playback (hls.js/MSE) and the `tfdt` patch were not tested.
- SIGSTOP/SIGCONT and the CPU/I/O cost on the target server were not measured.
- The 40 ms A/V figures are measured on start times derived from the total duration (aligning the end
  of the restarted run with the reference's), not by looking at real decoding.
