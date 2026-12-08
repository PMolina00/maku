// Búsqueda en vivo de /solicitar: resultados mientras se escribe, sin pulsar Enter.
// Solo se inserta el HTML que devuelve el servidor (ya escapado); ante cualquier fallo se navega a /solicitar normal.
(() => {
  const q = document.getElementById('q'), res = document.getElementById('sol-resultados'), aviso = document.getElementById('sol-anuncio');
  if (!q || !res || !aviso) return;
  const ESPERA = 300;
  let espera, ctl;
  const ejecutar = async () => {
    const texto = q.value.trim();
    if (ctl) ctl.abort();
    if (texto.length > 0 && texto.length < 2) return;
    ctl = new AbortController();
    const destino = texto ? '/solicitar?q=' + encodeURIComponent(texto) : '/solicitar';
    const url = texto ? destino + '&parcial=1' : '/solicitar?parcial=1';
    try {
      const r = await fetch(url, { signal: ctl.signal, credentials: 'same-origin' });
      if (r.redirected || !r.ok) throw new Error('sesion');
      res.innerHTML = await r.text();
      history.replaceState(null, '', destino);
      const n = res.querySelectorAll('.mk-sol-res').length;
      aviso.textContent = !texto ? '' : n ? (n === 1 ? 'Encontraste 1 resultado' : 'Encontraste ' + n + ' resultados') : 'No encontraste resultados';
    } catch (e) {
      if (e.name !== 'AbortError') location.href = destino;
    }
  };
  q.addEventListener('input', () => { clearTimeout(espera); espera = setTimeout(ejecutar, ESPERA); });
  q.form.addEventListener('submit', (ev) => {
    clearTimeout(espera);
    const n = q.value.trim().length;
    if (n === 1) return;
    ev.preventDefault();
    ejecutar();
  });
})();
