'use strict';
addEventListener('error', e => { try { post('uiError', { text: `${e.message} (line ${e.lineno})` }); } catch { } });
addEventListener('unhandledrejection', e => { try { post('uiError', { text: String(e.reason) }); } catch { } });
const $ = s => document.querySelector(s);
const post = (cmd, o = {}) => webkit.messageHandlers.kc.postMessage(JSON.stringify({ cmd, ...o }));
const raw = s => webkit.messageHandlers.kc.postMessage(s);
// el('div.cls', {props}, ...children): children are text, never HTML.
function el(t, p = {}, ...k) {
  const [tag, ...c] = t.split('.'), e = document.createElement(tag || 'div');
  if (c.length) e.className = c.join(' ');
  for (const [n, v] of Object.entries(p)) n in e ? e[n] = v : e.setAttribute(n, v);
  e.append(...k.filter(x => x != null));
  return e;
}
const PICS = {{PICS}};
// Every drawn icon becomes its picture; only the drag handle stays as drawn.
for (const n in PICS) {
  const S = 'http://www.w3.org/2000/svg', y = $('#i-' + n) || $('symbol').parentElement.appendChild(document.createElementNS(S, 'symbol')), m = document.createElementNS(S, 'image');
  y.id = 'i-' + n; y.setAttribute('viewBox', '0 0 16 16'); m.setAttribute('width', 16); m.setAttribute('height', 16); m.setAttribute('href', PICS[n]); y.replaceChildren(m);
}
const icon = n => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'), u = document.createElementNS('http://www.w3.org/2000/svg', 'use'); u.setAttribute('href', '#i-' + n); s.append(u); return s; };
const host = u => { try { return new URL(u).host.replace(/^www\./, ''); } catch { return ''; } };
const HUES = ['#c2410c', '#be123c', '#0f766e', '#4d7c0f', '#a16207', '#0369a1', '#a21caf', '#4338ca', '#7c3aed', '#15803d', '#7f1d1d'];
// A site's colour comes from its name; open tabs of different sites never share one
// while there are colours left.
const taken = new Map();
const hash = h => { let n = 2166136261; for (const c of h) n = Math.imul(n ^ c.charCodeAt(0), 16777619); return ((n ^ n >>> 15) >>> 0) % HUES.length; };
const hue = u => { const h = host(u); return h ? HUES[taken.get(h) ?? hash(h)] : 'var(--dim)'; };
function spread() {
  const open = new Set(tabs.map(t => host(t.url)).filter(Boolean));
  for (const h of taken.keys()) if (!open.has(h)) taken.delete(h);
  for (const h of open) if (!taken.has(h)) { const used = new Set(taken.values()); let n = hash(h); if (used.size < HUES.length) while (used.has(n)) n = (n + 1) % HUES.length; taken.set(h, n); }
}
let bigOn = false, edges = [], hauling = false; // one page fills the space; the borders between pages, and whether one is in hand
const paneBars = new Map();
let pics = {}; // host → its icon
const fav = u => { const p = pics[host(u)]; return p ? el('span.fav.pic', { style: `background-image:url(${p})` }) : letter(u); };
const letter = u => el('span.fav', { style: `background-color:${hue(u)}` }, (host(u)[0] || '•').toUpperCase());
const kb = n => n < 1000 ? n + ' B' : n < 1e6 ? Math.round(n / 1000) + ' KB' : (n / 1e6).toFixed(1) + ' MB';
const usd = n => n ? '$' + (n < .01 ? n.toFixed(4) : n.toFixed(2)) : '';

let tabs = [], panes = [], active = 0, S = null, slots = [], key = { set: true }, models = null, modelErr = '', ledger = [], panel = '', busy = false, aiTab = 0, choice = null, sideOpen = true, width = 400, pickFor = '', mark = null, book = { items: [], never: [] }, armed = false, dating = false, filing = false;
const cur = () => tabs.find(t => t.id === active) || { url: '', title: '' };

