// ---- start page
let begun = null, moreNews = false, homeSeen = false, noteT, openTale = '', briefed = null, dragged = null, moreKinds2 = false, morePast = false;
const ago = t => { const m = (Date.now() - new Date(t)) / 6e4; return !(m < 2e4) ? '' : m < 1 ? 'now' : m < 60 ? Math.round(m) + ' min' : m < 1440 ? Math.round(m / 60) + ' h' : Math.round(m / 1440) + ' d'; };
const since = t => { const a = ago(t); return a === 'now' ? 'just now' : a && a + ' ago'; };
const opens = u => e => goTo({ url: u }, e), still = n => !!S.startStill?.[n], flip = (k, n) => { save({ [k]: { [n]: !S[k]?.[n] } }); afterSave(() => post('start')); };
const few = k => el('button.btn', { onclick: k[1] }, k[0]), same = {};
// part draws a widget again only if what it shows has changed, so nothing flickers.
function part(id, what, draw) { const k = JSON.stringify(what); if (same[id] === k && cardOf[id]?.querySelector('.in').firstChild) return; card(id); same[id] = k; draw(inside(id)); }

function drawStart() {
  if (!begun || !S || moving) return; const d = begun;
  setPlaces(); for (const p of places) card(p.id);
  drawHello(); drawViews(); drawTiles();
  const on = id => !at3(id).off;
  if (on('news')) drawNews(d);
  if (on('cont')) drawCont(d);
  if (on('today')) drawToday(d);
  if (on('ai')) drawAiTiles();
  if (on('market')) drawMarket(d);
  if (on('explore')) drawExplore(d);
  if (on('kinds')) drawKinds(d);
  if (on('count')) drawCount(d);
  if (on('clock')) drawClocks(d);
  drawPrayer(d.prayer || {});
  { const i = inside('marks'); if (!i.contains(favBox)) i.replaceChildren(favBox); card('marks').dataset.none = favBox.children.length ? '' : '1'; }
  { const i = inside('note'); if (!i.contains(noteBox)) i.replaceChildren(noteBox); if (document.activeElement !== noteBox) noteBox.value = d.note; }
  for (const c of d.own || []) part('own:' + c.name, [c, Object.keys(pics).length], i => { card('own:' + c.name).dataset.own = c.name; i.replaceChildren(c.sites.length ? links(c.sites) : el('p.note', {}, 'Drag a shortcut here, or add a site from the ⋯ menu.')); });
  inOrder(); pack();
}
const links = l => el('div.links', {}, ...l.map(s => el('button', { title: s.url, onclick: opens(s.url), ...(s.used ? { oncontextmenu: e => { e.preventDefault(); kindMenu(s, e); } } : {}) }, logo(s.url), el('span', { dir: 'auto' }, s.name))));

