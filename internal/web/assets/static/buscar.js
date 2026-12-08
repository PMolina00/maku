// Búsqueda en vivo (M-49): resultados mientras se escribe en /buscar y panel de sugerencias en la barra.
// Solo se inserta el HTML que devuelve el servidor (ya escapado); ante cualquier fallo se navega a /buscar normal.
(() => {
  const $ = (id) => document.getElementById(id);
  const ESPERA = 150;
  const pedir = (url, senal) => fetch(url, { signal: senal, credentials: 'same-origin' }).then((r) => {
    if (r.redirected || !r.ok) throw new Error('sesion');
    return r.text();
  });
  const ruta = (q, genero, extra) => {
    const p = new URLSearchParams();
    if (q) p.set('q', q);
    if (genero) p.set('genero', genero);
    const base = p.toString();
    const url = '/buscar' + (base ? '?' + base : '');
    return extra ? url + (base ? '&' : '?') + extra : url;
  };

  // Página /buscar: campo grande, chips y cuadrícula.
  const q = $('q'), res = $('resultados');
  if (q && res) {
    const form = q.form, gen = form.elements.genero, borrar = $('q-borrar'), aviso = $('anuncio');
    let espera, ctl;
    const ejecutar = async () => {
      clearTimeout(espera);
      if (ctl) ctl.abort();
      ctl = new AbortController();
      const texto = q.value.trim(), destino = ruta(texto, gen.value);
      try {
        res.innerHTML = await pedir(ruta(texto, gen.value, 'parcial=1'), ctl.signal);
        history.replaceState(null, '', destino);
        const c = res.querySelector('.mk-contador');
        aviso.textContent = c ? c.textContent : '';
      } catch (e) {
        if (e.name !== 'AbortError') location.href = destino;
      }
    };
    const refrescar = () => { borrar.hidden = !q.value; };
    refrescar();
    q.addEventListener('input', () => { refrescar(); clearTimeout(espera); espera = setTimeout(ejecutar, ESPERA); });
    form.addEventListener('submit', (ev) => { ev.preventDefault(); q.blur(); ejecutar(); });
    borrar.addEventListener('click', () => { q.value = ''; refrescar(); q.focus(); ejecutar(); });
    res.addEventListener('click', (ev) => {
      const a = ev.target.closest('a.mk-chip');
      if (!a || ev.button || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
      ev.preventDefault();
      gen.value = new URL(a.href).searchParams.get('genero') || '';
      ejecutar();
    });
  }

  // Barra superior (escritorio): panel flotante tipo combobox.
  const b = $('q-bar'), sug = $('sug');
  if (b && sug) {
    let espera, ctl, sel = -1;
    const opciones = () => [...sug.querySelectorAll('[role=option]:not([aria-disabled])')];
    const cerrar = () => {
      sug.hidden = true; sel = -1;
      b.setAttribute('aria-expanded', 'false');
      b.removeAttribute('aria-activedescendant');
    };
    const marcar = (i) => {
      const o = opciones();
      o.forEach((x, k) => x.setAttribute('aria-selected', String(k === i)));
      sel = i;
      if (i < 0) { b.removeAttribute('aria-activedescendant'); return; }
      b.setAttribute('aria-activedescendant', o[i].id);
      o[i].scrollIntoView({ block: 'nearest' });
    };
    const buscar = async () => {
      if (ctl) ctl.abort();
      const texto = b.value.trim();
      if (!texto) { cerrar(); return; }
      ctl = new AbortController();
      try {
        sug.innerHTML = await pedir(ruta(texto, '', 'sugerir=1'), ctl.signal);
        sel = -1;
        sug.hidden = false;
        b.setAttribute('aria-expanded', 'true');
        b.removeAttribute('aria-activedescendant');
      } catch (e) {
        if (e.name !== 'AbortError') cerrar();
      }
    };
    b.addEventListener('input', () => { clearTimeout(espera); espera = setTimeout(buscar, ESPERA); });
    b.addEventListener('keydown', (ev) => {
      const n = opciones().length;
      if (ev.key === 'Escape') { cerrar(); return; }
      if ((ev.key === 'ArrowDown' || ev.key === 'ArrowUp') && n) {
        ev.preventDefault();
        if (sug.hidden) { sug.hidden = false; b.setAttribute('aria-expanded', 'true'); }
        marcar(ev.key === 'ArrowDown' ? (sel + 1) % n : (sel <= 0 ? n - 1 : sel - 1));
      } else if (ev.key === 'Enter' && sel >= 0 && !sug.hidden) {
        ev.preventDefault();
        location.href = opciones()[sel].href;
      }
    });
    document.addEventListener('click', (ev) => { if (!b.form.contains(ev.target)) cerrar(); });
    document.addEventListener('focusin', (ev) => { if (!b.form.contains(ev.target)) cerrar(); });
  }

  // Atajo "/": enfoca el campo de búsqueda si el foco no está en otro campo.
  document.addEventListener('keydown', (ev) => {
    if (ev.key !== '/' || ev.ctrlKey || ev.metaKey || ev.altKey) return;
    const t = ev.target;
    if (t.closest && t.closest('input, textarea, select, [contenteditable]')) return;
    const campo = q || (b && b.offsetParent ? b : null);
    if (!campo) return;
    ev.preventDefault();
    campo.focus();
  });
})();
