// ---- command palette: anything by name
let cmdAt = 0, cmds = [];
const SETS = [['blockAds', 'Block ads'], ['blockTrackers', 'Block trackers'], ['hideBanners', 'Block cookie banners'], ['disguise', 'Disguise this Mac'], ['freeCopy', 'Always allow copying and right-click'], ['skipSponsors', 'Skip sponsors in YouTube videos'], ['preload', 'Load links ahead'], ['askShare', 'Ask before sharing a site'], ['hidePersonal', 'Hide personal details from the AI'], ['zdr', 'Zero data retention only'], ['reopenTabs', 'Reopen tabs after quitting'], ['saveChats', 'Keep chats'], ['news', 'News on the start page'], ['autoBookmarks', 'Bookmark websites I visit twice'], ['autoUpdate', 'Look for updates every day']];
function allCommands() {
  const web = !!cur().url && !cur().term, L = [], add = (t, k, ic, f, more = '') => L.push({ t, k, ic, f, s: (t + ' ' + k + ' ' + more).toLowerCase() });
  for (const t of tabs) if (t.id !== active) add(t.title || host(t.url) || 'New tab', t.term ? 'Terminal' : 'Open tab', t.url || (t.term ? 'term' : 'plus'), () => { closePanels(); post('activate', { tab: t.id }); }, t.url);
  for (const b of book.items) add(b.title, b.folder || 'Bookmark', b.url, () => goTo(b, {}), b.url);
  if (web) for (const [t, ic, f, more] of [['Translate this page', 'lang', () => askTranslate(), 'arabic english language'], ['Summarize this page', 'sum', summarize], ['Read an archived copy', 'arch', () => runTool('arch'), 'paywall wayback'], ['Allow copying and right-click here', 'copy', () => runTool('copy'), 'select text'], ['Save video, sound or pictures', 'film', () => openMedia(), 'download image zoom'],
    ['Find on page', 'find', () => kc.menu('find')], ['Float the video', 'float', () => runTool('float')], ['Print', 'print', () => runTool('print')], ['Reload', 're', () => post('nav', { text: 'reload' })], ['Bookmark this page', 'star', () => $('#star').click()], ['Who this site talks to', 'shield', () => $('#shield').click(), 'privacy report']]) add(t, 'Page', ic, f, more);
  for (const [t, ic, f, more] of [['New tab', 'plus', () => post('new')], ['New window', 'window', () => runTool('window')], ['New terminal', 'term', () => runTool('term')], ['Reopen closed tab', 'undo', () => runTool('undo')], ['Attach a file for the AI', 'clip', () => runTool('clip'), 'pdf word document'], ['New chat', 'chat', () => $('#newchat').click()], ['Show or hide the assistant', 'chat', () => toggleSide()],
    ['Remote computers', 'remote', () => runTool('remote')], ['Downloads', 'load', () => show('loads')], ['Open a torrent file', 'load', () => { used('torrent'); torFile.click(); }, 'magnet bittorrent'], ['Record this page', 'film', () => { used('record'); openMedia(); }, 'screen video sound capture'], ['Privacy ledger', 'list', () => show('ledger')], ['Settings', 'gear', () => show('settings')], ['Start page', 'house', () => $('#homeb').click(), 'local home'], ['My website', 'heart', () => $('#webb').click(), 'internet home'], ['Choose the tools', 'tiles', () => chooseTools($('#rim').getBoundingClientRect()), 'bar customize'], ['Check for updates', 'update', () => $('#upd').click()], ['Tour', 'ok', () => show('tour')], ['Erase everything', 'trash', () => erase()]]) add(t, 'Action', ic, f, more);
  for (const [k, t] of SETS) add(t, S[k] ? 'On. Turn off' : 'Off. Turn on', 'gear', () => { save({ [k]: !S[k] }); toast(`${t}: ${S[k] ? 'off' : 'on'}`); }, 'setting');
  return L;
}
const KEYS = { 'Translate this page': '⌃⌘L', 'Summarize this page': '⌃⌘S', 'Read an archived copy': '⌃⌘Y', 'Save video, sound or pictures': '⌥⌘S', 'Find on page': '⌘F', 'Float the video': '⌥⌘P', Print: '⌘P', Reload: '⌘R', 'Bookmark this page': '⌘D', 'New tab': '⌘T', 'New window': '⌘N', 'New terminal': '⌥⌘T', 'Reopen closed tab': '⇧⌘T', 'Attach a file for the AI': '⌘O', 'Show or hide the assistant': '⌘E', 'Remote computers': '⌥⌘R', Downloads: '⌥⌘L', 'Privacy ledger': '⇧⌘L', Settings: '⌘,', 'Start page': '⇧⌘H', 'My website': '⌃⌘H', 'Erase everything': '⇧⌘⌫' };
function palette() {
  if (popFor === 'palette') return closeMenu(); raw('focus');
  const all = allCommands(), i = el('input', { placeholder: 'Find a tab, bookmark, setting or action', ariaLabel: 'Command palette', dir: 'auto', autocomplete: 'off', spellcheck: false }), list = el('div.cmds', { role: 'listbox' });
  const run = c => { closeMenu(); c.f(); }, draw = () => {
    const q = i.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    cmds = all.filter(c => q.every(w => c.s.includes(w))); if (q.length) cmds.sort((a, b) => b.t.toLowerCase().startsWith(q[0]) - a.t.toLowerCase().startsWith(q[0]));
    cmds = cmds.slice(0, 9); if (q.length) cmds.push({ t: `Ask the AI: ${i.value.trim()}`, k: '', ic: 'chat', f: () => { toggleSide(true); send(i.value); } }, { t: `Search or open: ${i.value.trim()}`, k: '', ic: 'find', f: () => { closePanels(); post('go', { text: i.value.trim(), on: true }); } });
    cmdAt = Math.min(cmdAt, Math.max(0, cmds.length - 1)); list.replaceChildren(...cmds.map((c, n) => el('button' + (n === cmdAt ? '.on' : ''), { role: 'option', tabIndex: -1, 'aria-selected': n === cmdAt, onclick: () => run(c) }, /^https?:/.test(c.ic) ? fav(c.ic) : icon(c.ic), el('span', { dir: 'auto' }, c.t), el('small', {}, KEYS[c.t] || c.k))));
  };
  i.oninput = () => { cmdAt = 0; draw(); fitPop(); };
  i.onkeydown = e => { e.stopPropagation(); if (e.key === 'Escape') closeMenu(); else if (e.key === 'Enter' && cmds[cmdAt]) { e.preventDefault(); run(cmds[cmdAt]); } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); cmdAt = (cmdAt + (e.key === 'ArrowDown' ? 1 : cmds.length - 1)) % cmds.length; draw(); } };
  cmdAt = 0; draw(); const r = area, w = Math.min(560, r.width - 12); pop(new DOMRect(r.left + (r.width - w) / 2, r.top + Math.min(70, r.height / 8), 0, 0), [i, list], w, 'palette');
}
function fitPop() { const m = $('#pop'); lift(m, place(m, popAt, m.offsetWidth), popAt); }

