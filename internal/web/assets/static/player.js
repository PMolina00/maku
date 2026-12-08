// Reproductor de maku: declara capacidades, pide el plan y carga el vídeo (directo, HLS o externo).
const MS = window.ManagedMediaSource || window.MediaSource;

const VIDEO = {
  h264: 'avc1.640028', av1: 'av01.0.08M.08', 'av1-10': 'av01.0.08M.10',
  hevc: 'hvc1.1.6.L120.90', 'hevc-10': 'hvc1.2.4.L120.90', vp9: 'vp09.00.40.08',
};
const AUDIO = {
  aac: ['mp4a.40.2'], opus: ['opus'], flac: ['fLaC', 'flac'],
  mp3: ['mp3'], ac3: ['ac-3'], eac3: ['ec-3'],
};

function soporta(tipo, codec) {
  const mime = `${tipo}/mp4; codecs="${codec}"`;
  // Con MediaSource manda lo que acepte MSE: canPlayType dice que sí a cosas (MP3 en MP4) que
  // luego no se pueden añadir a un SourceBuffer. canPlayType solo vale para HLS nativo.
  if (MS) return MS.isTypeSupported(mime);
  return document.createElement(tipo === 'video' ? 'video' : 'audio').canPlayType(mime) !== '';
}

function capacidades() {
  const video = Object.keys(VIDEO).filter((k) => soporta('video', VIDEO[k]));
  const audio = Object.keys(AUDIO).filter((k) => AUDIO[k].some((c) => soporta('audio', c)));
  return { video, audio };
}

const video = document.getElementById('video');
const estado = document.getElementById('estado');
const externo = document.getElementById('externo');

// Posición guardada desde donde reanudar (el servidor solo la envía si es > 10 s y no está visto).
function posIni() { return Number(video.dataset.pos) || 0; }

function mostrarError(msg, plan) {
  estado.textContent = msg;
  if (plan && plan.externo) mostrarExterno(plan.externo, true);
}

// Muestra el enlace externo como acción secundaria; `destacar` lo resalta (el navegador no puede reproducir).
function mostrarExterno(url, destacar) {
  externo.href = url;
  externo.hidden = false;
  document.getElementById('externo-caja').hidden = false;
  if (destacar) externo.classList.add('destacado');
}

document.getElementById('copiar').addEventListener('click', async () => {
  const abs = new URL(externo.getAttribute('href'), location.href).href;
  try {
    await navigator.clipboard.writeText(abs);
    estado.textContent = 'Enlace copiado';
  } catch (e) {
    const inp = document.getElementById('enlace-ext');
    inp.value = abs;
    inp.hidden = false;
    inp.focus();
    inp.select();
    estado.textContent = 'Copia el enlace manualmente';
  }
});

const IDIOMAS = {
  jpn: 'Japonés', eng: 'Inglés', spa: 'Español', fre: 'Francés', fra: 'Francés', ger: 'Alemán', deu: 'Alemán',
  ita: 'Italiano', por: 'Portugués', kor: 'Coreano', chi: 'Chino', zho: 'Chino', rus: 'Ruso', und: 'Desconocido',
  'es-419': 'Español (Latino)', 'pt-br': 'Portugués (Brasil)',
  es: 'Español', en: 'Inglés', ja: 'Japonés', fr: 'Francés', de: 'Alemán', it: 'Italiano', pt: 'Portugués',
  ko: 'Coreano', zh: 'Chino', ru: 'Ruso',
};
const CLAVE_IDIOMA = 'maku.audio.idioma';

// Las claves de IDIOMAS van en minúsculas; el código se normaliza igual (pt-BR -> pt-br).
function nombreIdioma(c) {
  c = (c || '').toLowerCase().replace('_', '-');
  return IDIOMAS[c] || (c ? c.toUpperCase() : 'Desconocido');
}

// Idioma base para comparar preferencias: es-419 y spa son ambos español.
function idiomaBase(c) {
  c = (c || '').toLowerCase().replace('_', '-').split('-')[0];
  return { es: 'spa', en: 'eng', ja: 'jpn', fr: 'fre', de: 'ger', it: 'ita', pt: 'por', ko: 'kor', zh: 'chi', ru: 'rus' }[c] || c;
}

function etiquetaAudio(a) {
  const canales = { 1: '1.0', 2: '2.0', 6: '5.1', 8: '7.1' }[a.canales] || (a.canales ? String(a.canales) : '');
  const cod = (a.codec || '').toUpperCase();
  let t = nombreIdioma(a.idioma);
  if (a.titulo) t += ` (${a.titulo})`;
  t += ` · ${cod}${canales ? ' ' + canales : ''}`;
  if (a.accion && a.accion !== 'copy') t += ` → ${a.accion.toUpperCase()}`;
  return t;
}

