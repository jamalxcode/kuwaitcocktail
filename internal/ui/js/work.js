// ---- work in the background, shown the same way everywhere
// A job has a key and, as far as they apply: the tool it came from, the tab it is about, what
// it is doing (say), how far it is (n, in percent; nothing while that is not known), and sign
// if a message stays until it is done.
const jobs = new Map(), ticks = new Map(); // ticks: tab → what became of its last job
// A ring that fills, or turns while nobody knows how far it is. In step with those before it,
// since tabs are drawn anew all the time.
function ring(n) { const r = el('i.ring', { ariaHidden: 'true' }); setRing(r, n); r.style.animationDelay = -(performance.now() % 800) + 'ms'; return r; }
function setRing(r, n) { r.classList.toggle('any', !(n > 0)); r.style.setProperty('--n', Math.min(100, n || 0)); }
function job(key, j, end = '') {
  const was = jobs.get(key); if (!j && !was) return;
  if (j) { jobs.set(key, j); ticks.delete(j.tab); } else jobs.delete(key);
  const tab = (j || was).tab;
  if (!j && tab && end) { const mine = { end }; ticks.set(tab, mine); if (tab === active) setTimeout(() => { if (ticks.get(tab) === mine) { ticks.delete(tab); drawTabs(); } }, 5000); }
  if (j?.sign) { const s = signFor === key && $('#toast span'); if (s) { if (s.textContent !== j.say) { s.textContent = j.say; placeToast(); } } else if (!was) keepToast(key, j.say, j.tool); } else if (!j && signFor === key) untoast();
  const r = j && was && tab === was.tab && document.querySelector(`.tab[data-id="${tab}"] .ring`); if (r) setRing(r, j.n); else if (tab) drawTabs();
  drawJobs();
}
// On its button; if that is not in the bar, on the one that holds the others.
function drawJobs() {
  const on = new Map(); for (const j of jobs.values()) if (j.tool) { const b = j.tool === 'upd' ? $('#upd') : $(`#tools [data-tool="${j.tool}"]`); on.set(b && !b.hidden ? b : $('#moreb'), j); }
  for (const b of document.querySelectorAll('#tools .ib, #upd')) {
    const j = on.get(b), r = b.querySelector('.ring'), name = b.querySelector('span'); b.classList.toggle('work', !!j); b.classList.toggle('calm', j?.tool === 'load'); b.ariaBusy = !!j;
    if (!j) { if (r) { r.remove(); if (name) name.textContent = b.named; } continue; }
    if (!r) { b.append(ring(j.n)); b.named = name?.textContent; } else setRing(r, j.n);
    if (name && j.tool !== 'load') name.textContent = j.n > 0 ? j.n + '%' : b.named; // Downloads keeps its name: it can take hours
  }
}
// What a tab shows of it: a ring, and then a tick until it is looked at.
const tabJob = id => { const j = [...jobs.values()].find(j => j.tab === id), k = ticks.get(id); return j ? ring(j.n) : k ? icon(k.end === 'ok' ? 'ok' : 'no') : null; };
function seenJobs() { for (const [k, j] of [...jobs]) if (j.tab && !tabs.some(t => t.id === j.tab)) jobs.delete(k); for (const k of [...ticks.keys()]) if (!tabs.some(t => t.id === k)) ticks.delete(k); }
function lookedAt(id) { const k = ticks.get(id); if (k) setTimeout(() => { if (ticks.get(id) === k) { ticks.delete(id); drawTabs(); } }, 2500); }
