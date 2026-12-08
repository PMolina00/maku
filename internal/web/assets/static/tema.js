// Tema de color: aplica el guardado antes de pintar (sin parpadeo) y engancha los botones [data-tema].
(() => {
  const TEMAS = ['sec9', 'neotokyo', 'wired', 'bebop', 'valkyrie'];
  const CLAVE = 'maku-tema';
  const raiz = document.documentElement;
  const marcar = () => document.querySelectorAll('[data-tema]').forEach((b) => {
    b.setAttribute('aria-pressed', String(b.dataset.tema === raiz.dataset.theme));
  });
  try {
    const t = localStorage.getItem(CLAVE);
    if (TEMAS.includes(t)) raiz.dataset.theme = t;
  } catch (e) { /* sin almacenamiento: queda el tema por defecto */ }
  document.addEventListener('click', (ev) => {
    const b = ev.target.closest('[data-tema]');
    if (!b || !TEMAS.includes(b.dataset.tema)) return;
    raiz.dataset.theme = b.dataset.tema;
    try { localStorage.setItem(CLAVE, b.dataset.tema); } catch (e) { /* se aplica solo en esta visita */ }
    marcar();
  });
  document.addEventListener('DOMContentLoaded', marcar);
})();
