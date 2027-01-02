// ---- notes beside the page. They belong to the site. They are drawn here and not in the
// page, so the site cannot read them
const MEMO = 222, PAPERS = ['sun', 'rose', 'sky', 'leaf'], unsaved = new Map();
let memoSites = {}, memoWant = '', drafts = []; // drafts have no words yet; memoWant is the site whose strip was opened without notes
const siteOf = t => !t || t.term || t.err || !t.url ? '' : t.site || '', memoSite = () => panel ? '' : siteOf(cur());
const memosOf = s => { const l = memoSites[s]?.list || []; return [...l, ...drafts.filter(d => d.site === s && !l.some(n => n.id === d.id))]; };
const memosOpen = s => !!s && (memoWant === s || memosOf(s).length > 0 && !memoSites[s]?.shut);
// Among several pages the strip stays for all of them, so that they do not jump.
const memoRoom = split => !panel && (split ? panes.some(p => memosOpen(siteOf(tabs.find(t => t.id === p.tab)))) : memosOpen(memoSite()));
const keepFocus = e => e.preventDefault(); // pressing a button leaves the note being written in hand
function saveMemo(n, site, text, now) {
  const was = unsaved.get(n.id); if (was) clearTimeout(was);
  const go = () => { unsaved.delete(n.id); post('memoSet', { id: n.id, text, value: { site, home: cur().site === site ? cur().url : '', color: n.color } }); };
  if (now) go(); else unsaved.set(n.id, setTimeout(go, 350));
}
function dropMemo(n, site, words) {
  clearTimeout(unsaved.get(n.id)); unsaved.delete(n.id); drafts = drafts.filter(d => d.id !== n.id); if (!memosOf(site).some(o => o.id !== n.id)) memoWant = '';
  if (!(memoSites[site]?.list || []).some(o => o.id === n.id)) return layout();
  saveMemo(n, site, '', true); if (words.trim()) toast('Note removed', 'good trash', 'Undo', () => saveMemo(n, site, words, true));
}
function addMemo() {
  const site = memoSite(); if (!site) return; let d = drafts.find(d => d.site === site && !memoSites[site]?.list.some(n => n.id === d.id));
  if (!d) drafts.push(d = { id: Date.now(), site, text: '', color: memosOf(site).at(-1)?.color || 'sun' });
  memoWant = site; if (memoSites[site]?.shut) shutMemos(false); layout(); raw('focus'); setTimeout(() => $(`#memos [data-id="${d.id}"] textarea`)?.focus(), 60);
}
function shutMemos(on) { const site = memoSite(); if (on) { memoWant = ''; drafts = []; } if (memoSites[site]) { memoSites[site].shut = on; post('memoShut', { on, value: { site } }); } layout(); }
function toggleMemos() {
  const site = memoSite(); if (!site) return toast('Open a web page first', 'need globe');
  if (memosOpen(site)) return shutMemos(true); if (!memosOf(site).length) return addMemo();
  memoWant = site; shutMemos(false); if ($('#memos').hidden) toast('Make the window wider to see your notes', 'need memo');
}
const fitMemo = a => { a.style.height = '0'; a.style.height = Math.max(58, a.scrollHeight) + 'px'; };
function memoCard(n, site) {
  let words = n.text; const a = el('textarea', { value: n.text, placeholder: 'Write a note', ariaLabel: `Note on ${site}`, dir: 'auto', spellcheck: false, maxLength: 20000 });
  a.oninput = () => { fitMemo(a); if (a.value.trim()) saveMemo(n, site, words = a.value); else { clearTimeout(unsaved.get(n.id)); unsaved.delete(n.id); } };
  a.onblur = () => { if (!a.value.trim()) dropMemo(n, site, words); else if (unsaved.has(n.id)) saveMemo(n, site, a.value, true); };
  a.onkeydown = e => { if (e.key === 'Escape') { a.blur(); post('nav', { text: 'focus' }); } };
  const paint = c => () => { n.color = c; card.className = 'memo p-' + c; if (a.value.trim()) saveMemo(n, site, a.value, true); };
  const card = el('div.memo.p-' + (PAPERS.includes(n.color) ? n.color : 'sun'), { 'data-id': n.id }, a, el('div.foot', {}, ...PAPERS.map(c => el('button.p-' + c, { title: 'Paper colour', ariaLabel: 'Paper colour: ' + c, onpointerdown: keepFocus, onmousedown: keepFocus, onclick: paint(c) })), el('i'),
    el('button.bin', { title: 'Remove this note', ariaLabel: 'Remove this note', onpointerdown: keepFocus, onmousedown: keepFocus, onclick: () => dropMemo(n, site, words) }, icon('trash'))));
  return card;
}
// Called by layout, with the place of the strip or null.
function drawMemos(at) {
  const box = $('#memos'), site = memoSite(), b = $('#tools [data-tool=memo]'), count = memosOf(site).filter(n => n.text).length, list = box.querySelector('.list');
  if (b) { b.dataset.n = count || ''; b.classList.toggle('lit', !!at && memosOpen(site)); }
  drafts = drafts.filter(d => d.site === site && !memoSites[site]?.list.some(n => n.id === d.id)); if (memoWant && memoWant !== site) memoWant = '';
  box.hidden = !at; if (!at) { list.replaceChildren(); return; }
  Object.assign(box.style, at); const name = box.querySelector('header span'); name.textContent = site || 'Notes'; box.querySelector('.none').hidden = !!memosOf(site).length; box.querySelector('[data-add]').disabled = !site;
  const have = new Map([...list.children].map(c => [c.dataset.id, c])), want = memosOf(site);
  for (const [id, c] of have) if (!want.some(n => String(n.id) === id)) c.remove();
  want.forEach((n, i) => {
    let c = have.get(String(n.id)); if (!c) c = memoCard({ ...n }, site);
    if (list.children[i] !== c) list.insertBefore(c, list.children[i] || null);
    const a = c.querySelector('textarea'); if (have.size && a !== document.activeElement && !unsaved.has(n.id) && a.value !== n.text) { const fresh = memoCard({ ...n }, site); c.replaceWith(fresh); fitMemo(fresh.querySelector('textarea')); } // changed in another window
    else if (!a.style.height) fitMemo(a);
  });
}
$('#memos [data-add]').onpointerdown = keepFocus; $('#memos [data-add]').onclick = addMemo; $('#memos [data-shut]').onclick = () => shutMemos(true);
