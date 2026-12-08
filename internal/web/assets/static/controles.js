// Controles propios del reproductor: play/pausa, barra de tiempo, volumen, panel de audio y subtítulos,
// pantalla completa, atajos y ocultado automático. No toca la carga del vídeo (eso es player.js).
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

  // --- Estado: lámpara, carga y botón play ---
  let esperando = false;
  function pintarEstado() {
    const cargando = esperando && !video.paused;
    const l = $('lampara');
    l.className = `dp-lamp ${cargando ? 'caution' : video.paused ? 'idle' : ''}`;
    l.textContent = cargando ? 'Cargando' : video.paused ? 'En pausa' : 'Reproduciendo';
    $('carga').hidden = !cargando;
    lienzo.toggleAttribute('data-rep', !video.paused);
    $('btn-play').setAttribute('aria-label', video.paused ? 'Reproducir' : 'Pausar');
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

  // --- Barra de tiempo (slider propio: puntero y teclado) ---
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
    barra.setAttribute('aria-valuetext', `${hms(t)} de ${hms(d)}`);
  }
  // Fin del búfer contiguo a la posición actual (segundos), o 0.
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
    // Lectura técnica discreta (solo escritorio): búfer por delante y, con hls.js, ancho de banda estimado.
    const h = window.makuHls && window.makuHls();
    let t = `Búfer ${Math.max(0, Math.round(fin - video.currentTime))} s`;
    if (h && Number.isFinite(h.bandwidthEstimate) && h.bandwidthEstimate > 0) {
      t += ` · Red ${(h.bandwidthEstimate / 1e6).toFixed(1)} Mb/s`;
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
    if (e === 'pointerup') video.currentTime = objetivo; // se busca al soltar: evita ráfagas de peticiones HLS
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

  // --- Volumen ---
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

  // --- Velocidad ---
  $('vel-lista').addEventListener('click', (ev) => {
    const b = ev.target.closest('[data-vel]');
    if (b) video.playbackRate = Number(b.dataset.vel);
  });
  video.addEventListener('ratechange', () => {
    $('vel-lista').querySelectorAll('[data-vel]').forEach((b) => {
      b.setAttribute('aria-pressed', String(Number(b.dataset.vel) === video.playbackRate));
    });
  });

  // --- Panel "Audio y subtítulos" ---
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

  // --- Pantalla completa (sobre #lienzo, para que subtítulos y controles se vean) ---
  function pantallaCompleta() {
    if (document.fullscreenElement || document.webkitFullscreenElement) {
      (document.exitFullscreen || document.webkitExitFullscreen).call(document);
    } else if (lienzo.requestFullscreen) {
      lienzo.requestFullscreen().catch(() => {});
    } else if (lienzo.webkitRequestFullscreen) {
      lienzo.webkitRequestFullscreen();
    } else if (video.webkitEnterFullscreen) {
      // iOS Safari (iPhone) no permite pantalla completa de un div: solo del <video>, con sus controles nativos.
      video.webkitEnterFullscreen();
    }
  }
  $('pantalla').addEventListener('click', pantallaCompleta);
  document.addEventListener('fullscreenchange', () => {
    $('pantalla').setAttribute('aria-pressed', String(!!document.fullscreenElement));
  });

  // --- Ocultado automático de los controles y del cursor ---
  let temporizador = 0;
  function mostrar() {
    lienzo.classList.remove('ocultos');
    clearTimeout(temporizador);
    if (!video.paused && panel.hidden) temporizador = setTimeout(() => esconder(false), 3000);
  }
  function esconder(forzar) {
    if (video.paused || !panel.hidden) return;
    // Con ratón, no se esconden mientras el puntero está sobre los controles (en táctil :hover se queda pegado).
    if (!forzar && !tactil && lienzo.querySelector('.mk-rp-top:hover, .mk-rp-bot:hover')) return;
    lienzo.classList.add('ocultos');
  }
  let estabaOculto = false;
  lienzo.addEventListener('pointerdown', () => { estabaOculto = lienzo.classList.contains('ocultos'); mostrar(); });
  lienzo.addEventListener('pointermove', mostrar);
  lienzo.addEventListener('keydown', mostrar);

  // Clic en el vídeo: play/pausa con ratón; con el dedo, el primer toque solo muestra los controles.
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

  // --- Atajos de teclado (no actúan si el foco está en un campo; la barra de tiempo frena sus propias flechas) ---
  document.addEventListener('keydown', (ev) => {
    if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
    const t = ev.target;
    if (t.closest && t.closest('input, textarea, select, [contenteditable]')) return;
    if (ev.key === 'Escape') {
      if (!panel.hidden) { cerrarPanel(true); ev.preventDefault(); }
      return;
    }
    const enBoton = t.closest && t.closest('button, a'); // Espacio sobre un botón ya lo activa el navegador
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
