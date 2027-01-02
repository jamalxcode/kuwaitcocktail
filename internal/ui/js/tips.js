// ---- tour
const TOUR = [
  ['shield', 'Private from the start', 'Cookies stay in memory and go when you leave a site. Trackers and dangerous sites are blocked. There is no list of the pages you visit, and nothing is sent anywhere without being listed in the privacy ledger.', '#shield'],
  ['chat', 'An assistant that does things', 'Ask a question, or tell it what to do: “Compare these three laptops”, “Fill in this form with me”. It asks before it reads a site, and before anything big. It runs on your own OpenRouter key, or on an AI on this Mac.', '#aside'],
  ['spark', 'Pictures, speech, video and more', 'Simply ask in the chat: “Make a picture of this page”. Or choose the kind of AI here. The expected cost is shown before you press the button.', '#other'],
  ['star-on', 'One button for bookmarks', 'Keep a page, save it for later, or visit it once and forget it. Drag bookmarks to reorder them, or onto a folder.', '#star'],
  ['view-grid', 'Tabs your way', 'Show one tab or up to twelve at once, in every window. Right-click a tab to pin it, group it or move it to its own window. Tabs the assistant opens get a group of their own.', '#viewb'],
  ['new', 'Ask about what you select', 'Select text on any page to explain it, translate it or ask about it. Right-click it for more.', ''],
];
let tourAt = 0;
const unpoint = () => document.querySelector('.point')?.classList.remove('point');
function drawTour(i) {
  tourAt = i; unpoint(); const [ic, t, p, at] = TOUR[i], end = () => { save({ toured: true }); show('tour'); if (!key.set) toggleSide(true); }; if (at) $(at)?.classList.add('point');
  $('#tour').replaceChildren(icon(ic), el('h1', {}, t), el('p', {}, p), el('div.acts', {}, i ? el('button.btn', { onclick: () => drawTour(i - 1) }, 'Back') : el('button.btn', { onclick: end }, 'Skip'), i < TOUR.length - 1 ? el('button.btn.pri', { onclick: () => drawTour(i + 1) }, 'Next') : el('button.btn.pri', { onclick: end }, 'Start browsing')), el('div.dots', {}, `${i + 1} of ${TOUR.length}`));
}

// ---- tips: one short one, when a feature first becomes useful
// [name, where, title, words, when]. Who took the tour before knows the ones marked with !.
let moves = 0, movedTo = '', hintedAt = Date.now() - 80000;
const HINTS = [
  ['!shield', '#shield', 'Private from the start', 'Cookies go when you leave a site, and trackers are blocked. The shield shows who this site talks to.', () => cur().secure],
  ['lang', '#offer', 'A page in another language', 'The browser noticed this on your Mac. Press here to translate the page where it stands.', () => cur().tongue && !$('#offer').hidden],
  ['!chat', '#aside', 'Ask about this page', 'The assistant can read it, explain it, or do something here for you. It asks before it reads a site.', () => cur().page && $('#empty').isConnected && !$('#empty').hidden],
  ['media', '#filmb', 'Keep this video', 'Save it, take only its sound, or float it over your other windows.', () => cur().page === 'video' && $('#filmb').offsetParent],
  ['!star', '#star', 'Keep a page', 'Keep it, save it for later, or visit it once and forget it. Your bookmark bar appears with the first one.', () => moves >= 3 && !book.items.length && cur().url],
  ['!views', '#viewb', 'See several tabs at once', 'Show up to twelve tabs side by side, or one large with the others small.', () => tabs.length >= 4],
  ['group', '#tabs', 'Many tabs open?', 'Right-click one to pin it, group it, or group them all by website.', () => tabs.length >= 7],
  ['make', '#aside', 'Pictures, songs and video too', 'Just ask in the chat: “Make a picture of this page”. You see the cost first.', () => texts.size >= 2],
  ['bars', '#tools', 'Make the bars yours', 'Right-click a bar to move it, hide the names, or choose the tools.', () => moves >= 8 && !$('#tools').hidden],
  ['palette', '#addr', 'Find anything by name', 'Press ⌘K, then type a tab, a bookmark, a setting or something to do.', () => moves >= 14],
];
const learn = k => { if (S && !S.seen?.[k]) { (S.seen ??= {})[k] = true; save({ seen: { [k]: true } }); } };
function hint() {
  if (!S?.tips || busy || panel || bubFor || document.hidden || Date.now() - hintedAt < 90000 || /^(INPUT|TEXTAREA)$/.test(document.activeElement?.tagName) && document.activeElement.value || cur().loading || !$('#pop').hidden) return;
  const h = HINTS.find(([k, at, , , when]) => !S.seen?.[k.replace('!', '')] && !(S.toured && k[0] === '!') && $(at)?.offsetParent && when()); if (!h) return;
  const [k, at, t, p] = h; if (!light('hint', spot($(at)), [el('b', {}, t), el('p', {}, p), el('button.btn', { onclick: () => hush('hint') }, 'Got it')], 290)) return;
  hintedAt = Date.now(); $(at).classList.add('point'); learn(k.replace('!', '')); bubT = setTimeout(() => hush('hint'), 20000);
}
setInterval(hint, 3000);

// ---- model results
let results = {}, tips = [];
const useTip = t => { save({ slots: { ...S.slots, [t.slot]: t.model } }); toast(`${shortName(t.model)} is now used for ${slots.find(s => s.id === t.slot)?.name}`, 'good chat'); };
function scored(slot, m) { const t = results[slot]?.[m]; return t ? `For you: worked ${t.good} of ${t.tasks}, about ${usd(t.cost / t.tasks) || '$0'} and ${Math.round(t.secs / t.tasks)} s each` : ''; }