// ---- layout: the web view sits exactly over #page
function layout() {
  const low = S?.tabBar !== 'top', names = S?.barLabels;
  document.body.classList.toggle('low', low); $('#tools').classList.toggle('names', !!names);
  const top = [...document.querySelectorAll(low ? '#bar,.tray' : '#strip,#bar,.tray')].reduce((h, e) => h + (e.hidden ? 0 : e.offsetHeight + parseFloat(getComputedStyle(e).marginBottom)), 0);
  // The update button lives in the tools bar, or in the toolbar while that is hidden.
  const u = $('#upd'), home = S?.toolsBar === 'off' ? $('#bar') : $('#tools');
  if (u.parentElement !== home) { if (home.id === 'bar') $('#gear').before(u); else home.append(u); }
  if (!$('#home').hidden) setTimeout(() => { if (begun) pack(); });
  setTimeout(fitAIs);
  const box = { top, right: 6, bottom: low ? 46 : 6, left: 6 };
  // Each bar takes its strip from the page area. Top and bottom bars run the full
  // width; the AI sidebar fits inside whatever is docked on the right.
  for (const b of BARS.toSorted((a, b) => /left|right/.test(S?.[a.key]) - /left|right/.test(S?.[b.key]))) {
    // The bookmark bar takes no room while there is nothing in it.
    const e = $(b.id), at = e.id === 'marks' && !inBar().length ? 'off' : S?.[b.key] || 'off', v = at === 'left' || at === 'right', size = e.id === 'tools' ? names ? v ? 62 : 50 : 46 : v ? 34 : 30;
    e.hidden = at === 'off'; if (e.hidden) continue;
    e.classList.toggle('v', v);
    const px = n => n + 'px';
    Object.assign(e.style, v ? { top: px(box.top), bottom: px(box.bottom), left: at === 'left' ? px(box.left - 2) : 'auto', right: at === 'right' ? px(box.right - 2) : 'auto', width: px(size - 2), height: 'auto' }
      : { left: '8px', right: '8px', top: at === 'top' ? px(box.top - 3) : 'auto', bottom: at === 'bottom' ? px(box.bottom - 2) : 'auto', height: px(size - 2), width: 'auto' });
    box[at] += size;
  }
  const edge = box.right, split = !panel && (panes.length > 1 || bigOn); let right = sideOpen ? edge + width + 24 : edge;
  const noted = memoRoom(split) && innerWidth - box.left - right - MEMO >= 300; if (noted) right += MEMO;
  // The same sums as placeTabs in the native layer.
  const W = Math.max(0, innerWidth - box.left - right) + 8, H = Math.max(0, innerHeight - box.top - box.bottom) + 8;
  const put = (e, p, by = 0, bar = 0) => { const x = Math.round(p.x * W), y = Math.round(p.y * H) + bar; Object.assign(e.style, { left: box.left + x - by + 'px', top: box.top + y - by + 'px', width: Math.max(0, Math.round((p.x + p.w) * W) - 8 - x) + 2 * by + 'px', height: Math.max(0, Math.round((p.y + p.h) * H) - 8 - y) + 2 * by + 'px', right: 'auto', bottom: 'auto' }); };
  const all = { x: 0, y: 0, w: 1, h: 1 }, where = id => split ? panes.find(p => p.tab === id) : id === active ? all : null;
  area = new DOMRect(box.left, box.top, W - 8, H - 8);
  document.body.classList.toggle('split', split);
  put($('#page'), where(active) || all, 0, where(active)?.bar); put($('#rim'), all); $('#rim').hidden = split; $('#rim').classList.toggle('dark', !!cur().term && !panel);
  $('#rim').classList.toggle('lit', !split && !panel && (!!cur().url || !!cur().term)); $('#rim').style.setProperty('--c', cur().url ? hue(cur().url) : 'var(--accent)');
  const glow = busy && !panel && where(aiTab); $('#glow').hidden = !glow; if (glow) put($('#glow'), glow, 3);
  $('#panes').replaceChildren(...(split ? panes : []).map(p => {
    const t = tabs.find(t => t.id === p.tab) || {}, on = p.tab === active, blank = !on && !t.term && (!t.url || t.err);
    const e = el('div.pane' + (on ? '.on' : '') + (t.term ? '.dark' : ''), { style: `--c: ${t.url ? hue(t.url) : 'var(--accent)'}` }, blank ? el('button.rest', { onclick: () => post('activate', { tab: p.tab }) }, t.err ? null : el('img', { src: $('#home img').src, alt: '' }), el('span', { dir: 'auto' }, t.err ? 'This page didn’t load' : t.shows ? 'Downloads' : 'New tab')) : null);
    put(e, p, 0, p.bar); return e;
  }));
  drawPaneBars(split, put); drawEdges(split, box.left, box.top, W, H);
  for (const [id, t] of T) { const p = !panel && where(id); t.box.hidden = !p; if (p) put(t.box, p, 0, p.bar); }
  $('#terms').hidden = ![...T.values()].some(t => !t.box.hidden);
  $('#viewb use').setAttribute('href', '#i-view-' + (S?.tabLayout || 'one'));
  $('#side').hidden = $('#grip').hidden = !sideOpen;
  Object.assign($('#side').style, { top: box.top + 'px', bottom: box.bottom + 16 + 'px', right: edge + 8 + 'px', width: width + 'px' });
  Object.assign($('#grip').style, { top: box.top + 'px', bottom: box.bottom + 'px', right: edge + width + 8 + 'px' });
  $('#aside').classList.toggle('on', sideOpen);
  drawMemos(noted ? { top: box.top + 'px', bottom: box.bottom + 'px', right: right - MEMO + (sideOpen ? 6 : 2) + 'px', width: MEMO - 14 + 'px' } : null);
  post('layout', { value: { Top: box.top, Right: right, Bottom: box.bottom, Left: box.left } });
  fitTerm(); placeToast(); recut();
}
addEventListener('resize', () => { closeMenu(); closeSug(); layout(); });

// ---- arranging tabs
let winsOpen = 1;
const VIEWS = [['one', 'One tab'], ['grid', 'Grid'], ['cols', 'Columns'], ['rows', 'Rows'], ['main', 'One large']];
$('#viewb').onclick = () => {
  if (wasPop === 'views') return closeMenu();
  pop(spot($('#viewb')), [el('div.note', {}, 'Show your open tabs as'), el('div.looks', {}, ...VIEWS.map(([v, t]) => el('button', { role: 'menuitemradio', 'data-v': v, 'aria-pressed': v === (S?.tabLayout || 'one'), onclick: () => { closeMenu(); post('arrange', { text: v }); } }, icon('view-' + v), el('span', {}, t)))), winsOpen > 1 && el('div.note', {}, `In all ${winsOpen} windows`), winsOpen > 1 && item('window', 'Fit the windows on the screen too', () => post('tile')), el('hr'), ...flips()], 390, 'views');
};

