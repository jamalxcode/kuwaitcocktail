// ---- small menus: float over the page, which is cut out beneath them
let popFor = '', wasPop = '';
function pop(at, kids, w = 260, id = '') {
  closeMenu(); hush(); const m = $('#pop'), p = $('#rim').getBoundingClientRect(); m.replaceChildren(...kids.filter(Boolean)); m.hidden = false; popFor = id;
  Object.assign(m.style, { width: w + 'px', maxHeight: p.height - 11 + 'px' });
  const h = m.offsetHeight, x = Math.max(6, Math.min(at.left - p.left, p.width - w - 6)), y = Math.max(5, Math.min(at.bottom - p.top + 4, p.height - h - 5));
  Object.assign(m.style, { left: p.left + x + 'px', top: p.top + y + 'px' }); raw('focus'); post('popover', { value: { X: x, Y: y, W: w, H: h } });
  setTimeout(() => m.querySelector('input,button')?.focus(), 60);
}
// A small box over the page that leaves the rest of the page usable: for selected text, a look
// at a tab, or a tip.
let bubFor = '', bubT = 0;
function light(kind, at, kids, w) {
  if (!$('#pop').hidden || !$('#bm').hidden || !$('#sug').hidden) return false;
  const m = $('#bub'), p = $('#rim').getBoundingClientRect(); clearTimeout(bubT); m.className = kind; m.replaceChildren(...kids.filter(Boolean)); m.hidden = false; bubFor = kind; m.style.width = w ? w + 'px' : 'max-content';
  const h = m.offsetHeight, W = m.offsetWidth, x = Math.max(5, Math.min(at.left + at.width / 2 - W / 2 - p.left, p.width - W - 5)), under = at.bottom - p.top + 8, y = at.bottom <= p.top ? 5 : at.top >= p.bottom ? p.height - h - 5 : under + h < p.height - 5 ? Math.max(5, under) : Math.max(5, at.top - p.top - h - 8);
  Object.assign(m.style, { left: p.left + x + 'px', top: p.top + y + 'px' }); post('popover', { value: { X: x, Y: y, W, H: h, Light: true } }); return true;
}
function hush(kind) { if (!bubFor || kind && kind !== bubFor) return; clearTimeout(bubT); if (bubFor === 'hint') unpoint(); bubFor = ''; $('#bub').hidden = true; post('popover', { value: {} }); }
function closePop() { hush(); if ($('#pop').hidden) return; $('#pop').hidden = true; popFor = ''; post('popover', { value: {} }); }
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

