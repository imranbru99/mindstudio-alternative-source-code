// Visitor pages are plain forms and work without this script. It waits for steps, copies, prints and moves the focus.
(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-copy]').forEach(b => { b.onclick = async () => {
    const i = document.getElementById(b.dataset.copy);
    try { await navigator.clipboard.writeText(i.value); } catch { i.classList.remove('hide'); i.select(); document.execCommand('copy'); if (i.tagName === 'TEXTAREA') i.classList.add('hide'); }
    b.textContent = b.dataset.done;
  }; });
  $$('[data-print]').forEach(b => { b.onclick = () => print(); });
  $$('form').forEach(f => f.addEventListener('submit', () => setTimeout(() => $$('button', f).forEach(b => { b.disabled = true; }))));
  addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
  const wrong = $('.wrong input, .wrong textarea') || (document.referrer.startsWith(location.origin) && $('#focus'));
  if (wrong) wrong.focus();
  const busy = $('[data-busy]');
  if (busy) { let n = 0; const look = async () => {
    try { const r = await fetch(busy.dataset.busy, { cache: 'no-store' }); if (r.status === 404 || !(await r.json()).busy) return location.reload(); } catch { /* the next look may work */ }
    setTimeout(look, Math.min(5000, 700 + 300 * n++));
  }; setTimeout(look, 600); }
})();
