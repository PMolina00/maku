// maku subtitles: JASSUB (ASS text), libpgs (PGS images) and a custom VobSub renderer, loaded only when a track is picked.
const V = '/assets/vendor/';
const CLAVE = 'maku.subs.idioma';

function etiqueta(s, nombreIdioma) {
  let t = nombreIdioma(s.idioma);
  if (s.titulo) t += ` (${s.titulo})`;
  if (s.formato === 'sup') t += ' · PGS';
  if (s.formato === 'vob') t += ' · VobSub';
  if (s.forzado) t += ` · ${window.mkT('js.browse.forced')}`;
  return t;
}

// Returns the initial track: saved preference, the default one or -1 (no subtitles).
function inicial(subs, idiomaBase) {
  let g = '';
  try { g = localStorage.getItem(CLAVE) || ''; } catch (e) { /* no storage */ }
  if (g === 'off') return -1;
  let i = subs.findIndex((s) => g && s.idioma === g);
  if (i < 0 && g) i = subs.findIndex((s) => idiomaBase(s.idioma) === idiomaBase(g));
  if (i < 0 && !g) i = subs.findIndex((s) => s.defecto);
  return i;
}

export function iniciarSubs({ video, fileID, subs, nombreIdioma, idiomaBase, estado }) {
  const lista = document.getElementById('subs-lista');
  const base = `/subs/${fileID}/`;
  let activo = null; // { destruir() }
  let seq = 0;

  // Panel buttons: "Off" (-1) and one per track.
  const botones = [];
  [[window.mkT('js.browse.subs_off_button'), -1], ...subs.map((s, i) => [etiqueta(s, nombreIdioma), i])].forEach(([texto, i]) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'mk-rp-op';
    b.textContent = texto;
    b.addEventListener('click', () => cambiar(i));
    lista.appendChild(b);
    botones.push([i, b]);
  });
  function marcar(i) { botones.forEach(([k, b]) => b.setAttribute('aria-pressed', String(k === i))); }
  document.getElementById('subs-ctl').hidden = false;

  function quitar() {
    if (activo) { try { activo.destruir(); } catch (e) { /* already released */ } }
    activo = null;
    video.querySelectorAll('track').forEach((t) => t.remove());
  }

  async function ass(s) {
    const { default: JASSUB } = await import(`${V}jassub/jassub.es.js?v=1.8.8`);
    let fuentes = [];
    try {
      const r = await fetch(`${base}fonts.json`);
      if (r.ok) fuentes = (await r.json()).map((f) => `${base}font/${encodeURIComponent(f)}`);
    } catch (e) { /* no attached fonts */ }
    const j = new JASSUB({
      video,
      subUrl: `${base}${s.idx}.ass`,
      workerUrl: `${V}jassub/jassub-worker.js?v=1.8.8`,
      wasmUrl: `${V}jassub/jassub-worker.wasm`,
      modernWasmUrl: `${V}jassub/jassub-worker-modern.wasm`,
      availableFonts: { 'liberation sans': `${V}jassub/default.woff2` },
      fonts: fuentes,
    });
    await new Promise((ok, ko) => {
      j.addEventListener('ready', ok, { once: true });
      j.addEventListener('error', (e) => ko(e.error || new Error('JASSUB')), { once: true });
    });
    return { destruir: () => j.destroy() };
  }

  async function pgs(s) {
    const { PgsRenderer } = await import(`${V}libpgs/libpgs.js?v=0.9.0`);
    const r = new PgsRenderer({ video, subUrl: `${base}${s.idx}.sup`, workerUrl: `${V}libpgs/libpgs.worker.js?v=0.9.0` });
    await r.ready;
    return { destruir: () => r.dispose() };
  }

  // VobSub: PNG images prerendered on the server, overlaid on the video inside #lienzo.
  async function vob(s) {
    const r = await fetch(`${base}${s.idx}.vob.json`);
    if (!r.ok) throw new Error('vob');
    const { ancho, alto, cues } = await r.json();
    const cont = video.parentElement;
    const img = document.createElement('img');
    img.alt = '';
    img.style.cssText = 'position:absolute;display:none;pointer-events:none;z-index:2;';
    cont.appendChild(img);
    let cur = -1;
    let raf = 0;
    function buscar(t) { // last cue with ini <= t that has not ended yet
      let a = 0, b = cues.length - 1, i = -1;
      while (a <= b) {
        const m = (a + b) >> 1;
        if (cues[m].ini <= t) { i = m; a = m + 1; } else b = m - 1;
      }
      return i >= 0 && t < cues[i].fin ? i : -1;
    }
    function actualizar() {
      const i = buscar(video.currentTime);
      if (i !== cur) {
        cur = i;
        if (i >= 0) img.src = `data:image/png;base64,${cues[i].png}`;
        img.style.display = i >= 0 ? 'block' : 'none';
      }
      if (i < 0) return;
      // Visible video area inside the container (object-fit: contain leaves bars).
      const vw = video.videoWidth || ancho, vh = video.videoHeight || alto;
      const k = Math.min(video.clientWidth / vw, video.clientHeight / vh);
      const dw = vw * k, dh = vh * k;
      const ox = video.offsetLeft + video.clientLeft + (video.clientWidth - dw) / 2;
      const oy = video.offsetTop + video.clientTop + (video.clientHeight - dh) / 2;
      const c = cues[i];
      img.style.left = `${ox + (c.x * dw) / ancho}px`;
      img.style.top = `${oy + (c.y * dh) / alto}px`;
      img.style.width = `${(c.w * dw) / ancho}px`;
      img.style.height = `${(c.h * dh) / alto}px`;
    }
    function bucle() {
      actualizar();
      raf = video.paused ? 0 : requestAnimationFrame(bucle);
    }
    function arrancar() { if (!raf) bucle(); }
    const evs = ['timeupdate', 'seeked', 'loadedmetadata', 'resize'];
    evs.forEach((e) => video.addEventListener(e, actualizar));
    video.addEventListener('play', arrancar);
    window.addEventListener('resize', actualizar);
    document.addEventListener('fullscreenchange', actualizar);
    actualizar();
    arrancar();
    return {
      destruir: () => {
        cancelAnimationFrame(raf);
        raf = -1;
        evs.forEach((e) => video.removeEventListener(e, actualizar));
        video.removeEventListener('play', arrancar);
        window.removeEventListener('resize', actualizar);
        document.removeEventListener('fullscreenchange', actualizar);
        img.remove();
      },
    };
  }

  function nativo(s, n) {
    const t = document.createElement('track');
    t.kind = 'subtitles';
    t.label = etiqueta(s, nombreIdioma);
    t.srclang = 'und';
    t.src = `${base}${s.idx}.vtt`;
    video.appendChild(t);
    t.track.mode = 'showing';
    if (n === seq) estado.textContent = window.mkT('js.browse.subs_basic');
  }

  async function elegir(i) {
    const n = ++seq;
    quitar();
    if (i < 0) { estado.textContent = window.mkT('js.browse.subs_off'); return; }
    const s = subs[i];
    estado.textContent = window.mkT('js.browse.subs_loading');
    try {
      const a = await (s.formato === 'sup' ? pgs(s) : s.formato === 'vob' ? vob(s) : ass(s));
      if (n !== seq) { a.destruir(); return; }
      activo = a;
      estado.textContent = window.mkT('js.browse.subs_on', etiqueta(s, nombreIdioma));
    } catch (e) {
      if (n !== seq) return;
      if (s.formato === 'sup' || s.formato === 'vob') estado.textContent = window.mkT('js.browse.subs_failed', s.formato === 'vob' ? 'VobSub' : 'PGS');
      else nativo(s, n);
    }
  }

  function cambiar(i) {
    marcar(i);
    try { localStorage.setItem(CLAVE, i < 0 ? 'off' : subs[i].idioma); } catch (e) { /* ignore */ }
    elegir(i);
  }
  const ini = inicial(subs, idiomaBase);
  marcar(ini);
  if (ini >= 0) elegir(ini);
}
