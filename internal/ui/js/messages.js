// ---- messages from Go
window.kc = {
  tabs(d) { const sw = d.active !== active; if (bubFor === 'peek' && !d.tabs.some(t => t.id === peekAt)) unpeek(); setTimeout(() => $('#form').page?.draw()); tabs = d.tabs; seenJobs(); if (sw) lookedAt(d.active); panes = d.panes || []; bigOn = !!d.big; edges = d.edges || []; winsOpen = d.windows || 1; active = d.active; mark = d.mark; if (sw) { closeMenu(); closeSug(); $('#site').hidden = $('#find').hidden = $('#caution').hidden = true; } draw(); if (cur().url && cur().url !== movedTo) { movedTo = cur().url; moves++; if (bubFor === 'sel' || bubFor === 'hint') hush(); } for (const k of [...turned.keys()]) { const t = tabs.find(t => t.id === k); if (!t || turned.get(k).done && !t.lang) turned.delete(k); } if (sw || !cur().lang && $('#turn').querySelector('.ttl')?.textContent.startsWith('Translated')) drawTurn(); if (sw && cur().term && !busy && !panel) setTimeout(() => T.get(active)?.x.focus(), 60); },
  quote: drawQuote,
  used,
  icons(d) { if (!d) pics = {}; else Object.assign(pics, d); drawTabs(); drawMarks(); drawStart(); },
  bubble(r) {
    if (!r.w || panel) return hush('sel'); const p = $('#page').getBoundingClientRect(), b = (t, what, about) => el('button', { title: about, onclick: () => { hush('sel'); post('selection', { text: what }); } }, t);
    light('sel', new DOMRect(p.left + r.x * p.width, p.top + r.y * p.height, r.w * p.width, r.h * p.height), [b('Explain', 'explain', 'Sends the selected text to the assistant (⌃⌘E)'), b('Translate', 'translate', 'Sends the selected text to the assistant (⌃⌘T)'), b('Ask…', 'ask', 'Write your own question about it (⌃⌘A)'),
      el('button.x', { title: 'Close', ariaLabel: 'Close', onclick: () => { hush('sel'); toast('Show this when you select text?', '', 'Turn it off', () => { save({ bubble: false }); toast('Off. Settings can turn it on again', 'good'); }); } }, icon('x'))]);
  },
  peeked(d) { const s = bubFor === 'peek' && peekAt === d.tab && $('#bub .shot'); if (s) { s.style.backgroundImage = `url(data:image/jpeg;base64,${d.image})`; s.replaceChildren(); } },
  undo(d) { toast(d.text, 'good undo', d.cmd === 'reopenMany' && !d.id ? '' : 'Undo', () => post(d.cmd, { id: d.id || 0 })); },
  translate(d) { turned.set(d.tab, d); turnJob(d.tab); if (d.tab === active) drawTurn(); },
  kept(v) { kept = v; if (panel === 'settings') drawSettings(); },
  report(t) { report = reportBox.value = t; if (panel === 'settings') drawSettings(); },
  trials(d) { trial = { ...d, got: {} }; if (panel === 'settings') drawSettings(); },
  trial(d) { if (trial) { trial.got[d.model] = d; if (panel === 'settings') drawSettings(); } },
  trialEnd(n) { if (trial) { trial.on = false; trial.spent = n; if (panel === 'settings') drawSettings(); } },
  browsers(l) { found = l; if (panel === 'settings') drawSettings(); },
  imported(t) { imported = t; if (panel === 'settings') drawSettings(); else toast(t, 'good'); },
  mic: drawMic,
  cleared() { clearChat(); },
  replay(l) { clearChat(); for (const e of l) kc.agent(e); log.scrollTop = log.scrollHeight; },
  chats(l) { past = l || []; if (!$('#past').hidden) drawPast(); },
  pageText(d) { if (pageAsk?.id === d.id) pageAsk.done(d); },
  estimate(d) { const e = $('#est'); if (e && d.id === estId) e.textContent = 'Cost: ' + d.text.replace(/^About/, 'about'); },
  local(d) { localMsg = d.error || `Found ${d.found} ${d.found === 1 ? 'AI' : 'AIs'}. Choose one in the model list, under This Mac.`; models = null; if (panel === 'settings') drawSettings(); else toast(localMsg, d.error ? 'bad' : 'good chip'); },
  start(d) { begun = d; drawStart(); }, brief(d) { briefed = d; drawStart(); }, askHome: () => typeHome(),
  settings(d) { const first = !S; const had = S?.localAI; S = d.s; slots = d.slots; version = d.version; if (first) width = S.sidebarWidth; if (had !== undefined && had !== S.localAI) models = null; if (!$('#past').hidden) drawPast(); $('#appr').value = S.approval; drawModel(); if (panel === 'settings') drawSettings(); draw(); },
  book(d) { book = d; drawFavs(); drawStart(); drawMarks(); if (panel === 'settings') drawSettings(); },
  term(d) {
    if (d.gone) { const t = T.get(d.tab); if (t) { t.x.dispose(); t.box.remove(); T.delete(d.tab); } shutTerms.add(d.tab); return; }
    if (shutTerms.has(d.tab)) return; // output that was still on its way
    const t = termOf(d.tab);
    if (d.data) { const u = b64(d.data); t.x.write(u, () => post('termAck', { tab: d.tab, id: u.length })); }
    else if (d.again) t.x.reset(); else if (d.end) t.x.write('\r\n\x1b[2mEnded. Press Return to start again, or close this tab.\x1b[0m\r\n');
    if (!t.open) layout();
  },
  termReady() { },
  termStyle(d) { loadLook(d || {}).catch(() => { look.ready = true; fitTerm(); }); },
  termRead(d) { const t = T.get(d.tab), say = s => post('termText', { id: d.id, text: s }); if (!t) say(''); else t.x.write('', () => say(termText(t, d.what))); },
  computers(d) { computers = d.list || []; if (panel === 'remote') drawRemote(); },
  nearby(d) { near = d; if (panel === 'remote') drawRemote(); },
  homepage(u) { homepage = u; $('#webb').title = 'My website' + (u ? ': ' + u : '') + ' (⌃⌘H). Right-click to change it'; if (panel === 'settings') drawSettings(); },
  results(d) { results = d.results || {}; tips = d.tips || []; if (panel === 'settings') drawSettings(); },
  tip(t) {
    const c = el('div.card.tip', {}, el('b', {}, `${shortName(t.model)} may suit you better for ${slots.find(s => s.id === t.slot)?.name || t.slot}`), el('p', {}, `It ${t.why}.`), el('div.acts', {}, el('button.btn.pri', { onclick: () => { useTip(t); c.remove(); } }, 'Use it'), el('button.btn', { onclick: () => c.remove() }, 'Not now')));
    add(c);
  },
  money(d) { money = { ...d, at: ledger.reduce((a, e) => a + e.cost, 0) }; drawSent(); },
  install(d) {
    job('inst', d.percent != null && !d.error ? { tool: 'upd', n: d.percent } : null);
    const t = $('#inst'), [go, later] = t.querySelectorAll('button'), pct = d.percent != null; t.hidden = false;
    t.querySelector('span').textContent = d.error ? 'Could not update: ' + d.error : d.ready ? `Version ${d.version} is ready. Restarting takes a few seconds${S?.reopenTabs ? '' : ' and closes your tabs'}.` : `Downloading version ${d.version}… ${d.percent}%`;
    go.hidden = pct; go.textContent = d.error ? 'Open download page' : 'Restart now'; later.textContent = d.error ? 'Close' : pct ? 'Hide' : 'Later';
    go.onclick = () => { if (d.error) { t.hidden = true; layout(); post('open', { text: 'https://github.com/jamalxcode/kuwaitcocktail/releases/latest' }); } else { go.hidden = later.hidden = true; t.querySelector('span').textContent = 'Installing…'; post('updateInstall'); } };
    later.hidden = false; later.onclick = () => { t.hidden = true; layout(); }; layout();
  },
  update(d) {
    job('upd');
    if (!d.error) newVer = d.newer; // a failed check does not put the light out
    if (!d.quiet || d.newer) upd = d.error ? 'Could not check: ' + d.error : d.newer ? `Version ${d.latest} is available.` : 'You have the newest version.';
    const b = $('#upd'); b.classList.toggle('new', newVer); if (!d.error) b.title = b.ariaLabel = newVer ? `Version ${d.latest} is available. Click to update` : 'Check for updates';
    if (!d.quiet && newVer && !d.error) getUpdate(); // they asked, so get it
    if (panel === 'settings') drawSettings(); else if (!d.quiet) toast(upd, d.error ? 'bad' : 'good update', d.error && 'Try again', () => $('#upd').click());
  },
  due(d) { due = d; $('#due').hidden = !d; if (d) $('#due .ttl').textContent = `You asked to see “${d.title}” again`; closeMenu(); layout(); },
  key(d) { job('key'); const was = key.set; key = d; drawSent(); if (d.set && !was) toast('Key saved. You’re ready to go.', 'good key'); drawEmpty(); if (panel === 'settings') drawSettings(); else if (d.error && $('#empty').hidden) toast(d.error, 'bad'); },
  models(d) { models = d.error ? null : d.models; modelErr = d.error; drawModels(); drawModel(); if (panel === 'settings') drawSettings(); },
  specials(d) { if (making?.kind === d.kind || waiting?.kind === d.kind) job('ais'); if (d.error) specErr[d.kind] = d.error; else { specials[d.kind] = d.models; bests[d.kind] = d.best; } if (making?.kind === d.kind) { const m = making; making = null; if (d.error) { toast(d.error, 'bad'); chat(m.said); } else m.open(); } if (waiting?.kind === d.kind) { const a = waiting; waiting = null; if (d.error) toast(d.error, 'bad'); else switchAI(a); } if (pickKind === d.kind) drawModels(); if (d.kind === 'transcription' && panel === 'settings') drawSettings(); },
  making(d) { const x = made.get(d.id); if (x) x.step = d.step; },
  made: showMade,
  ledger(l) { ledger = l || []; drawSent(); if (panel === 'ledger') drawLedger(); },
  ledgerBody(d) { let t = d.body; try { t = JSON.stringify(JSON.parse(t), (k, v) => typeof v === 'string' && v.startsWith('data:image') ? `[screenshot, ${kb(v.length)}]` : v, 2).replace(/\\n/g, '\n'); } catch { } const p = document.querySelector(`details[data-id="${d.id}"] pre`); if (p) p.textContent = t || 'No longer kept. Only the 40 most recent are.'; if (!find.hidden) findHere(0); },
  ledgerFound(d) { if (d.text !== hitFor) return; inBodies = new Set(d.ids); markBodies(); if (!hits.length && d.ids.length) find.querySelector('span').textContent = `In ${d.ids.length} sent`; },
  site(d) {
    const th = Object.entries(d.third).sort((a, b) => b[1] - a[1]);
    $('#site dl').replaceChildren(el('dt', {}, 'This site'), el('dd', {}, d.site), el('dt', {}, 'Also contacted'), el('dd', {}, th.length ? th.map(([h, n]) => `${h} (${n})`).join(', ') : 'No other sites'),
      el('dt', {}, 'Data in memory'), el('dd', {}, d.stored.length ? `${d.stored.join(', ')}. ${d.stay ? 'Kept encrypted after you quit.' : `Removed ${d.minutes} min after you leave, or when the tab closes.`}` : 'None'));
    const here = (on, name, cmd) => [el('dt', {}, name), el('dd', {}, on ? 'On ' : 'Off ', el('button.btn', { onclick: () => { $('#site').hidden = true; layout(); post(cmd); } }, on ? 'Turn off for this site' : 'Turn on'))];
    $('#site dl').append(...(S.blockAds ? here(!d.ads, 'Ad blocker', 'siteAds') : []), ...(S.hideBanners ? here(!d.banners, 'Cookie banners', 'siteBanners') : []), ...(S.disguise ? here(!d.plain, 'Disguise this Mac', 'sitePlain') : []));
    if (d.stored.length && !d.stay && /^https?:/.test(cur().url) && !cur().once) $('#site dl').append(el('dt', {}, 'When you quit'), el('dd', {}, 'Forgotten ', el('button.btn', { onclick: () => { $('#site').hidden = true; layout(); post('stay'); toast(`What ${d.site} saves is kept encrypted on this Mac`, 'good key', 'Undo', () => post('unstay', { text: d.site })); } }, 'Keep what it saves')));
    if (d.gone) $('#site dl').append(el('dt', {}, 'Removed by you'), el('dd', {}, `${d.gone} here, ${goneAll()} in all `, el('button.btn', { onclick: () => { $('#site').hidden = true; layout(); post('goneAll', { text: d.site }); } }, 'Show again')));
    $('#site').hidden = false; layout();
  },
  download(d) {
    const was = loads.get(d.id)?.state; loads.set(d.id, d); clockLoad(d); if (was === 'going' && ended(d) && !inLoads()) fresh++; const n = [...loads.values()].filter(x => x.state === 'going').length, b = $('#loadb'); b.querySelector('i:not(.ring)')?.remove(); if (n) b.append(el('i', {}, n));
    if (was !== d.state) { if (d.state === 'going') toast('Downloading ' + d.name, 'wait load'); else if (d.state === 'failed') toast(`Download failed: ${d.error}`, 'bad load', 'See downloads', () => show('loads')); else if (d.state !== 'stopped') toast((d.state === 'saved' ? 'Saved ' : 'Downloaded ') + d.name, 'good load'); }
    if (inLoads()) drawLoads(); markLoads();
  },
  work(d) { job(d.key, d.end ? null : d, d.end); },
  notice(d) { toast(d.text, d.look, d.label, () => { for (const x of d.do) post(x.cmd, x); }, d.count); },
  typing(on) { pageKeys = on; showKeys(); },
  memos(d) { memoSites = d.sites || {}; layout(); if (panel === 'settings' && !$('#settings').contains(document.activeElement?.closest('input,textarea'))) drawSettings(); },
  shield(d) { const was = shield.own; shield = d; if (!ownBox.value.trim() || ownBox.value === was) ownBox.value = d.own; if (panel === 'settings') drawSettings(); },
  media: drawMedia,
  floating(on) { const b = $('#floatb'); b.classList.toggle('on', on); b.title = on ? 'Put the video back in its page (⌥⌘P)' : 'Float the video over other windows (⌥⌘P)'; },
  torrent(d) { used('torrent'); const t = $('#torr'); t.querySelector('span').replaceChildren(el('b', { dir: 'auto' }, d.name), `${[' ', d.size ? kb(d.size) : '', d.files > 1 ? d.files + ' files' : ''].filter(x => x.trim()).map((x, i) => (i ? ', ' : ' ') + x).join('')}. Torrents come from other people’s computers. Everyone sharing this one can see your IP address, and parts you have are passed on until it is complete.` + (d.programs?.length ? ` It contains programs: ${d.programs.join(', ')}.` : '')); t.hidden = false; layout(); },
  caution(d) { $('#caution .ttl').textContent = d.text; $('#caution').hidden = false; layout(); },
  capture(d) { const t = $('#capt'); t.hidden = !d; if (d) t.querySelector('span').textContent = d.all ? `Everything has loaded (${kb(d.got)}). Save it now.` : d.part ? `Saving the video: ${Math.round(d.part * 100)}%. Keep its page open.` : d.got ? `Saving as it plays: ${kb(d.got)} so far. Let it run to the end.` : 'Press play on the page. It is saved as it plays.'; layout(); },
  recording(d) { clearInterval(recTick); const t = $('#recb'); t.hidden = !d; if (d) { recAt = Date.now(); t.querySelector('button').disabled = false; const say = () => t.querySelector('span').textContent = `Recording ${d.sound ? 'sound' : 'picture and sound'} of ${d.site}: ${clock((Date.now() - recAt) / 1000)}`; say(); recTick = setInterval(say, 1000); } layout(); },
  closePanels,
  loadsCleared() { dropLoads(); },
  erased() { jobs.clear(); ticks.clear(); summing = false; drawJobs(); untoast(); handoff = making = waiting = recTo = briefed = null; afterMade = ''; for (const i of [ta, fi, $('#picker input'), $('#hform input'), bkPw, bkPw2, bkIn]) i.value = ''; report = null; ta.oninput(); dropLoads(true); $('#loadb i:not(.ring)')?.remove(); past = []; drawQuote(null); clearChat(); closeForm(); closePanels(); toast('Erased', 'good trash'); },
  menu(c) {
    const bar = BARS.find(b => b.key === c); if (bar) return save({ [c]: S[c] === 'off' ? bar.home : 'off' });
    if (c === 'palette') palette(); else if (c === 'memo') runTool('memo'); else if (c === 'translate') askTranslate(); else if (c === 'attach') runTool('clip'); else if (c === 'archive') runTool('arch'); else if (c === 'freeCopy') runTool('copy'); else if (c === 'summarize') { if (cur().url) summarize(); else toast('Open a web page first', 'need globe'); } else if (c === 'dup' || c === 'pin') post(c, { tab: active }); else if (c === 'others') post('closeOthers', { tab: active }); else if (c === 'location') focusUrl(); else if (c === 'update') $('#upd').click(); else if (c === 'bookmark') $('#star').click(); else if (c === 'remote') runTool('remote'); else if (c === 'settings' || c === 'ledger') show(c); else if (c === 'downloads') show('loads'); else if (c === 'media') openMedia(); else if (c === 'float') runTool('float'); else if (c === 'sidebar') toggleSide(); else if (c === 'erase') erase();
    else if (c === 'find') { find.hidden = false; layout(); raw('focus'); setTimeout(() => { fi.focus(); fi.select(); }, 60); } else if (c === 'findnext') doFind(); else if (c === 'findprev') doFind(1);
  },
  agent(e) {
    if (!['cost', 'hidden'].includes(e.type)) { heard = Date.now(); asking = e.type === 'ask'; }
    if (e.type === 'user') { log.querySelectorAll('.after,.again,.undo').forEach(x => x.remove()); add(el('div.me', { dir: 'auto' }, e.text, e.detail ? el('small', {}, e.detail) : null)); log.scrollTop = log.scrollHeight; if (!sideOpen) { sideOpen = true; layout(); } }
    else if (e.type === 'compare') { add(el('div.me', { dir: 'auto' }, e.text)); roundOf(e); log.scrollTop = log.scrollHeight; }
    else if (e.type === 'comparing' || e.type === 'compared') answered(e);
    else if (e.type === 'made') { made.set(e.id, { m: specials[e.kind]?.find(m => m.id === e.detail) || { id: e.detail, name: e.text, kind: e.kind, fields: [] }, e: add(el('div.made')) }); showMade({ id: e.id, out: e.out }); log.scrollTop = log.scrollHeight; }
    else if (e.type === 'hidden') hidden.set(e.text.toLowerCase(), e.detail);
    else if (e.type === 'cost') { task = e.cost || 0; drawSent(); }
    else if (e.type === 'finished') {
      log.querySelector('.rate')?.remove(); if (e.kind === 'quiet') return; const say = on => () => { post('rate', { id: e.id, on }); r.replaceChildren('Thanks. Only counted on this Mac.'); };
      const r = add(el('div.rate', {}, 'Did this work?', el('button', { onclick: say(true) }, 'Yes'), el('button', { onclick: say(false) }, 'No')));
    }
    else if (e.type === 'sources') { for (const q of e.steps) unsure.add(q); const t = texts.get(e.id); if (t) setTimeout(() => t.e.replaceChildren(...md(real(t.s))), 50); }
    else if (e.type === 'note') add(el('div.route', {}, e.text));
    else if (e.type === 'state') { busy = !!e.busy; log.classList.toggle('busy', busy); if (!busy) $('#wait').hidden = true; aiTab = e.tab || 0; job('ai', busy && (aiTab || summing) ? { tool: summing && 'sum', tab: aiTab } : null, log.querySelector('.err:last-child') ? 'bad' : 'ok'); if (!busy) summing = false; drawSend(); draw(); if (S) drawModel(); if (!busy) setTimeout(after, 60); }
    else if (e.type === 'model') { choice = e.choice; drawModel(); if (e.choice.slot) add(el('div.route', {}, `Using ${modelName(e.choice.model).replace(/^.*: /, '')}${e.choice.why ? ': ' + e.choice.why : ''}`)); }
    else if (e.type === 'text') {
      let t = texts.get(e.id); if (!t) { t = { s: '', e: add(el('div.ai')) }; texts.set(e.id, t); }
      t.s += e.text; if (!t.q) { t.q = true; setTimeout(() => { const b = atEnd(); t.q = false; t.e.replaceChildren(...md(real(t.s))); if (b) log.scrollTop = log.scrollHeight; }, 30); // not rAF: that stops while the window is covered
      }
    } else if (e.type === 'step') {
      let g = log.lastElementChild; if (!g?.classList.contains('steps')) g = add(el('div.steps'));
      const b = atEnd(), s = el('div.st.run', {}, el('i'), el('span', {}, real(e.text))); g.append(s); stepEls.set(e.id, s); if (b) log.scrollTop = log.scrollHeight;
    } else if (e.type === 'stepdone') {
      const s = stepEls.get(e.id); if (!s) return; if (e.undo) s.append(el('button.undo', { title: 'Take this step back', onclick: () => post('undoStep', { id: e.id }) }, 'Undo')); s.className = 'st' + (e.ok ? '' : ' bad'); s.firstChild.textContent = e.ok ? '✓' : '✕'; if (e.text) s.children[1].append(el('small', {}, e.text));
    } else if (e.type === 'undone') {
      const s = stepEls.get(e.id); if (!s) { if (e.text) toast(e.text, 'need undo'); return; } s.querySelector('.undo')?.remove(); if (e.ok) s.classList.add('undone'); s.children[1].append(el('small', {}, e.ok ? 'Undone' : 'Not undone: ' + e.text)); if (log.querySelectorAll('.undo').length < 2) log.querySelector('.backall')?.remove();
    } else if (e.type === 'error') {
      const go = id => () => { log.querySelectorAll('.again').forEach(x => x.remove()); if (id) { save({ model: id }); S.model = id; usedAI(chatAI(id)); drawModel(); } post('retry'); };
      log.querySelectorAll('.again').forEach(x => x.remove());
      add(el('div.err', {}, e.detail ? el('b', {}, modelName(e.detail).replace(/^.*: /, '') + ': ') : null, e.text, e.kind === 'retry' ? el('div.acts.again', {}, ...(e.options || []).map((id, i) => el('button.btn' + (i ? '' : '.pri'), { title: 'Sends the same question to this AI', onclick: go(id) }, 'Try with ' + shortName(id))), el('button.btn', { onclick: go() }, 'Try again')) : null));
    }
    else if (e.type === 'ask') {
      const ans = v => post('answer', { id: e.id, text: v }), acts = el('div.acts');
      (e.options || []).forEach((o, i) => acts.append(el('button.btn' + (i === 0 && e.kind !== 'question' ? '.pri' : ''), { onclick: () => ans(o) }, o)));
      if (e.kind === 'question' || e.kind === 'plan') { const plan = e.kind === 'plan', i = el('input', { placeholder: plan ? 'Or change it' : 'Reply', 'aria-label': 'Reply', dir: 'auto' }); i.onkeydown = k => { if (k.key === 'Enter' && i.value.trim()) ans(i.value); }; acts.append(i, el('button.btn' + (plan ? '' : '.pri'), { onclick: () => plan && !i.value.trim() ? i.focus() : ans(i.value.trim() || 'Done') }, plan ? 'Change' : 'Reply')); }
      const c = add(el('div.card', {}, el('b', { dir: 'auto' }, real(e.text)), e.detail && el('p', {}, e.detail), e.steps && el('ol', { dir: 'auto' }, ...e.steps.map(s => el('li', {}, real(s)))), acts)); cards.set(e.id, c); sideOpen = true; layout(); log.scrollTop = log.scrollHeight;
    } else if (e.type === 'asked') { const c = cards.get(e.id); if (c) { c.classList.add('done'); c.querySelector('.acts').replaceChildren(e.text || 'Answered'); c.querySelector('p')?.remove(); } }
  },
};
drawMarks(); clearChat(); drawSent(); drawSend(); layout(); post('ready');
