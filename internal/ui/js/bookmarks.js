// ---- bookmarks
const when = d => new Date(d).toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' });
function openMenu() { if ($('#star').disabled || !mark) return; closePop(); armed = dating = filing = false; $('#bm').hidden = false; raw('focus'); drawMenu(); setTimeout(() => $('#bm button')?.focus(), 60); }
function closeMenu() { closePop(); if ($('#bm').hidden) return; $('#bm').hidden = true; post('popover', { value: {} }); post('nav', { text: 'focus' }); }
function drawMenu() {
  if (!mark) return closeMenu();
  const m = $('#bm'), at = [...m.querySelectorAll('button')].indexOf(document.activeElement), k = mark.kind;
  const act = (cmd, o, say) => () => { closeMenu(); post(cmd, o); if (say) toast(say); };
  const big = (id, ic, c, t, s, f) => el('button' + (k === id ? '.on' : ''), { role: 'menuitem', onclick: f, style: `--c: var(--${c})` }, el('i', {}, icon(ic)), el('span', {}, el('b', {}, t), el('small', {}, k === id ? 'On. Choose again to undo' : s)), k === id ? icon('ok') : null);
  const small = (ic, t, f, s) => el('button.s', { role: 'menuitem', onclick: f }, icon(ic), el('span', {}, t, s ? el('small', {}, s) : null));
  const date = el('input', { type: 'date', 'aria-label': 'Date' });
  const kids = [
    k === 'auto' && el('p', {}, 'Saved automatically, because you came back.'),
    big('forever', 'star-on', 'green', 'Keep forever', 'Always remember this website', act(k === 'forever' ? 'unsave' : 'forever', {}, k !== 'forever' && 'Kept. This menu can now also keep you signed in here')),
    big('later', 'clock', 'blue', 'Save for later', 'I want to come back', act(k === 'later' ? 'unsave' : 'later', {}, k !== 'later' && 'On your home page until you open it again')),
    big('once', 'ghost', 'violet', 'Visit once', 'Forget when I close this tab', act(k === 'once' ? 'unsave' : 'once')),
    big('forget', 'trash', 'red', armed ? `Forget ${mark.site}?` : 'Forget completely', armed ? `Click again. Closes ${mark.tabs === 1 ? 'this tab' : mark.tabs + ' tabs'}, can’t be undone` : 'Remove everything saved about this website', () => { if (armed) act('forget')(); else { armed = true; drawMenu(); } }),
    el('hr'),
    small('bell', mark.remind ? 'Coming back ' + when(mark.remind) : 'Remind me', () => { dating = !dating; drawMenu(); }),
    dating && el('div.days', {}, el('button', { onclick: act('remind', { value: 1 }) }, 'Tomorrow'), el('button', { onclick: act('remind', { value: 7 }) }, 'Next week'), date, el('button', { onclick: () => date.value ? act('remind', { value: date.value })() : date.focus() }, 'Set date'),
      mark.remind ? el('button', { onclick: act('remind', { value: '' }) }, 'Cancel reminder') : null),
    mark.kind === 'forever' || mark.stay ? small('key', mark.stay ? 'Stop staying signed in' : 'Stay signed in here', act(mark.stay ? 'unstay' : 'stay', {}, mark.stay ? 'You’ll be signed out a few minutes after leaving' : 'Your sign-in here is now kept, encrypted on this Mac'), mark.stay ? null : 'Keeps this site’s cookies, encrypted') : null,
    small('folder', mark.folder ? 'In folder ' + mark.folder : 'Put in a folder', () => { filing = !filing; drawMenu(); }),
    filing && el('div.days', {}, ...foldersOf(inBar()).filter(f => f !== mark.folder).map(f => el('button', { onclick: act('folder', { text: f }, 'Moved to ' + f) }, f)), mark.folder ? el('button', { onclick: act('folder', { text: '' }) }, 'Take out') : null, asks('New folder', '', v => act('folder', { text: v }, 'Moved to ' + v)())),
    small('find', 'Find similar websites', () => { closeMenu(); toggleSide(true); send(`Find 5 websites similar to ${mark.site}. For each, give a link and one line on how it differs. Check that they exist.`); }, 'Asks the AI'),
    small('no', mark.never ? 'Allow saving automatically' : 'Never save automatically', act(mark.never ? 'always' : 'never')),
  ].filter(Boolean);
  if (date.value === '' && dating && m.querySelector('input')?.value) date.value = m.querySelector('input').value;
  m.replaceChildren(...kids);
  const p = $('#rim').getBoundingClientRect(), s = $('#star').getBoundingClientRect(), w = 366;
  const x = Math.max(6, Math.min(s.right - w, p.right - w - 6) - p.left);
  Object.assign(m.style, { left: p.left + x + 'px', top: p.top + 5 + 'px', maxHeight: p.height - 11 + 'px' });
  if (at >= 0) m.querySelectorAll('button')[at]?.focus();
  post('popover', { value: { X: x, Y: 5, W: w, H: m.offsetHeight } });
}
$('#bm').onkeydown = $('#pop').onkeydown = e => {
  const b = [...e.currentTarget.querySelectorAll('button')], i = b.indexOf(document.activeElement);
  if (e.key === 'Escape') closeMenu(); else if (e.key === 'ArrowDown') b[(i + 1) % b.length].focus(); else if (e.key === 'ArrowUp') b[(i + b.length - 1) % b.length].focus(); else return;
  e.preventDefault();
};
addEventListener('pointerdown', e => { if (!e.target.closest?.('#bm,#star,#pop')) closeMenu(); }, true);
function drawFavs() {
  const chip = b => grab(el('div.chip', { 'data-mark': b.url }, el('button', { title: b.url + (b.kind === 'auto' ? `\nSaved automatically, ${b.visits} visits` : '') + (b.remind ? '\nComing back ' + when(b.remind) : ''), onclick: () => post('go', { text: b.url }) }, fav(b.url), el('span', {}, b.title)),
    el('button.x', { 'aria-label': 'Remove ' + b.title, title: 'Remove', onclick: () => post('unsave', { text: b.url }) }, icon('x'))), b);
  const sec = (t, l) => l.length ? [t && el('h2', {}, t), el('div', {}, ...l.map(chip))] : [];
  $('#favs').replaceChildren(...[...sec('', inBar().filter(b => !b.folder).slice(0, 40)), ...foldersOf(inBar()).flatMap(f => { const [h, d] = sec(f, inBar().filter(b => b.folder === f)); h.prepend(icon('folder')); h.dataset.folder = f; h.oncontextmenu = e => { e.preventDefault(); folderMenu(f, e); }; if (d.children.length > 12) { const n = d.children.length - 11; [...d.children].slice(11).forEach(c => c.remove()); d.append(el('div.chip', {}, el('button', { onclick: e => openFolder(f, e.currentTarget) }, `${n} more`))); } return [h, d]; }), ...sec('For later', book.items.filter(b => b.kind === 'later'))].filter(Boolean));
}
let due = null;
{ const [o, t, d] = $('#due').querySelectorAll('button');
  o.onclick = () => { closePanels(); post('openDue', { text: due.url }); }; t.onclick = () => post('remind', { text: due.url, value: 1 }); d.onclick = () => post('remind', { text: due.url, value: '' }); }

