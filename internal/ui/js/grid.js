// ---- widgets of the start page: where they stand, moving and sizing them
const LINES = {
  news: 'M4 5h13v14H6a2 2 0 0 1-2-2zM17 9h3v8a2 2 0 0 1-2 2M7 8h7v4H7zM7 15h7', hist: 'M4 12a8 8 0 1 0 2.5-5.8L4 8.5M4 4v4.5h4.5M12 8v4.5l3 1.8', pen: 'M5 19h14M6 15.5 16 5.5l2.5 2.5-10 10H6z',
  day: 'M5 6h14v14H5zM5 10.5h14M9 3.5V8M15 3.5V8M9 15h2', layer: 'm12 4 8 4-8 4-8-4zM4 12l8 4 8-4M4 16l8 4 8-4', bars: 'M5 20v-5M10 20V10M15 20v-8M20 20V5', compass: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM15.5 8.5l-2 5-5 2 2-5z',
  grid: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z', mark: 'M7 4h10v16l-5-4-5 4z', moon: 'M19 14.5A8 8 0 0 1 9.5 5a8 8 0 1 0 9.5 9.5z', shelf: 'M4 7a1 1 0 0 1 1-1h5l2 2h7a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1z',
  find: 'M11 4.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM16 16l4.5 4.5', dots: 'M6 12h.01M12 12h.01M18 12h.01', next: 'm9 5 7 7-7 7', pin: 'M12 21c4-5 6-8 6-11a6 6 0 1 0-12 0c0 3 2 6 6 11zM12 8a2 2 0 1 0 0 4 2 2 0 0 0 0-4z', plus: 'M12 5v14M5 12h14', lock: 'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3', free: 'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 6.8-1.2',
  leaf: 'M5 19C5 9 11 5 20 5c0 9-4 14-12 13M5 19c2-5 5-7 9-9', rise: 'm4 17 5.5-6 4 3.5L20 7M15 7h5v5', world: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM3.5 12h17M12 3.5c5 5 5 12 0 17M12 3.5c-5 5-5 12 0 17', chip: 'M7 7h10v10H7zM10 3.5V7M14 3.5V7M10 17v3.5M14 17v3.5M3.5 10H7M3.5 14H7M17 10h3.5M17 14h3.5', ball: 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 8l4 3-1.5 4.5h-5L8 11z', heart: 'M12 20C6 16 4 13 4 9.5a4 4 0 0 1 8-1 4 4 0 0 1 8 1C20 13 18 16 12 20z',
  part: 'M8.5 19h8.5a3.5 3.5 0 0 0 .4-7 5 5 0 0 0-9.6.2A3.4 3.4 0 0 0 8.5 19zM7.8 9.8a3.6 3.6 0 0 1 5.7-3.1M9.5 2.5v1.3M3.5 8.5h1.3M5.2 4.2l1 1M14.5 4.2l-1 1',
  sun: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4', cloud: 'M7.5 18.5h9.5a4 4 0 0 0 .5-8 5.5 5.5 0 0 0-10.6-.5A4.3 4.3 0 0 0 7.5 18.5z', rain: 'M7.5 15h9.5a3.5 3.5 0 0 0 .5-7 5.5 5.5 0 0 0-10.6-.3A3.7 3.7 0 0 0 7.5 15zM8 18l-1 2.5M12.5 18l-1 2.5M17 18l-1 2.5', snow: 'M7.5 15h9.5a3.5 3.5 0 0 0 .5-7 5.5 5.5 0 0 0-10.6-.3A3.7 3.7 0 0 0 7.5 15zM8 19h.01M12 20.5h.01M16 19h.01', storm: 'M7.5 15h9.5a3.5 3.5 0 0 0 .5-7 5.5 5.5 0 0 0-10.6-.3A3.7 3.7 0 0 0 7.5 15zM13 13l-3 4h4l-3 4', fog: 'M4 9h16M6 13h13M4 17h14'
};
const line = n => { const N = 'http://www.w3.org/2000/svg', s = document.createElementNS(N, 'svg'), p = document.createElementNS(N, 'path'); s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('class', 'ln'); s.setAttribute('aria-hidden', 'true'); p.setAttribute('d', LINES[n] || LINES.grid); s.append(p); return s; };
const BRANDS = {{BRANDS}}, PHOTOS = {{PHOTOS}};
const LOGO = { 'youtube.com': 'youtube', 'chatgpt.com': 'chatgpt', 'openai.com': 'chatgpt', 'claude.ai': 'claude', 'mail.google.com': 'gmail', 'github.com': 'github', 'tradingview.com': 'tradingview', 'web.whatsapp.com': 'whatsapp', 'whatsapp.com': 'whatsapp', 'openrouter.ai': 'openrouter', 'gemini.google.com': 'gemini', 'perplexity.ai': 'perplexity', 'midjourney.com': 'midjourney' };
const logo = u => { const b = BRANDS[LOGO[host(u)]]; return b ? el('span.fav.pic.logo', { style: `background-image:url(${b})` }) : fav(u); };

