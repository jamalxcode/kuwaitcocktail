// ---- chat
// Something always shows that an answer is on its way, and from whom.
let heard = 0, asking = false;
setInterval(() => {
  const s = Math.round((Date.now() - heard) / 1000), on = busy && !asking && s > 0 && !log.querySelector('.steps .run'), w = $('#wait'); if (!on) { w.hidden = true; return; }
  const m = S.model === 'auto' ? choice?.model : S.model; w.lastChild.textContent = (m ? modelName(m).replace(/^.*: /, '') + ' is thinking…' : 'Choosing an AI…') + ` ${s} s`; const b = atEnd(); w.hidden = false; if (b) log.scrollTop = log.scrollHeight;
}, 500);
// Personal details the AI did not see come back here, on this Mac only.
const hidden = new Map(), real = s => s && s.replace(/\[(?:email|phone|id|card|account)-\d+\]/gi, m => hidden.get(m.toLowerCase()) ?? m);
const log = $('#log'), texts = new Map(), stepEls = new Map(), cards = new Map();
const atEnd = () => log.scrollHeight - log.scrollTop - log.clientHeight < 80;
function add(e) { const b = atEnd(); $('#empty').hidden = true; log.append(e); if (b) log.scrollTop = log.scrollHeight; return e; }
function drawEmpty() {
  const e = $('#empty'), l = key.set || S?.model.startsWith('local/') ? ideas() : null, sig = l ? l.head + l.map(x => x[0]).join('|') : 'key' + (key.error || ''); if (e.hidden || e.dataset.s === sig && e.children.length) return; e.dataset.s = sig;
  if (!l) e.replaceChildren(el('h2', {}, 'Connect OpenRouter'), el('p', {}, 'The AI runs on your own OpenRouter account. Your key is encrypted and locked to this Mac.'), ...keyForm(), key.error && el('div.err', {}, key.error), el('button', { onclick: () => post('open', { text: 'https://openrouter.ai/keys' }) }, 'Get a key from openrouter.ai'));
  else e.replaceChildren(el('h2', {}, l.head), ...l.map(([t, f]) => el('button', { onclick: f || (() => send(t)) }, t)));
}
// What can be asked about the page on screen. Those ending in … are finished by the user.
function ideas() {
  const t = cur(), many = tabs.filter(x => /^https?:/.test(x.url)).length > 1, start = s => [s + '…', () => { ta.value = s + ' '; ta.oninput(); ta.focus(); ta.setSelectionRange(ta.value.length, ta.value.length); }], ask = (head, ...l) => Object.assign(l.filter(Boolean).slice(0, 5), { head });
  const lang = t.tongue && !t.lang && ['Translate this page', () => askTranslate()], both = many && ['Compare what’s in my open tabs'], all = many && start('Across all my open tabs,');
  if (t.term) return ask('What about this terminal?', ['Explain what the last command printed'], ['Why did this fail, and how do I fix it?'], start('Write a command that'));
  if (!t.url || panel) return ask('What should we do?', start('Find the best price for'), start('Explain in simple words'), start('Make a picture of'), all, many ? both : start('Plan a trip to'));
  if (t.page === 'shop') return ask('Thinking of buying this?', ['Is this a good price?'], ['What do the reviews praise and complain about?'], ['Find something similar that costs less'], lang, both);
  if (t.page === 'article') return ask('About this article', lang, ['Summarize this page'], ['What are the other sides of this story?'], ['Read this page aloud'], both);
  if (t.page === 'form') return ask('Need a hand with this form?', ['Fill in this form with me'], ['What is this form asking for, and why?'], lang);
  if (t.page === 'pdf') return ask('About this document', ['Summarize this document'], ['List the dates, amounts and names in it'], ['What do I have to do or decide here?']);
  if (t.page === 'video') return ask('About this video', ['What is this video about?'], ['Find other videos like this one'], ['Save this video', () => openMedia()], lang);
  return ask('What should we do?', lang, ['Summarize this page'], start('On this page, find'), all || both, ['Make a picture of this page']);
}
// Small Markdown subset, built as DOM nodes. Model output can be steered by web
// pages, so it must never pass through an HTML parser. Images are not loaded.
const INL = /`([^`\n]+)`|!?\[([^\]\n]+)\]\((https?:\/\/[^\s)]+)(?:\s+"([^\n]*?)")?\)|(https?:\/\/[^\s<>)\]]+[^\s<>)\].,;:!?'"*])|\*\*(.+?)\*\*|(?<![\w*])[*_]([^*_\s][^*_\n]*)[*_](?!\w)/;
const link = (u, t) => el('a', { 'data-u': u, title: u }, t);
function inl(s, depth = 0) {
  const out = [];
  for (let m; s && (m = depth < 4 && INL.exec(s)); s = s.slice(m.index + m[0].length)) {
    out.push(s.slice(0, m.index));
    if (m[1] != null) out.push(el('code', {}, m[1]));
    else if (m[3]) { const a = link(m[3], m[2].replace(/\*\*/g, '')); if (m[4]) { const bad = unsure.has(m[4]); a.dataset.q = m[4]; a.className = 'src' + (bad ? ' bad' : ''); a.title = `${m[3]}\n\n“${m[4]}”` + (bad ? '\n\nThese words are not in what the AI read. Check this yourself.' : '\n\nShows these words on the page'); } out.push(a); }
    else if (m[5]) out.push(link(m[5], m[5].length > 60 ? m[5].slice(0, 57) + '…' : m[5]));
    else out.push(el(m[6] != null ? 'strong' : 'em', {}, ...inl(m[6] ?? m[7], depth + 1)));
  }
  return [...out, s].filter(x => x !== '');
}
function md(src) {
  const out = [], L = src.split('\n'), auto = { dir: 'auto' };
  let list = null, para = [], m;
  const flush = () => {
    if (para.length) out.push(el('p', auto, ...para.flatMap((l, i) => i ? [el('br'), ...inl(l)] : inl(l))));
    if (list) out.push(el(list.t, auto, ...list.i.map(x => el('li', {}, ...inl(x)))));
    para = []; list = null;
  };
  const cells = r => r.trim().replace(/^\||\|$/g, '').split('|');
  for (let i = 0; i < L.length; i++) {
    const l = L[i];
    if (/^\s*```/.test(l)) {
      flush(); const c = []; while (++i < L.length && !/^\s*```/.test(L[i])) c.push(L[i]);
      out.push(el('pre', {}, el('code', {}, c.join('\n'))));
    } else if (!l.trim()) { if (!(list && /^\s*([-*+]|\d+[.)])\s/.test(L[i + 1] || ''))) flush(); }
    else if (m = l.match(/^#{1,6}\s+(.*)/)) { flush(); out.push(el('h3', auto, ...inl(m[1]))); }
    else if (m = l.match(/^\s*(?:([-*+])|\d+[.)])\s+(.*)/)) { const t = m[1] ? 'ul' : 'ol'; if (!list || list.t !== t) { flush(); list = { t, i: [] }; } list.i.push(m[2]); }
    else if (/^\s*\|.*\|/.test(l) && /^\s*\|[\s:|-]+\|?\s*$/.test(L[i + 1] || '')) {
      flush(); const rows = [el('tr', {}, ...cells(l).map(x => el('th', {}, ...inl(x.trim()))))];
      for (i += 2; i < L.length && /^\s*\|/.test(L[i]); i++) rows.push(el('tr', {}, ...cells(L[i]).map(x => el('td', {}, ...inl(x.trim())))));
      i--; out.push(el('div.tw', {}, el('table', auto, ...rows)));
    } else if (/^\s*(---+|\*\*\*+)\s*$/.test(l)) flush();
    else if (m = l.match(/^>\s?(.*)/)) { flush(); out.push(el('blockquote', auto, ...inl(m[1]))); }
    else if (list && /^\s+/.test(l)) list.i[list.i.length - 1] += ' ' + l.trim();
    else { if (list) flush(); para.push(l); }
  }
  flush();
  return out;
}
const unsure = new Set(); // words given as a source that stand in nothing the AI read
log.onclick = e => { const a = e.target.closest('a[data-u]'); if (a) a.dataset.q ? post('source', { text: a.dataset.u, value: a.dataset.q }) : post(e.metaKey ? 'beside' : 'open', { text: a.dataset.u, on: e.shiftKey }); };
// ---- what goes with the next message
const fileIn = el('input', { type: 'file', hidden: true, accept: '.pdf,.docx,.doc,.rtf,.odt,.txt,.md,.csv,.tsv,.json,.html,.xml,image/*,text/*' }); document.body.append(fileIn);
const pickFile = () => { toggleSide(true); fileIn.value = ''; fileIn.click(); };
function giveFile(f) { if (!f) return; if (f.size > 40 * 2 ** 20) return toast('This file is too large. 40 MB is the most', 'bad'); closeForm(); toggleSide(true); const r = new FileReader(); r.onload = () => post('file', { text: f.name, value: r.result }); r.onerror = () => toast('This file could not be read', 'bad'); r.readAsDataURL(f); }
fileIn.onchange = () => giveFile(fileIn.files[0]); $('#clip').onclick = () => runTool('clip');
addEventListener('dragover', e => { if ([...e.dataTransfer.types].includes('Files')) { e.preventDefault(); document.body.classList.add('dropping'); } });
addEventListener('dragleave', e => { if (!e.relatedTarget) document.body.classList.remove('dropping'); });
addEventListener('drop', e => { document.body.classList.remove('dropping'); if (e.dataTransfer.files.length) { e.preventDefault(); giveFile(e.dataTransfer.files[0]); } });
function drawQuote(q) {
  const e = $('#quote'); e.hidden = !q; if (!q) return e.replaceChildren();
  e.replaceChildren(...[q.image ? el('img', { src: q.image, alt: '' }) : null, el('span', {}, q.name, q.note ? el('small', { style: 'white-space:normal' }, q.note) : q.text ? el('small', { dir: 'auto' }, q.text.slice(0, 200)) : null), el('button.ib', { type: 'button', ariaLabel: 'Remove', onclick: () => post('quote', { value: null }) }, icon('x'))].filter(Boolean));
  closeForm(); if (!sideOpen) toggleSide(true); else { raw('focus'); setTimeout(() => ta.focus(), 60); }
}
// ---- microphone
let recOn = false, recTo = null;
$('#mic').onclick = () => { if (recOn) return post('mic', { text: 'text' }); if (!key.set) return toast('Add your OpenRouter key first. It turns the recording into text', 'need key', 'Add key', () => setting('API key')); recTo = null; post('mic', { text: 'start' }); };
function drawMic(d) {
  const e = recTo?.isConnected ? $('#recbar') : $('#micbar'), b = (t, c, pri) => el('button.btn' + (pri ? '.pri' : ''), { type: 'button', onclick: () => post('mic', { text: c }) }, t);
  recOn = d.state === 'on'; $('#mic').classList.toggle('on', recOn); $('#micbar').hidden = true; if ($('#recbar')) $('#recbar').hidden = true;
  if (d.error) toast(d.error, 'bad');
  if (recOn) e.replaceChildren(d.full ? '' : el('i.rec'), el('span', {}, d.full ? 'The recording is full' : 'Listening', el('small', { style: 'white-space:normal' }, d.full ? `The microphone is off: ${d.full} minutes is the most one recording holds. What you said until now is kept.` + (recTo || !d.model ? '' : ` Done sends it to ${d.model}.`) : recTo ? 'Nothing is sent until you press the button below.' : d.keeps ? `${d.model} may keep recordings, which your zero data retention setting blocks. Choose another for dictation in Settings.` : d.model ? `Done sends the recording to ${d.model} through OpenRouter.` : 'Nothing has been sent yet.')), b('Cancel', 'drop'), recTo ? b('Done', 'file', true) : b('Done', 'text', true));
  else if (d.state === 'working') e.replaceChildren(ring(), el('span', {}, 'Turning it into text…'), b('Cancel', 'drop'));
  if (recOn || d.state === 'working') e.hidden = false;
  if (d.state === 'file' && recTo?.isConnected) recTo.put({ name: d.name, data: d.data });
  if (d.state === 'text') { if (!d.text) toast('No speech was heard', 'need mic'); else { ta.value = (ta.value.trim() ? ta.value.trim() + ' ' : '') + d.text.trim(); ta.oninput(); ta.focus(); } }
}
// ---- one question to several AIs
let cmp = null; const rounds = new Map();
$('#cmpb').onclick = () => { if (cmp) cmp = null; else { cmp = [...new Set([S.model !== 'auto' && S.model, ...(S.ais || []).filter(a => !a.kind && a.id !== 'auto').map(a => a.id), ...Object.values(S.slots)].filter(Boolean))].slice(0, 2); } drawCmp(); ta.focus(); };
function drawCmp() {
  const e = $('#cmp'); e.hidden = !cmp; $('#cmpb').classList.toggle('on', !!cmp); ta.placeholder = cmp ? 'One question for all of them' : 'Ask, or tell it what to do'; if (!cmp) return;
  e.replaceChildren(...cmp.map((id, i) => el('button.pick', { type: 'button', title: 'Choose another AI', onclick: () => openPicker('cmp' + i) }, el('span', {}, shortName(id)), icon('down'))), cmp.length < 3 ? el('button.btn', { type: 'button', onclick: () => openPicker('cmp' + cmp.length) }, 'Add') : el('button.btn', { type: 'button', onclick: () => { cmp.pop(); drawCmp(); } }, 'Use two'),
    el('small', { style: 'white-space:normal;flex-basis:100%' }, 'Only your question is sent, not pages or the chat so far.'));
}
function roundOf(e) {
  const r = { q: e.text, cols: e.steps.map(m => ({ m, s: '', note: el('small', {}, ring(), ' Thinking…'), out: el('div.ai'), box: null })) }; rounds.set(e.id, r);
  add(el('div.cmp', {}, ...r.cols.map(c => c.box = el('div', {}, el('b', {}, shortName(c.m)), c.out, c.note))));
}
function answered(e) {
  const r = rounds.get(e.id), c = r?.cols[e.tab || 0]; if (!c) return; const b = atEnd();
  if (e.type === 'comparing') c.s += e.text; else { c.s = e.text || c.s; c.note.textContent = e.ok ? usd(e.cost) || (c.m.startsWith('local/') ? 'Free, on this Mac' : '') : e.detail || 'No answer'; if (!e.ok) c.note.className = 'err';
    else c.box.append(el('button.btn', { onclick: () => { post('adopt', { text: r.q, value: { answer: c.s, model: c.m } }); save({ model: c.m }); usedAI(chatAI(c.m)); c.box.classList.add('won'); r.cols.forEach(x => x.box.querySelector('.btn')?.remove()); cmp = null; drawCmp(); toast(`${shortName(c.m)} carries on from here`, 'good chat'); } }, 'Continue with this')); }
  c.out.replaceChildren(...md(c.s)); if (b) log.scrollTop = log.scrollHeight;
}
// ---- earlier chats
let past = [];
$('#chatsb').onclick = () => { $('#past').hidden = false; post('chats'); drawPast(); };
function drawPast() {
  const close = () => $('#past').hidden = true;
  $('#past').replaceChildren(el('header', {}, el('h2', {}, 'Earlier chats'), past.length ? el('button.btn', { onclick: () => post('chatsClear') }, 'Delete all') : null, el('button.btn', { onclick: close }, 'Done')),
    row('Keep chats', 'Encrypted on this Mac. Off, a chat is gone when you quit.', sw('saveChats', S.saveChats)),
    el('div', {}, ...(past.length ? past.map(c => el('div.pc', {}, el('button', { onclick: () => { close(); post('chatOpen', { id: c.id }); } }, el('span', { dir: 'auto' }, c.title || 'Chat'), el('small', {}, new Date(c.time).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }))), el('button.ib', { title: 'Delete', ariaLabel: 'Delete ' + c.title, onclick: () => post('chatDelete', { id: c.id }) }, icon('trash')))) : [el('p', { style: 'color:var(--dim)' }, S.saveChats ? 'None yet.' : 'Chats are not being kept.')])));
}
$('#past').onkeydown = e => { if (e.key === 'Escape') $('#past').hidden = true; };
// Under the last answer: copy it, or hand it on.
function after() {
  log.querySelector('.after')?.remove(); const t = [...texts.values()].at(-1); if (!t || !t.s.trim() || log.querySelector('.err:last-child')) return;
  t.e.after(el('div.after', {}, el('button', { onclick: () => copyText(real(t.s)) }, 'Copy'), log.querySelectorAll('.undo').length > 1 ? el('button.backall', { title: 'Takes back every step that can be reversed, the newest first. What was sent to a site stays sent', onclick: () => post('undoStep', { id: 0 }) }, 'Go back to before') : null, sendTo({ name: 'Answer from the assistant', text: t.s }))); if (atEnd()) log.scrollTop = log.scrollHeight;
}
const noKey = () => !key.set && !S?.model.startsWith('local/');
// "Make a picture of this" opens the right kind of AI by itself. The request is recognized on
// this Mac, its form shows the cost, and nothing is sent before its button is pressed.
const WANTS = [
  ['image', /^(?:make|create|generate|draw|paint|design)(?: me| us)? (?:an? |the |some |\d+ |two |three )?(?:(?!of |for |about |with |from |in |to )[\w-]+ ){0,3}?(?:pictures?|images?|photos?|drawings?|illustrations?|logos?|posters?|wallpapers?|paintings?|cartoons?)(?= (?:of|for|about|from|that|with|showing|in|where|to|on|out)\b|[.,:!]|$)|^(?:draw|paint)(?: me)? (?!attention|conclusions?|on |from |a (?:line|comparison|conclusion|table|chart|diagram|graph))/i, /^(?:ارسم|(?:اصنع|أنشئ|صمم|اعمل|سو|سوي|سوّي)(?: لي)? (?:صورة|رسمة|لوحة|شعار))/],
  ['video', /^(?:make|create|generate)(?: me| us)? (?:an? |the |some )?(?:(?!of |for |about |with |from |in |to )[\w-]+ ){0,3}?(?:videos?|clips?|animations?)(?= (?:of|for|about|from|that|with|showing|in|where|to|on|out)\b|[.,:!]|$)/i, /^(?:اصنع|أنشئ|اعمل|سو|سوي|سوّي)(?: لي)? (?:فيديو|مقطع)/],
  ['music', /^(?:make|create|generate|write and sing|compose|sing)(?: me| us)? (?:an? |the |some )?(?:(?!of |for |about |with |from |in |to )[\w-]+ ){0,3}?(?:songs?|music|tunes?|jingles?|melod(?:y|ies))(?= (?:of|for|about|from|that|with|in|where|to|on|out)\b|[.,:!]|$)/i, /^(?:اصنع|أنشئ|اعمل|لحن|لحّن|سو|سوي|سوّي)(?: لي)? (?:أغنية|اغنية|موسيقى|لحن)/],
  ['speech', /^(?:read|say|speak)\b.{0,40}?\b(?:aloud|out loud|to me)\b/i, /^(?:اقرأ|اقرا)(?: لي)?.{0,40}بصوت/],
];
function wants(said) {
  const s = said.trim().replace(/^(?:please|can you|could you|would you|will you|i want you to|i(?:’|')?d like you to|من فضلك|لو سمحت|ممكن)[, ]+/i, '').replace(/^please /i, ''), w = WANTS.find(w => w[1].test(s) || w[2].test(s)); if (!w || s.length > 1500) return null;
  const page = /\b(?:of|from|for|about|out of|read) (?:this|the|it|what is on this)(?: (?:whole |entire )?(?:page|article|story|text|site|website))?(?: (?:aloud|out loud|to me))?[.!?]*$/i.test(s) || /(?:هذه الصفحة|هذا المقال|الصفحة|المقال)(?: بصوت(?: عال[يٍ]?)?)?[.!؟]*$/.test(s), text = w[0] === 'speech' ? s.replace(w[1], '').replace(/^(?:اقرأ|اقرا)(?: لي)?(?: بصوت(?: عال[يٍ]?)?)?/, '').replace(/^[\s:,]+/, '') : s;
  return { kind: w[0], page: page || w[0] === 'speech' && !text, text };
}
let making = null; const bests = {};
function startMaking(w, said) {
  const open = () => {
    const l = specials[w.kind] || [], id = (S.ais || []).find(a => a.kind === w.kind && l.some(m => m.id === a.id))?.id || bests[w.kind], m = l.find(m => m.id === id) || l[0]; if (!m) return chat(said);
    const page = w.page && /^https?:/.test(cur().url); handoff = page ? null : { kind: w.kind, text: w.text || said }; openForm(m, {}); usedAI({ id: m.id, name: nameOf(m), kind: m.kind }); learn('make');
    $('#form header').after(el('div.notme', {}, el('span', {}, `${nameOf(m)} can do this. Check the form, then press the button.`), el('button.btn', { type: 'button', onclick: () => { closeForm(); chat(said); } }, 'Ask the chat instead')));
    if (page) $('#form').page?.whole();
  };
  if (specials[w.kind]) open(); else { making = { kind: w.kind, open, said }; job('ais', { say: 'Finding an AI for this…', sign: true }); post('specials', { text: w.kind }); }
}
// send and chat say whether the words went anywhere, so that they stay in the box if not.
function send(t) { const w = !cmp && !busy && key.set && $('#quote').hidden && wants(t); if (!w) return chat(t); startMaking(w, t.trim()); return true; }
function chat(t) { t = t.trim(); if (!t) return; if (cmp) { if (cmp.length < 2) return void toast('Choose at least two AIs', 'need compare', 'Add one', () => openPicker('cmp' + cmp.length)); if (!key.set && cmp.some(m => !m.startsWith('local/'))) return void toast('Add your OpenRouter key first', 'need key', 'Add key', () => setting('API key')); post('compare', { id: ++makeId, text: t, value: cmp }); return true; } if (noKey()) { drawEmpty(); toast('Add your OpenRouter key first', 'need key', 'Add key', () => setting('API key')); return; } if (S) usedAI(chatAI(S.model)); post('send', { text: t }); return true; }
const ta = $('#comp textarea');
ta.oninput = () => { ta.style.height = 'auto'; ta.style.height = ta.scrollHeight + 'px'; drawSend(); };
ta.onkeydown = e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); $('#comp').requestSubmit(); } };
$('#comp').onsubmit = e => { e.preventDefault(); if (ta.value.trim()) { if (send(ta.value)) ta.value = ''; ta.oninput(); } else if (busy) post('stop'); };
function drawSend() { const stop = busy && !ta.value.trim(); $('#sendb').replaceChildren(icon(stop ? 'stop' : 'up')); $('#sendb').ariaLabel = stop ? 'Stop' : 'Send'; $('#sendb').title = stop ? 'Stop (⌘.)' : 'Send'; }
$('#appr').onchange = e => save({ approval: e.target.value });
function clearChat() { if (making) job('ais'); making = null; dropMade(); log.replaceChildren($('#empty')); $('#empty').hidden = false; texts.clear(); rounds.clear(); stepEls.clear(); cards.clear(); hidden.clear(); choice = null; task = 0; drawSent(); drawEmpty(); if (S) drawModel(); }
$('#newchat').onclick = () => { post('reset'); clearChat(); ta.focus(); };
$('#sent').onclick = () => show('ledger');
// Under the chat: this task, this month and what is left in the OpenRouter account.
// Shown when it matters: a costly task, a limit that is close, or when pointed at.
let task = 0, money = null, sentOpen = false;
for (const [e, v] of [['mouseenter', true], ['mouseleave', false], ['focus', true], ['blur', false]]) $('#sent').addEventListener(e, () => { sentOpen = v; drawSent(); });
function drawSent() {
  const s = ledger.reduce((a, e) => a + e.bytes, 0), c = ledger.reduce((a, e) => a + e.cost, 0), since = money ? Math.max(0, c - money.at) : 0, d = n => usd(n) || '$0';
  const month = money ? money.month + since : 0, left = money?.left != null ? money.left - since : Infinity, near = key.set && (S?.taskLimit > 0 && task >= S.taskLimit * .6 || S?.monthLimit > 0 && month >= S.monthLimit * .8 || left < 1), all = near || task >= .1 || $('#sent').matches(':hover, :focus-visible') || sentOpen;
  $('#sent').classList.toggle('near', !!near);
  $('#sent').textContent = !s ? 'Nothing has been sent this session' : !all ? 'What was sent, and what it cost' : ['Task ' + d(task), money ? `Spent ${d(money.month + since)} this month` : `Spent ${d(c)} this session`, money?.left != null && `${money.left - since < 0 ? '$0' : '$' + (money.left - since).toFixed(2)} left`].filter(Boolean).join(' · ');
  $('#sent').title = `${kb(s)} sent this session, ${d(c)}. Click for the privacy ledger`;
}

$('#grip').onpointerdown = e => {
  $('#grip').setPointerCapture(e.pointerId);
  $('#grip').onpointermove = m => { width = Math.round(Math.min(720, innerWidth - 440, Math.max(320, innerWidth - m.clientX - 2 - parseFloat($('#side').style.right)))); layout(); };
  $('#grip').onpointerup = $('#grip').onpointercancel = () => { $('#grip').onpointermove = null; save({ sidebarWidth: width }); };
};
