// ---- video and sound
const clock = s => { s = Math.round(s); const h = s / 3600 | 0, m = (s / 60 | 0) % 60; return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s % 60).padStart(2, '0'); };
function openMedia() { if (wasPop === 'media') return closeMenu(); post('media'); }
function drawMedia(d) {
  const at = spot($('#filmb').offsetParent ? $('#filmb') : $('#star')), go = (c, v) => () => { closeMenu(); post(c, v); };
  const NOTE = { locked: 'Protected by the site. It can’t be saved.', live: 'Live. It can be recorded.', played: 'Saved as it plays: the page starts over and runs through without sound.' };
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
function closeSug() { if ($('#sug').hidden) return; $('#sug').hidden = true; sug = []; at = -1; sink(); }
function suggestFor(text, most = 7) {
  const q = text.trim().toLowerCase().split(/\s+/).filter(Boolean), seen = new Set(), out = [], bare = u => u.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');
  const add = (o, text) => { const k = bare(o.url); if (out.length < most && !seen.has(k) && q.every(w => text.includes(w))) { seen.add(k); out.push(o); } };
  if (q.length) {
    for (const b of book.items) if (bare(b.url).startsWith(q[0])) add({ url: b.url, title: b.title }, (b.title + ' ' + bare(b.url)).toLowerCase());
    for (const t of tabs) if (t.id !== active && t.url) add({ url: t.url, title: t.title || host(t.url), tab: t.id }, (t.title + ' ' + bare(t.url)).toLowerCase());
    for (const b of book.items) add({ url: b.url, title: b.title }, (b.title + ' ' + bare(b.url)).toLowerCase());
  }
  return out;
}
let sugIn = null; // the bar they hang from
function showSug(l, bar, first = -1) { hush(); sug = l; at = first; sugIn = bar; if (!l.length) return closeSug(); $('#sug').hidden = false; drawSug(); }
const suggest = () => showSug(suggestFor($('#url').value), $('#addr'));
function drawSug() {
  const m = $('#sug'), b = sugIn.getBoundingClientRect();
  m.replaceChildren(...sug.map((s, i) => el('button' + (i === at ? '.on' : ''), { role: 'option', tabIndex: -1, 'aria-selected': i === at, onpointerdown: e => { e.preventDefault(); if (e.button !== 2) take(s, e); } }, s.run ? icon(s.icon) : fav(s.url), el('span', { dir: 'auto' }, s.title), el('small', {}, s.run ? (i === at ? '↩' : '') : s.tab ? 'Open tab' : host(s.url)))));
  m.style.width = b.width + 'px'; lift(m, { x: b.left, y: b.bottom + 5, w: b.width, h: m.offsetHeight, side: '', tail: 0 });
}
function take(s, e) { closeSug(); if (beside(e) && s.url && !s.tab) { $('#url').blur(); $('#hform input').value = ''; return goTo(s, e); } if (s.run) return s.run(); $('#url').blur(); $('#hform input').value = ''; closePanels(); if (s.tab) post('activate', { tab: s.tab }); else { post('go', { text: s.url }); post('nav', { text: 'focus' }); } }
$('#url').oninput = suggest;
const sugKey = e => {
  const i = e.target;
  if (e.key === 'Escape') { if ($('#sug').hidden) i.blur(); else closeSug(); }
  else if (sug.length && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) { e.preventDefault(); at = (at + (e.key === 'ArrowDown' ? 1 : sug.length + (at < 0 ? 0 : -1))) % sug.length; drawSug(); }
  else if (e.key === 'Enter' && !e.isComposing && sug[at]) { e.preventDefault(); take(sug[at], e); }
  else if (e.key === 'Enter' && e.metaKey && !e.isComposing && i.value.trim()) { e.preventDefault(); const t = i.value; closeSug(); i.blur(); goTo({ url: t }, e); }
};
$('#url').onkeydown = sugKey;
