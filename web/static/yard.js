(() => {
  const live = document.querySelector('[data-state]');
  if (live) {
    let typing = false; document.addEventListener('input', () => typing = true);
    const put = (k, v) => { const e = live.querySelector('[data-n="' + k + '"]'); if (e && v !== undefined) e.textContent = v; };
    const look = async () => {
      try {
        const r = await fetch(live.dataset.state); if (!r.ok) return;
        const d = await r.json();
        if (d.stamp !== live.dataset.stamp && !typing) return location.reload();
        for (const k of ['answers', 'need', 'judged', 'pairs', 'spent']) put(k, d[k]);
        const b = live.querySelector('[data-pct]'); if (b && d.percent !== undefined) b.style.width = d.percent + '%';
      } catch { }
    };
    setInterval(() => { if (!document.hidden) look(); }, 2500);
  }
  document.querySelectorAll('[data-copy]').forEach(b => b.onclick = async () => {
    const e = document.getElementById(b.dataset.copy), old = b.textContent;
    try { await navigator.clipboard.writeText(e.value ?? e.textContent); b.textContent = 'Copied'; }
    catch { const r = document.createRange(); r.selectNodeContents(e); getSelection().removeAllRanges(); getSelection().addRange(r); b.textContent = 'Marked, press Ctrl+C'; }
    setTimeout(() => b.textContent = old, 2000);
  });
  const pick = document.querySelector('.choose');
  if (pick) {
    let sent = false;
    pick.closest('form').addEventListener('submit', e => { if (sent) e.preventDefault(); sent = true; });
    addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    document.addEventListener('keydown', e => {
      if (e.repeat || e.ctrlKey || e.metaKey || e.altKey || /INPUT|TEXTAREA|SELECT/.test(e.target.tagName)) return;
      const b = pick.querySelector('[data-key="' + e.key + '"]'); if (b) { e.preventDefault(); b.click(); }
    });
  }
})();