// ---- greeting, clock and the colour of the hour
const SKY = [[0, '#dcd6f0', '#cfdcf0', '#171538', '#0b1e2c'], [3, '#e9daee', '#d5e0ee', '#221a3c', '#0d2230'], [5, '#ffe3d3', '#d8efe6', '#3c2733', '#12302f'], [8, '#fdecdc', '#d7f0ea', '#2d2b33', '#0f3133'], [12, '#e3f3fa', '#d9f2e8', '#123242', '#0f3430'], [16, '#fdeccb', '#fbdcc8', '#372d23', '#35252b'], [18.5, '#f9d3c6', '#dfcdf0', '#42253b', '#251e46'], [20.5, '#e3d3f3', '#cfd2f2', '#2c1c47', '#171c3d'], [24, '#dcd6f0', '#cfdcf0', '#171538', '#0b1e2c']];
const mix = (a, b, k) => '#' + [1, 3, 5].map(i => Math.round(parseInt(a.slice(i, i + 2), 16) * (1 - k) + parseInt(b.slice(i, i + 2), 16) * k).toString(16).padStart(2, '0')).join('');
function skyAt(h) { const i = SKY.findLastIndex((s, n) => s[0] <= h && n < SKY.length - 1), a = SKY[i], b = SKY[i + 1], k = (h - a[0]) / (b[0] - a[0]); return [1, 2, 3, 4].map(n => mix(a[n], b[n], k)); }
const greeting = h => h >= 4 && h < 12 ? 'Good morning' : h >= 12 && h < 17 ? 'Good afternoon' : 'Good evening';
// Codes of the World Meteorological Organization.
const SKIES = [[0, 'Clear', 'sun'], [2, 'Partly cloudy', 'part'], [3, 'Cloudy', 'cloud'], [48, 'Fog', 'fog'], [57, 'Drizzle', 'rain'], [67, 'Rain', 'rain'], [77, 'Snow', 'snow'], [82, 'Showers', 'rain'], [86, 'Snow showers', 'snow'], [99, 'Thunderstorm', 'storm']];
const hourOf = t => new Date(t).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
function drawHello(now = new Date()) {
  if (!S) return; const h = now.getHours() + now.getMinutes() / 60, c = skyAt(still('colour') ? 7 : h), box = $('#home').style, d = begun || {}, w = d.weather;
  box.setProperty('--sky1', `light-dark(${c[0]}, ${c[2]})`); box.setProperty('--sky2', `light-dark(${c[1]}, ${c[3]})`);
  const name = d.name || ''; $('#hi').hidden = still('greeting');
  $('#hi').replaceChildren(greeting(h), ...(name ? [', ', el('span', { dir: 'auto' }, name)] : []));
  const next = (d.events || []).find(e => !e.day && new Date(e.end) > now), left = (d.tasks || []).filter(t => !t.done).length;
  $('#soon').hidden = still('greeting') || !next && !left; $('#soon').textContent = [next && (new Date(next.start) <= now ? 'Now: ' + next.title : `${next.title} at ${hourOf(next.start)}`), left && (left === 1 ? '1 thing to do today' : left + ' things to do today')].filter(Boolean).join(' · ');
  const sky = w && SKIES.find(s => w.code <= s[0]);
  $('#when').replaceChildren(el('time', {}, hourOf(now)), el('div', {}, el('b', {}, now.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' })), d.place && el('small', {}, icon('place'), d.place)),
    w ? el('button.sky', { title: `${sky[1]}, ${Math.round(w.low)}° to ${Math.round(w.high)}°\nOpen-Meteo, ${since(w.at)}`, onclick: () => $('#tune').click() }, icon(sky[2] === 'sun' && !w.day ? 'moon' : sky[2]), Math.round(w.temp) + '°C')
      : S.weather ? el('span.sky', {}, d.failing?.weather ? 'No weather' : '…') : el('button.sky.ask', { title: 'Asks Open-Meteo about your city, not where you are', onclick: () => turnOn('weather') }, 'Show weather'));
}
function turnOn(k) { save({ [k]: true }); afterSave(() => { post('start'); post(k === 'calendar' ? 'startCalendar' : 'startAgain'); }); }

// ---- shortcuts
const FIRST = [['YouTube', 'https://www.youtube.com/'], ['ChatGPT', 'https://chatgpt.com/'], ['Claude', 'https://claude.ai/'], ['Gmail', 'https://mail.google.com/'], ['GitHub', 'https://github.com/'], ['TradingView', 'https://www.tradingview.com/'], ['WhatsApp', 'https://web.whatsapp.com/'], ['OpenRouter', 'https://openrouter.ai/']];
const dom = u => host(u).split('.').slice(-2).join('.');
function shortcuts() {
  const pins = (begun.pins || []).map(p => ({ name: p.name, url: p.url, pin: true })), l = [...pins], has = u => l.some(x => host(x.url) === host(u)), gone = new Set(begun.hidden || []);
  if (still('sites')) return l;
  for (const s of begun.top) if (l.length < 8 && !has(s.url)) l.push({ name: s.title, url: s.url });
  for (const [name, url] of FIRST) if (l.length < 8 && !has(url) && !gone.has(dom(url))) l.push({ name, url });
  return l;
}
function drawTiles() {
  const l = shortcuts(), box = $('#shorts'); box.hidden = !!S.startOff?.most; const k = JSON.stringify([l, Object.keys(pics).length]); if (same.tiles === k) return; same.tiles = k;
  $('#most').replaceChildren(...l.map(s => el('div.tile' + (s.pin ? '.pin' : ''), { draggable: true, 'data-u': s.url, 'data-n': s.name }, el('button', { title: s.url + (s.pin ? '\nPinned. Drag to move' : ''), onclick: opens(s.url), onauxclick: e => e.button === 1 && opens(s.url)(e), oncontextmenu: e => { e.preventDefault(); tileMenu(s, e); } }, logo(s.url), el('span', { dir: 'auto' }, s.name)))));
}
const unpin = s => post(s.pin ? 'startPin' : 'startHide', { text: s.url }), pinOn = s => post('startPin', { text: s.url, on: true, value: { Name: s.name } });
const tileMenu = (s, e) => pop(spotOf(e), [item('new', 'Open in a new tab', () => post('open', { text: s.url })), item('pin', s.pin ? 'Unpin' : 'Keep in front', () => s.pin ? unpin(s) : pinOn(s)), !s.pin && item('no', 'Don’t show here', () => unpin(s))], 230);
function lockTiles(v) { if (v) for (const s of shortcuts()) if (!s.pin) pinOn(s); save({ startStill: { sites: v } }); afterSave(() => post('start')); }
$('#mostb').onclick = () => {
  const on = !still('sites');
  pop(spot($('#mostb')), [asks('Add a site: its address', '', u => post('startPin', { text: https(u), on: true, value: {} })), item(on ? 'ok' : 'no', 'Follow what I use', () => lockTiles(on)), el('div.note', {}, on ? 'Sites you use often come forward and unused ones fade. Turn this off to lock them as they are now.' : 'Locked. Only you change these.'), el('hr'),
    ...shortcuts().map(s => item('x', 'Remove ' + s.name, () => unpin(s))), el('hr'), item('no', 'Hide the shortcuts', () => flip('startOff', 'most'))], 290, 'mostb');
};

// ---- news
const TOPIC = { World: 'globe', 'Near you': 'place', Technology: 'chip', AI: 'layer', Business: 'bars', Startups: 'leaf', Science: 'atom', Sport: 'ball', Sports: 'ball', Health: 'medic' };
function drawNews(d) {
  tops('news', el('button.btn.pri', { title: 'An AI sums up these headlines. The cost is shown first', onclick: () => askBrief({}) }, 'Brief me'));
  part('news', [d.stories, d.rising, d.words, d.busy, d.failed, d.pics && Object.keys(d.pics), moreNews, openTale, briefed, S.news, Math.floor(Date.now() / 3e5)], i => {
    if (!S.news) return i.replaceChildren(el('p.note', {}, 'News is off, so no publisher is asked for headlines.'), few(['Turn on news', () => { save({ news: true }); afterSave(() => post('start', { on: true })); }]));
    const [lead, ...rest] = d.stories, src = s => el('small', {}, ...(s.breaking ? [el('b.hotw', {}, 'Breaking'), ' · '] : []), el('b', {}, s.source), ...[since(s.time), s.why && 'about ' + s.why].filter(Boolean).flatMap(x => [' · ', x]));
    const more = s => !s.more?.length ? [] : [el('button.rep', { title: 'How others report it', 'aria-expanded': openTale === s.url, onclick: () => { openTale = openTale === s.url ? '' : s.url; drawStart(); } }, '+' + (s.reports - 1) + (s.reports === 2 ? ' report' : ' reports')), ...(openTale === s.url ? s.more.map(r => el('button.tale.sub', { dir: 'auto', title: r.url, onclick: opens(r.url) }, r.title, el('small', {}, el('b', {}, r.source)))) : [])];
    const pic = lead && d.pics?.[lead.url];
    i.replaceChildren(...[drawBrief(), lead ? el('button.tale.lead', { dir: 'auto', title: lead.title + '\n' + lead.url, onclick: opens(lead.url) }, el('span.photo', { style: `background-image:url(${pic || PHOTOS.skyline})` }, pic ? null : el('i', {}, 'Kuwait City')), el('span.hl', {}, lead.title), src(lead)) : [el('div.photo', { style: `background-image:url(${PHOTOS.skyline})` }, el('i', {}, 'Kuwait City')), el('p.note', {}, d.busy ? 'Asking the publishers…' : 'No headlines yet.')], ...(lead ? more(lead) : []),
      ...rest.slice(0, moreNews ? 23 : 2).flatMap(s => { return [el('button.tale.row' + (s.breaking ? '.hot' : ''), { dir: 'auto', title: s.title + '\n' + s.url, onclick: opens(s.url) }, el('span.tic', { title: s.topic || '' }, icon(TOPIC[s.topic] || 'news')), el('span', {}, el('span.hl', {}, s.title), src(s))), ...more(s)]; }),
      d.rising?.length && el('div.words.up', {}, el('small', {}, 'Trending'), ...d.rising.map(w => el('button', { title: 'Named by many outlets in the last hours. Press to search', dir: 'auto', onclick: e => goTo({ url: w + ' news' }, e, { on: true }) }, w))),
      moreNews && d.words.length && el('div.words', {}, el('small', {}, 'You read about'), ...d.words.slice(0, 8).map(w => el('button', { title: 'Press to stop using it', dir: 'auto', onclick: () => post('startMute', { text: w }) }, w))),
      moreNews && !d.busy && d.failed?.length && el('p.note', {}, 'No answer from ' + d.failed.join(', ') + '.'),
      rest.length > 2 && el('div.foot', {}, few([moreNews ? 'Fewer' : 'More news', () => { moreNews = !moreNews; drawStart(); }]), el('button.btn', { disabled: d.busy, title: d.at > '2000' ? 'Fetched ' + since(d.at) : '', onclick: () => post('start', { on: true }) }, d.busy ? 'Fetching…' : 'Refresh'))].flat().filter(Boolean));
  });
}
function askBrief(v) { briefed = { busy: true }; if (at3('news').fold) change('news', { fold: false }); drawStart(); post('brief', { text: '', value: v }); }
function drawBrief() {
  const b = briefed; if (!b) return null; const shut = () => { briefed = null; drawStart(); }, k = (s, f, pri) => el('button.btn' + (pri ? '.pri' : ''), { onclick: f }, s);
  if (b.busy) return el('div.brief', {}, ring(), ' Reading the headlines…');
  if (b.ask) return el('div.brief', {}, el('b', {}, b.ask), el('p', {}, b.detail), el('div.acts', {}, k('Get the brief', () => askBrief({ allow: true }), 1), k('Cancel', shut)));
  if (b.error) return el('div.brief', {}, b.error, el('div.acts', {}, ...[b.over && k('Go over the limit', () => askBrief({ allow: true, over: true })), k('Close', shut)].filter(Boolean)));
  return el('div.brief', { onclick: e => { const a = e.target.closest('a[data-u]'); if (a) goTo({ url: a.dataset.u }, e); } }, ...md(b.text), el('div.acts', {}, el('small', {}, ['From the headlines only', b.cost ? usd(b.cost) : ''].filter(Boolean).join(' · ')), k('Close', shut)));
}

// ---- going on, today, AIs, prices, surprises, groups
function drawCont(d) {
  const l = d.recent.slice(0, morePast ? 12 : 3);
  part('cont', [l, d.left, d.recent.length, Object.keys(pics).length, S.keepRecent, Math.floor(Date.now() / 6e4)], i => i.replaceChildren(...[
    d.left > 0 && el('button.btn.again', { onclick: () => post('startResume') }, d.left === 1 ? 'Open the page from last time' : `Open the ${d.left} pages from last time`),
    ...l.map(p => el('div.past', {}, el('button', { title: p.url, onclick: opens(p.url) }, logo(p.url), el('span', {}, el('b', { dir: 'auto' }, p.title || host(p.url)), el('small', {}, host(p.url) + ' · ' + (p.closed ? 'Closed ' : 'Viewed ') + since(p.at))), icon('fwd')), el('button.x', { title: 'Remove from this list', ariaLabel: 'Remove ' + (p.title || host(p.url)), onclick: () => post('startPast', { text: p.url }) }, icon('x')))),
    d.recent.length > 3 && el('div.foot', {}, few([morePast ? 'Fewer' : 'More', () => { morePast = !morePast; drawStart(); }])),
    !l.length && el('p.note', {}, 'Pages you looked at and tabs you closed appear here. ' + (S.keepRecent ? 'They stay for a week, encrypted.' : 'They are forgotten when you quit.'))].filter(Boolean)));
}
const taskIn = el('input.add', { placeholder: 'Add something to do', ariaLabel: 'Add something to do', dir: 'auto', autocomplete: 'off', onkeydown: e => { e.stopPropagation(); if (e.key === 'Enter' && !e.isComposing && taskIn.value.trim()) { post('startTask', { text: taskIn.value }); taskIn.value = ''; } if (e.key === 'Escape') taskIn.blur(); } }), todayBox = el('div');
function drawToday(d) {
  const i = inside('today'), now = new Date(), end = new Date(now); end.setHours(24, 0, 0, 0); if (!i.contains(taskIn)) i.replaceChildren(todayBox, taskIn);
  const late = book.items.filter(b => b.remind && b.remind > '2000' && new Date(b.remind) < end), ev = d.events || [], k = JSON.stringify([d.tasks, late.map(b => b.url), ev, d.eventsNo, S.calendar, Math.floor(now / 3e5)]); if (same.today === k) return; same.today = k;
  todayBox.replaceChildren(...[...ev.map(e => el('div.task.ev' + (!e.day && new Date(e.end) < now ? '.did' : ''), { title: e.where || '' }, el('time', {}, e.day ? 'All day' : hourOf(e.start)), el('span', { dir: 'auto' }, e.title))),
    ...late.map(b => el('button.task', { title: b.url, onclick: () => post('openDue', { text: b.url }) }, icon('bell'), el('span', { dir: 'auto' }, b.title))),
    ...d.tasks.map(t => el('div.task' + (t.done ? '.did' : ''), {}, el('label', {}, el('input', { type: 'checkbox', checked: !!t.done, onchange: e => post('startTick', { text: t.id, value: { done: e.target.checked } }) }), el('span', { dir: 'auto' }, t.text)), el('button.x', { title: 'Remove', ariaLabel: 'Remove ' + t.text, onclick: () => post('startTick', { text: t.id, value: { gone: true } }) }, icon('x')))),
    S.calendar && d.eventsNo ? el('p.note', {}, d.eventsNo, ' ', el('button.lk', { onclick: () => post('startCalendar') }, 'Try again')) : null,
    !S.calendar && el('button.lk.cal', { title: 'macOS asks you first. Appointments stay on this Mac', onclick: () => turnOn('calendar') }, 'Show today’s appointments')].filter(Boolean));
}
const AIS = [['ChatGPT', 'https://chatgpt.com/'], ['Claude', 'https://claude.ai/'], ['Gemini', 'https://gemini.google.com/'], ['Perplexity', 'https://www.perplexity.ai/'], ['OpenRouter', 'https://openrouter.ai/'], ['Midjourney', 'https://www.midjourney.com/']];
function drawAiTiles() {
  tops('ai', el('button.btn', { title: 'Choose the AI that the assistant beside the page uses', onclick: () => openPicker('') }, 'Assistant'));
  part('ai', 1, i => i.replaceChildren(el('div.ais', {}, ...AIS.map(([n, u]) => el('button', { title: host(u), onclick: opens(u) }, logo(u), el('span', {}, n))))));
}
const DOTS = ['#1c8f83', '#ff7a1a', '#ffbe1a', '#2f86e0', '#8a63d2', '#e0442e']; // as in the icons
function spark(l, up) {
  const N = 'http://www.w3.org/2000/svg', s = document.createElementNS(N, 'svg'), a = Math.min(...l), b = Math.max(...l), pts = l.map((v, i) => [i / (l.length - 1) * 88, 24 - (b > a ? (v - a) / (b - a) : .5) * 20]); s.setAttribute('viewBox', '0 0 88 28'); s.setAttribute('class', 'sp ' + (up ? 'up' : 'dn')); s.setAttribute('aria-hidden', 'true');
  const mk = (d, c) => { const p = document.createElementNS(N, 'path'); p.setAttribute('d', d); p.setAttribute('class', c); s.append(p); }, path = 'M' + pts.map(p => p.map(v => v.toFixed(1)).join(' ')).join('L'); mk(path + 'V28H0Z', 'a'); mk(path, 'l'); return s;
}
function drawMarket(d) {
  part('market', [d.prices, d.symbols, S.market, d.failing?.prices, d.priced], i => {
    if (!S.market) return i.replaceChildren(el('p.note', {}, 'Shows ' + d.symbols.map(s => d.known.find(k => k.url === s)?.name || s).join(', ') + '. Prices come from Yahoo Finance, which then sees which ones you watch.'), few(['Show prices', () => turnOn('market')]));
    const l = d.prices || [];
    i.replaceChildren(...[el('div.quotes', {}, ...l.map((q, n) => el('button', { title: `${q.name} (${q.symbol})${q.currency ? ', in ' + q.currency : ''}\nSince the last close`, onclick: opens('https://finance.yahoo.com/quote/' + encodeURIComponent(q.symbol)) }, el('i', { style: `background:${DOTS[n % DOTS.length]}` }), el('b', {}, q.name), el('span', {}, q.price.toLocaleString([], { minimumFractionDigits: 2, maximumFractionDigits: q.price < 10 ? 4 : 2 })), el('em' + (q.change < 0 ? '.dn' : '.up'), {}, (q.change < 0 ? '−' : '+') + Math.abs(q.change).toFixed(2) + '%'), q.points.length > 1 ? spark(q.points, q.change >= 0) : el('span')))),
      el('p.note', {}, l.length ? `Yahoo Finance, ${since(d.priced)}. May be delayed.` : !d.symbols.length ? 'Nothing to watch. Add a symbol from the ⋯ menu.' : d.failing?.prices ? 'Yahoo Finance did not answer.' : 'Asking for prices…')].filter(Boolean));
  });
}
const FINDS = { photos: 'Photographs', fact: 'Did you know?', website: 'A website to see', tool: 'A useful tool' };
function drawExplore(d) {
  const f = d.find; if (!f) return;
  part('explore', f.id, i => i.replaceChildren(f.pic ? el('div.photo.big', { style: `background-image:url(${PHOTOS[f.pic]})` }) : el('div.photo.plainp', { 'data-kind': f.kind }, f.kind === 'fact' ? icon('compass') : fav(f.url)), el('small.kind', {}, FINDS[f.kind] || ''), el('b.ft', {}, f.title), el('p', {}, f.text),
    el('div.foot', {}, el('button.btn.pri', { title: 'From a list that comes with the browser. Nothing is fetched until you open it', onclick: () => post('startFind') }, 'Surprise me →'), few([f.kind === 'fact' ? 'Read more' : 'Open', opens(f.url)]))));
}
function drawKinds(d) {
  const l = d.kinds.filter(g => !S.startOff?.['kind:' + g.name]), n = moreKinds2 ? l.length : 4;
  part('kinds', [l, n, Object.keys(pics).length], i => i.replaceChildren(el('div.kinds', {}, ...l.slice(0, n).map(g => el('div', {}, el('h3', {}, g.name), links(g.sites.slice(0, moreKinds2 ? 12 : 6))))), ...(l.length > 4 ? [el('div.foot', {}, few([moreKinds2 ? 'Fewer' : 'All groups', () => { moreKinds2 = !moreKinds2; drawStart(); }]))] : [])));
}
const kindMenu = (s, e) => pop(spotOf(e), [el('div.note', {}, 'Put ' + s.name + ' under'), ...begun.kinds.map(g => item('folder', g.name, () => post('startMove', { text: s.url, value: g.name }))), el('hr'), item('no', 'Don’t show this site', () => post('startHide', { text: s.url }))], 240);
function drawPrayer(p) {
  const c = card('pray'); c.dataset.none = p.list ? '' : '1'; if (!p.list || at3('pray').off) return;
  const n = p.list.find(x => x.next) || p.tomorrow, left = n ? Math.max(0, Math.round((new Date(n.at) - Date.now()) / 6e4)) : 0;
  tops('pray', el('button.btn', { title: 'Choose another city', onclick: e => pop(spot(e.currentTarget), cities(), 260) }, p.city));
  part('pray', [p, left], i => i.replaceChildren(el('div.pray', {}, ...p.list.map(x => el('div' + (x.next ? '.next' : ''), {}, el('small', {}, x.name), el('b', {}, x.clock)))), el('p.note', {}, n ? `${n.name} in ${left >= 60 ? Math.floor(left / 60) + ' h ' : ''}${left % 60} min${p.tomorrow ? ', at ' + n.clock : ''}` : '')));
}
const cities = () => [el('div.note', {}, 'Prayer times are worked out on this Mac. Nobody is asked.'), item(S.city ? 'globe' : 'ok', 'By my time zone', () => pickCity('')), ...(begun.prayer?.cities || []).map(x => item(S.city === x ? 'ok' : 'globe', x, () => pickCity(x)))];
function pickCity(c) { save({ city: c }); afterSave(() => post('start')); }

// ---- days to count down to, and the time elsewhere. Both are worked out here.
const wide2 = (ph, more = {}) => el('input.add', { placeholder: ph, ariaLabel: ph, dir: 'auto', autocomplete: 'off', ...more });
const dayName = wide2('What for?'), dayDate = wide2('Day', { type: 'date' }), dayForm = el('form.adds', { onsubmit: e => { e.preventDefault(); addDay(); } }, dayName, dayDate, el('button.btn', { title: 'Count down to this day' }, 'Add')), dayList = el('div');
function addDay() { if (!dayName.value.trim() || !dayDate.value) return toast('Write a name and choose a day', 'need day'); post('startDay', { text: dayName.value, value: { date: dayDate.value } }); dayName.value = dayDate.value = ''; }
const ymd = d => [d.getFullYear(), String(d.getMonth() + 1).padStart(2, '0'), String(d.getDate()).padStart(2, '0')].join('-');
const daysTo = s => { const n = new Date(); return Math.round((new Date(s + 'T12:00') - new Date(ymd(n) + 'T12:00')) / 864e5); };
const nextOn = (m, d) => { const n = new Date(), y = n.getFullYear(), s = y => ymd(new Date(y, m - 1, d)); return s(y) >= ymd(n) ? s(y) : s(y + 1); };
const USUAL = [['National Day', 2, 25], ['Liberation Day', 2, 26], ['New Year', 1, 1]];
function drawCount(d) {
  const i = inside('count'), l = d.days || []; if (!i.contains(dayForm)) i.replaceChildren(dayList, dayForm); dayDate.min = ymd(new Date());
  const k = JSON.stringify([l, ymd(new Date())]); if (same.count === k && dayList.firstChild) return; same.count = k;
  dayList.replaceChildren(...l.map(x => { const n = daysTo(x.date); return el('div.task.cnt' + (n < 0 ? '.past2' : ''), {}, el('b', {}, Math.abs(n)), el('span', {}, el('span', { dir: 'auto' }, x.name), el('small', {}, `${n === 0 ? 'Today' : n === 1 ? 'day to go' : n > 1 ? 'days to go' : n === -1 ? 'day ago' : 'days ago'} · ${new Date(x.date + 'T12:00').toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' })}`)), el('button.x', { title: 'Remove', ariaLabel: 'Remove ' + x.name, onclick: () => post('startDay', { text: x.id, value: { gone: true } }) }, icon('x'))); }),
    ...(l.length ? [] : [el('p.note', {}, 'Count the days to something:'), el('div.words', {}, ...USUAL.map(([n, m, a]) => el('button', { onclick: () => post('startDay', { text: n, value: { date: nextOn(m, a) } }) }, n)))]));
}
// Cities people look for that the time zones do not name.
const NEAR = { 'San Francisco': 'America/Los_Angeles', 'Washington': 'America/New_York', 'Boston': 'America/New_York', 'Miami': 'America/New_York', 'Houston': 'America/Chicago', 'Mumbai': 'Asia/Kolkata', 'Delhi': 'Asia/Kolkata', 'New Delhi': 'Asia/Kolkata', 'Doha': 'Asia/Qatar', 'Abu Dhabi': 'Asia/Dubai', 'Muscat': 'Asia/Muscat', 'Manama': 'Asia/Bahrain', 'Mecca': 'Asia/Riyadh', 'Medina': 'Asia/Riyadh', 'Jeddah': 'Asia/Riyadh', 'Beijing': 'Asia/Shanghai', 'Geneva': 'Europe/Zurich', 'Munich': 'Europe/Berlin', 'Milan': 'Europe/Rome', 'Barcelona': 'Europe/Madrid', 'Edinburgh': 'Europe/London', 'Manchester': 'Europe/London', 'Alexandria': 'Africa/Cairo', 'Osaka': 'Asia/Tokyo', 'Kuwait City': 'Asia/Kuwait', UTC: 'UTC' };
let townsOf = null; const towns = () => townsOf ||= { ...Object.fromEntries(Intl.supportedValuesOf('timeZone').filter(z => z.includes('/') && !z.startsWith('Etc/')).map(z => [z.split('/').at(-1).replaceAll('_', ' '), z])), ...NEAR };
const clockList = el('div'), townIn = wide2('Add a city', { onkeydown: e => { e.stopPropagation(); if (e.key === 'Enter' && !e.isComposing) addTown(); if (e.key === 'Escape') { townIn.value = ''; hintTowns(); } }, oninput: () => hintTowns() }), townHints = el('div.words');
const foundTowns = () => { const q = townIn.value.trim().toLowerCase(); return q ? Object.keys(towns()).filter(t => t.toLowerCase().includes(q)).sort((a, b) => b.toLowerCase().startsWith(q) - a.toLowerCase().startsWith(q) || a.length - b.length).slice(0, 5) : []; };
function hintTowns() { townHints.replaceChildren(...foundTowns().map(t => el('button', { onclick: () => addTown(t) }, t))); }
function addTown(t = foundTowns()[0]) { if (!t) return townIn.value.trim() && toast('That place is not known. Try a large city nearby.', 'need place'); post('startClock', { text: t, value: towns()[t], on: true }); townIn.value = ''; hintTowns(); }
// Minutes ahead of this Mac, by writing the same moment in both places.
const ahead = (z, now) => { const at = o => { const p = Object.fromEntries(new Intl.DateTimeFormat('en-US', { timeZone: o, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric' }).formatToParts(now).map(p => [p.type, +p.value])); return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute); }; return (at(z) - at(undefined)) / 6e4; };
function drawClocks(d, now = new Date()) {
  const i = inside('clock'), l = d.clocks || []; if (!i.contains(townIn)) i.replaceChildren(clockList, townIn, townHints);
  const k = JSON.stringify([l, Math.floor(now / 6e4)]); if (same.clock === k && clockList.firstChild) return; same.clock = k;
  clockList.replaceChildren(...l.map(c => { const m = ahead(c.zone, now), h = Math.abs(m) / 60, there = new Date(now.getTime() + m * 6e4), off = there.getDate() === now.getDate() ? '' : there > now ? ', tomorrow' : ', yesterday', dark = there.getHours() < 6 || there.getHours() >= 18;
    return el('div.task.clk', {}, icon(dark ? 'moon' : 'sun'), el('span', {}, el('span', { dir: 'auto' }, c.name), el('small', {}, (m ? `${h % 1 ? Math.floor(h) + ' h ' + Math.round(h % 1 * 60) + ' min' : h + ' h'} ${m > 0 ? 'ahead' : 'behind'}` : 'Same time') + off)), el('time', {}, hourOf(there)), el('button.x', { title: 'Remove', ariaLabel: 'Remove ' + c.name, onclick: () => post('startClock', { text: c.name, value: c.zone }) }, icon('x'))); }),
    ...(l.length ? [] : [el('p.note', {}, 'See the time in other cities. Nobody is asked: this Mac knows it.')]));
}

// What each widget's menu offers besides moving.
const tickOff = (k, n, t) => item(S[k]?.[n] ? 'no' : 'ok', t, () => flip(k, n));
const OPTIONS = {
  news: () => [tickOff('startStill', 'news', 'Put what I read about first'), tickOff('startStill', 'pics', 'Pictures of the main stories'), tickOff('startStill', 'keep', 'Keep the headlines for the next start, encrypted'), item(S.news ? 'ok' : 'no', 'Fetch news', () => { save({ news: !S.news }); afterSave(() => post('start')); }), item('globe', 'Topics and feeds', () => topics(card('news').querySelector('.dots')))],
  cont: () => [item(S.keepRecent ? 'ok' : 'no', 'Keep for a week after quitting, encrypted', () => { save({ keepRecent: !S.keepRecent }); afterSave(() => post('start')); }), item('trash', 'Forget these pages', () => post('startPast', { text: '' }))],
  today: () => [item(S.calendar ? 'ok' : 'no', 'Appointments from the calendar', () => S.calendar ? (save({ calendar: false }), afterSave(() => post('start'))) : turnOn('calendar'))],
  market: () => [asks('Add a symbol, such as AAPL', '', v => post('startSymbol', { text: v, on: true })), ...begun.known.filter(k => !begun.symbols.includes(k.url)).slice(0, 5).map(k => item('plus', k.name, () => post('startSymbol', { text: k.url, on: true }))), ...begun.symbols.map(s => item('x', 'Remove ' + (begun.prices?.find(q => q.symbol === s)?.name || begun.known.find(k => k.url === s)?.name || s), () => post('startSymbol', { text: s }))), item(S.market ? 'ok' : 'no', 'Show prices', () => S.market ? (save({ market: false }), afterSave(() => post('start'))) : turnOn('market'))],
  explore: () => [tickOff('startStill', 'explore', 'Suit it to what I use')],
  kinds: () => [tickOff('startStill', 'kinds', 'Sort the sites I use into groups'), el('div.note', {}, 'Show'), ...begun.kinds.map(g => tickOff('startOff', 'kind:' + g.name, g.name))]
};
function topics(b) { pop(spot(b), [el('div.note', {}, 'News about'), ...(begun?.topics || []).map(t => tickOff('newsOff', t, t)), ...(begun?.feeds || []).map(f => item('x', 'Remove ' + host(f), () => post('startFeed', { text: f }))), asks('Add a feed: its https address', '', f => post('startFeed', { text: f, on: true }))], 280, 'topics'); }
const https = s => /^https?:\/\//i.test(s = s.trim()) ? s : 'https://' + s;
function shelfOptions(id) {
  const c = begun.own.find(c => 'own:' + c.name === id), set = v => post('startOwn', { text: c.name, value: v });
  return [asks('Name of this shelf', c.name, n => { at3(id).id = 'own:' + n; keepPlaces(); set({ ...c, name: n }); }), asks('Add a site: its address', '', u => set({ ...c, sites: [...c.sites, { name: '', url: https(u) }] })), ...c.sites.map(s => item('x', 'Remove ' + s.name, () => set({ ...c, sites: c.sites.filter(x => x !== s) }))), item('trash', 'Remove this shelf', () => set(null))];
}

// ---- dragging shortcuts: to the front, or onto a shelf
{ const box = $('#home'), clear = () => box.querySelectorAll('.drop').forEach(x => x.classList.remove('drop'));
  box.addEventListener('dragstart', e => { const t = e.target.closest?.('.tile'); dragged = t ? { site: t.dataset.u, name: t.dataset.n } : null; if (dragged) { e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', dragged.site); } });
  const target = e => dragged && (e.target.closest?.('.sheet[data-own], .tile') || e.target.closest?.('#most'));
  box.addEventListener('dragover', e => { const t = target(e); clear(); if (!t) return; e.preventDefault(); t.classList.add('drop'); });
  box.addEventListener('dragend', () => { dragged = null; clear(); });
  box.addEventListener('drop', e => {
    const t = target(e), g = dragged; clear(); dragged = null; if (!t || !g) return; e.preventDefault(); e.stopPropagation();
    if (t.dataset.own) { const c = begun.own.find(c => c.name === t.dataset.own); if (c && !c.sites.some(s => s.url === g.site)) post('startOwn', { text: c.name, value: { name: c.name, sites: [...c.sites, { name: g.name, url: g.site }] } }); }
    else post('startPin', { text: g.site, on: true, value: { Name: g.name, Before: t.classList.contains('pin') && t.dataset.u !== g.site ? t.dataset.u : '' } });
  });
}
const favBox = el('div', { id: 'favs' }), noteBox = el('textarea', { dir: 'auto', placeholder: 'Write a quick note…', ariaLabel: 'Note', title: 'Encrypted on this Mac' });
{ const t = noteBox, keep = () => { clearTimeout(noteT); if (begun && begun.note !== t.value) { begun.note = t.value; post('startNote', { text: t.value }); } };
  t.oninput = () => { clearTimeout(noteT); noteT = setTimeout(keep, 600); }; t.onblur = keep; }
setInterval(() => { if (homeSeen && !document.hidden) { drawHello(); if (begun && !moving) { if (!at3('clock').off) drawClocks(begun); if (!at3('count').off) drawCount(begun); } } }, 10000);
setInterval(() => { if (begun && homeSeen && !document.hidden && !dragged && !moving && !popFor) post('start'); }, 60000);
$('#tune').onclick = () => {
  const t = (k, text) => item(S[k] ? 'ok' : 'no', text, () => S[k] ? (save({ [k]: false }), afterSave(() => post('start'))) : turnOn(k));
  pop(spot($('#tune')), [S.name && item('x', 'Remove the name', () => { save({ name: '' }); afterSave(() => post('start')); }), asks('A name for the greeting, if you like', S.name || '', n => { save({ name: n }); afterSave(() => post('start')); }), item('globe', 'City: ' + (begun?.place || 'not set'), () => pop(spot($('#tune')), cities(), 260)), el('hr'), el('div.note', {}, 'From outside, only when you want it'), t('weather', 'Weather, from Open-Meteo'), t('market', 'Prices, from Yahoo Finance'), t('calendar', 'Appointments, from this Mac’s calendar'), t('news', 'News, from the publishers'), el('hr'), el('div.note', {}, 'What the page does by itself'), tickOff('startStill', 'colour', 'Colours follow the time of day'), tickOff('startStill', 'greeting', 'Greet me'), item(still('sites') ? 'no' : 'ok', 'Shortcuts follow what I use', () => lockTiles(!still('sites'))), tickOff('startOff', 'most', 'Show the shortcuts'), tickOff('startStill', 'news', 'News I read about comes first'), tickOff('startStill', 'kinds', 'Sort the sites I use into groups'), tickOff('startStill', 'explore', 'Surprises suit what I use'), tickOff('startStill', 'ask', 'Questions go to the AI'), el('hr'), item('gear', 'All of this in Settings', () => { setMore = false; setting('The start page'); })], 300, 'tune');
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
