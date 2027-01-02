// ---- short messages: a raised note below the address bar, over the page
// look is what it means (good, need, bad, wait or nothing) and then, if the usual picture
// does not fit, another one. label and f make a button that puts things right.
const SAYS = { good: 'ok', need: 'bell', bad: 'no', wait: 'sand' };
let toastT = 0, toastAt = '', toastFor = 0, signFor = ''; // signFor: the job whose message is shown
function toast(text, look = '', label = '', f = null, count = 0) {
  signFor = ''; const e = $('#toast'), [kind, pic] = look.split(' '), shows = pic || SAYS[kind];
  e.replaceChildren(...[shows && icon(shows), el('span', { dir: 'auto' }, text), count > 0 && el('b.tally', { title: 'Everything you removed for good' }, count === 1 ? 'Your first' : `${count} so far`), label && el('button.btn', { onclick: () => { untoast(); f(); } }, label)].filter(Boolean));
  e.className = [kind, cur().url && !panel && 'over'].filter(Boolean).join(' '); e.hidden = false; void e.offsetWidth; e.classList.add('in'); toastAt = ''; placeToast();
  toastFor = Math.max(label ? 8000 : 4000, text.length * 70); stayToast();
}
// It goes by itself, but not while it is pointed at.
function stayToast(ms = toastFor) { clearTimeout(toastT); if (!signFor) toastT = setTimeout(untoast, ms); }
// One about a job stays until that is done.
function keepToast(key, text, tool) { toast(text, 'wait'); signFor = key; clearTimeout(toastT); }
function untoast() {
  signFor = ''; const e = $('#toast'); clearTimeout(toastT); if (e.hidden) return; e.classList.remove('in'); toastAt = ''; post('note', { value: {} }); toastT = setTimeout(() => e.hidden = true, 180);
}
// In the middle of the address bar, below what stands at the top of the page area.
function placeToast() {
  const e = $('#toast'); if (!e.classList.contains('in') || e.hidden) return;
  e.style.maxWidth = Math.min(520, area.width - 16) + 'px';
  const u = $('#url').getBoundingClientRect(), w = e.offsetWidth, h = e.offsetHeight, heads = [...document.querySelectorAll('#page header, .pbar')].filter(x => x.checkVisibility()).map(x => { const b = x.getBoundingClientRect(); return { top: b.top, bottom: b.bottom - (x.dataset.pane ? UNDER : 0) }; }).filter(b => b.bottom > b.top && b.top < area.top + 60);
  const x = Math.round(Math.max(area.left + 8, Math.min(u.left + u.width / 2 - w / 2, area.right - w - 8))), y = Math.round(Math.max(area.top, ...heads.map(b => b.bottom)) + 10);
  Object.assign(e.style, { left: x + 'px', top: y + 'px' }); // also when a bar above has come or gone, and it stays where it was on the page
  const to = [x - area.left, y - area.top, w, h].join(); if (to === toastAt) return; toastAt = to;
  post('note', { value: { X: x - area.left, Y: y - area.top, W: w, H: h } });
}
$('#toast').onmouseenter = () => clearTimeout(toastT);
$('#toast').onmouseleave = () => { if ($('#toast').classList.contains('in')) stayToast(2000); };
$('#toast').onclick = e => { if (!e.target.closest('button')) untoast(); };
