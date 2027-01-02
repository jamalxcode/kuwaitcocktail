// ---- the bar over each of several pages, and the edges between them
// Small drawn signs; the pictures of the larger buttons are too busy at this size.
const SIGNS = { back: 'M10 3 5 8l5 5', re: 'M13 8a5 5 0 1 1-1.500-3.600M13 2v3h-3', x: 'm4 4 8 8M12 4l-8 8', more: 'M3.500 8h.01M8 8h.01M12.500 8h.01', big: 'M9.500 2.500h4v4M6.500 13.500h-4v-4M13.500 2.500 9 7M2.500 13.500 7 9', small: 'M13 7H9V3M3 9h4v4M9 7l4.500-4.500M7 9l-4.500 4.500', window: 'M9 2.500h4.500V7M13.500 2.500 7.500 8.500M11.500 9.500v4h-9v-9h4', fit: 'M2 3v10M14 3v10M4.500 8h7M6.500 6l-2 2 2 2M9.500 6l2 2-2 2', sound: 'M2.500 6.200v3.600H5L8.500 13V3L5 6.200zM11 5.700a3.300 3.300 0 0 1 0 4.600M12.800 3.800a6 6 0 0 1 0 8.400', quiet: 'M2.500 6.200v3.600H5L8.500 13V3L5 6.200zM11 6l3.500 4M14.500 6 11 10', pin: 'M6 2.500h4l-.5 4 2 2.500h-7l2-2.500zM8 9v4.500' };
function sign(n) { const N = 'http://www.w3.org/2000/svg', s = document.createElementNS(N, 'svg'), p = document.createElementNS(N, 'path'); s.setAttribute('viewBox', '0 0 16 16'); p.setAttribute('d', SIGNS[n]); s.append(p); return s; }
const tabOf = id => tabs.find(t => t.id === id) || {};
function paneMenu(t, at) {
  const web = t.url && !t.term, go = (c, o) => () => post(c, { tab: t.id, ...o });
  pop(at, [item(t.fit ? 'ok' : 'view-cols', 'Fit to box', go('paneFit')), item(t.stay ? 'ok' : 'pin', 'Keep in place', go('paneStay')), web && item(t.muted ? 'ok' : 'no', 'Mute', go('paneMute')), el('hr'),
    web && item('re', 'Reload', go('nav', { text: 'reload' })), item('window', 'Open in a new window', go('detach')), item('view-one', bigOn ? 'Back to the layout' : 'Make big', go('paneBig')), !bigOn && edges.length && item('view-grid', 'Make all the same size', go('paneEven')), el('hr'), item('x', 'Close', go('close'))].filter(Boolean), 230);
}
function newBar(id) {
  const b = { at: {} }, btn = (n, title, f, cls = '') => b.at[n] = el('button' + cls, { title, ariaLabel: title, onclick: e => { e.stopPropagation(); f(e.currentTarget); } }, sign(n)), go = (c, o) => () => post(c, { tab: id, ...o });
  b.name = el('span', { dir: 'auto' }); b.fav = el('i.pf');
  b.e = el('div.pbar', { 'data-pane': id, ondblclick: e => { if (!e.target.closest('button')) post('paneBig', { tab: id }); }, oncontextmenu: e => { e.preventDefault(); paneMenu(tabOf(id), spotOf(e)); } },
    btn('back', 'Back', go('nav', { text: 'back' })), btn('re', 'Reload', go('nav', { text: 'reload' })), b.fav, b.name,
    btn('pin', 'Kept in place. Press to let it move', go('paneStay')), btn('sound', 'Mute', go('paneMute')), btn('fit', 'Fit to box: shows the full width of the page', go('paneFit'), '.wide'), btn('more', 'More for this site', e => paneMenu(tabOf(id), spot(e))),
    btn('window', 'Open in a new window', go('detach'), '.roomy'), btn('big', 'Make big', go('paneBig')), btn('x', 'Close', go('close')));
  b.e.onpointerdown = ev => haul(ev, id, b.e); return b;
}
function drawPaneBar(b, t) {
  const k = JSON.stringify([t.url && host(t.url), t.title, t.term, t.shows, t.back, t.stay, t.muted, t.sound, t.fit, t.err, bigOn, Object.keys(pics).length]); if (b.k === k) return; b.k = k;
  const web = !!t.url && !t.term, a = b.at, swap = (n, s, title) => { a[n].replaceChildren(sign(s)); a[n].title = a[n].ariaLabel = title; };
  b.name.textContent = t.title || host(t.url) || 'New tab'; b.name.title = [t.title, t.url].filter(Boolean).join('\n') + '\nDrag to change places. Double-click to make it big';
  b.fav.replaceChildren(t.term ? icon(t.remote ? 'remote' : 'term') : t.shows ? icon('load') : t.url ? fav(t.url) : icon('plus'));
  a.back.hidden = a.re.hidden = !web; a.back.disabled = !t.back && !(t.err && t.url); a.pin.hidden = !t.stay || bigOn; a.fit.hidden = !web; a.fit.classList.toggle('on', !!t.fit);
  a.sound.hidden = !web || !t.sound && !t.muted; swap('sound', t.muted ? 'quiet' : 'sound', t.muted ? 'Turn the sound on' : 'Mute');
  swap('big', bigOn ? 'small' : 'big', bigOn ? 'Back to the layout' : 'Make big');
}
function drawPaneBars(split, put) {
  const box = $('#pbars'), shown = split ? panes : [];
  for (const id of [...paneBars.keys()]) if (!shown.some(p => p.tab === id)) { paneBars.get(id).e.remove(); paneBars.delete(id); }
  for (const p of shown) {
    let b = paneBars.get(p.tab); if (!b) { b = newBar(p.tab); paneBars.set(p.tab, b); box.append(b.e); }
    const t = tabOf(p.tab); drawPaneBar(b, t); put(b.e, p); b.e.style.height = p.bar - 4 + 'px'; b.e.style.setProperty('--c', t.url ? hue(t.url) : 'var(--accent)'); b.e.classList.toggle('on', p.tab === active);
  }
  if (hauling) return; // the edge in hand stays where it is
  box.querySelectorAll('.edge').forEach(e => e.remove());
}
const ENDS = ['pointerup', 'pointercancel', 'pointerdown']; // the last in case letting go was missed
// The gaps between pages, which can be dragged.
function drawEdges(split, left, top, W, H) {
  const box = $('#pbars'), l = split && !bigOn ? edges : [];
  const lay = (e, d) => { const at = Math.round(d.at * (d.down ? H : W)) - 8, a = Math.round(d.from * (d.down ? W : H)), z = Math.round(d.to * (d.down ? W : H)) - 8 - a; Object.assign(e.style, d.down ? { left: left + a + 'px', top: top + at + 'px', width: z + 'px', height: '8px' } : { left: left + at + 'px', top: top + a + 'px', width: '8px', height: z + 'px' }); };
  if (hauling) { for (const e of box.querySelectorAll('.edge')) { const d = l.find(d => d.line === e.d.line && d.item === e.d.item); if (d) lay(e, d); } return; }
  for (const d of l) {
    const e = el('div.edge' + (d.down ? '.down' : ''), { title: 'Drag to change the size. Double-click to make all the same', ondblclick: () => post('paneEven') }); e.d = d; lay(e, d); box.append(e);
    e.onpointerdown = ev => {
      if (ev.button) return; ev.preventDefault(); hauling = true; e.classList.add('held'); let want = null, due = 0, done = false;
      const send = () => { due = 0; if (want !== null) post('paneSize', { value: { Line: d.line, Item: d.item, At: want } }); want = null; };
      const move = m => { want = d.down ? (m.clientY - top + 4) / H : (m.clientX - left + 4) / W; due ||= setTimeout(send, 30); };
      const end = () => { removeEventListener('pointermove', move); done = true; for (const k of ENDS) removeEventListener(k, end); clearTimeout(due); send(); hauling = false; e.classList.remove('held'); setTimeout(layout, 60); };
      addEventListener('pointermove', move); addEventListener('pointerup', end); addEventListener('pointercancel', end); setTimeout(() => done || addEventListener('pointerdown', end));
    };
  }
}
// Dragging a page by its bar onto another one changes their places.
function haul(ev, id, bar) {
  if (ev.button || ev.target.closest('button')) return; let on = false, to = null, done = false;
  const over = m => { const a = area, hit = panes.find(p => { const x = (m.clientX - a.left) / (a.width + 8), y = (m.clientY - a.top) / (a.height + 8); return x >= p.x && x < p.x + p.w && y >= p.y && y < p.y + p.h; }); return hit && hit.tab !== id ? hit.tab : null; };
  const mark = t => { to = t; for (const [k, b] of paneBars) b.e.classList.toggle('to', k === t); };
  const move = m => { if (!on && Math.hypot(m.clientX - ev.clientX, m.clientY - ev.clientY) < 7 || bigOn) return; on = true; bar.classList.add('held'); mark(over(m)); };
  const end = m => { removeEventListener('pointermove', move); done = true; for (const k of ENDS) removeEventListener(k, end); bar.classList.remove('held'); const t = to; mark(null); if (m.type !== 'pointerup') return; if (t) post('paneSwap', { tab: id, id: t }); else if (!on && id !== active) post('activate', { tab: id }); };
  addEventListener('pointermove', move); addEventListener('pointerup', end); addEventListener('pointercancel', end); setTimeout(() => done || addEventListener('pointerdown', end));
}
