// ---- downloads
const loads = new Map();
const torFile = el('input', { type: 'file', accept: '.torrent', hidden: true, onchange: () => { const f = torFile.files[0]; torFile.value = ''; if (!f) return; if (f.size > 10 << 20) return toast('This is not a torrent file', 'bad load'); const r = new FileReader(); r.onload = () => post('torrentFile', { text: r.result }); r.readAsDataURL(f); } });
const left = s => s < 60 ? 'less than a minute left' : s < 5400 ? `about ${Math.round(s / 60)} min left` : s < 172800 ? `about ${Math.round(s / 3600)} h left` : 'more than two days left';
const portion = d => d.size > 0 ? Math.min(99, Math.floor(d.got / d.size * 100)) : -1, ended = d => d.state === 'done' || d.state === 'saved';
// How fast each one goes, over the last seconds, and since when nothing came.
const pace = new Map();
function clockLoad(d) {
  if (d.state !== 'going') return pace.delete(d.id);
  const now = Date.now(), p = pace.get(d.id) || { at: now, got: d.got, v: 0, moved: now };
  if (d.got > p.last) p.moved = now; p.last = d.got;
  if (now - p.at >= 1000) { const v = (d.got - p.got) / (now - p.at) * 1000; p.v = p.v ? p.v * .7 + v * .3 : v; p.at = now; p.got = d.got; }
  pace.set(d.id, p);
}
const underway = d => d.state === 'going' || d.state === 'waiting' || d.state === 'paused';
function sayLoad(d) {
  if (d.state === 'failed') return 'Failed: ' + d.error; if (d.state === 'stopped') return 'Stopped'; if (!underway(d)) return '✓ Done · ' + kb(d.size || d.got);
  const n = portion(d), far = [n >= 0 && d.got ? n + '%' : '', d.got ? kb(d.got) + (d.size > 0 ? ' of ' + kb(d.size) : '') : d.size > 0 ? kb(d.size) : ''];
  if (d.state !== 'going') return [d.state === 'paused' ? 'Paused' : 'Waiting for its turn', ...far].filter(Boolean).join(' · ');
  const p = pace.get(d.id), v = d.speed || p?.v || 0, still = p && Date.now() - p.moved > 30000;
  return [n >= 0 ? n + '%' : '', kb(d.got) + (d.size > 0 ? ' of ' + kb(d.size) : ''), still ? (d.from === 'Torrent' ? 'Waiting: nobody is sending parts right now' : 'Waiting: nothing has come for a while') : [v > 1 ? kb(v) + '/s' : '', v > 1 && d.size > 0 ? left((d.size - d.got) / v) : ''].filter(Boolean).join(' · '), d.note].filter(Boolean).join(' · ');
}
// What the tab says: how far it is, also while another tab is in front.
let fresh = 0; // ended and not looked at yet
function loadTitle() {
  const all = [...loads.values()], l = all.filter(d => d.state === 'going' || d.state === 'waiting'), size = l.reduce((n, d) => n + d.size, 0), got = l.reduce((n, d) => n + d.got, 0), still = all.filter(d => d.state === 'paused').length;
  const n = l.length && l.every(d => d.size > 0) ? Math.min(99, Math.floor(got / size * 100)) : -1;
  return { n, t: l.length ? (n >= 0 ? n + '% · ' : '') + (l.length > 1 ? l.length + ' downloads' : l[0].name) : still ? still + ' paused' : fresh ? '✓ Downloads done' : 'Downloads' };
}
function markLoads() {
  const { n, t } = loadTitle(), all = [...loads.values()], k = all.filter(d => d.state === 'going' || d.state === 'waiting').length, b = $('#loadb');
  b.querySelector('i:not(.ring)')?.remove(); if (k) b.append(el('i', {}, k));
  job('loads', all.some(d => d.state === 'going') ? { tool: 'load', n } : null); for (const e of document.querySelectorAll('.tab.dl')) { e.querySelector('.ttl').textContent = t; e.style.setProperty('--part', Math.max(0, n) + '%'); e.ariaLabel = t; }
}
const loadDo = (what, l) => { if (l.length) post('loadsDo', { text: what + ' ' + l.map(d => d.id).join() }); };
const loadRows = new Map(); // kept while they are on screen, so that a button stays under the pointer
const chosen = new Set(); let lastPick = 0;
function pickLoad(id, e) {
  const l = shownLoads().map(d => d.id), a = l.indexOf(lastPick), b = l.indexOf(id);
  if (e.shiftKey && a >= 0) { chosen.clear(); for (const x of l.slice(Math.min(a, b), Math.max(a, b) + 1)) chosen.add(x); }
  else { const only = chosen.size === 1 && chosen.has(id), had = chosen.has(id); if (!e.metaKey) chosen.clear(); if (e.metaKey ? had : only) chosen.delete(id); else chosen.add(id); lastPick = id; }
  drawLoads();
}
function loadRow(d) {
  let r = loadRows.get(d.id); const k = d.state + d.name + d.pause + d.again, b = (t, what, tip) => el('button.btn', { title: tip || '', onclick: () => loadDo(what, [d]) }, t);
  if (r?.k !== k) {
    r = { k, say: el('small'), bar: underway(d) ? el('progress', { ariaLabel: d.name }) : null }; loadRows.set(d.id, r);
    const acts = ended(d) ? [b('Show in Finder', 'show')] : underway(d) ? [d.state === 'paused' ? b('Resume', 'resume') : d.state === 'waiting' ? b('Start now', 'resume', 'Does not wait for the others') : d.pause ? b('Pause', 'pause') : null, b('Cancel', 'stop')] : d.again ? [b('Try again', 'again')] : [];
    r.e = el('div.ld.' + d.state + (ended(d) ? '.ok' : ''), { role: 'option', tabIndex: 0, onclick: e => { if (!e.target.closest('button')) pickLoad(d.id, e); }, onkeydown: e => { if (e.target === r.e && (e.key === ' ' || e.key === 'Enter')) { e.preventDefault(); pickLoad(d.id, e); } } },
      el('i.kind', { ariaHidden: 'true' }, d.from === 'Torrent' ? 'TOR' : (/\.([a-z0-9]{1,4})$/i.exec(d.name)?.[1] || '').toUpperCase()), el('b', { dir: 'auto' }, d.name), r.say, el('span.acts', {}, ...acts.filter(Boolean)), r.bar);
  }
  const t = [d.from, sayLoad(d)].filter(Boolean).join(' · '); if (r.say.textContent !== t) r.say.textContent = t;
  if (r.bar) { if (d.size > 0 || d.state !== 'going') { r.bar.max = d.size || 1; r.bar.value = d.size ? d.got : 0; } else r.bar.removeAttribute('value'); }
  r.e.ariaSelected = chosen.has(d.id);
  return r.e;
}
function forget(ids) { for (const id of ids) for (const m of [loads, loadRows, pace, chosen]) m.delete(id); drawLoads(); markLoads(); } // in every window
function dropLoads(all) { fresh = 0; forget([...loads.values()].filter(d => all || !underway(d)).map(d => d.id)); }
const inLoads = () => !panel && cur().shows === 'loads';
// The page itself stays; only its rows and the state of its buttons change.
const loadFind = el('input', { type: 'search', placeholder: 'Search', ariaLabel: 'Search downloads', dir: 'auto', autocomplete: 'off', spellcheck: false, oninput: () => { if (isMagnet(loadFind.value)) { addMagnet(loadFind.value); loadFind.value = ''; } drawLoads(); } });
const shownLoads = () => { const q = loadFind.value.trim().toLowerCase(); return [...loads.values()].reverse().filter(d => !q || (d.name + ' ' + d.from).toLowerCase().includes(q)); };
const meant = f => [...loads.values()].filter(d => (chosen.size ? chosen.has(d.id) : true) && f(d)); // the chosen ones, or else all
const canPause = d => d.state === 'waiting' || d.state === 'going' && d.pause, canGo = d => d.state === 'paused' || (d.state === 'failed' || chosen.size && d.state === 'stopped') && d.again;
const loadTool = (i, name, f) => el('button', { title: name, ariaLabel: name, onclick: f }, icon(i));
const loadTools = [
  loadTool('pause', 'Pause', () => loadDo('pause', meant(canPause))),
  loadTool('again', 'Resume or try again', () => { const l = meant(canGo); loadDo('resume', l.filter(d => d.state === 'paused')); loadDo('again', l.filter(d => d.state !== 'paused')); }),
  loadTool('minus', 'Remove from the list', () => loadDo('drop', meant(() => chosen.size))),
  loadTool('broom', 'Clear what has ended', () => post('loadsClear')),
];
const loadList = el('div.lds', { role: 'listbox', ariaLabel: 'Downloads', ariaMultiSelectable: 'true' }), loadSum = el('span'), loadHead = el('header');
const loadMost = el('select', { ariaLabel: 'Downloads at once', onchange: () => save({ loadsAtOnce: +loadMost.value }) }, ...[1, 2, 3, 4, 5, 6, 8, 10].map(n => el('option', { value: n }, n + ' at once')));
// Torrents join the same list. Nothing is sent before the user agrees in the bar that follows.
const isMagnet = s => /^\s*magnet:\?/i.test(s), addMagnet = s => { if (!isMagnet(s)) return toast('This is not a magnet link', 'bad load'); torLink.value = ''; torRow.hidden = true; post('go', { text: s.trim(), tab: active }); };
const torLink = el('input', { type: 'text', placeholder: 'Paste a magnet link', ariaLabel: 'Magnet link', autocomplete: 'off', spellcheck: false, onkeydown: e => { if (e.key === 'Enter') addMagnet(torLink.value); else if (e.key === 'Escape') torRow.hidden = true; } });
const torRow = el('div.ldbar.ldtor', { hidden: true }, torLink, el('button.btn.pri', { onclick: () => addMagnet(torLink.value) }, 'Add'), el('button.btn', { onclick: () => { torRow.hidden = true; torFile.click(); } }, 'Open a torrent file'));
let loadsAre = '';
function drawLoads() {
  const page = $('#loads'), all = [...loads.values()], l = shownLoads(), n = s => all.filter(d => d.state === s).length;
  if (inLoads()) fresh = 0;
  if (!page.firstChild) { page.append(loadHead, torRow, el('div.ldbar', {}, loadFind, el('div.seg', {}, ...loadTools)), el('div.ldsum', {}, loadSum, loadMost), loadList, torFile, el('p.ldfoot')); page.onkeydown = e => { if ((e.key === 'Backspace' || e.key === 'Delete') && chosen.size && !/INPUT|SELECT/.test(e.target.tagName)) { e.preventDefault(); loadTools[2].click(); } }; }
  const rows = l.map(loadRow), k = l.map(d => d.id + d.state + d.name + d.pause + d.again).join() + '|' + all.length;
  loadTools[0].disabled = !meant(canPause).length; loadTools[1].disabled = !meant(canGo).length; loadTools[2].disabled = !chosen.size; loadTools[3].disabled = !all.some(d => !underway(d));
  for (const [b, one, many] of [[loadTools[0], 'Pause', 'Pause all'], [loadTools[1], 'Resume or try again', 'Resume all']]) b.title = b.ariaLabel = chosen.size ? one : many;
  const v = all.reduce((v, d) => v + (d.state === 'going' ? d.speed || pace.get(d.id)?.v || 0 : 0), 0), sum = [[n('going'), 'going'], [n('waiting'), 'waiting'], [n('paused'), 'paused']].filter(x => x[0]).map(x => x.join(' ')).concat(v > 1 ? kb(v) + '/s' : [], chosen.size ? chosen.size + ' selected' : []).join(' · ');
  if (loadSum.textContent !== sum) loadSum.textContent = sum; if (document.activeElement !== loadMost) loadMost.value = S.loadsAtOnce || 3; loadSum.parentNode.hidden = !all.length;
  if (k === loadsAre) return; loadsAre = k;
  loadHead.replaceChildren(el('h1', {}, 'Downloads'), el('button.btn', { style: 'margin-right:8px', onclick: () => { torRow.hidden = !torRow.hidden; if (!torRow.hidden) torLink.focus(); } }, 'Add torrent'), el('button.btn', { title: 'Closes this tab. Downloads go on', onclick: () => post('close', { tab: active }) }, 'Close'));
  loadList.replaceChildren(...rows); loadList.hidden = !rows.length;
  page.querySelector('.ldnone')?.remove();
  if (!rows.length) loadList.after(el('div.ldnone', {}, icon('folder'), el('b', {}, all.length ? 'Nothing found' : 'Your download list is empty'), el('span', {}, all.length ? 'No download has this name.' : 'As soon as you download something, it will appear here.')));
  page.querySelector('.ldfoot').textContent = (all.length ? 'You can close this tab: downloads go on until you quit. This list is forgotten when you quit. The files stay.' : '');
}
setInterval(() => { if (inLoads() && [...loads.values()].some(d => d.state === 'going')) drawLoads(); }, 5000); // one that stands still says so