// Selector de pista de audio: solo con HLS y más de una pista. Devuelve el índice inicial.
function prepararAudio(plan) {
  const audios = plan.audios || [];
  let guardado = '';
  try { guardado = localStorage.getItem(CLAVE_IDIOMA) || ''; } catch (e) { /* sin almacenamiento */ }
  let ini = audios.findIndex((a) => guardado && a.idioma === guardado);
  if (ini < 0 && guardado) ini = audios.findIndex((a) => idiomaBase(a.idioma) === idiomaBase(guardado));
  if (ini < 0) ini = Math.max(0, audios.findIndex((a) => a.defecto));
  if (plan.via !== 'hls' || audios.length < 2) return ini;
  const lista = document.getElementById('audio-lista');
  audios.forEach((a, i) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'mk-rp-op';
    b.textContent = etiquetaAudio(a);
    b.setAttribute('aria-pressed', String(i === ini));
    b.addEventListener('click', () => cambiarAudio(i));
    lista.appendChild(b);
  });
  audioActual = ini;
  document.getElementById('audio-ctl').hidden = false;
  return ini;
}

let hls = null; // instancia activa de hls.js (null con HLS nativo)
window.makuHls = () => hls; // para las lecturas técnicas de controles.js
let audioActual = 0; // índice de la pista de audio en uso
let cambiarAudio = () => {}; // lo define cargarHls; lo llaman los botones del panel

// Carga el master de la pista de audio `a` (cada pista tiene su CODECS), desde la posición `t`.
function cargarFuente(plan, a, t) {
  const url = `${plan.url}?a=${a}`;
  if (window.Hls && Hls.isSupported()) {
    hls = new Hls({ enableWorker: true, startPosition: t });
    const h = hls;
    let recuperado = false;
    h.on(Hls.Events.ERROR, (_, data) => {
      if (!data.fatal) return;
      if (data.type === Hls.ErrorTypes.MEDIA_ERROR && !recuperado) {
        recuperado = true;
        h.recoverMediaError();
        return;
      }
      h.destroy();
      mostrarError(`Error de reproducción (${data.type}: ${data.details}).`, plan);
    });
    h.loadSource(url);
    h.attachMedia(video);
  } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
    video.src = url;
    if (t > 0) video.addEventListener('loadedmetadata', () => { video.currentTime = t; }, { once: true });
  } else {
    mostrarError('Este navegador no reproduce HLS.', plan);
    return false;
  }
  return true;
}

function cargarHls(plan, audioIni) {
  const reanudar = posIni();
  // Cambiar de pista = recargar la fuente en la posición actual (el códec cambia entre pistas).
  cambiarAudio = (i) => {
    if (i === audioActual) return;
    audioActual = i;
    document.querySelectorAll('#audio-lista button').forEach((b, k) => b.setAttribute('aria-pressed', String(k === i)));
    const t = video.currentTime;
    const sonaba = !video.paused;
    try { localStorage.setItem(CLAVE_IDIOMA, plan.audios[i].idioma); } catch (e) { /* ignorar */ }
    if (hls) { hls.destroy(); hls = null; }
    if (cargarFuente(plan, i, t) && sonaba) video.play().catch(() => {});
  };
  return cargarFuente(plan, audioIni, reanudar);
}

// --- Versión compatible (vídeo que el navegador no decodifica) ---

function pintarOptim(o) {
  document.getElementById('optim-btn').hidden = true;
  document.getElementById('optim-texto').hidden = o.fase === 'error';
  document.getElementById('optim-prog').hidden = false;
  const barra = document.getElementById('optim-barra');
  const fase = document.getElementById('optim-fase');
  const pct = Math.round(o.porcentaje || 0);
  barra.hidden = false;
  barra.value = pct;
  fase.textContent = o.fase === 'pendiente' ? 'En cola' : `Preparando… ${pct} %`;
}

function sondearOptim(id) {
  const t = setInterval(async () => {
    let o;
    try {
      const r = await fetch(`/api/optimizar/${id}`);
      if (!r.ok) return;
      o = await r.json();
    } catch (e) { return; }
    if (o.fase === 'hecho') { clearInterval(t); location.reload(); return; }
    if (o.fase === 'error') { clearInterval(t); errorOptim(o); return; }
    pintarOptim(o);
  }, 5000);
}

