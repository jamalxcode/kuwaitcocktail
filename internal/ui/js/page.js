// ---- translating the page where it stands
const turned = new Map(); // tab → how far
const TONGUES = ['Arabic', 'English', 'French', 'Spanish', 'German', 'Turkish', 'Hindi', 'Urdu', 'Persian'];
function askTranslate() {
  if (!cur().url || cur().term) return toast('Open a web page first', 'need globe'); if (!key.set && !slots.length) return toast('Add your OpenRouter key first', 'need key', 'Add key', () => setting('API key'));
  turned.set(active, { choose: true }); drawTurn();
}
// What the translation is doing now.
const turnSay = d => d.say === 'reading' ? 'reading the page' : !d.ready ? 'waiting for the AI' + (d.of > 1 ? `, ${d.of} parts` : '') : `${d.ready} of ${d.of} parts ready`;
function turnJob(id) {
  const d = turned.get(id); d && (d.say || d.of) ? job('turn' + id, { tool: 'lang', tab: id, n: d.percent, say: turnSay(d) }) : job('turn' + id, null, d?.error ? 'bad' : d?.done && !d.stopped ? 'ok' : '');
}
function drawTurn() {
  const t = $('#turn'), d = turned.get(active) || (cur().lang ? { done: true, to: cur().lang } : null); t.hidden = !d; if (!d) return layout();
  const go = (to, v = {}) => () => { turned.set(active, { percent: 0, to, say: 'reading' }); turnJob(active); drawTurn(); post('translate', { text: to, value: v }); }, b = (s, f, pri) => el('button.btn' + (pri ? '.pri' : ''), { onclick: f }, s), shut = () => { turned.delete(active); $('#turn').hidden = true; layout(); };
  const back = () => { turned.delete(active); cur().lang = ''; post('original'); drawTurn(); };
  let say = '', kids = [];
  if (d.choose) { const s = el('select', { ariaLabel: 'Another language', onchange: () => go(s.value)() }, el('option', { value: '' }, 'Other'), ...TONGUES.slice(2).map(x => el('option', { value: x }, x))); say = 'Translate this page into'; kids = [b('العربية', go('Arabic'), 1), b('English', go('English'), 1), s, b('Cancel', shut)]; }
  else if (d.ask) { say = d.ask + ' ' + d.detail; kids = [b('Translate', go(d.to, { allow: true }), 1), b('Cancel', shut)]; }
  else if (d.error) { say = d.error; kids = [d.over ? b('Go over the limit', go(d.to, { allow: true, over: true })) : null, b('Close', shut)]; }
  else if (d.done) { say = `${d.stopped ? 'Stopped. Partly translated' : 'Translated'} into ${d.to}${d.cost ? ' for ' + usd(d.cost) : ''}.`; kids = [d.more || d.stopped ? b('Translate the rest', go(d.to, { allow: true }), 1) : b('New text', go(d.to, { allow: true })), b('Show original', back), b('Hide', shut)]; }
  else { say = `Translating into ${d.to}: ${turnSay(d)}`; kids = [b('Stop', () => post('translateStop'))]; }
  t.replaceChildren(d.say || d.of ? ring(d.percent) : icon('lang'), el('span.ttl', { style: 'flex:1;white-space:normal' }, say), ...kids.filter(Boolean)); layout();
}

