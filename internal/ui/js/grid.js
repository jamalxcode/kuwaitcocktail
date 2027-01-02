// ---- widgets of the start page: where they stand, moving and sizing them
const dots = () => { const N = 'http://www.w3.org/2000/svg', s = document.createElementNS(N, 'svg'), p = document.createElementNS(N, 'path'); s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('aria-hidden', 'true'); p.setAttribute('d', 'M6 12h.01M12 12h.01M18 12h.01'); s.append(p); return s; };
const BRANDS = {{BRANDS}}, PHOTOS = {{PHOTOS}};
const LOGO = { 'youtube.com': 'youtube', 'chatgpt.com': 'chatgpt', 'openai.com': 'chatgpt', 'claude.ai': 'claude', 'mail.google.com': 'gmail', 'github.com': 'github', 'tradingview.com': 'tradingview', 'web.whatsapp.com': 'whatsapp', 'whatsapp.com': 'whatsapp', 'openrouter.ai': 'openrouter', 'gemini.google.com': 'gemini', 'perplexity.ai': 'perplexity', 'midjourney.com': 'midjourney' };
const logo = u => { const b = BRANDS[LOGO[host(u)]]; return b ? el('span.fav.pic.logo', { style: `background-image:url(${b})` }) : fav(u); };

// What each widget is called, its icon, and its own menu entries.
const WIDGETS = { news: ['Daily brief', 'news'], note: ['Quick notes', 'new'], market: ['Market watch', 'bars'], today: ['Today', 'day'], explore: ['Explore', 'compass'], ai: ['AI models', 'layer'], cont: ['Continue browsing', 'hist'], kinds: ['Your websites', 'kinds'], pray: ['Prayer times', 'moon'], marks: ['Bookmarks', 'star-on'], count: ['Countdown', 'sand'], clock: ['World clock', 'clock'] };
const named = id => id.startsWith('own:') ? [id.slice(4), 'folder'] : WIDGETS[id];
const GAP = 14, SHARE = [1.25, 1, 1.18]; // the picture's columns are not equal
let places = [], locked = false, moving = null, cardOf = {}, packT = 0;
const afterSave = f => setTimeout(f, 120); // once a changed setting has arrived

// card makes a widget's frame once; what is inside is drawn by start.js.
function card(id) {
  if (cardOf[id]) return cardOf[id];
  const [title, ic] = named(id), c = el('section.sheet', { id: id.startsWith('own:') ? '' : id + 'c', 'data-w': id, ariaLabel: title });
  const more = el('button.ib.dots', { title: 'Move, resize, hide', ariaLabel: title + ': options', 'aria-haspopup': 'menu' }, dots()); more.onclick = () => widgetMenu(id, more);
  const open = el('button.ib.open', { title: 'Show', ariaLabel: 'Show ' + title, onclick: () => change(id, { fold: false }) }, icon('down'));
  const h = el('h2', { onpointerdown: e => lifted(e, id), ondblclick: e => { if (!e.target.closest('button') && !locked) change(id, { fold: !at3(id).fold }); } }, icon(ic), el('span.nm', { dir: 'auto' }, title), el('span.acts'), open, more);
  const grip = el('div.grip', { title: 'Drag to resize. Double-click to fit', onpointerdown: e => sized(e, id), ondblclick: () => change(id, { high: 0 }) });
  c.append(h, el('div.in'), grip); cardOf[id] = c; $('#cards').append(c); sizes.observe(c); return c;
}
const inside = id => card(id).querySelector('.in'), tops = (id, ...k) => card(id).querySelector('.acts').replaceChildren(...k.filter(Boolean));
const at3 = id => places.find(p => p.id === id) || {};
const sizes = new ResizeObserver(() => { clearTimeout(packT); packT = setTimeout(pack); }); sizes.observe($('#cards'));

