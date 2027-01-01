// ---- video and sound
const clock = s => { s = Math.round(s); const h = s / 3600 | 0, m = (s / 60 | 0) % 60; return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s % 60).padStart(2, '0'); };
function openMedia() { if (wasPop === 'media') return closeMenu(); post('media'); }
function drawMedia(d) {
  const at = ($('#filmb').offsetParent ? $('#filmb') : $('#star')).getBoundingClientRect(), go = (c, v) => () => { closeMenu(); post(c, v); };
  const NOTE = { locked: 'Protected by the site. It can’t be saved.', live: 'Live. It can be recorded.', played: 'Saved as it plays: the page reloads, and you let it run.' };
  const rec = v => () => { used('record'); go('record', v)(); };
  const two = (a, b) => el('div.acts', {}, a, b), one = c => el('div.clip', {}, el('b', { dir: 'auto' }, c.title || c.host), el('small', {}, [c.sound ? 'Sound' : 'Video', c.secs && clock(c.secs), c.high && c.high + 'p', c.host].filter(Boolean).join(' · ')), NOTE[c.kind] && el('small', {}, NOTE[c.kind]),
    c.kind === 'locked' || c.kind === 'live' ? null : two(c.sound ? null : el('button.btn.pri', { disabled: d.busy && c.kind === 'played', onclick: go('mediaSave', { id: c.id }) }, 'Save video'), el('button.btn', { disabled: d.busy && c.kind === 'played', onclick: go('mediaSave', { id: c.id, on: true }) }, 'Save sound')));
  const pic = p => el('div.clip', {}, el('b', { dir: 'auto' }, p.title || p.host), el('small', {}, [p.w && p.h ? `${p.w} × ${p.h} on the page` : '', p.host].filter(Boolean).join(' · ')), el('div.acts', {}, el('button.btn', { onclick: go('pictureSave', { id: p.id }) }, 'Save full size'))), pics = d.pictures || [];
  const seen = d.list.some(c => !c.sound);
  pop(at, [...(d.list.length ? d.list.map(one) : [el('p.note', {}, 'No video or sound was found on this page yet. Start playing it, then look again.')]), ...pics.slice(0, 5).map(pic),
    !met('record') && !d.list.some(c => c.kind === 'live') ? el('button', { onclick: () => { used('record'); drawMedia(d); } }, icon('film'), el('span', {}, 'Record instead')) : el('div.clip', {}, el('b', {}, 'Record while it plays'), el('small', {}, 'Films this tab and the sound of this browser, as you see and hear it. Press Stop when you have enough.'),
      el('div.acts', {}, seen ? el('button.btn.pri', { onclick: rec({ id: 1 }) }, 'Only the video') : null, el('button.btn' + (seen ? '' : '.pri'), { onclick: rec({}) }, 'Whole page'), el('button.btn', { onclick: rec({ on: true }) }, 'Only sound')))], 340, 'media');
}
{ const [a, c] = $('#capt').querySelectorAll('button'); a.onclick = () => post('mediaEnd', { on: true }); c.onclick = () => post('mediaEnd'); $('#recb button').onclick = () => { $('#recb button').disabled = true; post('recordStop'); };
  $('#caution button').onclick = () => { $('#caution').hidden = true; layout(); }; }
{ const t = $('#torr'), [go, no] = t.querySelectorAll('button'), end = c => () => { t.hidden = true; layout(); post(c); }; go.onclick = end('torrentGo'); no.onclick = end('torrentNo'); }
let recAt = 0, recTick = 0;
$('#star').onclick = () => $('#bm').hidden ? openMenu() : closeMenu();
$('#aside').onclick = () => toggleSide(); $('#gear').onclick = () => show('settings');
$('#addr').onsubmit = e => { e.preventDefault(); const v = $('#url').value; $('#url').blur(); closePanels(); post('go', { text: v, on: true }); post('nav', { text: 'focus' }); };
$('#url').onfocus = () => { $('#url').value = cur().url; setTimeout(() => $('#url').select()); };
$('#url').onblur = () => { closeSug(); drawBar(); };
// Suggestions come from bookmarks and open tabs only; nothing is looked up.
let sug = [], at = -1;
function closeSug() { if ($('#sug').hidden) return; $('#sug').hidden = true; sug = []; at = -1; post('popover', { value: {} }); }
function suggest() {
  hush();
  const q = $('#url').value.trim().toLowerCase().split(/\s+/).filter(Boolean), seen = new Set(), bare = u => u.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');
  sug = []; at = -1;
  const add = (o, text) => { const k = bare(o.url); if (sug.length < 7 && !seen.has(k) && q.every(w => text.includes(w))) { seen.add(k); sug.push(o); } };
  if (q.length) {
    for (const b of book.items) if (bare(b.url).startsWith(q[0])) add({ url: b.url, title: b.title }, (b.title + ' ' + bare(b.url)).toLowerCase());
    for (const t of tabs) if (t.id !== active && t.url) add({ url: t.url, title: t.title || host(t.url), tab: t.id }, (t.title + ' ' + bare(t.url)).toLowerCase());
    for (const b of book.items) add({ url: b.url, title: b.title }, (b.title + ' ' + bare(b.url)).toLowerCase());
  }
  if (!sug.length) return closeSug();
  $('#sug').hidden = false; drawSug();
}
function drawSug() {
  const m = $('#sug'), p = $('#rim').getBoundingClientRect(), b = $('#addr').getBoundingClientRect();
  m.replaceChildren(...sug.map((s, i) => el('button' + (i === at ? '.on' : ''), { role: 'option', tabIndex: -1, 'aria-selected': i === at, onpointerdown: e => { e.preventDefault(); take(s); } }, fav(s.url), el('span', { dir: 'auto' }, s.title), el('small', {}, s.tab ? 'Open tab' : host(s.url)))));
  const x = Math.max(6, b.left - p.left), w = Math.min(b.width, p.width - x - 6);
  Object.assign(m.style, { left: p.left + x + 'px', top: p.top + 5 + 'px', width: w + 'px' });
  post('popover', { value: { X: x, Y: 5, W: w, H: m.offsetHeight } });
}
function take(s) { closeSug(); $('#url').blur(); closePanels(); if (s.tab) post('activate', { tab: s.tab }); else { post('go', { text: s.url }); post('nav', { text: 'focus' }); } }
$('#url').oninput = suggest;
$('#url').onkeydown = e => {
  if (e.key === 'Escape') { if ($('#sug').hidden) $('#url').blur(); else closeSug(); }
  else if (sug.length && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) { e.preventDefault(); at = (at + (e.key === 'ArrowDown' ? 1 : sug.length + (at < 0 ? 0 : -1))) % sug.length; drawSug(); }
  else if (e.key === 'Enter' && sug[at]) { e.preventDefault(); take(sug[at]); }
};