function errorOptim(o) {
  const btn = document.getElementById('optim-btn');
  btn.hidden = false;
  btn.disabled = false;
  document.getElementById('optim-barra').hidden = true;
  document.getElementById('optim-prog').hidden = false;
  document.getElementById('optim-fase').textContent = `No se pudo preparar la versión: ${o.error || 'error desconocido'}`;
}

function ofrecerOptim(id, o) {
  const btn = document.getElementById('optim-btn');
  document.getElementById('optim-caja').hidden = false;
  btn.addEventListener('click', async () => {
    btn.disabled = true;
    try {
      const r = await fetch(`/api/optimizar/${id}`, { method: 'POST' });
      if (!r.ok) throw new Error((await r.text()).trim() || `Error ${r.status}`);
      pintarOptim(await r.json());
      sondearOptim(id);
    } catch (e) {
      errorOptim({ error: e.message });
    }
  });
  if (o.fase === 'pendiente' || o.fase === 'en_curso') { pintarOptim(o); sondearOptim(id); }
  else if (o.fase === 'error') errorOptim(o);
}

async function iniciar() {
  const id = video.dataset.file;
  let resp;
  try {
    resp = await fetch(`/api/play/${id}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(capacidades()),
    });
  } catch (e) {
    mostrarError('No se pudo contactar con el servidor.');
    return;
  }
  if (resp.status === 409) {
    mostrarError('El archivo aún no está preparado; vuelve a intentarlo en unos minutos.');
    return;
  }
  if (!resp.ok) {
    mostrarError((await resp.text()).trim() || `Error ${resp.status}.`);
    return;
  }
  const plan = await resp.json();
  if (plan.externo) {
    mostrarExterno(plan.externo, false);
    if (plan.externo_caduca_h) document.getElementById('caduca-h').textContent = plan.externo_caduca_h;
  }
  if (plan.via === 'externo') {
    mostrarError(`Externo · ${plan.motivo}`, plan);
    if (plan.optim) ofrecerOptim(id, plan.optim);
    return;
  }
  const ok = plan.via === 'hls' ? cargarHls(plan, prepararAudio(plan)) : cargarDirecto(plan);
  if (ok) estado.textContent = `${plan.via === 'hls' ? 'HLS' : 'Directo'} · ${plan.motivo}`;
  if (ok && posIni() > 0) estado.textContent += ` · Reanudando en ${mmss(posIni())}`;
  if (ok && (plan.subs || []).length) {
    try {
      const m = await import(video.dataset.subs);
      m.iniciarSubs({ video, fileID: id, subs: plan.subs, nombreIdioma, idiomaBase, estado });
    } catch (e) {
      estado.textContent += ' · No se pudo cargar el módulo de subtítulos.';
    }
  }
}

// La pantalla completa (sobre #lienzo) y el resto de controles viven en controles.js.

// Fallo del propio elemento (vía directa o HLS nativo): ofrece el reproductor externo.
video.addEventListener('error', () => {
  estado.textContent = 'El navegador no pudo reproducir este archivo.';
  if (externo.getAttribute('href') !== '#') mostrarExterno(externo.href, true);
});

iniciar();

// --- Progreso de reproducción y siguiente episodio ---

function mmss(s) {
  s = Math.floor(s);
  const h = Math.floor(s / 3600);
  const m = String(Math.floor((s % 3600) / 60)).padStart(h ? 2 : 1, '0');
  const ss = String(s % 60).padStart(2, '0');
  return h ? `${h}:${m}:${ss}` : `${m}:${ss}`;
}

// Carga la vía Directo, reanudando en la posición guardada.
function cargarDirecto(plan) {
  const t = posIni();
  video.src = plan.url;
  if (t > 0) video.addEventListener('loadedmetadata', () => { video.currentTime = t; }, { once: true });
  return true;
}

function guardarProgreso() {
  const d = video.duration;
  if (!Number.isFinite(d) || d <= 0 || video.currentTime <= 0) return;
  fetch(`/api/progreso/${video.dataset.file}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ posicion: video.currentTime, duracion: d }),
    keepalive: true,
  }).catch(() => {});
}

let temporizador = null;
video.addEventListener('playing', () => { if (!temporizador) temporizador = setInterval(guardarProgreso, 15000); });
video.addEventListener('pause', () => { clearInterval(temporizador); temporizador = null; guardarProgreso(); });
window.addEventListener('pagehide', guardarProgreso);
video.addEventListener('ended', () => {
  guardarProgreso();
  const sig = video.dataset.siguiente;
  if (sig) {
    const b = document.getElementById('siguiente');
    if (b) b.classList.add('destacado');
    estado.textContent = 'Fin del episodio';
  }
});
