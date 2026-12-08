// Subtítulos de maku: JASSUB (texto ASS), libpgs (imagen PGS) y un motor propio para VobSub, cargados solo al elegir una pista.
const V = '/assets/vendor/';
const CLAVE = 'maku.subs.idioma';

function etiqueta(s, nombreIdioma) {
  let t = nombreIdioma(s.idioma);
  if (s.titulo) t += ` (${s.titulo})`;
  if (s.formato === 'sup') t += ' · PGS';
  if (s.formato === 'vob') t += ' · VobSub';
  if (s.forzado) t += ' · forzado';
  return t;
}

// Devuelve la pista inicial: preferencia guardada, la marcada por defecto o -1 (sin subtítulos).
function inicial(subs, idiomaBase) {
  let g = '';
  try { g = localStorage.getItem(CLAVE) || ''; } catch (e) { /* sin almacenamiento */ }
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

  // Botones del panel: "No" (-1) y una por pista.
  const botones = [];
  [['No', -1], ...subs.map((s, i) => [etiqueta(s, nombreIdioma), i])].forEach(([texto, i]) => {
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
    if (activo) { try { activo.destruir(); } catch (e) { /* ya liberado */ } }
    activo = null;
    video.querySelectorAll('track').forEach((t) => t.remove());
  }

  async function ass(s) {
    const { default: JASSUB } = await import(`${V}jassub/jassub.es.js?v=1.8.8`);
    let fuentes = [];
    try {
      const r = await fetch(`${base}fonts.json`);
      if (r.ok) fuentes = (await r.json()).map((f) => `${base}font/${encodeURIComponent(f)}`);
    } catch (e) { /* sin fuentes adjuntas */ }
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

  // VobSub: imágenes PNG precalculadas en el servidor, superpuestas sobre el vídeo dentro de #lienzo.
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
    function buscar(t) { // último cue con ini <= t que aún no ha terminado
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
      // Área visible del vídeo dentro del contenedor (object-fit: contain deja bandas).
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
    if (n === seq) estado.textContent = 'Subtítulos en modo básico (sin estilos).';
  }

  async function elegir(i) {
    const n = ++seq;
    quitar();
    if (i < 0) { estado.textContent = 'Subtítulos desactivados.'; return; }
    const s = subs[i];
    estado.textContent = 'Cargando subtítulos…';
    try {
      const a = await (s.formato === 'sup' ? pgs(s) : s.formato === 'vob' ? vob(s) : ass(s));
      if (n !== seq) { a.destruir(); return; }
      activo = a;
      estado.textContent = `Subtítulos: ${etiqueta(s, nombreIdioma)}.`;
    } catch (e) {
      if (n !== seq) return;
      if (s.formato === 'sup' || s.formato === 'vob') estado.textContent = `No se pudieron cargar los subtítulos ${s.formato === 'vob' ? 'VobSub' : 'PGS'}.`;
      else nativo(s, n);
    }
  }

  function cambiar(i) {
    marcar(i);
    try { localStorage.setItem(CLAVE, i < 0 ? 'off' : subs[i].idioma); } catch (e) { /* ignorar */ }
    elegir(i);
  }
  const ini = inicial(subs, idiomaBase);
  marcar(ini);
  if (ini >= 0) elegir(ini);
}