// What each widget is called, its icon, and its own menu entries.
const WIDGETS = { news: ['Daily brief', 'news'], note: ['Quick notes', 'pen'], market: ['Market watch', 'bars'], today: ['Today', 'day'], explore: ['Explore', 'compass'], ai: ['AI models', 'layer'], cont: ['Continue browsing', 'hist'], kinds: ['Your websites', 'grid'], pray: ['Prayer times', 'moon'], marks: ['Bookmarks', 'mark'] };
const named = id => id.startsWith('own:') ? [id.slice(4), 'shelf'] : WIDGETS[id];
const GAP = 16, SHARE = [1.25, 1, 1.18]; // the picture's columns are not equal
let places = [], locked = false, moving = null, cardOf = {}, packT = 0;
const afterSave = f => setTimeout(f, 120); // once a changed setting has arrived

// card makes a widget's frame once; what is inside is drawn by start.js.
function card(id) {
  if (cardOf[id]) return cardOf[id];
  const [title, ic] = named(id), c = el('section.sheet', { id: id.startsWith('own:') ? '' : id + 'c', 'data-w': id, ariaLabel: title });
  const more = el('button.ib.dots', { title: 'Move, resize, hide', ariaLabel: title + ': options', 'aria-haspopup': 'menu' }, line('dots')); more.onclick = () => widgetMenu(id, more);
  const open = el('button.ib.open', { title: 'Show', ariaLabel: 'Show ' + title, onclick: () => change(id, { fold: false }) }, line('next'));
  const h = el('h2', { onpointerdown: e => lifted(e, id), ondblclick: e => { if (!e.target.closest('button') && !locked) change(id, { fold: !at3(id).fold }); } }, line(ic), el('span.nm', { dir: 'auto' }, title), el('span.acts'), open, more);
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
function keepPlaces() { begun.plan = { places, locked }; post('startPlan', { text: begun.layout, value: begun.plan }); }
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
    (p.fold ? item.bind(null, 'down') : upward)(p.fold ? 'Show what is in it' : 'Collapse', () => change(id, { fold: !p.fold })), item('no', 'Hide', () => { change(id, { off: true }); toast(named(id)[0] + ' is hidden. What it holds is kept.', 'Show again', () => change(id, { off: false })); }), item(locked ? 'key' : 'pin', locked ? 'Unlock this layout' : 'Lock this layout', () => lockLayout(!locked))], 270, 'w:' + id);
}
function lockLayout(v) { locked = v; drawViews(); keepPlaces(); toast(v ? 'Locked. Nothing moves until you unlock it' : 'Unlocked. Drag a widget by its title'); }
function drawViews() {
  $('#home').classList.toggle('locked', locked);
  $('#views').replaceChildren(...begun.layouts.map(n => el('button' + (n === begun.layout ? '.on' : ''), { 'aria-pressed': n === begun.layout, title: `The ${n} layout. What the widgets hold stays the same`, onclick: () => { if (n !== begun.layout) { glide(); post('startLayout', { text: n }); } } }, n)));
  $('#lockb').replaceChildren(line(locked ? 'lock' : 'free')); $('#lockb').title = locked ? 'Unlock this layout' : 'Lock this layout'; $('#lockb').ariaLabel = $('#lockb').title; $('#lockb').ariaPressed = locked;
}
$('#lockb').onclick = () => lockLayout(!locked);
$('#addw').onclick = () => {
  const gone = places.filter(p => p.off);
  pop(spot($('#addw')), [...gone.map(p => item('plus', named(p.id)[0], () => { change(p.id, { off: false }); drawStart(); setTimeout(() => card(p.id).scrollIntoView({ block: 'nearest', behavior: 'smooth' }), 340); })), !gone.length && el('div.note', {}, 'Every widget is on the page.'), el('hr'), asks('New shelf of your own: its name', '', n => post('startOwn', { value: { name: n, sites: [] } })), item('undo', 'Put this layout back as it came', () => { glide(); post('startPlan', { text: begun.layout, value: null }); })], 280, 'addw');
};
