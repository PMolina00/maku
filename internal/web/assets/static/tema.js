// Color theme: applies the saved theme before first paint (no flicker) and wires the [data-tema] buttons.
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
  } catch (e) { /* no storage: the default theme stays */ }
  document.addEventListener('click', (ev) => {
    const b = ev.target.closest('[data-tema]');
    if (!b || !TEMAS.includes(b.dataset.tema)) return;
    raiz.dataset.theme = b.dataset.tema;
    try { localStorage.setItem(CLAVE, b.dataset.tema); } catch (e) { /* applies to this visit only */ }
    marcar();
  });
  document.addEventListener('DOMContentLoaded', marcar);
})();
