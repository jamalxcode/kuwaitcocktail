// ---- small menus: float over the window; the page is cut out beneath them
// Each stands next to the button it came from, with a small arrow to it.
let popFor = '', wasPop = '', popAt = null, area = new DOMRect(); // area: where the pages are
const spot = e => Object.assign(e.getBoundingClientRect(), { from: e });
// Puts m beside the area at, on the side away from its bar, and returns where.
function place(m, at, W) {
  const near = !!(at.width || at.height), g = near ? 12 : 4, pad = 8, vw = innerWidth, vh = innerHeight, mid = near ? at.left + at.width / 2 : at.left;
  Object.assign(m.style, { width: W ? W + 'px' : 'max-content', maxHeight: 'none' });
  const w = m.offsetWidth, full = m.offsetHeight, down = vh - pad - at.bottom - g, up = at.top - g - pad;
  let side = at.bottom <= area.top + 1 ? 'down' : at.top >= area.bottom - 1 ? 'up' : at.right <= area.left + 1 && vw - at.right - g - pad >= w ? 'right' : at.left >= area.right - 1 && at.left - g - pad >= w ? 'left' : full <= down || down >= up ? 'down' : 'up';
  const flat = side === 'left' || side === 'right', h = Math.min(full, flat ? vh - 2 * pad : Math.max(80, side === 'down' ? down : up)), keep = (v, lo, hi) => Math.round(Math.max(lo, Math.min(v, hi)));
  const x = side === 'right' ? at.right + g : side === 'left' ? at.left - g - w : keep(near ? mid - w / 2 : mid, pad, vw - w - pad), y = side === 'down' ? at.bottom + g : side === 'up' ? at.top - g - h : keep(at.top + at.height / 2 - h / 2, pad, vh - h - pad);
  m.style.maxHeight = h + 'px';
  return { x: Math.round(x), y: Math.round(y), w, h, side: near ? side : '', tail: flat ? keep(at.top + at.height / 2 - y, 24, h - 24) : keep(mid - x, 24, w - 24) };
}
// Shows m there, above everything. The page is cut out beneath it and takes its shadow.
function lift(m, b, at, light) {
  Object.assign(m.style, { left: b.x + 'px', top: b.y + 'px' });
  const t = $('#tail'); t.hidden = !b.side; t.className = b.side;
  if (b.side) Object.assign(t.style, { left: (b.side === 'left' ? b.x + b.w : b.side === 'right' ? b.x : b.x + b.tail) + 'px', top: (b.side === 'up' ? b.y + b.h : b.side === 'down' ? b.y : b.y + b.tail) + 'px' });
  document.querySelector('.held')?.classList.remove('held'); at?.from?.classList.add('held');
  cutAt = { b, light }; cutOut();
}
// The place is told as a place on the page, so it is told again when a bar moves the page.
let cutAt = null;
function cutOut() {
  const { b, light } = cutAt; cutAt.in = area.left + ' ' + area.top;
  post('popover', { value: { X: b.x - area.left, Y: b.y - area.top, W: b.w, H: b.h, Light: !!light, Side: b.side, Tail: b.tail } });
}
function recut() { if (cutAt && cutAt.in !== area.left + ' ' + area.top) cutOut(); }
function sink() { cutAt = null; $('#tail').hidden = true; document.querySelector('.held')?.classList.remove('held'); post('popover', { value: {} }); }
function pop(at, kids, w = 260, id = '') {
  closeMenu(); hush(); const m = $('#pop'); m.replaceChildren(...kids.filter(Boolean)); m.hidden = false; popFor = id; popAt = at; raw('focus'); lift(m, place(m, at, w), at);
  setTimeout(() => (m.querySelector('[aria-pressed=true]') || m.querySelector('input,button'))?.focus(), 60);
}
// A small box that leaves the rest of the page usable: for selected text, a look at a tab, or a tip.
let bubFor = '', bubT = 0;
function light(kind, at, kids, w) {
  if (!$('#pop').hidden || !$('#bm').hidden || !$('#sug').hidden) return false;
  const m = $('#bub'); clearTimeout(bubT); m.className = kind; m.replaceChildren(...kids.filter(Boolean)); m.hidden = false; bubFor = kind; lift(m, place(m, at, w), at, true); return true;
}
function hush(kind) { if (!bubFor || kind && kind !== bubFor) return; clearTimeout(bubT); if (bubFor === 'hint') unpoint(); bubFor = ''; $('#bub').hidden = true; sink(); }
function closePop() { hush(); if ($('#pop').hidden) return; $('#pop').hidden = true; popFor = ''; sink(); }
addEventListener('pointerdown', () => wasPop = popFor, true);
// Dragging a bar by its handle or an empty spot docks it to the side the pointer nears.
for (const b of BARS) $(b.id).onpointerdown = e => {
  if (e.button || e.target.closest('button')) return;
  e.preventDefault();
  const bar = $(b.id), from = S[b.key], head = $('#bar').getBoundingClientRect().bottom;
  bar.setPointerCapture(e.pointerId); bar.classList.add('drag');
  bar.onpointermove = m => {
    const near = { left: m.clientX, right: innerWidth - m.clientX, top: Math.max(0, m.clientY - head), bottom: Math.max(0, innerHeight - m.clientY - (S.tabBar === 'top' ? 0 : 44)) };
    const [side, far] = Object.entries(near).sort((x, y) => x[1] - y[1])[0];
    if (far < 90 && side !== S[b.key]) { S[b.key] = side; layout(); }
  };
  bar.onpointerup = bar.onpointercancel = () => { bar.onpointermove = bar.onpointerup = bar.onpointercancel = null; bar.classList.remove('drag'); if (S[b.key] !== from) save({ [b.key]: S[b.key] }); };
};
for (const b of BARS) $(b.id).onwheel = e => { if (!$(b.id).classList.contains('v') && !e.deltaX) $(b.id).scrollLeft += e.deltaY; };
const tipOf = (t, k) => k ? `${t} (${k})` : t;
$('#tools').append(handle(), ...TOOLS.map(t => t ? el('button.ib', { ...({ load: { id: 'loadb' }, film: { id: 'filmb' }, float: { id: 'floatb' } }[t[0]] || {}), 'data-tool': t[0], title: tipOf(t[1], t[5]), 'aria-label': t[1], onclick: () => runTool(t[0]), ...(t[2] ? { 'data-page': 1 } : {}) }, icon(t[0]), el('span', {}, t[4])) : el('div.sep')),
  el('button.ib', { id: 'moreb', title: 'More tools', ariaLabel: 'More tools', 'aria-haspopup': 'menu', onclick: moreTools }, icon('more'), el('span', {}, 'More')));
for (const id of ['#tools', '#marks', '#strip', '#bar']) $(id).addEventListener('contextmenu', e => { if (!e.defaultPrevented && !e.target.closest('input')) barMenu(e, e.target.closest('[data-tool]')?.dataset.tool); });

