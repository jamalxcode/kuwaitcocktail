// ---- tools and bookmark bars
const SIDES = [['top', 'Under the address bar'], ['left', 'Left side'], ['right', 'Right side'], ['bottom', 'Bottom'], ['off', 'Hidden']];
const BARS = [{ id: '#marks', key: 'bookmarkBar', home: 'top' }, { id: '#tools', key: 'toolsBar', home: 'left' }];
// A website with its own button: its tab if there is one, else a new one.
const openSite = u => { closePanels(); const t = tabs.find(t => host(t.url) === host(u)); t ? post('activate', { tab: t.id }) : post('open', { text: u }); };
let summing = false; // the assistant's task began with this button
const summarize = () => { toggleSide(true); const was = busy; if (send('Summarize this page') && !was && !cmp) summing = true; };
// [icon, what it does, needs a page, action, name, shortcut]. The last ones join the bar by
// themselves once they have been used a few times.
const TOOLS = [['find', 'Find on page', 1, () => kc.menu('find'), 'Find', '⌘F'], ['out', 'Zoom out', 1, () => post('nav', { text: 'zoomout' }), 'Smaller', '⌘−'], ['in', 'Zoom in', 1, () => post('nav', { text: 'zoomin' }), 'Larger', '⌘+'], ['film', 'Save video, sound and pictures, or record', 1, () => openMedia(), 'Save', '⌥⌘S'], ['float', 'Float the video over other windows', 1, () => post('float'), 'Float', '⌥⌘P'], ['lang', 'Translate this page', 1, () => askTranslate(), 'Translate', '⌃⌘L'], ['print', 'Print', 1, () => post('nav', { text: 'print' }), 'Print', '⌘P'],
  ['sum', 'Summarize this page', 1, summarize, 'Summarize', '⌃⌘S'], ['memo', 'Notes beside this page', 1, () => toggleMemos(), 'Notes', '⌃⌘N'], ['arch', 'Look for an archived copy of this page', 1, () => post('archive'), 'Archive', '⌃⌘Y'], ['copy', 'Allow copying and right-click on this site', 1, () => post('freeCopy'), 'Copying', ''], null, ['clip', 'Attach a file for the assistant', 0, () => pickFile(), 'Attach', '⌘O'], ['term', 'New terminal', 0, () => post('term'), 'Terminal', '⌥⌘T'], ['remote', 'Remote computers', 0, () => show('remote'), 'Remote', '⌥⌘R'], ['window', 'New window', 0, () => post('window'), 'Window', '⌘N'], ['gram', 'Telegram in a tab', 0, () => openSite('https://web.telegram.org/'), 'Telegram', ''], ['load', 'Downloads', 0, () => show('loads'), 'Downloads', '⌥⌘L'], ['undo', 'Reopen closed tab', 0, () => post('reopen'), 'Reopen', '⇧⌘T'], ['list', 'Privacy ledger: everything that was sent', 0, () => show('ledger'), 'Ledger', '⇧⌘L']];
