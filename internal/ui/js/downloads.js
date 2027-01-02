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
function sayLoad(d) {
  if (d.state === 'failed') return 'Failed: ' + d.error; if (d.state === 'stopped') return 'Stopped'; if (d.state !== 'going') return '✓ Done · ' + kb(d.size || d.got);
  const p = pace.get(d.id), v = d.speed || p?.v || 0, n = portion(d), still = p && Date.now() - p.moved > 30000;
  return [n >= 0 ? n + '%' : '', kb(d.got) + (d.size > 0 ? ' of ' + kb(d.size) : ''), still ? (d.from === 'Torrent' ? 'Waiting: nobody is sending parts right now' : 'Waiting: nothing has come for a while') : [v > 1 ? kb(v) + '/s' : '', v > 1 && d.size > 0 ? left((d.size - d.got) / v) : ''].filter(Boolean).join(' · '), d.note].filter(Boolean).join(' · ');
}
// What the tab says: how far it is, also while another tab is in front.
let fresh = 0; // ended and not looked at yet
function loadTitle() {
  const l = [...loads.values()].filter(d => d.state === 'going'), size = l.reduce((n, d) => n + d.size, 0), got = l.reduce((n, d) => n + d.got, 0);
  const n = l.length && l.every(d => d.size > 0) ? Math.min(99, Math.floor(got / size * 100)) : -1;
  return { n, t: l.length ? (n >= 0 ? n + '% · ' : '') + (l.length > 1 ? l.length + ' downloads' : l[0].name) : fresh ? '✓ Downloads done' : 'Downloads' };
}
function markLoads() { const { n, t } = loadTitle(); job('loads', [...loads.values()].some(d => d.state === 'going') ? { tool: 'load', n } : null); for (const e of document.querySelectorAll('.tab.dl')) { e.querySelector('.ttl').textContent = t; e.style.setProperty('--part', Math.max(0, n) + '%'); e.ariaLabel = t; } }
const loadRows = new Map(); // kept while they are on screen, so that a button stays under the pointer
function loadRow(d) {
  let r = loadRows.get(d.id); const k = d.state + d.name;
  if (r?.k !== k) {
    r = { k, say: el('small'), bar: d.state === 'going' ? el('progress') : null }; loadRows.set(d.id, r);
    r.e = el('div.ld' + (ended(d) ? '.ok' : ''), {}, el('b', { dir: 'auto' }, d.name), r.say, d.state === 'going' ? el('button.btn', { onclick: () => post('loadDo', { id: d.id, text: 'stop' }) }, 'Cancel') : ended(d) ? el('button.btn', { onclick: () => post('loadDo', { id: d.id, text: 'show' }) }, 'Show in Finder') : null, r.bar);
  }
  const t = [d.from, sayLoad(d)].filter(Boolean).join(' · '); if (r.say.textContent !== t) r.say.textContent = t;
  if (r.bar) { if (d.size > 0) { r.bar.max = d.size; r.bar.value = d.got; } else r.bar.removeAttribute('value'); }
  return r.e;
}
function dropLoads(all) { for (const d of [...loads.values()]) if (all || d.state !== 'going') for (const m of [loads, loadRows, pace]) m.delete(d.id); fresh = 0; drawLoads(); markLoads(); } // in every window
const inLoads = () => !panel && cur().shows === 'loads';
let loadsAre = '';
function drawLoads() {
  const l = [...loads.values()].reverse(), rows = l.map(loadRow), k = l.map(d => d.id + d.state + d.name).join() + met('torrent');
  if (inLoads()) fresh = 0; if (k === loadsAre && $('#loads').firstChild) return; loadsAre = k;
  $('#loads').replaceChildren(el('header', {}, el('h1', {}, 'Downloads'), l.some(d => d.state !== 'going') ? el('button.btn', { style: 'margin-right:8px', onclick: () => post('loadsClear') }, 'Clear list') : null, met('torrent') ? el('button.btn', { style: 'margin-right:8px', onclick: () => torFile.click() }, 'Open a torrent file') : null, torFile, el('button.btn', { title: 'Closes this tab. Downloads go on', onclick: () => post('close', { tab: active }) }, 'Close')),
    el('p', {}, 'You can close this tab: downloads go on until you quit. This list is forgotten when you quit. The files stay.' + (met('torrent') ? ' To download a magnet link, click it or paste it in the address bar.' : '')),
    ...(rows.length ? rows : [el('p', {}, 'Nothing downloaded yet.')]));
}
setInterval(() => { if (inLoads() && [...loads.values()].some(d => d.state === 'going')) drawLoads(); }, 5000); // one that stands still says so
