// ---- model picker
function openPicker(slot, kind = '') { pickFor = slot; pickKind = kind; allAIs = false; moreKinds = ADVANCED.includes(kind); $('#picker input').value = ''; toggleSide(true); $('#picker').hidden = false; loadModels(); drawModels(); setTimeout(() => $('#picker input').focus(), 80); }
$('#model').onclick = () => openPicker('', spec?.kind); $('#other').onclick = () => openPicker('', 'image');
$('#again').onclick = () => { closeForm(); openPicker(''); }; $('#picker [data-x]').onclick = () => $('#picker').hidden = true;
$('#picker input').oninput = drawModels; $('#picker').onkeydown = e => { if (e.key === 'Escape') $('#picker').hidden = true; };
let pickKind = '', allAIs = false, moreKinds = false; const ADVANCED = ['decisions', 'embeddings', 'rerank'], kindsShown = () => KINDS.filter(k => moreKinds || !ADVANCED.includes(k[0]));
// What each kind of AI is for. Text models chat; each of the others has a form.
const KINDS = [
  ['', 'Text', 'Chat, and work in the browser for you'],
  ['image', 'Images', 'Make or edit pictures', 'Make picture'],
  ['video', 'Video', 'Make or edit video. This is the slowest and most expensive kind', 'Make video'],
  ['speech', 'Speech', 'Read text aloud', 'Read aloud'],
  ['music', 'Music', 'Make a song or a tune from your words', 'Make song'],
  ['transcription', 'Transcription', 'Turn a recording into text', 'Write it down'],
  ['decisions', 'Decision', 'Answer one question with odds, without writing', 'Decide'],
  ['embeddings', 'Embeddings', 'Measure how close texts are in meaning', 'Compare'],
  ['rerank', 'Rerank', 'Put texts in order of how well they answer a question', 'Rank'],
];
const kindOf = k => KINDS.find(x => x[0] === k), specials = {}, specErr = {};
function loadModels() { if (pickKind ? !specials[pickKind] : !models) { if (pickKind) { delete specErr[pickKind]; post('specials', { text: pickKind }); } else { modelErr = ''; post('models'); } } }
function setKind(k) { pickKind = k; loadModels(); drawModels(); $('#mlist').scrollTop = 0; }
$('#ktabs').onkeydown = e => {
  const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (!d) return; e.preventDefault();
  const K = kindsShown(); setKind(K[(K.findIndex(x => x[0] === pickKind) + d + K.length) % K.length][0]); $('#ktabs [aria-selected=true]').focus();
};
function pick(id) {
  if (pickKind) { const m = specials[pickKind].find(m => m.id === id); openForm(m); usedAI({ id, name: nameOf(m), kind: m.kind }); $('#picker').hidden = true; return; }
  if (pickFor.startsWith('cmp')) { cmp[+pickFor.slice(3)] = id; $('#picker').hidden = true; drawCmp(); return; }
  if (!pickFor) { closeForm(); usedAI(chatAI(id)); }
  if (!pickFor) save({ model: id }); else if (pickFor === 'router') save({ router: id }); else save({ slots: { ...S.slots, [pickFor]: id } });
  $('#picker').hidden = true;
}
function drawModels() {
  tip(null);
  $('#ktabs').hidden = !!pickFor; $('#ktabs').replaceChildren(...kindsShown().map(([k, t, about]) => el('button', { type: 'button', role: 'tab', title: about, tabIndex: k === pickKind ? 0 : -1, 'aria-selected': k === pickKind, onclick: () => setKind(k) }, t)), el('button.adv', { type: 'button', title: 'For experts: answer with odds, compare meanings, put texts in order', 'aria-expanded': moreKinds, onclick: () => { moreKinds = !moreKinds; if (!moreKinds && ADVANCED.includes(pickKind)) setKind(''); else drawModels(); } }, moreKinds ? 'Fewer' : 'Advanced…'));
  const list = pickKind ? specials[pickKind] : models, fault = pickKind ? specErr[pickKind] : modelErr;
  const q = $('#picker input').value.toLowerCase().split(/\s+/).filter(Boolean), now = pickKind ? spec?.id : !pickFor ? S.model : pickFor === 'router' ? S.router : pickFor.startsWith('cmp') ? cmp[+pickFor.slice(3)] : S.slots[pickFor], L = [];
  if (pickKind && !q.length) L.push(el('p.what', {}, kindOf(pickKind)[2] + '. Choose a model to fill in its form.'));
  if (!pickFor && !pickKind && !q.length && !allAIs) { // four that suit nearly everyone
    const here = models?.find(m => m.local && m.tools) || models?.find(m => m.local), four = [['auto', 'Automatic', 'Chooses the best AI for each task'], [S.slots.quick, 'Fast', 'Short answers in a moment, for very little'], [S.slots.reason, 'Smartest', 'Thinks longer. For hard questions'], [here?.id, 'Private on this Mac', here ? 'Nothing leaves this Mac, and it is free' : 'Nothing leaves this Mac, and it is free. Press to set it up']];
    $('#mlist').replaceChildren(el('div.four', {}, ...four.map(([id, t, about]) => el('button.m' + (id === now ? '.on' : ''), { 'aria-pressed': id === now, onclick: () => id ? pick(id) : setting('Use AIs on this Mac') }, t, el('small', {}, about + (id && id !== 'auto' ? `. Now ${shortName(id)}` : ''))))), el('button.btn', { onclick: () => { allAIs = true; drawModels(); } }, models ? `All ${models.length} AIs` : 'All AIs')); return;
  }
  if (!pickFor && !pickKind && !q.length) L.push(el('button.m' + (now === 'auto' ? '.on' : ''), { onclick: () => pick('auto') }, 'Automatic', el('small', {}, 'Chooses the best AI for each task')));
  if (!list) L.push(el('p', { style: 'padding:8px;color:var(--dim)' }, fault || 'Loading models from OpenRouter'), fault && el('button.btn', { onclick: () => { loadModels(); drawModels(); } }, 'Try again'));
  else {
    const fit = list.filter(m => (pickKind || m.tools || pickFor === 'router' || pickFor.startsWith('cmp')) && q.every(w => (m.name + ' ' + m.id + ' ' + (m.good ?? m.about)).toLowerCase().includes(w)));
    const shut = m => S.zdr && !m.zdr, show = l => makers(l, list).map(([who, l]) => el('div.mk', { role: 'group', 'aria-label': who }, el('b', {}, who, l.word && l.word !== who ? el('small', {}, ' ' + l.word) : null), ...l.map(({ m, s }) => {
      const no = shut(m);
      return el('button' + (m.id === now ? '.on' : '') + (no ? '.no' : ''), { 'data-id': m.id, 'aria-label': m.name, 'aria-disabled': no && !pickKind, onclick: () => no && !pickKind ? toast('Your setting Zero data retention only blocks this AI', 'need lock', 'Change it', () => setting('Zero data retention only')) : pick(m.id) }, s);
    })));
    L.push(...show(fit.filter(m => !shut(m)))); const no = fit.filter(shut);
    if (no.length) L.push(el('section.barred', {}, el('b', {}, pickKind ? 'May keep what you send' : 'Blocked by your privacy settings'), el('p', {}, pickKind ? 'You chose to use only AIs that keep nothing. These may keep it, so their form asks you first.' : 'You chose to use only AIs that keep nothing after answering. These may keep what you send.'), el('button.btn', { onclick: () => setting('Zero data retention only') }, 'Change this setting'), ...show(no)));
    if (!fit.length) L.push(el('p', { style: 'padding:8px;color:var(--dim)' }, 'No model matches.'));
  }
  $('#mlist').replaceChildren(...L.filter(Boolean));
}
// Names on a maker's line leave out what the line already says.
const SHORT = [[/\((free|TEE|beta|thinking)\)/gi, '$1'], [/\bPreview\b/gi, 'prev'], [/\bLatest\b/gi, 'latest'], [/\bInstruct\b/gi, 'inst'], [/\bExperimental\b/gi, 'exp'], [/\bThinking\b/gi, 'think'], [/\bReasoning\b/gi, 'reason'], [/\bCustom Tools\b/gi, 'tools'], [/\bMultimodal\b/gi, 'multi'], [/\s+/g, ' ']];
function makers(list, all) {
  const key = m => m.id.replace(/^~/, '').split('/')[0], names = {}, out = new Map();
  for (const m of all) { const i = m.name.indexOf(': '); if (i > 0) { const n = names[key(m)] ??= {}, k = m.name.slice(0, i); n[k] = (n[k] || 0) + 1; } }
  for (const m of list) {
    const k = key(m), who = names[k] ? Object.entries(names[k]).sort((a, b) => b[1] - a[1])[0][0] : k === 'openrouter' ? 'OpenRouter' : k[0].toUpperCase() + k.slice(1);
    if (!out.has(who)) out.set(who, []);
    out.get(who).push({ m, s: m.name.replace(/^[^:]*: /, '').replace(new RegExp('^' + who.replace(/[^\w ]/g, '.') + ' (?=.)'), '') });
  }
  for (const l of out.values()) { // a word most names start with is said once, beside the maker
    const n = {}; for (const x of l) { const w = x.s.match(/^[A-Za-z]{3,}(?=[ \d-])/)?.[0]; if (w) n[w] = (n[w] || 0) + 1; }
    let [w, c] = Object.entries(n).sort((a, b) => b[1] - a[1])[0] || [];
    const next = new Set(l.filter(x => w && x.s.startsWith(w + ' ')).map(x => x.s.slice(w.length + 1).split(' ')[0])); if (next.size === 1 && /^[A-Z][a-z]+$/.test([...next][0]) && l.filter(x => x.s.startsWith(`${w} ${[...next][0]} `)).length === c) w += ' ' + [...next][0];
    l.word = c > 2 && c > l.length / 2 ? w : '';
    for (const x of l) {
      if (l.word && x.s.startsWith(l.word)) x.s = x.s.slice(l.word.length).replace(/^[ -]+/, '') || x.s;
      for (const [a, b] of SHORT) x.s = x.s.replace(a, b);
    }
    l.sort((a, b) => a.s.localeCompare(b.s, 'en', { numeric: true }));
  }
  return [...out].sort((a, b) => a[0].localeCompare(b[0]));
}
let tipT;
function tip(b) {
  clearTimeout(tipT); const t = $('#mtip'), m = b && (pickKind ? specials[pickKind] : models)?.find(m => m.id === b.dataset.id);
  if (!m) { t.hidden = true; return; }
  tipT = setTimeout(() => {
    if (!b.isConnected) return;
    const n = m.context, size = n >= 1e6 ? +(n / 1e6).toFixed(1) + 'M' : Math.round(n / 1e3) + 'K';
    t.replaceChildren(...[el('b', { dir: 'auto' }, m.name), m.good && el('p', {}, 'Good for ' + m.good + '.'), m.about && el('p.d', { dir: 'auto' }, m.about),
      m.kind ? m.price && el('p', {}, m.price) : el('p', {}, m.local ? 'Free, and private: it runs on this Mac.' : [`$${+m.in.toFixed(2)} in, $${+m.out.toFixed(2)} out per million tokens`, m.vision ? 'sees images' : 'text only', n && `reads ${size} tokens`].filter(Boolean).join(' · ')),
      el('p', {}, m.local ? '' : m.zdr ? 'Zero retention.' + (S.zdr && m.talks ? ' With that it can only chat, not see or use your pages.' : '') : S.zdr ? m.kind ? 'May retain data. The form asks before anything is sent.' : 'May retain data, so your settings block it.' : 'May retain data.')].filter(Boolean));
    t.hidden = false;
    const p = $('#picker').getBoundingClientRect(), r = b.getBoundingClientRect(), h = t.offsetHeight, below = r.bottom - p.top + 6;
    t.style.top = (below + h < p.height - 6 ? below : Math.max(6, r.top - p.top - h - 6)) + 'px';
  }, t.hidden ? 180 : 40);
}
$('#mlist').onmouseover = e => tip(e.target.closest('[data-id]'));
$('#mlist').onmouseleave = $('#mlist').onscroll = () => tip(null);
$('#mlist').addEventListener('focusin', e => tip(e.target.closest('[data-id]')));
$('#mlist').addEventListener('focusout', () => tip(null));
function drawModel() {
  const auto = S.model === 'auto'; drawAIs();
  $('#model span').textContent = spec ? spec.name : auto ? 'Automatic' : modelName(S.model);
  const used = auto && choice?.model ? shortName(choice.model) : '';
  $('#model small').textContent = spec ? '' : used;
  // "Auto" until the router has picked a model, then the one doing the work.
  const now = auto ? (used ? 'Automatic: ' + used : 'Automatic') : shortName(S.model);
  $('#aside small').textContent = now; $('#aside').title = `Assistant, using ${now} (⌘E)`; $('#aside').classList.toggle('busy', busy);
}