function setPlaces() {
  const own = (begun.own || []).map(c => 'own:' + c.name);
  places = begun.plan.places.filter(p => WIDGETS[p.id] || own.includes(p.id)); locked = !!begun.plan.locked;
  for (const id of own) if (!places.some(p => p.id === id)) places.push({ id, col: 1, wide: 1 });
  planWas = { on: begun.layout, v: latest[begun.layout] = JSON.stringify({ places, locked }) };
  for (const id in cardOf) if (!places.some(p => p.id === id)) { sizes.unobserve(cardOf[id]); cardOf[id].remove(); delete cardOf[id]; }
}
const shown = p => !p.off && card(p.id).dataset.none !== '1';
// pack puts every widget under the ones before it, in its column.
function pack() {
  const box = $('#cards'), W = box.clientWidth; if (!W || !places.length) return;
  const n = W >= 880 ? 3 : W >= 560 ? 2 : 1, part = n === 3 ? SHARE : Array(n).fill(1), sum = part.reduce((a, b) => a + b), room = W - GAP * (n - 1), w = part.map(x => x / sum * room), x = w.map((_, i) => w.slice(0, i).reduce((a, b) => a + b, 0) + GAP * i), y = Array(n).fill(0);
  box.cols = { n, w, x };
  for (const p of places) {
    const c = card(p.id), on = shown(p); c.hidden = !on; if (!on) continue;
    const wide = Math.min(p.wide || 1, n); let col = Math.min(p.col, n - wide);
    if (n < 3) for (let i = 0, low = 1e9; i <= n - wide; i++) { const t = Math.max(...y.slice(i, i + wide)); if (t < low - 1) { low = t; col = i; } }
    const top = Math.max(...y.slice(col, col + wide)), width = w.slice(col, col + wide).reduce((a, b) => a + b) + GAP * (wide - 1);
    c.classList.toggle('fold', !!p.fold); c.classList.toggle('tall', !!p.high && !p.fold); c.dataset.wide = wide;
    c.style.width = width + 'px'; c.style.height = p.high && !p.fold ? p.high + 'px' : '';
    const high = c.offsetHeight, mine = moving?.id === p.id && moving.card;
    if (mine) Object.assign($('#slot').style, { translate: `${x[col]}px ${top}px`, width: width + 'px', height: high + 'px' }); else c.style.translate = `${x[col]}px ${top}px`;
    for (let i = col; i < col + wide; i++) y[i] = top + high + GAP;
  }
  box.style.height = Math.max(...y) + 'px';
}
// Every change can be taken back with ⌘Z, and brought back with ⇧⌘Z.
let planWas = { on: '', v: '' }; const undone = [], redone = [], latest = {}; // how each layout was last seen
function takeBack(from, to) {
  const was = from.pop(); if (!was) return false;
  to.push({ on: was.on, v: was.on === begun.layout ? JSON.stringify({ places, locked }) : latest[was.on] || was.v }); latest[was.on] = was.v; glide();
  if (was.on !== begun.layout) post('startLayout', { text: was.on });
  post('startPlan', { text: was.on, value: JSON.parse(was.v) }); begun.layout = was.on; begun.plan = JSON.parse(was.v); drawStart(); setTimeout(() => post('start'), 60); return true;
}
addEventListener('keydown', e => {
  if (!e.metaKey || e.ctrlKey || e.altKey || e.key.toLowerCase() !== 'z' || !begun || !$('#home').checkVisibility() || moving || /INPUT|TEXTAREA/.test(document.activeElement?.tagName)) return;
  e.preventDefault(); const back = !e.shiftKey; closeMenu(); toast(takeBack(...(back ? [undone, redone] : [redone, undone])) ? back ? 'Taken back. ⇧⌘Z brings it back' : 'Done again' : back ? 'Nothing to take back' : 'Nothing to do again', 'good undo');
});
function keepPlaces() {
  const v = JSON.stringify({ places, locked }); if (planWas.v && planWas.on === begun.layout && v !== planWas.v) { undone.push(planWas); if (undone.length > 40) undone.shift(); redone.length = 0; } planWas = { on: begun.layout, v }; latest[begun.layout] = v;
  begun.plan = { places, locked }; post('startPlan', { text: begun.layout, value: begun.plan }); }
function change(id, v) { Object.assign(at3(id), v); settle(); }
function settle() { inOrder(); glide(); pack(); keepPlaces(); }
function glide() { const b = $('#cards'); b.classList.add('glide'); clearTimeout(b.t); b.t = setTimeout(() => b.classList.remove('glide'), 320); }
// The keyboard goes through them as they are seen.
function inOrder() { const b = $('#cards'), l = places.map(p => card(p.id)); if (b.contains(document.activeElement) && /INPUT|TEXTAREA/.test(document.activeElement.tagName)) return; let was = null; for (const c of l) { if (was ? was.nextSibling !== c : b.firstChild !== c) was ? was.after(c) : b.prepend(c); was = c; } }