const LATER = ['arch', 'copy', 'clip'], CORE = ['find', 'lang', 'sum', 'memo', 'film', 'gram', 'load', 'list'], RARE = ['term', 'remote'], OFTEN = 3;
// How often a tool has to be used before it is in the bar. With S.simple the bar starts with
// the CORE ones, and the RARE ones come with their first use.
const need = id => LATER.includes(id) ? OFTEN : !S?.simple || CORE.includes(id) ? 0 : RARE.includes(id) ? 1 : OFTEN;
const uses = id => S?.tools?.[id] || 0, inTools = id => uses(id) >= need(id);
// Recording and torrents show their buttons in other places once they have been used.
const met = id => !S?.simple || uses(id) > 0;
const setTool = (id, on) => { const n = on ? need(id) : -1; (S.tools ??= {})[id] = n; save({ tools: { [id]: n } }); drawTools(); };
// Something outside the bar was used: after a few times it gets a place there, unless the
// user took it out.
function used(id) {
  const t = TOOLS.find(t => t?.[0] === id), n = uses(id); if (!S || n < 0 || (t ? inTools(id) : n)) return;
  (S.tools ??= {})[id] = n + 1; save({ tools: { [id]: n + 1 } });
  if (t && inTools(id) && S.toolsBar !== 'off') { drawTools(); toast(`“${t[4]}” is now in the tools bar, because you use it`, 'good', 'Undo', () => setTool(id, false)); }
}
const runTool = id => { used(id); TOOLS.find(t => t?.[0] === id)[3](); };
// The tools that are not in the bar.
function moreTools() {
  if (wasPop === 'more') return closeMenu(); const at = spot($('#moreb')), off = !cur().url || !!panel;
  pop(at, [...TOOLS.filter(t => t && !inTools(t[0])).map(t => { const b = item(t[0], t[1], () => runTool(t[0]), t[5]); b.disabled = !!t[2] && off; return b; }), el('hr'), item('tiles', 'Choose the tools', () => chooseTools(at))], 320, 'more');
}
// The two switches people look for most; also in the menu of the button that arranges tabs.
const flips = () => { const low = S.tabBar !== 'top', left = S.toolsBar === 'left'; return [item(low ? 'tabs-top' : 'tabs-low', low ? 'Tabs at the top' : 'Tabs at the bottom', () => save({ tabBar: low ? 'top' : 'bottom' })), S.toolsBar !== 'off' && item(left ? 'side-right' : 'side-left', left ? 'Tools on the right' : 'Tools on the left', () => save({ toolsBar: left ? 'right' : 'left' }))]; };
// Right-click a bar to arrange all of them.
function barMenu(e, tool) {
  e.preventDefault(); const at = spotOf(e), on = S.toolsBar !== 'off', sides = (key, t) => pop(at, [el('div.note', {}, t), ...SIDES.map(([v, t]) => item(S[key] === v ? 'ok' : v === 'off' ? 'x' : 'side-' + (v === 'right' ? 'right' : 'left'), t, () => save({ [key]: v })))]), t = TOOLS.find(t => t?.[0] === tool);
  pop(at, [t && item('x', `Take “${t[4]}” out of the bar`, () => { setTool(tool, false); toast(`“${t[4]}” was taken out`, 'good', 'Undo', () => setTool(tool, true)); }), t && el('hr'),
    ...flips(),
    item('side-left', 'Place the tools bar', () => sides('toolsBar', 'Tools bar')), item('star-on', inBar().length ? 'Place the bookmark bar' : 'Place the bookmark bar (empty now)', () => sides('bookmarkBar', 'Bookmark bar')), el('hr'),
    on && item(S.barLabels ? 'no' : 'ok', S.barLabels ? 'Hide the names' : 'Show the names', () => save({ barLabels: !S.barLabels })), on && item('tiles', 'Choose the tools', () => chooseTools(at)), on && !S.simple && item('undo', 'Start again with seven tools', () => { const was = { ...S.tools }, none = Object.fromEntries(Object.keys(was).map(k => [k, 0])); save({ simple: true, tools: none }); toast('Others join as you use them', 'good', 'Undo', () => save({ simple: false, tools: was })); }),
    item(on ? 'x' : 'ok', on ? 'Hide the tools bar' : 'Show the tools bar', () => save({ toolsBar: on ? 'off' : 'left' }), '⇧⌘K')], 300, 'bars');
}
function chooseTools(at) {
  pop(at, [el('div.note', {}, 'Tools in the bar'), ...TOOLS.filter(Boolean).map(([id, about, , , name]) => el('button', { role: 'menuitemcheckbox', 'aria-checked': inTools(id), title: about, onclick: e => { setTool(id, !inTools(id)); const b = e.currentTarget; b.ariaChecked = inTools(id); b.lastChild.replaceChildren(inTools(id) ? '✓' : ''); } }, icon(id), el('span', {}, name), el('kbd', {}, inTools(id) ? '✓' : '')))], 230, 'tools');
}
const handle = () => el('div.h', { title: 'Drag to another side' }, icon('grip'));
// Find also works on the browser's own pages; the other page tools only on websites.
function drawTools() {
  const off = !cur().url || !!panel;
  for (const b of $('#tools').querySelectorAll('[data-tool]')) { b.hidden = !inTools(b.dataset.tool); if (b.dataset.page) b.disabled = b.dataset.tool === 'find' ? off && !panel : off; }
  $('#moreb').hidden = TOOLS.every(t => !t || inTools(t[0])); drawJobs();
}
const inBar = () => book.items.filter(b => b.kind !== 'later'), foldersOf = l => [...new Set(l.map(b => b.folder).filter(Boolean))].sort((a, b) => a.localeCompare(b));
// With the command key held, or the middle button, things open in a new tab; with shift too, in front.
const beside = e => !!e && (e.metaKey || e.button === 1);
const goTo = (b, e, o) => { const n = beside(e); closeMenu(); if (!n || e.shiftKey) closePanels(); post(n ? 'beside' : 'go', { text: b.url, ...o, ...(n && { on: !!e.shiftKey }) }); };
function drawMarks() {
  const l = inBar(), one = b => { const e = el('button.b', { title: b.title + '\n' + b.url, 'aria-label': b.title, 'data-mark': b.url, onclick: e => goTo(b, e), onauxclick: e => e.button === 1 && goTo(b, e) }, fav(b.url), el('span', { dir: 'auto' }, b.title)); return grab(e, b); };
  const many = f => el('button.b', { title: 'Folder: ' + f, 'aria-label': f, 'data-folder': f, 'aria-haspopup': 'menu', onclick: e => openFolder(f, e.currentTarget), oncontextmenu: e => { e.preventDefault(); folderMenu(f, e); } }, icon('folder'), el('span', { dir: 'auto' }, f));
  $('#marks').replaceChildren(handle(), ...(l.length ? [...foldersOf(l).map(many), ...l.filter(b => !b.folder).slice(0, 40).map(one)]
    : [el('p.note', {}, 'Your bookmarks appear here. Press ⌘D on a page to add it.')]));
}
function openFolder(f, e) {
  if (wasPop === f) return; const l = inBar().filter(b => b.folder === f);
  pop(spot(e), l.map(b => grab(el('button', { role: 'menuitem', title: b.url, 'data-mark': b.url, onclick: e => goTo(b, e) }, fav(b.url), el('span', { dir: 'auto' }, b.title)), b)), 270, f);
}
const item = (ic, t, f, key) => el('button', { role: 'menuitem', onclick: () => { closeMenu(); f(); } }, icon(ic), el('span', { dir: 'auto' }, t), key ? el('kbd', {}, key) : null);
// A text box inside a menu.
function asks(label, was, done) { const i = el('input', { placeholder: label, ariaLabel: label, value: was, dir: 'auto', autocomplete: 'off' }); i.onkeydown = e => { e.stopPropagation(); if (e.key === 'Escape') closeMenu(); if (e.key === 'Enter') { const v = i.value.trim(); if (v) { closeMenu(); done(v); } } }; setTimeout(() => { i.focus(); i.select(); }, 90); return i; }
const spotOf = e => new DOMRect(e.clientX, e.clientY, 0, 0);
function folderMenu(f, e) { const at = spotOf(e); pop(at, [item('new', 'Rename folder', () => pop(at, [asks('Folder name', f, v => post('folderName', { text: f, value: v }))])), item('folder', 'Dissolve folder, keep bookmarks', () => post('folderName', { text: f, value: '' }))]); }
function markMenu(b, e) {
  const at = spotOf(e), put = f => post('folder', { text: f, value: b.url });
  pop(at, [item('plus', 'Open in new tab', () => post('open', { text: b.url })), item('new', 'Rename', () => pop(at, [asks('Title', b.title, v => post('renameMark', { text: b.url, value: v }))])),
    ...foldersOf(inBar()).filter(f => f !== b.folder).map(f => item('folder', 'Move to ' + f, () => put(f))), item('folder', 'Move to a new folder', () => pop(at, [asks('Folder name', '', put)])),
    b.folder && item('undo', 'Take out of ' + b.folder, () => put('')), item('trash', 'Remove', () => post('unsave', { text: b.url }))]);
}
// Drag a bookmark next to another one, or onto a folder.
function grab(e, b) {
  e.oncontextmenu = ev => { ev.preventDefault(); markMenu(b, ev); };
  e.addEventListener('pointerdown', d => {
    if (d.button) return; let on = false, to = null;
    const move = m => {
      if (!on && Math.hypot(m.clientX - d.clientX, m.clientY - d.clientY) < 7) return; on = true; document.body.classList.add('moving');
      const t = document.elementFromPoint(m.clientX, m.clientY)?.closest('[data-mark],[data-folder]'); if (t !== to) { to?.classList.remove('drop'); to = t; if (to && to.dataset.mark !== b.url) to.classList.add('drop'); }
    };
    const end = u => {
      removeEventListener('pointermove', move); removeEventListener('pointerup', end); removeEventListener('pointercancel', end); document.body.classList.remove('moving'); to?.classList.remove('drop');
      if (!on) return; addEventListener('click', c => { c.stopPropagation(); c.preventDefault(); }, { capture: true, once: true }); setTimeout(() => dispatchEvent(new Event('click')), 0);
      if (!to || to.dataset.mark === b.url || u.type !== 'pointerup') return;
      const near = inBar().find(x => x.url === to.dataset.mark), f = near ? near.folder || '' : to.dataset.folder, l = inBar().filter(x => (x.folder || '') === f), from = l.findIndex(x => x.url === b.url), at = near ? l.indexOf(near) : l.length, rest = l.filter(x => x.url !== b.url).map(x => x.url);
      rest.splice(near ? at : rest.length, 0, b.url); closeMenu(); post('arrangeMarks', { text: f, value: rest });
    };
    addEventListener('pointermove', move); addEventListener('pointerup', end); addEventListener('pointercancel', end);
  });
  return e;
}
