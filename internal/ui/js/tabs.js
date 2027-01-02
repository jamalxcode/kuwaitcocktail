// ---- tabs & toolbar
// Tabs with the same title on different sites also show the site.
const twin = t => t.title && tabs.some(x => x !== t && x.title === t.title && host(x.url) !== host(t.url));
const folded = new Set(), tint = g => HUES[hash(g)];
function tabMenu(t, e) {
  const at = spotOf(e), put = g => post('group', { tab: t.id, text: g }), all = [...new Set(tabs.map(x => x.group).filter(Boolean))], others = tabs.some(x => x !== t && !x.pin && !x.term);
  pop(at, [t.url && item('re', 'Reload', () => post('nav', { tab: t.id, text: 'reload' }), t.id === active ? '⌘R' : ''), t.url && item('copy', 'Duplicate', () => post('dup', { tab: t.id })), item('pin', t.pin ? 'Unpin' : 'Pin', () => post('pin', { tab: t.id })), t.url && item(t.muted ? 'ok' : 'no', 'Mute', () => post('paneMute', { tab: t.id })), el('hr'),
    ...all.filter(g => g !== t.group).map(g => item('folder', 'Add to ' + g, () => put(g))), item('folder', 'Put in a new group', () => pop(at, [asks('Group name', '', put)])), t.group && item('undo', 'Take out of ' + t.group, () => put('')),
    item('view-cols', 'Group tabs by website', () => post('groupSites', { tab: t.id })), item('window', 'Move to a new window', () => post('detach', { tab: t.id })), el('hr'),
    item('undo', 'Reopen closed tab', () => post('reopen'), '⇧⌘T'), others && item('no', 'Close other tabs', () => post('closeOthers', { tab: t.id })), item('x', 'Close', () => post('close', { tab: t.id }), t.id === active ? '⌘W' : '')], 270);
}
function groupMenu(g, e) {
  const at = spotOf(e);
  pop(at, [item('new', 'Rename group', () => pop(at, [asks('Group name', g, v => post('groupName', { text: g, value: v }))])), item('undo', 'Ungroup', () => post('groupName', { text: g, value: '' })), item('x', 'Close these tabs', () => post('groupClose', { text: g }))]);
}
function head(g) {
  const n = tabs.filter(t => t.group === g).length, shut = folded.has(g), ai = g.startsWith('✦ ');
  return el('button.grp', { style: `--c: ${tint(g)}`, title: `${g}\n${n} tabs. Click to ${shut ? 'open' : 'fold'}, right-click for more`, 'aria-expanded': !shut, 'data-group': g, onclick: () => { shut ? folded.delete(g) : folded.add(g); drawTabs(); }, oncontextmenu: e => { e.preventDefault(); groupMenu(g, e); } }, ai ? icon('spark') : null, el('span', { dir: 'auto' }, ai ? g.slice(2) : g), shut ? el('small', {}, n) : null);
}
function drawTabs() {
  spread(); const seen = new Set();
  $('#tabs').replaceChildren(...tabs.flatMap((t, i) => {
    const h = t.group && !seen.has(t.group) ? head(t.group) : null; seen.add(t.group); if (t.group && folded.has(t.group) && t.id !== active) return h ? [h] : [];
    const e = el('div.tab' + (t.id === active ? '.on' : panes.length > 1 && panes.some(p => p.tab === t.id) ? '.seen' : '') + (t.loading ? '.load' : '') + (busy && t.id === aiTab ? '.ai' : '') + (t.group ? '.ing' : '') + (t.doze ? '.doze' : '') + (t.pin ? '.pin' : '') + (t.shows ? '.dl' : ''), { 'data-id': t.id, 'aria-label': t.title || host(t.url) || 'New tab', style: `--c: ${hue(t.url)}; --g: ${t.group ? tint(t.group) : ''}`, role: 'tab', 'aria-selected': t.id === active, draggable: false },
      t.term ? icon(t.remote ? 'remote' : 'term') : t.shows ? icon('load') : fav(t.url), busy && t.id === aiTab ? icon('spark') : t.once ? icon('ghost') : null, tabJob(t.id), el('span.ttl', { dir: 'auto' }, t.title || host(t.url) || 'New tab', twin(t) ? el('small', {}, ' ' + host(t.url)) : null),
      el('button.x', { 'aria-label': 'Close tab', onclick: ev => { ev.stopPropagation(); post('close', { tab: t.id }); } }, icon('x')));
    e.onauxclick = ev => ev.button === 1 && post('close', { tab: t.id }); e.oncontextmenu = ev => { ev.preventDefault(); tabMenu(t, ev); };
    e.onpointerdown = ev => {
      if (ev.button || ev.target.closest('.x')) return;
      if (t.id !== active) { closePanels(); post('activate', { tab: t.id }); }
      const move = m => {
        const all = [...$('#tabs').querySelectorAll('.tab')], at = all.find(c => m.clientX < c.getBoundingClientRect().right) || all.at(-1);
        const to = tabs.findIndex(x => x.id === +at.dataset.id), now = tabs.findIndex(x => x.id === t.id);
        if (Math.abs(m.clientX - ev.clientX) > 12 && to !== now && now >= 0) { tabs.splice(to, 0, tabs.splice(now, 1)[0]); drawTabs(); post('move', { tab: t.id, value: to }); }
      };
      addEventListener('pointermove', move);
      const end = () => { removeEventListener('pointermove', move); for (const k of ENDS) removeEventListener(k, end); };
      addEventListener('pointerup', end); addEventListener('pointercancel', end);
    };
    return h ? [h, e] : [e];
  }));
  markLoads();
}
function drawBar() {
  const t = cur(), u = $('#url');
  if (document.activeElement !== u) u.value = t.term ? 'Terminal on ' + t.term : t.shows ? 'Downloads' : t.url ? host(t.url) || t.url : '';
  $('#back').disabled = !t.back && !(t.err && t.url); $('#fwd').disabled = !t.forward;
  $('#reload').firstChild.firstChild.setAttribute('href', t.loading ? '#i-x' : '#i-re');
  $('#reload').disabled = $('#star').disabled = $('#shield').disabled = !t.url;
  const k = mark?.kind || ''; $('#star').className = 'ib ' + k; $('#star').querySelector('use').setAttribute('href', k === 'later' ? '#i-clock' : k === 'once' ? '#i-ghost' : k ? '#i-star-on' : '#i-star'); if (!$('#bm').hidden) drawMenu();
  const open = t.url && !t.secure && !t.loading && t.url.startsWith('http:');
  $('#shield').querySelector('use').setAttribute('href', open ? '#i-shield-bad' : '#i-shield'); $('#shield').title = open ? 'Not encrypted' : 'Site privacy';
  Object.assign($('#prog').style, { width: (t.loading ? Math.max(8, t.progress * 100) : 100) + '%', opacity: t.loading ? 1 : 0 });
  $('#home').hidden = !!panel || !!t.url || !!t.term || !!t.shows; for (const n of ['remote', 'tour']) $('#' + n).hidden = panel !== n; $('#fail').hidden = !!panel || !t.err; $('#loads').hidden = !inLoads(); if (inLoads()) { if (fresh) setTimeout(markLoads); drawLoads(); }
  if (!$('#home').hidden && !homeSeen && S) post('start'); homeSeen = !$('#home').hidden && !!S;
  $('#settings').hidden = panel !== 'settings'; $('#ledger').hidden = panel !== 'ledger';
  drawTools(); drawOffer(); drawKey(); askStay(); if (!$('#empty').hidden) drawEmpty();
  if (t.err) drawFail(t);
}
const draw = () => { drawTabs(); drawBar(); layout(); };
// ---- a look at a tab the pointer rests on
let peekAt = 0, peekT = 0;
const unpeek = () => { clearTimeout(peekT); peekAt = 0; hush('peek'); };
$('#tabs').addEventListener('mouseover', e => {
  const b = e.target.closest('.tab'), id = b ? +b.dataset.id : 0; if (id === peekAt) return;
  const open = bubFor === 'peek'; unpeek(); if (!id || !S?.previews || e.buttons) return; peekAt = id;
  peekT = setTimeout(() => {
    const t = tabs.find(t => t.id === id), b = $(`#tabs [data-id="${id}"]`); if (!t || !b || peekAt !== id) return; const seen = id === active || panes.length > 1 && panes.some(p => p.tab === id), why = t.once ? 'Visit once' : t.doze ? 'Asleep. It loads when you open it' : '';
    if (light('peek', spot(b), [seen || !t.url || t.once || t.doze || t.err ? null : el('div.shot', {}, fav(t.url)), el('div', {}, el('b', { dir: 'auto' }, t.title || host(t.url) || 'New tab'), el('small', {}, [host(t.url), t.group, why].filter(Boolean).join(' · ')))], 270) && $('#bub .shot')) post('peek', { tab: id });
  }, open ? 60 : 550);
});
$('#tabs').addEventListener('mouseleave', unpeek); $('#tabs').addEventListener('pointerdown', unpeek, true);
// ---- what this page calls for, in the address bar
const passed = new Set(), tongueOf = c => { try { return new Intl.DisplayNames(['en'], { type: 'language' }).of(c); } catch { return c; } };
function drawOffer() {
  const t = cur(), b = $('#offer'), key = k => k + ' ' + (k === 'again' ? host(t.url) : t.url), free = k => !passed.has(key(k));
  const o = panel || !t.url || t.term || t.err ? null : t.login && free('key') ? ['key', 'Fill in password', 'Opens a box that Apple Passwords or 1Password can fill. Nothing is kept'] : t.out && free('again') ? ['again', 'Sign in again', `${host(t.url)} has signed you out. Click to go to its sign-in page; the box for Apple Passwords or 1Password opens by itself`] : t.locked && free('copy') ? ['copy', 'Allow copying', 'This site stopped you from selecting, copying or right-clicking. Click to allow it until you quit'] : t.wall && free('arch') && !/(^|\.)archive\.org$/.test(host(t.url)) ? ['arch', 'Archived copy', 'This page seems to be for subscribers. Click to ask the Internet Archive for a public copy (⌃⌘Y)'] : t.tongue && !t.lang && !turned.has(t.id) && free('lang') ? ['lang', 'Translate', `This page is in ${tongueOf(t.tongue)}. Click to translate it (⌃⌘L)`] : null;
  b.hidden = !o; if (!o) { b.dataset.o = ''; return; } if (b.dataset.o === key(o[0])) return; b.dataset.o = key(o[0]);
  b.replaceChildren(icon(o[0] === 'again' ? 'key' : o[0]), el('span', {}, o[1])); b.title = o[2] + '. Right-click for more'; b.ariaLabel = o[1];
  b.onclick = () => { if (o[0] === 'key') return post('fillPass'); passed.add(key(o[0])); b.hidden = true; if (o[0] === 'again') { passed.delete(key('again')); b.dataset.o = ''; return post('again'); } runTool(o[0]); };
  b.oncontextmenu = e => { e.preventDefault(); e.stopPropagation(); pop(spot(b), [item('x', o[0] === 'again' ? 'Not on this site' : 'Not on this page', () => { passed.add(key(o[0])); drawOffer(); }), o[0] === 'lang' && item('no', `Never for ${tongueOf(t.tongue)}`, () => { const was = t.tongue; passed.add(key('lang')); save({ noTranslate: { [was]: true } }); drawOffer(); toast(`Pages in ${tongueOf(was)} are left alone`, 'good lang', 'Undo', () => { passed.delete(key('lang')); save({ noTranslate: { [was]: false } }); drawOffer(); }); })], 240); };
}
// ---- the key: what happens to the sign-in on this site when the browser quits
const keyState = t => panel || !t.url || t.term || t.err || t.out ? null : t.unsaved ? ['bad', 'Not saved', 'Your sign-in could not be saved on this Mac, so it lasts until you quit'] : t.kept ? ['kept', 'Kept', 'What this site saves, such as your sign-in, is kept after quitting'] : t.entered ? ['lost', 'Forgotten when you quit', 'Your sign-in here is forgotten when you quit'] : null;
function drawKey() {
  const t = cur(), b = $('#kept'), k = keyState(t); b.hidden = !k; if (!k) return; b.className = k[0]; b.title = k[2] + '. Click to change'; b.ariaLabel = k[2]; b.lastChild.textContent = k[1];
}
$('#kept').onclick = () => {
  if (wasPop === 'kept') return closeMenu(); const t = cur(), k = keyState(t), h = mark?.site || host(t.url); if (!k) return;
  pop(spot($('#kept')), [el('div.note', {}, k[2] + (t.kept && !t.unsaved ? `. Cookies and storage of ${h} are kept encrypted on this Mac.` : '.')),
    t.kept ? item('no', `Forget ${h} when I quit`, () => { post('unstay', { text: h }); toast(`${h} is forgotten when you quit`, 'good key', 'Undo', () => post('stay')); }) : item('ok', `Stay signed in to ${h}`, () => { post('stay'); toast(`You stay signed in to ${h}`, 'good key', 'Undo', () => post('unstay', { text: h })); }),
    item('key', 'Fill in password', () => post('fillPass'), '⇧⌘\\'), item('undo', `${h} is stuck: start it again`, () => post('anew', { tab: t.id })), item('gear', 'All sites you stay signed in to', () => { show('settings'); setting('Stay signed in'); })], 300, 'kept');
};
// The question after a sign-in. Closing it leaves things as they are.
const askedStay = new Set();
function askStay() {
  const t = cur(), q = t.ask; if (!q) for (const k of askedStay) if (k.startsWith(t.id + ' ')) askedStay.delete(k);
  if (!q || panel || askedStay.has(t.id + ' ' + q.site) || !$('#pop').hidden || t.loading) return; askedStay.add(t.id + ' ' + q.site);
  if (q.file) return askFile(t, q);
  const say = yes => () => { closeMenu(); post(yes ? 'stayYes' : 'stayNo', { tab: t.id }); toast(yes ? `You stay signed in to ${q.site}` : `${q.site} is forgotten when you quit`, 'good key'); };
  pop(spot($('#kept').hidden ? $('#star') : $('#kept')), [el('div.stayq', {}, icon('key'), el('b', {}, `Stay signed in to ${q.site}?`),
    el('p', {}, q.kept ? 'Yes, unless you say no. Next time you open the browser, you will still be signed in.' : 'If you say yes, you will still be signed in the next time you open the browser.'),
    q.also && el('p', {}, `You signed in through ${q.also}, so that is kept too, and its other sites will know you as well.`),
    el('p.small', {}, 'Kept encrypted on this Mac. Anyone using this Mac under your account is signed in too.'),
    el('div.two', {}, el('button.btn', { onclick: say(false) }, 'No, forget it'), el('button.btn.pri', { onclick: say(true) }, 'Yes, stay signed in')))], 340, 'stayq');
  setTimeout(() => document.activeElement?.blur(), 90); // a key meant for the page is no answer
}
// The same after a file was given to a site that keeps what it makes of it in the browser.
function askFile(t, q) {
  const say = yes => () => { closeMenu(); post(yes ? 'stayYes' : 'stayNo', { tab: t.id }); toast(yes ? `What ${q.site} saves is kept` : `What ${q.site} saved is forgotten when you quit`, 'good key'); };
  pop(spot($('#kept').hidden ? $('#star') : $('#kept')), [el('div.stayq', {}, icon('key'), el('b', {}, `Keep what you added to ${q.site}?`),
    el('p', {}, 'This site saves what was in your file in the browser, perhaps nowhere else. ' + (q.kept ? 'It is kept, unless you say no.' : 'If you say yes, it is still there the next time you open the browser.')),
    el('p.small', {}, 'Kept encrypted on this Mac, together with a sign-in if you have one there.'),
    el('div.two', {}, el('button.btn', { onclick: say(false) }, 'No, forget it'), el('button.btn.pri', { onclick: say(true) }, 'Yes, keep it')))], 340, 'stayq');
  setTimeout(() => document.activeElement?.blur(), 90);
}
for (const e of [$('#strip'), $('#bar')]) {
  e.onmousedown = e => { if (!e.target.closest('.tab,button,form')) raw('drag'); };
  e.ondblclick = e => { if (!e.target.closest('.tab,button,form')) raw('zoom'); };
}
$('#newtab').onclick = () => { closePanels(); post('new'); focusUrl(); };
$('#back').onclick = () => post('nav', { text: 'back' }); $('#fwd').onclick = () => post('nav', { text: 'forward' });
$('#homeb').onclick = () => { closePanels(); post('home'); }; $('#webb').onclick = () => { closePanels(); post('web'); };
let homepage = ''; const web = () => /^https?:/.test(cur().url), setHome = u => post('setHome', { text: u });
const typeHome = () => pop(spot($('#webb')), [el('div.note', {}, 'The heart button opens a website of your own choice. Which one?'), asks('Address, such as example.com', homepage, u => { setHome(u); toast('The heart button now opens it', 'good heart'); }), web() && item('heart', 'Use the open page', () => setHome(cur().url))], 300);
$('#webb').oncontextmenu = e => {
  e.preventDefault();
  pop(spot($('#webb')), [web() && cur().url !== homepage && item('heart', 'Make this page My website', () => { setHome(cur().url); toast('The heart button now opens this page', 'good heart'); }), item('new', 'Type an address', typeHome),
    homepage && item('undo', 'Clear it', () => setHome('')), item('gear', 'Settings', () => show('settings'))]);
};
function homeRow() {
  const i = el('input', { value: homepage, placeholder: 'example.com', ariaLabel: 'Address of My website', dir: 'ltr', autocomplete: 'off', spellcheck: false, onchange: () => setHome(i.value) });
  return [row('My website', 'The website that the heart button and ⌃⌘H open. Encrypted on this Mac.', el('div.stack.hp', {}, i, web() ? el('button.btn', { onclick: () => setHome(cur().url) }, 'Use the open page') : null, homepage ? el('button.btn', { onclick: () => setHome('') }, 'Clear') : null))];
}
// Everything the start page does, in one place. Its own gear button has the same switches.
const redo = () => afterSave(() => post('start')), swOn = (k, n) => el('input.sw', { type: 'checkbox', checked: !S[k]?.[n], ariaLabel: n, onchange: () => flip(k, n) });
function startRows() {
  const ask = k => el('input.sw', { type: 'checkbox', checked: !!S[k], ariaLabel: k, onchange: e => { if (e.target.checked) turnOn(k); else { save({ [k]: false }); redo(); } } }), towns2 = begun?.prayer?.cities || [];
  const nm = el('input', { value: S.name || '', placeholder: 'No name', ariaLabel: 'Name for the greeting', dir: 'auto', autocomplete: 'off', spellcheck: false, onchange: () => { save({ name: nm.value.trim() }); redo(); } });
  const city = el('select', { ariaLabel: 'City', onchange: e => pickCity(e.target.value) }, el('option', { value: '' }, 'By my time zone'), ...towns2.map(c => el('option', { value: c }, c))); city.value = S.city || '';
  return [el('h2', {}, 'Start page'),
    row('The start page', 'The house button and new tabs open it. Drag widgets by their title; ⌘Z takes a change back.', el('button.btn', { onclick: () => { closePanels(); post('home'); } }, 'Open it')),
    row('Weather', 'From Open-Meteo, which learns the city below and not where you are.', ask('weather')),
    row('City', 'For the weather and prayer times.', city),
    row('Prices', 'From Yahoo Finance, which sees which ones you watch.', ask('market')),
    row('Today’s appointments', 'From this Mac’s calendar. macOS asks you first, and they stay here.', ask('calendar')),
    row('News on the start page', 'Headlines straight from the publishers and The World Now (news.sala.company), which gathers many more. Reports of the same thing become one. Fetched at most every half hour while you look at the page. They see your internet address, as with any visit, but not what you like: sorting happens on this Mac.', sw('news', S.news)),
    row('Headlines ready at once', 'Keeps the last ones, encrypted, so that the page does not start empty. They are the same for everyone with your topics.', swOn('startStill', 'keep')),
    adv(row('Pictures of the main stories', 'Fetched from the publishers, whatever you read.', swOn('startStill', 'pics'))),
    row('Questions go to the AI', 'What looks like a question in the search bar is answered by the assistant. Turned off, everything is searched for.', swOn('startStill', 'ask')),
    row('Name in the greeting', 'Only if you like. It stays on this Mac.', nm),
    adv(row('Greet me', '', swOn('startStill', 'greeting'))), adv(row('Colours follow the time of day', '', swOn('startStill', 'colour'))),
    adv(row('Show the shortcuts', '', swOn('startOff', 'most'))), adv(row('Shortcuts follow what I use', 'Turned off, they stay as they are now.', el('input.sw', { type: 'checkbox', checked: !still('sites'), ariaLabel: 'Shortcuts follow what I use', onchange: e => lockTiles(!e.target.checked) }))),
    adv(row('News I read about comes first', '', swOn('startStill', 'news'))), adv(row('Sort the sites I use into groups', '', swOn('startStill', 'kinds'))), adv(row('Surprises suit what I use', '', swOn('startStill', 'explore'))),
    adv(row('Keep “Continue browsing” for a week', 'Encrypted. Turned off, it is forgotten when you quit.', el('input.sw', { type: 'checkbox', checked: S.keepRecent, ariaLabel: 'Keep Continue browsing', onchange: e => { save({ keepRecent: e.target.checked }); redo(); } }))),
    row('Learn what I use', 'To put your sites and news first, the browser counts site visits and words from page titles, encrypted on this Mac and never sent. Older use fades. Mail, banks, chats and health sites only count as visits. Turning this off forgets it all.', sw('learnUse', S.learnUse)),
    row('Forget what it learned', 'Your sites, interests and what you hid. Your note and feeds stay.', el('button.btn', { onclick: () => { post('startForget'); toast('Forgotten', 'good trash'); } }, 'Forget'))];
}