// hold follows the pointer until it is let go. Escape puts everything back.
function hold(e, move, end) {
  const key = k => { if (k.key === 'Escape') { k.stopPropagation(); stop(false); } }, stop = ok => { removeEventListener('pointermove', move); removeEventListener('pointerup', up); removeEventListener('pointercancel', no); removeEventListener('keydown', key, true); end(ok); }, up = () => stop(true), no = () => stop(false);
  addEventListener('pointermove', move); addEventListener('pointerup', up); addEventListener('pointercancel', no); addEventListener('keydown', key, true);
}
function lifted(e, id) {
  if (e.button || locked || e.target.closest('button')) return; e.preventDefault(); document.activeElement?.blur?.();
  const c = card(id), box = $('#cards'), page = $('#page'), r = c.getBoundingClientRect(), dx = e.clientX - r.left, dy = e.clientY - r.top, was = JSON.stringify(places); let p = at3(id), px = e.clientX, py = e.clientY, tick = 0;
  const follow = () => {
    const b = box.getBoundingClientRect(), { n, w, x } = box.cols, X = px - dx - b.left, Y = py - dy - b.top, wide = Math.min(p.wide || 1, n), mid = X + Math.min(r.width, 200) / 2; c.style.translate = `${X}px ${Y}px`;
    let col = 0; for (let i = 0; i < n; i++) if (mid > x[i] - GAP) col = i; col = Math.min(col, n - wide);
    const rest = places.filter(q => q !== p), slot = rest.findIndex(q => { if (!shown(q)) return false; const o = card(q.id), s = o.style.translate.split(' ').map(parseFloat), l = s[0], t = s[1] || 0; return l < x[col] + w.slice(col, col + wide).reduce((a, v) => a + v, 0) && l + o.offsetWidth > x[col] && Y < t + Math.min(o.offsetHeight / 2, 120); });
    rest.splice(slot < 0 ? rest.length : slot, 0, p); const now = { ...p, col: n === 3 ? col : p.col };
    if (rest.some((q, i) => q !== places[i]) || now.col !== p.col) { Object.assign(p, now); places = rest; pack(); }
  };
  hold(e, m => {
    px = m.clientX; py = m.clientY;
    if (!moving) { if (Math.hypot(px - e.clientX, py - e.clientY) < 5) return; moving = { id, card: c }; c.classList.add('up'); box.classList.add('glide', 'busy'); $('#slot').hidden = false; tick = setInterval(() => { const s = page.getBoundingClientRect(), v = py < s.top + 50 ? -14 : py > s.bottom - 50 ? 14 : 0; if (v) { page.scrollTop += v; follow(); } }, 16); pack(); }
    follow();
  }, ok => {
    clearInterval(tick); if (!moving) return; moving = null; c.classList.remove('up'); box.classList.remove('busy'); $('#slot').hidden = true;
    if (ok) settle(); else { places = JSON.parse(was); glide(); pack(); } drawStart();
  });
}
function sized(e, id) {
  if (e.button || locked) return; e.preventDefault(); e.stopPropagation();
  const c = card(id), p = at3(id), box = $('#cards'), w0 = c.offsetWidth, h0 = c.offsetHeight, was = { wide: p.wide, high: p.high, col: p.col }; let on = false;
  hold(e, m => {
    const dx = m.clientX - e.clientX, dy = m.clientY - e.clientY; if (!on && Math.hypot(dx, dy) < 4) return; on = true; moving = { id }; box.classList.add('glide', 'busy'); c.classList.add('sizing');
    const { n, w } = box.cols, col = Math.min(p.col, n - 1); let wide = 1, best = 1e9; for (let k = 1; k <= n - (n === 3 ? col : 0); k++) { const s = w.slice(n === 3 ? col : 0, (n === 3 ? col : 0) + k).reduce((a, b) => a + b) + GAP * (k - 1); if (Math.abs(w0 + dx - s) < best) { best = Math.abs(w0 + dx - s); wide = k; } }
    p.wide = wide; p.high = Math.abs(dy) < 8 ? was.high : Math.round(Math.max(90, h0 + dy)); pack();
  }, ok => { moving = null; box.classList.remove('busy'); c.classList.remove('sizing'); if (!on) return; if (!ok) Object.assign(p, was); settle(); drawStart(); });
}
// Everything the pointer can do is in the menu too.
function shift(id, dx, dy) {
  const p = at3(id), span = q => [q.col, q.col + (q.wide || 1)], over = q => q !== p && shown(q) && span(q)[0] < span(p)[1] && span(q)[1] > span(p)[0];
  if (dx) { p.col = Math.max(0, Math.min(3 - (p.wide || 1), p.col + dx)); return settle(); }
  const i = places.indexOf(p); let j = i + dy; while (places[j] && !over(places[j])) j += dy; if (!places[j]) return; places.splice(i, 1); places.splice(j, 0, p); settle();
}
const upward = (t, f) => { const b = item('down', t, f); b.firstChild.style.rotate = '180deg'; return b; };
function widgetMenu(id, b) {
  const p = at3(id), three = $('#cards').cols?.n === 3, more = (OPTIONS[id] || (id.startsWith('own:') ? shelfOptions : null))?.(id) || [], again = f => () => { f(); setTimeout(() => b.click(), 340); };
  pop(spot(b), [...more, more.length && el('hr'), ...(locked ? [] : [upward('Move up', again(() => shift(id, 0, -1))), item('down', 'Move down', again(() => shift(id, 0, 1))), ...(three ? [p.col > 0 && item('back', 'Move left', again(() => shift(id, -1, 0))), p.col + p.wide < 3 && item('fwd', 'Move right', again(() => shift(id, 1, 0))), p.wide < 3 && item('side-right', 'Wider', again(() => { p.wide++; p.col = Math.min(p.col, 3 - p.wide); settle(); })), p.wide > 1 && item('side-left', 'Narrower', again(() => { p.wide--; settle(); }))] : []), p.high && item('undo', 'Fit the height to what is in it', () => change(id, { high: 0 }))]),
    (p.fold ? item.bind(null, 'down') : upward)(p.fold ? 'Show what is in it' : 'Collapse', () => change(id, { fold: !p.fold })), item('no', 'Hide', () => { change(id, { off: true }); toast(named(id)[0] + ' is hidden. What it holds is kept.', 'good', 'Show again', () => change(id, { off: false })); }), undone.length && item('undo', 'Take back the last change', () => takeBack(undone, redone), '⌘Z'), item(locked ? 'free' : 'lock', locked ? 'Unlock this layout' : 'Lock this layout', () => lockLayout(!locked))], 270, 'w:' + id);
}
function lockLayout(v) { locked = v; drawViews(); keepPlaces(); toast(v ? 'Locked. Nothing moves until you unlock it' : 'Unlocked. Drag a widget by its title', v ? 'good lock' : 'good free'); }
function drawViews() {
  $('#home').classList.toggle('locked', locked);
  $('#views').replaceChildren(...begun.layouts.map(n => el('button' + (n === begun.layout ? '.on' : ''), { 'aria-pressed': n === begun.layout, title: `The ${n} layout. What the widgets hold stays the same`, onclick: () => { if (n !== begun.layout) { glide(); post('startLayout', { text: n }); } } }, n)));
  $('#lockb').replaceChildren(icon(locked ? 'lock' : 'free')); $('#lockb').title = locked ? 'Unlock this layout' : 'Lock this layout'; $('#lockb').ariaLabel = $('#lockb').title; $('#lockb').ariaPressed = locked;
}
$('#lockb').onclick = () => lockLayout(!locked);
$('#addw').onclick = () => {
  const gone = places.filter(p => p.off);
  pop(spot($('#addw')), [...gone.map(p => item('plus', named(p.id)[0], () => { change(p.id, { off: false }); drawStart(); setTimeout(() => card(p.id).scrollIntoView({ block: 'nearest', behavior: 'smooth' }), 340); })), !gone.length && el('div.note', {}, 'Every widget is on the page.'), el('hr'), asks('New shelf of your own: its name', '', n => post('startOwn', { value: { name: n, sites: [] } })), undone.length && item('undo', 'Take back the last change', () => takeBack(undone, redone), '⌘Z'), item('undo', 'Put this layout back as it came', () => { glide(); undone.push({ on: begun.layout, v: JSON.stringify({ places, locked }) }); redone.length = 0; post('startPlan', { text: begun.layout, value: null }); })], 280, 'addw');
};
