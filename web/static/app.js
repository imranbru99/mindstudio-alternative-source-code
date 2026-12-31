(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const $$ = (s, r = document) => [...r.querySelectorAll(s)], look = document.getElementById('look');
  let last = null; // the field into which a value is put
  $$('.desk input, .desk textarea').forEach(i => i.addEventListener('focus', () => { last = i; }));
  $$('[data-put]').forEach(b => { b.onclick = () => {
    if (!last || last.type === 'checkbox') return;
    const bare = last.classList.contains('mono'), t = bare ? b.dataset.put : '{' + b.dataset.put + '}';
    last.setRangeText(t, last.selectionStart ?? last.value.length, last.selectionEnd ?? last.value.length, 'end'); last.focus(); last.dispatchEvent(new Event('input', { bubbles: true }));
  }; });
  $$('.mf').forEach(m => { const k = m.querySelector('select'), o = m.querySelector('[data-choice]'), set = () => { o.hidden = k.value !== 'choice'; }; k.addEventListener('change', set); set(); });
  $$('form[data-look]').forEach(f => {
    let timer = 0, turn = 0;
    const draw = async () => {
      const mine = ++turn;
      try { const r = await fetch(f.dataset.look, { method: 'POST', body: new URLSearchParams(new FormData(f)) }); const t = await r.text(); if (r.ok && mine === turn && look) look.innerHTML = t; } catch { /* the next change tries again */ }
    };
    f.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(draw, 300); });
    let changed = false; f.addEventListener('input', () => { changed = true; }); f.addEventListener('submit', () => { changed = false; });
    addEventListener('beforeunload', e => { if (changed) e.preventDefault(); });
  });
})();