const focusUrl = () => { raw('focus'); setTimeout(() => { $('#url').focus(); $('#url').select(); }, 60); };
// The start page's bar takes addresses, bookmarks, searches and questions. What Enter will do
// is the first line beneath it.
const ASKS = /^(who|whom|whose|what|why|how|when|where|which|is|are|was|were|can|could|does|do|did|should|would|will|explain|write|summari[sz]e|tell|compare|translate|draft|help|suggest|recommend|من|ما|ماذا|لماذا|كيف|متى|أين|هل|اشرح|اكتب|لخص)\s+\S+\s+\S/i;
const isQuestion = t => key.set && !S.startStill?.ask && !/^\S+\.\S+$/.test(t) && (/[?؟]$/.test(t) && /\s/.test(t) || ASKS.test(t));
function homeGo(t, ask) { t = t.trim(); $('#hform input').value = ''; if (ask) { toggleSide(true); t ? send(t) : $('#comp textarea').focus(); } else if (t) { post('go', { text: t, on: true }); post('nav', { text: 'focus' }); } }
function homeSug() {
  const t = $('#hform input').value.trim(); if (!t) return closeSug();
  const adr = !/\s/.test(t) && (/^https?:\/\//i.test(t) || /^[^.\s]+(\.[^.\s]+)+/.test(t) || /^localhost\b/i.test(t)), found = suggestFor(t, 5), web = { icon: adr ? 'globe' : 'find', title: adr ? 'Open ' + t : 'Search the web for “' + t + '”', run: () => homeGo(t) }, ai = { icon: 'spark', title: 'Ask the AI: “' + t + '”', run: () => homeGo(t, true) };
  const exact = !isQuestion(t) && !adr && found[0] && (found[0].title.toLowerCase() === t.toLowerCase() || t.length > 2 && host(found[0].url).startsWith(t.toLowerCase())) ? found.shift() : null;
  showSug([...(isQuestion(t) ? [ai, web] : [exact, web, ai]), ...found].filter(Boolean), $('#hform'), 0);
}
$('#hform input').oninput = homeSug; $('#hform input').onblur = () => closeSug(); $('#hform input').onkeydown = e => sugKey(e);
$('#hform').onsubmit = e => { e.preventDefault(); const t = $('#hform input').value.trim(); if (t) homeGo(t, isQuestion(t)); };
$('#hask').onclick = () => homeGo($('#hform input').value, true);
function toggleSide(v = !sideOpen) { sideOpen = v; layout(); if (v) { raw('focus'); setTimeout(() => $('#comp textarea').focus(), 60); } }

// ---- trays
const find = $('#find'), fi = find.querySelector('input');
const doFind = back => { if (panel) return findHere(back ? -1 : 1); fi.value && post('find', { text: fi.value, on: !!back }); };
// Search in settings, the ledger and remote computers, which are not web pages.
let hits = [], hitAt = -1, hitFor = '', inBodies = new Set();
function unfind() { hits = []; hitAt = -1; hitFor = ''; inBodies.clear(); CSS.highlights.clear(); find.querySelector('span').textContent = ''; }
function findHere(step) {
  const q = fi.value.trim().toLowerCase(), doc = panel && $('#' + panel);
  if (!q || !doc || find.hidden) { const was = inBodies.size; unfind(); if (was) markBodies(); return; }
  const same = q === hitFor; hits = [];
  if (!same) { inBodies.clear(); if (panel === 'ledger') post('ledgerFind', { text: q }); }
  const w = document.createTreeWalker(doc, NodeFilter.SHOW_TEXT);
  for (let n; n = w.nextNode();) {
    if (!n.parentElement.checkVisibility()) continue;
    const s = n.data.toLowerCase();
    for (let i = s.indexOf(q); i >= 0 && hits.length < 5000; i = s.indexOf(q, i + q.length)) { if (i + q.length > n.length) break; const r = new Range(); r.setStart(n, i); r.setEnd(n, i + q.length); hits.push(r); }
  }
  hitAt = !hits.length ? -1 : same ? (Math.max(0, hitAt) + step + hits.length) % hits.length : 0; hitFor = q;
  CSS.highlights.set('found', new Highlight(...hits)); CSS.highlights.set('here', new Highlight(...(hits[hitAt] ? [hits[hitAt]] : []))); CSS.highlights.get('here').priority = 1;
  find.querySelector('span').textContent = hits.length ? `${hitAt + 1} of ${hits.length}` : 'No match';
  if (step && hits[hitAt]) { const r = hits[hitAt].getBoundingClientRect(), p = $('#page').getBoundingClientRect(); if (r.top < p.top + 20 || r.bottom > p.bottom - 20) $('#page').scrollTop += r.top - p.top - p.height / 3; }
  markBodies();
}
function markBodies() { document.querySelectorAll('.ent[data-id]').forEach(d => { d.querySelector('.hit')?.remove(); if (inBodies.has(+d.dataset.id)) d.querySelector('summary small').append(el('span.hit', {}, ' · also found in what was sent, open to see')); }); }
fi.oninput = () => panel ? findHere(1) : doFind(); fi.onkeydown = e => { if (e.key === 'Enter') doFind(e.shiftKey); if (e.key === 'Escape') { find.hidden = true; unfind(); markBodies(); layout(); } };
find.querySelectorAll('[data-b]').forEach(b => b.onclick = () => doFind(b.dataset.b));
document.querySelectorAll('.tray [data-x]').forEach(b => b.onclick = () => { b.parentElement.hidden = true; if (b.parentElement === find) { unfind(); markBodies(); } layout(); });
$('#shield').onclick = () => { if ($('#site').hidden) post('site'); else { $('#site').hidden = true; layout(); } };

