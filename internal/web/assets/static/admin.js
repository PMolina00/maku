// Actualiza en vivo el panel de /admin cada 5 s con GET /api/admin/estado.
(() => {
  const barra = document.querySelector('progress[data-k="hechos"]');
  const lampara = document.querySelector('[data-lampara]');
  const lista = document.querySelector('[data-sesiones]');
  const vacio = document.querySelector('[data-sin-sesiones]');
  function medidores(ms) {
    document.querySelectorAll('[data-med]').forEach((el) => {
      const m = ms && ms[el.dataset.med];
      if (!m) return;
      el.querySelector('[data-lectura]').textContent = m.lectura;
      el.classList.toggle('caution', m.precaucion);
      el.querySelector('[data-lectura]').classList.toggle('dp-caution', m.precaucion);
      const seg = el.querySelector('[data-seg]');
      if (!seg) return;
      seg.classList.toggle('caution', m.precaucion);
      seg.querySelectorAll('i').forEach((i, n, todos) => i.classList.toggle('on', n * 100 < Math.max(m.pct, 0) * todos.length));
    });
  }
  function sesiones(ss) {
    if (!lista) return;
    lista.replaceChildren(...(ss || []).map((s) => {
      const li = document.createElement('li');
      li.className = 'mk-ses';
      [['mk-ses-nombre', s.Archivo], ['dp-chip signal', s.Via], ['dp-label dp-dim', s.Desde]].forEach(([c, t]) => {
        const sp = document.createElement('span');
        sp.className = c;
        sp.textContent = t;
        li.append(sp);
      });
      return li;
    }));
    if (vacio) vacio.hidden = !!(ss && ss.length);
  }
  async function refrescar() {
    try {
      const r = await fetch('/api/admin/estado', { headers: { Accept: 'application/json' } });
      if (!r.ok) return;
      const j = await r.json();
      document.querySelectorAll('[data-k]').forEach((el) => {
        if (el !== barra && j[el.dataset.k] !== undefined) el.textContent = j[el.dataset.k];
      });
      if (barra) {
        if (j.total > 0) { barra.max = j.total; barra.value = j.hechos; } else { barra.removeAttribute('value'); }
      }
      if (lampara) { lampara.className = 'dp-lamp ' + j.lampara; lampara.textContent = j.lampara_texto; }
      medidores(j.medidores);
      sesiones(j.sesiones);
    } catch (e) { /* sin red: se reintenta en el siguiente ciclo */ }
  }
  setInterval(refrescar, 5000);
})();