// ---- the AIs at the top of the panel: pinned first, then the most recent
const nameOf = m => m.name.replace(/^.*?: /, ''), sameAI = (a, b) => a.id === b.id && a.kind === b.kind;
function usedAI(a) { // moves to the front of the recent ones; a pinned one stays where it is
  const l = S.ais || [], old = l.find(x => sameAI(x, a)); if (old?.pin) return;
  const rest = l.filter(x => !sameAI(x, a)); rest.splice(rest.filter(x => x.pin).length, 0, { ...a, pin: false }); S.ais = rest; save({ ais: rest }); drawAIs();
}
function pinAI(a) {
  const l = (S.ais || []).filter(x => !sameAI(x, a)), n = l.filter(x => x.pin).length; l.splice(n, 0, { ...a, pin: !a.pin }); S.ais = l; save({ ais: l }); drawAIs();
}
let waiting = null; // a specialized AI whose list is still loading
function switchAI(a) {
  $('#picker').hidden = true; waiting = null;
  if (!a.kind) { closeForm(); save({ model: a.id }); S.model = a.id; usedAI(a); drawModel(); ta.focus(); return; }
  const m = specials[a.kind]?.find(m => m.id === a.id);
  if (m) { openForm(m); usedAI(a); } else if (specials[a.kind]) toast('OpenRouter no longer offers ' + a.name, 'need', 'Choose another', () => openPicker(''));
  else { waiting = a; job('ais', { say: `Loading ${a.name}…`, sign: true }); post('specials', { text: a.kind }); }
}
const chatAI = id => ({ id, name: id === 'auto' ? 'Automatic' : shortName(id), kind: '', pin: false });
// The row has room for short names only; the full one shows when it is pointed at.
const tiny = s => s.replace(/\s*\([^)]*\)/g, '').replace(/\b(Preview|Experimental|Instruct|Latest)\b/gi, '').replace(/\s+/g, ' ').trim() || s;
function fitAIs() {
  const b = $('#ais'), more = b.lastElementChild, l = [...b.querySelectorAll('.aic')], W = b.clientWidth - 18; if (!W || !l.length) return;
  for (const x of [...l, more]) x.hidden = false; const w = l.map(x => x.offsetWidth + 5), on = l.findIndex(x => x.classList.contains('on')), sum = w.reduce((a, v) => a + v, 0); if (sum <= W) { more.hidden = true; return; }
  let left = W - more.offsetWidth - (on < 0 ? 0 : w[on]), n = 0; l.forEach((x, i) => { if (i === on) return; if (left >= w[i]) left -= w[i]; else { left = -1; x.hidden = true; n++; } }); more.firstChild.textContent = n + ' more';
}
function drawAIs() {
  const now = spec ? { id: spec.id, kind: spec.kind } : { id: S.model, kind: '' }, l = S.ais?.length ? S.ais : [chatAI(S.model)], b = $('#ais');
  b.replaceChildren(...l.map(a => {
    const kind = a.kind ? kindOf(a.kind)?.[1] : '', on = sameAI(a, now);
    return el('div.aic' + (on ? '.on' : '') + (a.pin ? '.pinned' : ''), {}, el('button', { title: [a.name, kind].filter(Boolean).join(', '), 'aria-pressed': on, onclick: () => switchAI(a) }, a.id === 'auto' ? 'Automatic' : tiny(a.name), kind ? el('small', {}, ' ' + kind) : null),
      el('button.pin', { title: a.pin ? 'Unpin' : 'Keep here', ariaLabel: (a.pin ? 'Unpin ' : 'Keep ') + a.name, onclick: () => pinAI(a) }, icon('pin')));
  }), el('button.btn.aimore', { title: 'All the AIs you used lately', 'aria-haspopup': 'menu', onclick: e => pop(spot(e.currentTarget), [...l.map(a => item(sameAI(a, now) ? 'ok' : a.pin ? 'pin' : 'chat', [a.id === 'auto' ? 'Automatic' : a.name, a.kind && kindOf(a.kind)?.[1]].filter(Boolean).join(' · '), () => switchAI(a))), el('hr'), item('tiles', 'All AIs', () => openPicker(''))], 300, 'ais') }, el('span'), icon('down')));
  fitAIs();
}

