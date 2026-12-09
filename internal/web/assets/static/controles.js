// Custom player controls: play/pause, seek bar, volume, audio and subtitles panel,
// fullscreen, shortcuts and auto-hide. Video loading is handled by player.js.
(() => {
  const $ = (id) => document.getElementById(id);
  const lienzo = $('lienzo');
  const video = $('video');
  const barra = $('barra');
  const panel = $('panel');
  const btnPanel = $('btn-panel');
  const tactil = window.matchMedia('(hover: none)').matches;

  function hms(s) {
    s = Math.max(0, Math.floor(s || 0));
    const h = Math.floor(s / 3600);
    const m = String(Math.floor((s % 3600) / 60)).padStart(h ? 2 : 1, '0');
    return `${h ? h + ':' : ''}${m}:${String(s % 60).padStart(2, '0')}`;
  }
  const dur = () => (Number.isFinite(video.duration) ? video.duration : 0);
  const limitar = (v, a, b) => Math.min(b, Math.max(a, v));
  function saltar(d) { video.currentTime = limitar(video.currentTime + d, 0, dur() || Infinity); }
  function alternar() { if (video.paused) video.play().catch(() => {}); else video.pause(); }

  // --- Status: lamp, loading and play button ---
  let esperando = false;
  function pintarEstado() {
    const cargando = esperando && !video.paused;
    const l = $('lampara');
    l.className = `dp-lamp ${cargando ? 'caution' : video.paused ? 'idle' : ''}`;
    l.textContent = window.mkT(cargando ? 'js.browse.loading' : video.paused ? 'js.browse.paused' : 'js.browse.playing');
    $('carga').hidden = !cargando;
    lienzo.toggleAttribute('data-rep', !video.paused);
    $('btn-play').setAttribute('aria-label', window.mkT(video.paused ? 'js.browse.play' : 'js.browse.pause'));
  }
  ['waiting', 'stalled'].forEach((e) => video.addEventListener(e, () => { esperando = true; pintarEstado(); }));
  ['playing', 'canplay', 'seeked', 'pause', 'play', 'ended'].forEach((e) => video.addEventListener(e, () => {
    if (e !== 'play') esperando = false;
    pintarEstado();
    mostrar();
  }));
  $('btn-play').addEventListener('click', alternar);
  $('btn-atras').addEventListener('click', () => saltar(-10));
  $('btn-adelante').addEventListener('click', () => saltar(10));

  // --- Seek bar (custom slider: pointer and keyboard) ---
  let arrastrando = false;
  let objetivo = 0;
  function pintarTiempo(t) {
    const d = dur();
    const f = d ? limitar(t / d, 0, 1) * 100 : 0;
    $('barra-pos').style.width = `${f}%`;
    $('barra-tirador').style.left = `${f}%`;
    $('t-act').textContent = hms(t);
    $('t-rest').textContent = `-${hms(d - t)}`;
    barra.setAttribute('aria-valuemax', String(Math.floor(d)));
    barra.setAttribute('aria-valuenow', String(Math.floor(t)));
    barra.setAttribute('aria-valuetext', window.mkT('js.browse.time_of', hms(t), hms(d)));
  }
  // End of the buffered range containing the current position (seconds), or 0.
  function finBufer() {
    const b = video.buffered;
    for (let i = 0; i < b.length; i++) {
      if (video.currentTime >= b.start(i) - 0.3 && video.currentTime <= b.end(i)) return b.end(i);
    }
    return 0;
  }
  function pintarBufer() {
    const d = dur();
    const fin = finBufer();
    $('barra-buf').style.width = `${d ? limitar(fin / d, 0, 1) * 100 : 0}%`;
    // Subtle technical readout (desktop only): buffer ahead and, with hls.js, estimated bandwidth.
    const h = window.makuHls && window.makuHls();
    let t = window.mkT('js.browse.buffer', Math.max(0, Math.round(fin - video.currentTime)));
    if (h && Number.isFinite(h.bandwidthEstimate) && h.bandwidthEstimate > 0) {
      t += window.mkT('js.browse.net', (h.bandwidthEstimate / 1e6).toFixed(1));
    }
    $('lect').textContent = t;
  }
  function alAvanzar() {
    if (!arrastrando) pintarTiempo(video.currentTime);
    pintarBufer();
  }
  ['timeupdate', 'loadedmetadata', 'durationchange', 'progress', 'seeked'].forEach((e) => video.addEventListener(e, alAvanzar));

  const tiempoEn = (ev) => {
    const r = barra.getBoundingClientRect();
    return dur() * limitar((ev.clientX - r.left) / r.width, 0, 1);
  };
  barra.addEventListener('pointerdown', (ev) => {
    if (!dur()) return;
    arrastrando = true;
    barra.setPointerCapture(ev.pointerId);
    objetivo = tiempoEn(ev);
    pintarTiempo(objetivo);
  });
  barra.addEventListener('pointermove', (ev) => {
    if (!arrastrando) return;
    objetivo = tiempoEn(ev);
    pintarTiempo(objetivo);
  });
  ['pointerup', 'pointercancel'].forEach((e) => barra.addEventListener(e, (ev) => {
    if (!arrastrando) return;
    arrastrando = false;
    if (e === 'pointerup') video.currentTime = objetivo; // seek on release to avoid bursts of HLS requests
  }));
  barra.addEventListener('keydown', (ev) => {
    const paso = { ArrowLeft: -5, ArrowDown: -5, ArrowRight: 5, ArrowUp: 5 }[ev.key];
    if (paso !== undefined) saltar(paso);
    else if (ev.key === 'Home') video.currentTime = 0;
    else if (ev.key === 'End') video.currentTime = dur();
    else return;
    ev.preventDefault();
    ev.stopPropagation();
  });

  // --- Volume ---
  const vol = $('vol');
  function pintarVolumen() {
    const mudo = video.muted || video.volume === 0;
    vol.value = mudo ? 0 : video.volume;
    lienzo.toggleAttribute('data-mudo', mudo);
    $('btn-mudo').setAttribute('aria-pressed', String(mudo));
  }
  function ajustarVolumen(d) {
    video.muted = false;
    video.volume = limitar(Math.round((video.volume + d) * 20) / 20, 0, 1);
  }
  function silenciar() { video.muted = !video.muted; }
  video.addEventListener('volumechange', pintarVolumen);
  vol.addEventListener('input', () => { video.muted = false; video.volume = Number(vol.value); });
  $('btn-mudo').addEventListener('click', silenciar);

  // --- Speed ---
  $('vel-lista').addEventListener('click', (ev) => {
    const b = ev.target.closest('[data-vel]');
    if (b) video.playbackRate = Number(b.dataset.vel);
  });
  video.addEventListener('ratechange', () => {
    $('vel-lista').querySelectorAll('[data-vel]').forEach((b) => {
      b.setAttribute('aria-pressed', String(Number(b.dataset.vel) === video.playbackRate));
    });
  });

  // --- "Audio and subtitles" panel ---
  function abrirPanel() {
    panel.hidden = false;
    btnPanel.setAttribute('aria-expanded', 'true');
    mostrar();
    panel.focus();
  }
  function cerrarPanel(foco) {
    panel.hidden = true;
    btnPanel.setAttribute('aria-expanded', 'false');
    if (foco) btnPanel.focus();
    mostrar();
  }
  btnPanel.addEventListener('click', () => (panel.hidden ? abrirPanel() : cerrarPanel(true)));

  // --- Fullscreen (on #lienzo, so subtitles and controls stay visible) ---
  function pantallaCompleta() {
    if (document.fullscreenElement || document.webkitFullscreenElement) {
      (document.exitFullscreen || document.webkitExitFullscreen).call(document);
    } else if (lienzo.requestFullscreen) {
      lienzo.requestFullscreen().catch(() => {});
    } else if (lienzo.webkitRequestFullscreen) {
      lienzo.webkitRequestFullscreen();
    } else if (video.webkitEnterFullscreen) {
      // iOS Safari (iPhone) cannot fullscreen a div, only the <video> with its native controls.
      video.webkitEnterFullscreen();
    }
  }
  $('pantalla').addEventListener('click', pantallaCompleta);
  document.addEventListener('fullscreenchange', () => {
    $('pantalla').setAttribute('aria-pressed', String(!!document.fullscreenElement));
  });

  // --- Auto-hide of the controls and cursor ---
  let temporizador = 0;
  function mostrar() {
    lienzo.classList.remove('ocultos');
    clearTimeout(temporizador);
    if (!video.paused && panel.hidden) temporizador = setTimeout(() => esconder(false), 3000);
  }
  function esconder(forzar) {
    if (video.paused || !panel.hidden) return;
    // With a mouse, keep them while the pointer is over the controls (on touch, :hover sticks).
    if (!forzar && !tactil && lienzo.querySelector('.mk-rp-top:hover, .mk-rp-bot:hover')) return;
    lienzo.classList.add('ocultos');
  }
  let estabaOculto = false;
  lienzo.addEventListener('pointerdown', () => { estabaOculto = lienzo.classList.contains('ocultos'); mostrar(); });
  lienzo.addEventListener('pointermove', mostrar);
  lienzo.addEventListener('keydown', mostrar);

  // Click on the video: play/pause with a mouse; on touch, the first tap only shows the controls.
  lienzo.addEventListener('click', (ev) => {
    if (ev.target.closest('.mk-rp-top, .mk-rp-bot, .mk-rp-optim')) return;
    if (!panel.hidden) { cerrarPanel(false); return; }
    if (ev.pointerType === 'touch' || (tactil && ev.pointerType !== 'mouse')) {
      if (!estabaOculto && !video.paused) esconder(true);
      return;
    }
    alternar();
  });
  lienzo.addEventListener('dblclick', (ev) => {
    if (!ev.target.closest('.mk-rp-top, .mk-rp-bot, .mk-rp-optim')) pantallaCompleta();
  });

  // --- Keyboard shortcuts (ignored while a field has focus; the seek bar stops its own arrow keys) ---
  document.addEventListener('keydown', (ev) => {
    if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
    const t = ev.target;
    if (t.closest && t.closest('input, textarea, select, [contenteditable]')) return;
    if (ev.key === 'Escape') {
      if (!panel.hidden) { cerrarPanel(true); ev.preventDefault(); }
      return;
    }
    const enBoton = t.closest && t.closest('button, a'); // the browser already activates a focused button on Space
    const k = ev.key.length === 1 ? ev.key.toLowerCase() : ev.key;
    if (k === ' ') { if (enBoton) return; alternar(); }
    else if (k === 'k') alternar();
    else if (k === 'ArrowLeft') saltar(-10);
    else if (k === 'ArrowRight') saltar(10);
    else if (k === 'ArrowUp') ajustarVolumen(0.05);
    else if (k === 'ArrowDown') ajustarVolumen(-0.05);
    else if (k === 'm') silenciar();
    else if (k === 'f') pantallaCompleta();
    else return;
    ev.preventDefault();
    mostrar();
  });

  pintarEstado();
  pintarVolumen();
  pintarTiempo(0);
})();
