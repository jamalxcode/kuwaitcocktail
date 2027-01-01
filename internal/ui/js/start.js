// ---- start page
let begun = null, moreNews = false, homeSeen = false, noteT;
const PARTS = [['most', 'Most used sites'], ['news', 'News'], ['pray', 'Prayer times'], ['marks', 'Bookmarks'], ['note', 'Note'], ['shelves', 'Directory']];
const ago = t => { const m = (Date.now() - new Date(t)) / 6e4; return !(m < 2e4) ? '' : m < 1 ? 'now' : m < 60 ? Math.round(m) + ' min' : m < 1440 ? Math.round(m / 60) + ' h' : Math.round(m / 1440) + ' d'; };
const opens = u => e => goTo({ url: u }, e);
function drawStart() {
  if (!begun || !S) return; const d = begun, off = S.startOff || {}, nc = $('#newsc');
  const pins = d.pins || [], pinned = new Set(pins.map(p => host(p.url)));
  $('#most').replaceChildren(...pins.map(p => el('div.tile.pin', { draggable: true, 'data-u': p.url }, el('button', { title: p.url + '\nPinned. Drag to move', onclick: opens(p.url) }, fav(p.url), el('span', { dir: 'auto' }, p.name)), el('button.x', { title: 'Unpin', ariaLabel: 'Unpin ' + p.name, onclick: () => post('startPin', { text: p.url }) }, icon('x')))),
    ...(off.most ? [] : d.top.filter(s => !pinned.has(host(s.url))).map(s => el('div.tile', { draggable: true, 'data-u': s.url, 'data-n': s.title }, el('button', { title: s.url, onclick: opens(s.url) }, fav(s.url), el('span', { dir: 'auto' }, s.title)), el('button.x.pinb', { title: 'Keep in front', ariaLabel: 'Pin ' + s.title, onclick: () => post('startPin', { text: s.url, on: true, value: { Name: s.title } }) }, icon('pin')), el('button.x', { title: 'Don’t show here', ariaLabel: 'Don’t show ' + s.title, onclick: () => post('startHide', { text: s.url }) }, icon('x'))))));
  nc.hidden = !!off.news || !S.news; $('#notec').hidden = !!off.note; $('#marksc').hidden = !!off.marks || !$('#favs').children.length;
  nc.firstChild.replaceChildren(d.words.length ? 'News for you' : 'News', el('button.btn', { title: 'An AI sums up these headlines. The cost is shown first', onclick: () => askBrief({}) }, 'Brief me'), el('button.btn', { style: 'margin-left:0', disabled: d.busy, title: d.at > '2000' ? 'Fetched ' + (ago(d.at) === 'now' ? 'just now' : ago(d.at) + ' ago') : '', onclick: () => post('start', { on: true }) }, d.busy ? 'Fetching…' : 'Refresh'));
  const list = moreNews ? d.stories : d.stories.slice(0, 9);
  nc.lastChild.replaceChildren(...[drawBrief(), d.rising?.length && el('div.words.up', {}, el('small', {}, 'Rising'), ...d.rising.map(w => el('button', { title: 'Named by many outlets in the last hours. Press to search', dir: 'auto', onclick: () => post('go', { text: w + ' news', on: true }) }, w))), d.words.length && el('div.words', {}, ...d.words.slice(0, 8).map(w => el('button', { title: 'You read about this. Press to stop using it', dir: 'auto', onclick: () => post('startMute', { text: w }) }, w))),
    ...list.flatMap(s => [el('button.tale' + (s.breaking ? '.hot' : ''), { dir: 'auto', title: s.title + '\n' + s.url, onclick: opens(s.url) }, el('span.hl', {}, s.title), el('small', {}, ...(s.breaking ? [el('b', {}, 'Breaking'), ' · '] : []), [s.source, ago(s.time)].filter(Boolean).join(' · '), ...(s.why ? [' · ', el('b', {}, s.why)] : []))),
      ...(s.more?.length ? [el('button.rep', { title: 'How others report it', 'aria-expanded': openTale === s.url, onclick: () => { openTale = openTale === s.url ? '' : s.url; drawStart(); } }, '+' + (s.reports - 1) + (s.reports === 2 ? ' report' : ' reports')), ...(openTale === s.url ? s.more.map(r => el('button.tale.sub', { dir: 'auto', title: r.url, onclick: opens(r.url) }, r.title, el('small', {}, r.source))) : [])] : [])]),
    !list.length && el('p.note', {}, d.busy ? 'Asking the publishers…' : 'No headlines yet.'),
    d.stories.length > 9 && el('button.btn', { onclick: () => { moreNews = !moreNews; drawStart(); } }, moreNews ? 'Fewer' : 'More'),
    !d.busy && d.failed?.length && el('p.note', {}, 'No answer from ' + d.failed.join(', ') + '.')].filter(Boolean));
  const t = $('#notec textarea'); if (document.activeElement !== t) t.value = d.note;
  drawPrayer(d.prayer || {}, off.pray);
  $('#cards').querySelectorAll('.shelf').forEach(c => c.remove());
  $('#cards').append(...(d.own || []).map(c => el('section.sheet.shelf.own', { 'data-k': 'own:' + c.name, 'data-own': c.name }, el('h2', {}, c.name, el('button.btn', { title: 'Change this shelf', ariaLabel: 'Change ' + c.name, onclick: e => editShelf(c, e.currentTarget) }, 'Edit')), c.sites.length ? el('div.links', {}, ...c.sites.map(l => el('button', { title: l.url, onclick: opens(l.url) }, fav(l.url), el('span', { dir: 'auto' }, l.name)))) : el('p.note', {}, 'Drag a site here, or press Edit.'))));
  if (!off.shelves) $('#cards').append(...d.shelves.map(c => el('section.sheet.shelf', { 'data-k': 'dir:' + c.name }, el('h2', {}, c.name), el('div.links', {}, ...c.sites.map(l => el('button', { title: l.url, onclick: opens(l.url) }, fav(l.url), el('span', { dir: 'auto' }, l.name)))))));
  arrange();
}
let openTale = '', briefed = null, dragged = null;
const cardKey = c => c.dataset.k || c.id;
function arrange() {
  const o = begun.order || [], all = [...$('#cards').children], at = c => { const i = o.indexOf(cardKey(c)); return i < 0 ? 1e3 : i; }, now = all.map((c, i) => [c, at(c), i]).sort((a, b) => a[1] - b[1] || a[2] - b[2]).map(x => x[0]);
  if (now.some((c, i) => c !== all[i]) && !$('#cards').contains(document.activeElement?.closest?.('textarea'))) $('#cards').append(...now);
  for (const c of all) { const h = c.querySelector('h2'); h.draggable = true; h.title = 'Drag to move this card'; }
}
{ const box = $('#home'), cards = $('#cards'), clear = () => box.querySelectorAll('.drop').forEach(x => x.classList.remove('drop'));
  box.addEventListener('dragstart', e => { const h = e.target.closest?.('.sheet > h2'), t = e.target.closest?.('.tile'); dragged = h ? { card: h.parentNode } : t ? { site: t.dataset.u, name: t.dataset.n || t.querySelector('span:last-child').textContent } : null; if (dragged) { e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', dragged.site || cardKey(dragged.card)); } });
  const target = e => dragged?.card ? e.target.closest?.('.sheet') : dragged?.site ? e.target.closest?.('.own, .tile') || (e.target.closest?.('#most')) : null;
  box.addEventListener('dragover', e => { const t = target(e); clear(); if (!t || t === dragged.card) return; e.preventDefault(); t.classList.add('drop'); });
  box.addEventListener('dragend', () => { dragged = null; clear(); });
  box.addEventListener('drop', e => {
    const t = target(e), g = dragged; clear(); dragged = null; if (!t || !g) return; e.preventDefault(); e.stopPropagation();
    if (g.card) { if (t === g.card) return; const r = t.getBoundingClientRect(); e.clientY > r.top + r.height / 2 ? t.after(g.card) : t.before(g.card); begun.order = [...cards.children].map(cardKey); post('startOrder', { value: begun.order }); }
    else if (t.dataset.own) { const c = begun.own.find(c => c.name === t.dataset.own); if (c && !c.sites.some(s => s.url === g.site)) post('startOwn', { text: c.name, value: { name: c.name, sites: [...c.sites, { name: g.name, url: g.site }] } }); }
    else post('startPin', { text: g.site, on: true, value: { Name: g.name, Before: t.classList.contains('pin') && t.dataset.u !== g.site ? t.dataset.u : '' } });
  });
}
const https = s => /^https?:\/\//i.test(s = s.trim()) ? s : 'https://' + s;
function editShelf(c, at) {
  const set = v => post('startOwn', { text: c.name, value: v });
  pop(at.getBoundingClientRect(), [asks('Name of this shelf', c.name, n => set({ ...c, name: n })), asks('Add a site: its address', '', u => set({ ...c, sites: [...c.sites, { name: '', url: https(u) }] })), ...c.sites.map(s => item('x', 'Remove ' + s.name, () => set({ ...c, sites: c.sites.filter(x => x !== s) }))), el('hr'), item('trash', 'Remove this shelf', () => set(null))], 290);
}
function drawPrayer(p, off) {
  const c = $('#prayc'); c.hidden = !!off || !p.list; if (c.hidden) return;
  const n = p.list.find(x => x.next) || p.tomorrow, left = n ? Math.max(0, Math.round((new Date(n.at) - Date.now()) / 6e4)) : 0;
  c.firstChild.replaceChildren('Prayer times', el('button.btn', { title: 'Choose another city', onclick: e => pop(e.currentTarget.getBoundingClientRect(), [el('div.note', {}, 'Worked out on this Mac. Nobody is asked.'), item(S.city ? 'globe' : 'ok', 'By my time zone', () => pickCity('')), ...p.cities.map(x => item(S.city === x ? 'ok' : 'globe', x, () => pickCity(x)))], 260) }, p.city));
  c.lastChild.replaceChildren(el('div.pray', {}, ...p.list.map(x => el('div' + (x.next ? '.next' : ''), {}, el('small', {}, x.name), el('b', {}, x.clock)))), el('p.note', {}, n ? `${n.name} in ${left >= 60 ? Math.floor(left / 60) + ' h ' : ''}${left % 60} min${p.tomorrow ? ', at ' + n.clock : ''}` : ''));
}
function pickCity(c) { save({ city: c, startOff: { pray: false } }); setTimeout(() => post('start'), 120); }
setInterval(() => { if (begun && homeSeen && !document.hidden && !dragged && !popFor) post('start'); }, 60000);
function askBrief(v) { briefed = { busy: true }; drawStart(); post('brief', { text: '', value: v }); }
function drawBrief() {
  const b = briefed; if (!b) return null; const shut = () => { briefed = null; drawStart(); }, k = (s, f, pri) => el('button.btn' + (pri ? '.pri' : ''), { onclick: f }, s);
  if (b.busy) return el('div.brief', {}, 'Reading the headlines…');
  if (b.ask) return el('div.brief', {}, el('b', {}, b.ask), el('p', {}, b.detail), el('div.acts', {}, k('Get the brief', () => askBrief({ allow: true }), 1), k('Cancel', shut)));
  if (b.error) return el('div.brief', {}, b.error, el('div.acts', {}, ...[b.over && k('Go over the limit', () => askBrief({ allow: true, over: true })), k('Close', shut)].filter(Boolean)));
  return el('div.brief', { onclick: e => { const a = e.target.closest('a[data-u]'); if (a) goTo({ url: a.dataset.u }, e); } }, ...md(b.text), el('div.acts', {}, el('small', {}, ['From the headlines only', b.cost ? usd(b.cost) : ''].filter(Boolean).join(' · ')), k('Close', shut)));
}
{ const t = $('#notec textarea'), keep = () => { clearTimeout(noteT); if (begun && begun.note !== t.value) { begun.note = t.value; post('startNote', { text: t.value }); } };
  t.oninput = () => { clearTimeout(noteT); noteT = setTimeout(keep, 600); }; t.onblur = keep; }
$('#tune').onclick = () => {
  const at = $('#tune').getBoundingClientRect(), flip = (k, n) => () => { save({ [k]: { [n]: !S[k]?.[n] } }); setTimeout(() => { post('start'); $('#tune').click(); }, 120); }, tick = (k, n, t) => item(S[k]?.[n] ? 'no' : 'ok', t, flip(k, n));
  pop(at, [asks('New shelf: its name', '', n => post('startOwn', { value: { name: n, sites: [] } })), asks('Pin a site: its address', '', u => post('startPin', { text: https(u), on: true, value: {} })), el('div.note', {}, 'Show on this page'), ...PARTS.map(([n, t]) => tick('startOff', n, t)), el('div.note', {}, 'News about'), ...(begun?.topics || []).map(t => tick('newsOff', t, t)),
    ...(begun?.feeds || []).map(f => item('x', 'Remove ' + host(f), () => post('startFeed', { text: f }))), asks('Add a feed: its https address', '', f => post('startFeed', { text: f, on: true }))], 280, 'tune');
};
$('#reload').onclick = () => post('nav', { text: cur().loading ? 'stop' : 'reload' });
// A page that did not load, or one that was stopped and why.
const STOPPED = { threats: 'Dangerous site', own: 'On your block list', shops: 'Fake shop', gambling: 'Gambling site', adult: 'Adult site', typo: 'Did you mean another address?', lookalike: 'This may be a fake', brand: 'This may be a fake', bank: 'Open your bank another way', new: 'Brand-new site', short: 'Where this link goes', scam: 'Fake virus warning' };
function drawFail(t) {
  const w = t.warn, k = w?.kind, b = (s, c, text, pri) => el('button.btn' + (pri ? '.pri' : ''), { onclick: () => post(c, { text }) }, s), acts = []; let adr = t.url;
  if (!w) { acts.push(b('Try again', 'nav', 'reload', 1)); if (/^https?:/.test(t.url) && /\./.test(host(t.url))) acts.push(el('button.btn', { title: 'Asks the Internet Archive, which then learns this address (⌃⌘Y)', onclick: () => runTool('arch') }, 'Look for an archived copy')); }
  else if (k === 'short') {
    const to = w.better.startsWith('http'); if (to) adr = w.better; else if (!w.better) adr = 'Finding out where it goes…';
    if (to) acts.push(b('Open it', 'allow', '', 1)); acts.push(b('Go back', 'retreat', '', !to)); if (w.better === '?') acts.push(b('Open anyway', 'allow', 'once'));
  } else {
    const meant = w.better && k === 'typo'; if (w.better) acts.push(b('Go to ' + w.better, 'meant', '', meant)); acts.push(b('Go back', 'retreat', '', !meant), b('Open anyway', 'allow', 'once'));
    if (!['typo', 'scam', 'lookalike', 'brand', 'bank'].includes(k)) acts.push(b('Always allow', 'allow', 'always'));
  }
  $('#fail h2').textContent = w ? STOPPED[k] || 'This site was stopped' : 'This page didn’t load'; $('#fail p').textContent = t.err; $('#fail .adr').textContent = adr;
  const s = k + adr + t.err; if ($('#fail').dataset.s !== s) { if (w) closeMenu(); $('#fail').dataset.s = s; $('#fail .acts').replaceChildren(...acts); $('#fail .pic').replaceChildren(...(w ? [icon(k === 'short' || k === 'typo' ? 'find' : 'shield-bad')] : [])); }
}