// The page on screen can fill the form: as it is, or summed up by a chat model first.
const PAGE = { image: ['Make a picture of it', 'Whole page', 'Summary'], speech: ['Read it to me', 'Whole page', 'Summary'], music: ['Make a song of it', 'Whole page', 'Summary, with lyrics'] };
let pageAsk = null; // the one request in progress
function pageBox(m, put) {
  const w = PAGE[m.kind]; if (!w) return null;
  const note = el('small', { role: 'status' }), acts = el('div.acts'), name = el('b', { dir: 'auto' }), box = el('div.page', { role: 'group', ariaLabel: w[0] }, el('small', {}, 'The page you are on: ' + w[0].toLowerCase()), name, acts, note);
  const draw = () => { const c = cur(), ok = /^https?:/.test(c.url); name.textContent = ok ? c.title || c.url : 'Open a web page to use it here'; for (const b of acts.children) if (b.tagName === 'BUTTON') b.disabled = !ok; };
  const start = () => { acts.replaceChildren(el('button.btn', { type: 'button', title: 'Puts the text of the page in the form. Nothing is sent yet', onclick: () => go(false) }, w[1]), el('button.btn', { type: 'button', title: 'A chat model sums up the page first', onclick: () => go(true) }, w[2])); draw(); };
  const go = (short, allow = false, over = false, site = '') => {
    const id = ++makeId; note.textContent = short ? 'Summing up the page…' : 'Reading the page…';
    acts.replaceChildren(el('button.btn', { type: 'button', onclick: () => post('makeStop', { id }) }, 'Stop'));
    pageAsk = { id, done(d) {
      pageAsk = null; start(); note.textContent = d.error || '';
      const yesNo = (yes, f) => acts.replaceChildren(el('button.btn.pri', { type: 'button', onclick: f }, yes), el('button.btn', { type: 'button', onclick: () => { note.textContent = ''; start(); } }, 'No'));
      if (d.ask) { note.textContent = d.ask + ' ' + d.detail; yesNo('Share', () => go(short, true, over, d.site)); acts.firstChild.focus(); return; }
      if (d.over) { yesNo('Go over my limit this once', () => go(short, allow, true, site)); return; }
      if (d.error || !d.text) return;
      put(d.text);
      note.textContent = [short ? `Summary of ${d.site}${d.cost ? ', ' + usd(d.cost) : ''}.` : `Text of ${d.site}.`, 'Change it below if you like. It is sent when you press the button.', d.cut ? 'The page is long, so the end was left out.' : '', d.hid ? 'Personal details were left out.' : ''].filter(Boolean).join(' ');
    } };
    post('pageText', { id, text: m.id, value: { kind: m.kind, short, allow, over, site } });
  };
  start(); box.draw = draw; box.whole = () => go(false); return box;
}

