// ---- panels
function show(p) { closeMenu(); if (p === 'loads') { closePanels(); untoast(); return post('loads'); } panel = panel === p ? '' : p; if (panel === 'settings') { setFind.value = setAt = ''; drawSettings(); post('kept'); } if (panel === 'ledger') drawLedger(); if (panel === 'tour') drawTour(0); else unpoint(); if (panel === 'remote') { drawRemote(); if (Date.now() - nearAt > 30000) scan(); } if (!find.hidden) { find.hidden = true; unfind(); } $('#page').scrollTop = 0; post('overlay', { on: !!panel }); draw(); }
function closePanels() { if (panel) show(panel); }
// Opens the settings at one of them.
let setAt = ''; // stays marked when the page is drawn again
const markSet = () => { if (!setAt) return null; const r = [...document.querySelectorAll('#settings .row')].find(r => r.firstChild.firstChild.textContent === setAt); r?.classList.add('here'); return r; };
function setting(t) {
  $('#picker').hidden = true; if (panel !== 'settings') show('settings'); setAt = t; setFind.value = ''; const r = markSet(); if (r?.dataset.adv) setMore = true; sift();
  for (const ms of [60, 300]) setTimeout(() => markSet()?.scrollIntoView({ block: 'center' }), ms);
}
const save = v => post('settings', { value: v });
const sw = (name, on) => el('input.sw', { type: 'checkbox', checked: on, onchange: e => save({ [name]: e.target.checked }) });
const row = (title, about, ...ctl) => el('div.row', {}, el('div', {}, title, about && el('small', {}, about)), ...ctl);
const choose = (name, opts, num) => { const s = el('select', { onchange: e => save({ [name]: num ? +e.target.value : e.target.value }), 'aria-label': name }, ...opts.map(([v, t]) => el('option', { value: v }, t))); s.value = S[name]; return s; };
// Until the model list has been fetched, a readable name is made from the ID.
const modelName = id => models?.find(m => m.id === id)?.name || id.replace(/^.*\//, '').split(/[-:]/).map(w => /^(gpt|glm)$/i.test(w) ? w.toUpperCase() : w[0]?.toUpperCase() + w.slice(1)).join(' ');
const shortName = id => modelName(id).replace(/^.*?: /, '');
const pickBtn = (slot, id) => el('button.pick', { onclick: () => openPicker(slot) }, el('span', {}, modelName(id)), icon('down'));
function keyForm() {
  const i = el('input', { type: 'password', placeholder: 'sk-or-…', 'aria-label': 'OpenRouter API key', autocomplete: 'off' });
  const go = () => { if (i.value.trim()) { post('key', { text: i.value }); i.value = ''; job('key', { say: 'Checking the key with OpenRouter…', sign: true }); } };
  i.onkeydown = e => { if (e.key === 'Enter') go(); }; // returning false here would cancel the key
  return [i, el('button.btn.pri', { onclick: go }, 'Save key')];
}
// A test of the user's AIs: what it costs at most comes first.
let kept = '', report = null, trial = null, trialCap = .1;
const reportBox = el('textarea.report', { ariaLabel: 'Problem report', spellcheck: false, dir: 'ltr' });
function trialRow() {
  const t = trial, no = !key.set && !t?.models?.some(m => m.startsWith('local/'));
  const about = 'Gives each AI you use four small made-up tasks: a sum, comparing prices, a page that tries to trick it, and a page in Arabic. It shows which is best, fastest and cheapest for you. Nothing about you is sent.';
  if (!t) return row('Test my AIs', about, el('button.btn', { disabled: no, onclick: () => post('trials') }, 'See the cost'));
  const c = el('select', { ariaLabel: 'Stop at', onchange: () => { trialCap = +c.value; } }, ...[.05, .1, .25, 1].map(v => el('option', { value: v, selected: v === trialCap }, 'Stop before $' + v.toFixed(2))));
  const MARK = { works: '✓', talks: '◐', failed: '✕', skipped: '–', waiting: '…' }, SAY = { works: 'Works, and can operate pages', talks: 'Can chat', failed: 'Failed', skipped: 'Not tested', waiting: 'Asking…' };
  const ok = t.on ? [] : t.models.filter(m => t.got[m]?.state === 'works'), top = Math.max(0, ...ok.map(m => t.got[m].pass)), least = (l, k) => l.toSorted((a, b) => t.got[a][k] - t.got[b][k])[0];
  const good = ok.filter(m => t.got[m].pass === top), fine = ok.filter(m => t.got[m].pass >= Math.min(top, 3)), prize = ok.length > 1 ? { Best: least(good, 'cost'), Fastest: least(fine, 'secs'), Cheapest: least(fine, 'cost') } : {};
  return row('Test my AIs', t.on || t.spent != null ? about : `${about} ${t.models.length} AIs. Together at most ${usd(t.most) || '$0'}, usually far less.`,
    el('div.stack', {}, ...(t.on || t.spent != null ? t.models.map(m => { const r = t.got[m]; return el('div.trial' + (r ? '.' + r.state : ''), {}, el('i', {}, r ? MARK[r.state] : ''), el('span', {}, modelName(m).replace(/^.*: /, ''), ...Object.entries(prize).filter(p => p[1] === m).map(p => el('b.prize', {}, p[0])), prize.Best !== m || S.model === m ? null : el('button.link', { onclick: () => { save({ model: m }); toast(modelName(m).replace(/^.*: /, '') + ' answers from now on', 'good chat'); } }, 'Use it'), el('small', {}, r ? [r.of > 1 ? `${r.pass} of ${r.of} tasks` : SAY[r.state], r.secs ? r.secs.toFixed(1) + ' s' : '', usd(r.cost), r.note].filter(Boolean).join(' · ') : 'Waiting'))); }) : []),
      el('div.acts', {}, ...(t.on ? [el('button.btn', { onclick: () => post('trialStop') }, 'Stop')] : t.spent != null ? [el('small', {}, `Cost ${usd(t.spent) || 'nothing'}.`), el('button.btn', { onclick: () => { trial = null; post('trials'); } }, 'Test again')]
        : [c, el('button.btn.pri', { onclick: () => { trial.on = true; post('trial', { value: { limit: trialCap, models: t.models } }); drawSettings(); } }, 'Start the test'), el('button.btn', { onclick: () => { trial = null; drawSettings(); } }, 'Not now')]))));
}
// Settings for everyday use come first; the others wait under Advanced. Searching looks
// through all of them.
let setMore = false; const adv = r => { if (r) r.dataset.adv = 1; return r; };
const setFind = el('input.setfind', { type: 'search', placeholder: 'Search settings', ariaLabel: 'Search settings', dir: 'auto', autocomplete: 'off', spellcheck: false, oninput: () => sift() });
function layOut(p, list) {
  const main = [], more = []; let h = null, about = null, in1 = false, in2 = false;
  for (const e of list) {
    if (e.tagName === 'H2') { h = e; about = null; in1 = in2 = false; continue; }
    if (e.tagName === 'P') { about = e; continue; }
    const a = !!e.dataset.adv, to = a ? more : main; // a heading goes along with its first setting
    if (!(a ? in2 : in1)) { const first = !in1 && !in2; to.push(first ? h : h.cloneNode(true)); if (about) to.push(first ? about : null); if (a) in2 = true; else in1 = true; }
    to.push(e);
  }
  p.replaceChildren(el('header', {}, el('h1', {}, 'Settings'), setFind, el('button.btn', { onclick: () => show('settings') }, 'Done')), el('div', {}, ...main),
    el('button.btn.setmore', { 'aria-expanded': setMore, onclick: () => { setMore = !setMore; sift(); } }), el('div.setadv', {}, ...more), el('p.setnone', {}, 'No setting matches. Try another word.'));
  markSet(); sift();
}
function sift() {
  const p = $('#settings'), q = setFind.value.trim().toLowerCase().split(/\s+/).filter(Boolean), b = p.querySelector('.setmore'), box = p.querySelector('.setadv'); if (!b) return; let n = 0;
  for (const part of [box.previousElementSibling.previousElementSibling, box]) {
    let h = null, about = null, any = false, name = ''; const end = () => { if (h) h.hidden = !any; if (about) about.hidden = !any; };
    for (const e of part.children) {
      if (e.tagName === 'H2') { end(); h = e; about = null; any = false; name = e.textContent.toLowerCase(); continue; }
      if (e.tagName === 'P') { about = e; continue; }
      const t = name + ' ' + e.textContent.toLowerCase(); e.hidden = !q.every(w => t.includes(w)); if (!e.hidden) { any = true; n++; }
    }
    end();
  }
  b.hidden = !!q.length; b.textContent = setMore ? 'Hide advanced settings' : `Advanced settings (${box.querySelectorAll('.row').length})`; b.ariaExpanded = setMore; box.hidden = !q.length && !setMore; p.querySelector('.setnone').hidden = !!n;
}
function drawSettings() {
  if (!S) return;
  const p = $('#settings'), at = $('#page').scrollTop;
  const typing = document.activeElement === setFind; layOut(p, [
    el('h2', {}, 'OpenRouter'),
    key.set ? row('API key saved', 'Encrypted on this Mac and locked to its Secure Enclave. Unlocked only while a request is being sent to openrouter.ai.', el('button.btn.danger', { onclick: () => post('key', { text: '' }) }, 'Remove'))
      : row('API key', 'Checked with OpenRouter, then encrypted and locked to this Mac’s Secure Enclave.', ...keyForm()),
    key.error && el('div.err', {}, key.error),
    el('h2', {}, 'Models'), el('p', {}, 'With Automatic, the router reads your request and passes it to one of the models below. It can also hand over midway if a task turns out harder. Pick a single model in the sidebar to skip the router.'),
    adv(trialRow()),
    adv(row('Router', 'Decides who does the work. Sees your words, never page content.', pickBtn('router', S.router))),
    ...slots.flatMap(s => [adv(row(s.name, [s.about, scored(s.id, S.slots[s.id])].filter(Boolean).join('. '), pickBtn(s.id, S.slots[s.id]))), ...tips.filter(t => t.slot === s.id).map(t => row('Suggestion: ' + shortName(t.model), 'It ' + t.why + '.', el('button.btn.pri', { onclick: () => useTip(t) }, 'Use it')))]),
    adv(Object.keys(results).length ? row('Your results', 'How many tasks each model finished, their cost and time. Nothing about the tasks themselves. Encrypted on this Mac and never sent.', el('button.btn', { onclick: () => post('resultsClear') }, 'Forget')) : null),
    el('h2', {}, 'AIs on this Mac'), el('p', {}, 'With Ollama or LM Studio running, its AIs appear in the model list under This Mac. What you ask them never leaves this Mac and costs nothing.'),
    row('Use AIs on this Mac', S.localAI ? 'Answers at ' + S.localURL : '', sw('localAI', S.localAI)),
    adv(row('Find them', localMsg || 'Looks at the usual addresses on this Mac, or the one you write here.', localAt, el('button.btn', { onclick: () => { localMsg = 'Looking…'; post('localFind', { text: localAt.value }); drawSettings(); } }, 'Find'))),
    ...startRows(),
    el('h2', {}, 'Chats and voice'),
    row('Keep chats', 'Saves your chats encrypted on this Mac, without page content or anything an AI made. Off, a chat is gone when you quit. Chats kept earlier stay until you delete them.', sw('saveChats', S.saveChats)),
    row('Websites in', 'Every site is asked for this language. Where one goes by your country instead, such as LinkedIn, the browser tells it, or opens its front page in this language once. Choosing another language on a site still works. A change counts fully after a restart.', choose('siteLang', [['', 'My Mac’s first language'], ['en', 'English'], ['ar', 'Arabic'], ['fr', 'French'], ['es', 'Spanish'], ['de', 'German'], ['it', 'Italian'], ['pt', 'Portuguese'], ['tr', 'Turkish'], ['ur', 'Urdu'], ['hi', 'Hindi'], ['fa', 'Persian'], ['ru', 'Russian'], ['zh', 'Chinese'], ['ja', 'Japanese'], ['ko', 'Korean'], ['none', 'Whatever each site picks']])),
    row('Translate selected text into', '', choose('language', ['English', 'Arabic', 'French', 'Spanish', 'German', 'Italian', 'Portuguese', 'Turkish', 'Urdu', 'Hindi', 'Persian', 'Russian', 'Chinese', 'Japanese', 'Korean'].map(x => [x, x]))),
    ...Object.keys(S.noTranslate || {}).filter(k => S.noTranslate[k]).map(k => adv(row(tongueOf(k), 'Translation is not offered for this language.', el('button.btn', { onclick: () => save({ noTranslate: { [k]: false } }) }, 'Offer it again')))),
    adv(row('Dictation', 'The AI that turns your voice into text. The recording goes to it through OpenRouter when you press Done, and is not saved.', specials.transcription ? choose('voice', [['', 'Automatic'], ...specials.transcription.filter(m => m.zdr || !S.zdr).map(m => [m.id, m.name])]) : el('button.btn', { onclick: () => post('specials', { text: 'transcription' }) }, S.voice ? shortName(S.voice) : 'Automatic'))),
    el('h2', {}, 'Bars'),
    el('p', {}, 'You can also right-click a bar.'),
    row('Show downloads in a tab', 'When a download starts, a tab opens with how far it is. The Downloads button opens it at any time.', sw('loadsTab', S.loadsTab)),
    row('Downloads at once', 'The others wait for their turn.', choose('loadsAtOnce', [1, 2, 3, 4, 5, 6, 8, 10].map(n => [n, String(n)]), true)),
    row('Small sounds', 'Soft clicks when a tab closes, a download finishes, a page is pinned or something is removed for good.', sw('sounds', S.sounds)),
    row('Keep it simple', 'The tools bar starts with eight tools. Others join once you use them, and recording and torrents show up once you need them. Everything stays within reach under More, in the menus and with ⌘K.', sw('simple', S.simple)),
    row('Tabs', '', choose('tabBar', [['bottom', 'Bottom'], ['top', 'Top']])),
    row('Bookmark bar', 'Shows once you have a bookmark. Drag its handle to move it to another side.', choose('bookmarkBar', SIDES)),
    row('Tools bar', 'Drag its handle to move it. Attach, Archive and Copying join it once you have used them three times.', choose('toolsBar', SIDES), el('button.btn', { onclick: e => chooseTools(e.currentTarget.getBoundingClientRect()) }, 'Choose tools')),
    row('Icons of websites', 'Made from pages you have open, without asking anyone. Many sites show their icon only when asked for it, which is one more request to the site you are on. Kept encrypted for bookmarks and pinned sites.', choose('siteIcons', [['seen', 'From the page'], ['ask', 'Ask the site'], ['off', 'Letters only']])),
    adv(row('Names under the tools', '', sw('barLabels', S.barLabels))),
    adv(row('Look at a tab by pointing at it', 'Shows a small picture of it after half a second, made on the spot and not kept. A sleeping tab shows how it last looked. Visit once tabs are left out.', sw('previews', S.previews))),
    adv(row('Help with selected text', 'Selecting text on a page shows Explain, Translate and Ask. Nothing is sent until you press one.', sw('bubble', S.bubble))),
    row('Tips', 'One short tip when a feature first becomes useful.', el('button.btn', { onclick: () => { const all = Object.fromEntries(Object.keys(S.seen || {}).map(k => [k, false])); hintedAt = 0; save({ tips: true, toured: false, seen: all }); toast('Tips will appear again', 'good'); } }, 'Show them again'), sw('tips', S.tips)),
    el('h2', {}, 'AI permissions'),
    row('Approvals', 'Big actions are buying, sending, posting, deleting, submitting forms and passwords, and any button the browser can’t tell is harmless. Full control lets the AI do these without asking, except on bank and email sites, where it asks before every action, and in terminals, where it asks before any command that could change something.', choose('approval', [['sensitive', 'Ask before big actions'], ['all', 'Ask before every action'], ['none', 'Full control']])),
    row('Ask before sharing a site', 'The AI must get your OK for each site, and for each AI company, before content is sent. Everything sent is in the privacy ledger either way.', sw('askShare', S.askShare)),
    row('Hide personal details', 'Emails, phone numbers, ID numbers, cards and bank accounts on pages and terminals are replaced before anything is sent, and covered in screenshots. The AI can still use them without seeing them. What you write yourself is sent as written. Text inside pictures is not recognised.', sw('hidePersonal', S.hidePersonal)),
    adv(row('Ask before public lookups', 'When the AI looks something up, it reads pages out of sight and signed out, so they hold only what anyone can see. Turn this on to be asked first.', sw('askPublic', S.askPublic))),
    row('Zero data retention only', 'Use only providers that keep nothing after answering. Some models are unavailable.', sw('zdr', S.zdr)),
    adv(row('No training on your data', 'Skip providers that may store or train on requests.', sw('denyTraining', S.denyTraining))),
    row('Spending limit', 'The AI pauses and asks when one task has cost this much.', choose('taskLimit', [[.25, '$0.25 per task'], [.5, '$0.50 per task'], [1, '$1 per task'], [3, '$3 per task'], [10, '$10 per task'], [0, 'No limit']], true)),
    row('Monthly limit', 'Chat, forms and everything else stop and ask once your key has spent this much in a calendar month, here or in other apps. Going over needs your OK.', choose('monthLimit', [[0, 'No limit'], [5, '$5 a month'], [10, '$10 a month'], [20, '$20 a month'], [50, '$50 a month'], [100, '$100 a month'], ...([0, 5, 10, 20, 50, 100].includes(S.monthLimit) ? [] : [[S.monthLimit, '$' + S.monthLimit + ' a month']])], true)),
    el('h2', {}, 'Browsing privacy'),
    row('Remove cookies after leaving a site', 'Except where you stay signed in, cookies and site data are only kept in memory. The short wait lets sign-ins that pass through another site finish.', choose('cookieMinutes', [[1, 'After 1 minute'], [5, 'After 5 minutes'], [15, 'After 15 minutes'], [60, 'After 1 hour']], true)),
    row('Stay signed in', 'After you sign in to a site, it still knows you the next time you open the browser. Its cookies and storage are kept encrypted on this Mac. A box tells you each time and lets you say no. Banks and payment services are kept only if you say yes.', choose('stayIn', [['', 'Everywhere I sign in'], ['ask', 'Ask me each time'], ['off', 'Only where I choose']])),
    ...(book.stay || []).map(s => row(s, 'What this site saves, such as your sign-in, is kept encrypted on this Mac.', el('button.btn', { onclick: () => post('unstay', { text: s }) }, 'Stop'))),
    adv(row('Put unused tabs to sleep', 'Closes the page of a tab nobody has looked at for a while, which frees memory. The tab stays, with its history and sign-in, and loads again when you open it. Pages that play something, or that you typed into, stay awake.', choose('sleepMinutes', [[0, 'Never'], [15, 'After 15 minutes'], [30, 'After 30 minutes'], [60, 'After 1 hour'], [240, 'After 4 hours']], true))),
    adv(row('Allow copying and right-click everywhere', 'Undoes what sites do to stop you from selecting, copying or right-clicking. Apps with a menu of their own, such as maps and documents, lose it. For one site, use View, Allow Copying.', sw('freeCopy', S.freeCopy))),
    row('Skip sponsors in YouTube videos', 'Jumps over sponsors, introductions and “like and subscribe”, as marked by the SponsorBlock community. Asks sponsor.ajay.app with four letters that hundreds of videos share, so it does not learn which one you watch. Listed in the ledger.', sw('skipSponsors', S.skipSponsors)),
    adv(row('Load links ahead', 'Fetches a page when you point at its link, so that it opens at once. Only within the same site, which then also learns of links you pointed at but did not open.', sw('preload', S.preload))),
    row('Reopen tabs after quitting', 'Keeps the addresses and titles of open tabs, encrypted. Visit once tabs are never kept. Turning this off deletes the list.', sw('reopenTabs', S.reopenTabs)),
    el('h2', {}, 'Dangerous and fake sites'), el('p', {}, 'Addresses are compared with these lists on this Mac. Nobody is asked about where you go.'),
    ...shield.lists.map(l => adv(row(l.name, [l.about, l.error ? 'Last update failed: ' + l.error + '.' : l.on && l.count ? `${l.count.toLocaleString()} addresses, from ${new Date(l.time).toLocaleDateString()}.` : l.on ? shield.busy ? 'Downloading…' : 'Not downloaded yet.' : ''].filter(Boolean).join(' '), sw2('lists', l.id, l.on)))),
    adv(row('Update the lists every day', 'Downloads them from GitHub and jsDelivr, which see your IP address and nothing else. Each download is in the ledger. The lists are not signed by their makers, so the browser checks that they are complete and never lets them block well-known sites.', el('button.btn', { disabled: shield.busy, onclick: () => post('listsNow') }, shield.busy ? 'Updating…' : 'Update now'), sw('listUpdates', S.listUpdates))),
    row('Mistyped and fake addresses', 'Asks when an address is a letter away from a well-known one or from your bookmarks, when it imitates one, when a link leads to an unknown “bank”, and before you type a password on a site that is new to you. Also hides fake virus warnings.', sw('mistypes', S.mistypes)),
    adv(row('Show where short links go', 'Asks bit.ly and the like for the destination, without cookies, and shows it before opening. Sites you know open directly.', sw('shortLinks', S.shortLinks))),
    adv(row('Protect devices at home', 'Keeps websites from reaching your router, printer and other devices, or programs on this Mac.', sw('homeShield', S.homeShield))),
    adv(row('Your own block list', 'One address on each line, or a hosts file. Encrypted on this Mac.', el('div.stack', {}, ownBox), el('div.stack', {}, el('button.btn', { onclick: () => post('ownList', { text: ownBox.value }) }, 'Save list'), el('button.btn', { onclick: () => ownFile.click() }, 'Add a file'), ownFile))),
    ...shield.allowed.map(h => adv(row(h, 'You always allow this site.', el('button.btn', { onclick: () => post('disallow', { text: h }) }, 'Stop')))),
    el('h2', {}, 'Ads, trackers and bookmarks'),
    row('Block ads', 'Stops ads before they load and closes the gaps they leave. If a site does not work, turn it off there with the shield in the address bar.', sw('blockAds', S.blockAds)),
    ...shield.ads.map(h => adv(row(h, 'Ads are allowed here.', el('button.btn', { onclick: () => post('siteAds', { text: h }) }, 'Block again')))),
    (shield.gone || []).length > 1 && row('Removed by you', `${goneAll()} things on ${shield.gone.length} sites. Right-click something on a page and choose Remove This for Good.`),
    ...(shield.gone || []).map(([h, n]) => row(h, `You removed ${n === 1 ? 'one thing' : n + ' things'} here.`, el('button.btn', { onclick: () => post('goneAll', { text: h }) }, 'Show again'))),
    row('Block cookie banners', 'Hides the questions about cookies. Banners of well-known makers are answered too, always with no. If a page seems stuck, its banner may be waiting; turn this off there with the shield.', sw('hideBanners', S.hideBanners)),
    ...shield.banners.map(h => adv(row(h, 'Cookie banners are shown here.', el('button.btn', { onclick: () => post('siteBanners', { text: h }) }, 'Hide again')))),
    row('Block trackers', 'Blocks about 12,000 known trackers, and all third-party cookies. Trackers on no list can still get through. Applies to new tabs.', sw('blockTrackers', S.blockTrackers)),
    row('Disguise this Mac', 'Sites can recognize a computer by how it draws pictures and makes sound. This adds noise to both, different for each site and session, and hides the size of your screen. Photo editors on the web may need it off; use the shield in the address bar.', sw('disguise', S.disguise)),
    ...shield.plain.map(h => adv(row(h, 'Sees this Mac without the disguise.', el('button.btn', { onclick: () => post('sitePlain', { text: h }) }, 'Disguise again')))),
    adv(row('Fraudulent site warnings', 'Checks addresses against a list, which sends partial, hashed addresses to a safe-browsing service. Off means nothing is sent. Applies to new tabs.', sw('fraudWarnings', S.fraudWarnings))),
    adv(row('Bookmark websites I visit twice', 'To notice a second visit, the browser keeps an encrypted list of site names you visited once, for up to 90 days. Turning this off deletes that list.', sw('autoBookmarks', S.autoBookmarks))),
    ...book.never.map(s => adv(row(s, 'Never saved automatically', el('button.btn', { onclick: () => post('always', { text: s }) }, 'Allow again')))),
    adv(row('Import bookmarks', imported || 'From another browser on this Mac, with its folders. Only its bookmarks are read, once, and nothing leaves this Mac. Ones you already have are skipped.', found ? el('div.stack', {}, ...found.map(b => el('button.btn', { onclick: () => { imported = 'Reading the bookmarks of ' + b.name; post('import', { text: b.id }); drawSettings(); } }, 'From ' + b.name)), el('button.btn', { onclick: () => imFile.click() }, 'From a file'), imFile) : el('button.btn.pri', { onclick: () => post('importList') }, 'Import'))),
    adv(row('Export bookmarks', 'A standard file that Safari, Chrome, Firefox, Opera and others can import. It is not encrypted.', el('button.btn', { disabled: !book.items.length, onclick: () => post('export') }, 'Export'))),
    adv(row('Delete all bookmarks', `${book.items.length} saved, encrypted on this Mac.`, el('button.btn.danger', { onclick: wipe }, 'Delete'))),
    Object.keys(memoSites).length > 0 && row('Notes beside pages', (n => `${n === 1 ? 'One note' : n + ' notes'} on ${Object.keys(memoSites).length === 1 ? 'one site' : Object.keys(memoSites).length + ' sites'}, encrypted on this Mac. Find them with ⌘K.`)(Object.values(memoSites).reduce((a, m) => a + m.list.length, 0)), el('button.btn.danger', { onclick: wipeMemos }, 'Delete')),
    ...homeRow(),
    row('Search engine', '', choose('search', [['duckduckgo', 'DuckDuckGo'], ['brave', 'Brave Search'], ['startpage', 'Startpage'], ['kagi', 'Kagi'], ['google', 'Google'], ['bing', 'Bing']])),
    row('Erase everything', 'Closes all tabs and forgets cookies, every chat, the ledger, sites visited once, what the start page learned and every kept sign-in. A recording is stopped and its file saved. Bookmarks, notes and settings stay.', el('button.btn.danger', { onclick: erase }, 'Erase now')),
    el('h2', {}, 'Move to another Mac'), el('p', {}, 'A backup holds your bookmarks, notes, settings, start page and saved computers, encrypted with a password you choose. It never holds your API key, sign-ins, tabs or chats. Without the password nobody can open it, not even you.'),
    adv(row('Save a backup', 'At least 10 characters.', el('div.stack', {}, bkPw, bkPw2), el('button.btn', { onclick: () => { if (bkPw.value !== bkPw2.value) return toast('The two passwords are not the same', 'need key'); if ([...bkPw.value].length < 10) return toast('Use a password of at least 10 characters', 'need key'); post('backup', { text: bkPw.value }); bkPw.value = bkPw2.value = ''; } }, 'Save backup'))),
    adv(row('Restore a backup', 'Adds its bookmarks and start page to yours and replaces your settings.', bkIn, el('button.btn', { onclick: () => bkIn.value ? bkFile.click() : toast('Write the password of the backup first', 'need key') }, 'Choose file'), bkFile)),
    el('h2', {}, 'About'),
    row('Tour', 'The main features in six short steps.', el('button.btn', { onclick: () => show('tour') }, 'Show')),
    row('Kuwait Cocktail ' + version, upd || 'Checking asks GitHub for the newest version number.', upd && newVer ? el('button.btn.pri', { onclick: getUpdate }, 'Update') : el('button.btn', { onclick: askUpdate }, 'Check for updates')),
    kept ? row('Go back to version ' + kept, 'The version you used before the last update is kept on this Mac. This swaps the two and restarts the browser. You can swap again at any time.', el('button.btn', { onclick: () => post('goBack') }, 'Go back')) : null,
    adv(row('Report a problem', 'Puts together the version, the settings you changed and recent errors, without addresses, names or chats. You read it first, and nothing is sent unless you send it.', report == null ? el('button.btn', { onclick: () => post('report') }, 'Make a report') : el('div.stack', {}, reportBox, el('div.acts', {}, el('button.btn.pri', { onclick: () => copyText(reportBox.value) }, 'Copy'), el('button.btn', { title: 'Opens the public page for reports, empty. Paste the report there yourself', onclick: () => { copyText(reportBox.value); post('open', { text: 'https://github.com/jamalxcode/kuwaitcocktail/issues/new' }); } }, 'Copy and open GitHub'), el('button.btn', { onclick: () => { report = null; drawSettings(); } }, 'Discard'))))),
    adv(row('Look for updates every day', 'Once a day, asks GitHub for the newest version number, and lights up the update button if there is one. Listed in the ledger.', sw('autoUpdate', S.autoUpdate)))].filter(Boolean)); if (typing) setFind.focus();
  $('#page').scrollTop = at;
}
// Kept outside the page so that redrawing it does not lose what is being typed.
const field1 = (label, type = 'password') => el('input', { type, placeholder: label, ariaLabel: label, autocomplete: 'off', spellcheck: false });
const bkPw = field1('Password'), bkPw2 = field1('Same password again'), bkIn = field1('Password of the backup'), localAt = field1('127.0.0.1:11434', 'text'); let localMsg = '';
const bkFile = el('input', { type: 'file', hidden: true, onchange: async () => { const f = bkFile.files[0]; bkFile.value = ''; if (!f) return; if (f.size > 64 << 20) return toast('This is not a backup', 'bad'); post('restore', { text: bkIn.value, value: await f.text() }); bkIn.value = ''; } });
let shield = { lists: [], allowed: [], ads: [], banners: [], plain: [], own: '', busy: false };
const sw2 = (name, k, on) => el('input.sw', { type: 'checkbox', checked: on, ariaLabel: k, onchange: e => save({ [name]: { [k]: e.target.checked } }) });
const ownBox = el('textarea', { rows: 4, cols: 26, spellcheck: false, ariaLabel: 'Your own block list', placeholder: 'example.com' });
const ownFile = el('input', { type: 'file', hidden: true, onchange: async () => { const f = ownFile.files[0]; ownFile.value = ''; if (!f) return; if (f.size > 20 << 20) return toast('This file is too large', 'bad'); ownBox.value = (ownBox.value.trim() + '\n' + await f.text()).trim() + '\n'; post('ownList', { text: ownBox.value }); } });
let found = null, imported = '';
const imFile = el('input', { type: 'file', accept: '.html,.htm,.plist,.json', hidden: true, onchange: () => { const f = imFile.files[0]; imFile.value = ''; if (!f) return; if (f.size > 64 << 20) return toast('This is not a bookmarks file', 'bad'); const r = new FileReader(); r.onload = () => post('import', { value: r.result }); r.readAsDataURL(f); } });
const askUpdate = () => { job('upd', { tool: 'upd', say: 'Asking GitHub for the newest version…', sign: true }); post('update'); };
const getUpdate = () => post('updateGet');
$('#upd').onclick = () => newVer ? getUpdate() : askUpdate();
let version = '', upd = '', newVer = false, eraseArmed = 0, wipeArmed = 0;
const goneAll = () => (shield.gone || []).reduce((a, [, n]) => a + n, 0); // how much the user removed for good
function wipe() { if (Date.now() - wipeArmed < 4000) { wipeArmed = 0; post('bookDelete'); } else { wipeArmed = Date.now(); toast('Press again to delete every bookmark and reminder', 'need trash'); } }
let memoArmed = 0;
function wipeMemos() { if (Date.now() - memoArmed < 4000) { memoArmed = 0; post('memosDelete'); } else { memoArmed = Date.now(); toast('Press again to delete every note', 'need trash'); } }
function erase() { if (Date.now() - eraseArmed < 4000) { eraseArmed = 0; post('erase'); } else { eraseArmed = Date.now(); toast('Press again to close all tabs and erase this session', 'need trash'); } }
const folds = new Set(), when2 = t => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
function drawLedger() {
  const p = $('#ledger'), tot = ledger.reduce((a, e) => a + e.bytes, 0), cost = ledger.reduce((a, e) => a + e.cost, 0);
  const open = new Set([...p.querySelectorAll('details[data-id][open]')].map(d => +d.dataset.id)), bodies = new Map([...p.querySelectorAll('details[data-id]')].map(d => [+d.dataset.id, d.querySelector('pre').textContent]));
  p.replaceChildren(
    el('header', {}, el('h1', {}, 'Privacy ledger'), el('button.btn', { onclick: () => show('ledger') }, 'Done')),
    el('p', {}, `Every request the browser itself has sent this session: ${ledger.length} requests, ${kb(tot)}${cost ? ', ' + usd(cost) : ''}. Open one to read exactly what was sent. Kept in memory only. Websites you visit make their own requests; the shield in the address bar shows those.`),
    ...(() => { const ent = e => {
      const pre = el('pre', {}, bodies.get(e.id) || '');
      const d = el('details.ent', { open: open.has(e.id), 'data-id': e.id }, el('summary', {}, el('span', {}, when2(e.time)),
        el('span', {}, e.purpose + (e.model ? ' · ' + e.model : ''), el('small', {}, `to ${e.host}` + (e.sites.length ? `, with content from ${e.sites.join(', ')}` : ', no site content') + (e.status !== 'ok' ? ` · ${e.status}` : ''))),
        el('span.r', {}, e.bytes ? kb(e.bytes) : '–'), el('span.r', {}, usd(e.cost) || '–')), pre);
      d.ontoggle = () => { if (d.open && !pre.textContent) post('ledgerBody', { id: e.id }); };
      return d;
    };
    // Checks that send nothing of the user's would bury the rest, so those of a kind share a line.
    const dull = e => !e.model && !e.sites.length && !e.cost && e.status === 'ok', kin = Map.groupBy(ledger.toReversed().filter(dull), e => e.purpose + '|' + e.host), many = [...kin].filter(([, l]) => l.length > 1), in2 = new Set(many.flatMap(([, l]) => l)), rest = ledger.toReversed().filter(e => !in2.has(e));
    const line = ([k, l]) => { const d = el('details.ent.many', { open: folds.has(k), 'data-k': k }, el('summary', {}, el('span', {}, when2(l[0].time)), el('span', {}, `${l[0].purpose} · ${l.length} times`, el('small', {}, `to ${l[0].host}, no site content. Open to see each`)), el('span.r', {}, l.some(e => e.bytes) ? kb(l.reduce((a, e) => a + e.bytes, 0)) : '–'), el('span.r', {}, '–')), el('div.ins')), put = () => { const b = d.querySelector('.ins'); if (d.open && !b.firstChild) b.replaceChildren(...l.map(ent)); }; put(); d.ontoggle = e => { if (e.target !== d) return; folds[d.open ? 'add' : 'delete'](k); put(); }; return d; };
    return [rest.length && el('h2', {}, 'What was sent'), ...rest.map(ent), many.length && el('h2', {}, 'Routine checks'), ...many.map(line)].filter(Boolean); })());
  if (!find.hidden) findHere(0);
}

