// ---- specialized models
// The form comes from what OpenRouter says the model accepts. Results stay in the
// chat, in memory, until it is cleared or the user saves them.
let afterMade = '', spec = null, makeId = (1 + Math.floor(Math.random() * 1e6)) * 1000, estId = 0, handoff = null; // IDs never meet those of other windows
const made = new Map(), blobs = new Set();
const fold = v => { $('#form').classList.toggle('fold', v); log.scrollTop = log.scrollHeight; }; // leaves room for the result
function closeForm() { if (recOn && recTo) { post('mic', { text: 'drop' }); recTo = null; } if (pageAsk) post('makeStop', { id: pageAsk.id }); pageAsk = null; spec = null; $('#form').hidden = true; $('#form').replaceChildren(); $('#comp').hidden = false; if (S) drawModel(); }
let typed = () => ({});
function openForm(m, keep = spec?.kind === m.kind ? typed() : {}) {
  spec = m; const [kind, , , verb] = kindOf(m.kind), F = $('#form'), get = {}, boxes = {}; let pics = null;
  const field = f => {
    const note = () => f.hint && el('small', {}, f.hint), name = f.label + (f.need || ['toggle', 'choice', 'number'].includes(f.type) ? '' : ' (optional)'), was = keep[f.name];
    let box;
    if (f.type === 'files') {
      const l = Array.isArray(was) ? was.filter(x => x.data.startsWith('data:' + f.accept.replace('*', ''))).slice(0, f.max) : [], row = el('div.files');
      const draw = () => row.replaceChildren(...l.map((x, i) => el('span', {}, x.data.startsWith('data:image') ? el('img', { src: x.data, alt: '' }) : null, x.name, el('button', { type: 'button', ariaLabel: 'Remove ' + x.name, onclick: () => { l.splice(i, 1); draw(); } }, icon('x')))),
        l.length < f.max ? el('button.btn', { type: 'button', onclick: () => inp.click() }, l.length ? 'Add' : 'Choose file') : '', l.length < f.max && f.accept === 'audio/*' ? el('button.btn', { type: 'button', onclick: () => { recTo = box; post('mic', { text: recOn ? 'file' : 'start' }); } }, 'Record') : '');
      let after = Promise.resolve(); // one choice after the other, and each in its own order
      const take = files => { const good = []; for (const x of files) {
        if (l.length + good.length >= f.max) { toast(`At most ${f.max} here`, 'need'); break; }
        if (x.size > 25 << 20) { toast(x.name + ' is larger than 25 MB', 'bad'); continue; }
        if (!x.type.startsWith(f.accept.replace('*', ''))) { toast(x.name + ' is not the right kind of file', 'bad'); continue; }
        good.push(new Promise(ok => { const r = new FileReader(); r.onload = () => ok({ name: x.name || 'Pasted picture', data: r.result }); r.onerror = () => { toast(x.name + ' could not be read', 'bad'); ok(null); }; r.readAsDataURL(x); }));
      }
        after = after.then(() => Promise.all(good)).then(got => { for (const x of got) if (x && l.length < f.max) l.push(x); draw(); cost(); }); };
      const inp = el('input', { type: 'file', accept: f.accept, multiple: f.max > 1, hidden: true, onchange: () => { take(inp.files); inp.value = ''; } });
      draw(); get[f.name] = () => l; box = el('div.fl', { role: 'group', ariaLabel: f.label }, name, row, inp, note()); box.put = x => { if (l.length >= f.max) l.pop(); l.push(x); draw(); cost(); }; box.take = take; box.accept = f.accept.replace('*', '');
      if (f.accept === 'image/*') pics ??= { add(x) { if (l.length >= f.max) l.pop(); l.push(x); draw(); } };
    } else if (f.type === 'toggle') {
      const i = el('input.sw', { type: 'checkbox', checked: was ?? f.start === 'true' }); get[f.name] = () => i.checked; box = el('label.tg', {}, name, i);
    } else {
      const many = f.type === 'text' || f.type === 'lines';
      const i = f.type === 'choice' ? el('select', {}, ...f.values.map(o => el('option', { value: o.v }, o.t))) : el(many ? 'textarea' : 'input', { dir: f.type === 'link' ? 'ltr' : 'auto', autocomplete: 'off', ...(many ? { rows: 3 } : {}), ...(f.type === 'number' ? { inputMode: 'decimal', placeholder: f.max < 1e6 && f.max ? `${+(f.min || 0)} to ${f.max}` : '' } : {}) });
      const v = was ?? f.start ?? ''; i.value = v; if (f.type === 'choice' && i.selectedIndex < 0) i.value = f.start ?? '';
      if (f.type === 'choice' && f.name === 'type') i.onchange = sift;
      get[f.name] = () => i.value; box = el('label', {}, name, i, note());
    }
    box.when = f.when; box.small = ['choice', 'number', 'toggle'].includes(f.type) || f.type === 'files' && f.max === 1 && !f.need; return boxes[f.name] = box;
  };
  let costT; function cost() { clearTimeout(costT); costT = setTimeout(() => { if (spec === m) post('estimate', { id: ++estId, text: m.id, value: { kind: m.kind, values: Object.fromEntries(Object.entries(values()).map(([n, v]) => [n, Array.isArray(v) ? v.map(x => ({ name: x.name })) : v])) } }); }, 350); }
  const sift = () => { const k = get.type?.(); for (const b of Object.values(boxes)) if (b.when) b.hidden = b.when !== k; };
  const group = l => { const out = []; for (const f of l) { const b = field(f); if (!b.small) out.push(b); else { const last = out.at(-1); if (last?.className === 'two') last.append(b); else out.push(el('div.two', {}, b)); } } return out; };
  const page = pageBox(m, t => { const i = boxes[m.kind === 'speech' ? 'input' : 'prompt']?.querySelector('textarea'); if (i) { i.value = t; i.scrollTop = 0; cost(); } });
  const then = ['speech', 'music'].includes(kind) ? el('select', { onchange: e => { e.stopPropagation(); afterMade = then.value; } }, ...[['', 'Show it here'], ['play', 'Play it'], ['save', 'Save it to a file']].map(([v, t]) => el('option', { value: v }, t))) : null; if (then) then.value = afterMade;
  const more = m.fields.filter(f => f.more), risky = S.zdr && !m.zdr, ok = el('input', { type: 'checkbox', onchange: () => bad.hidden = true }), bad = el('div.bad', { role: 'alert', hidden: true }), est = el('b', { id: 'est', role: 'status' }, 'Cost: working it out');
  F.replaceChildren(...[
    el('header', {}, el('div', {}, el('small', {}, kindOf(kind)[1]), el('b', { title: m.name }, m.name)), el('button.btn.show', { type: 'button', onclick: () => fold(false) }, 'Show form'), el('button.btn', { type: 'button', onclick: () => openPicker('', kind) }, 'Change'), el('button.ib', { type: 'button', title: 'Back to chat', ariaLabel: 'Back to chat', onclick: () => { closeForm(); ta.focus(); } }, icon('x'))),
    page, ...group(m.fields.filter(f => !f.more)), then && el('label', {}, 'When it is ready', then, el('small', {}, kind === 'speech' ? 'You get an MP3 file. It stays in the chat until you clear it' : 'It stays in the chat until you clear it')),
    more.length ? el('details', {}, el('summary', {}, 'More options'), el('div', {}, ...group(more))) : null,
    risky ? el('div.warn', {}, 'This model’s providers may keep what you send. Your zero data retention setting normally blocks it.', el('label', {}, ok, 'Allow it for this request')) : null,
    el('div.foot', {}, el('div.with', { id: 'recbar', hidden: true }), bad, est, el('button.btn.pri', {}, verb),
    el('small', {}, `Sends what you fill in here to OpenRouter. ${m.price ? `Its price: ${m.price}. ` : ''}`, el('a', { href: '#', onclick: e => { e.preventDefault(); post('open', { text: 'https://openrouter.ai/' + m.id }); } }, 'See price')))].filter(Boolean));
  fold(false); sift();
  const values = () => Object.fromEntries(Object.entries(get).filter(([n]) => !boxes[n].hidden).map(([n, g]) => [n, g()]));
  typed = () => Object.fromEntries(Object.entries(get).map(([n, g]) => [n, g()])); F.addPicture = x => pics?.add(x); F.page = page;
  F.oninput = F.onchange = cost; cost();
  if (handoff?.kind === kind) {
    const h = handoff; handoff = null; let done = !h.text && !h.file;
    if (h.text) for (const n of ['prompt', 'input', 'text', 'texts', 'documents', 'query']) { const i = boxes[n]?.querySelector('textarea, input:not([type=checkbox]):not([type=file])'); if (i && !done) { i.value = h.text; done = true; } }
    if (h.file) { const b = Object.values(boxes).find(b => b.put && h.file.data.startsWith('data:' + b.accept)); if (b) { b.put(h.file); done = true; } }
    if (!done) toast('This model does not take that. Choose another one', 'need'); cost();
  }
  const into = files => { for (const x of files) { const b = Object.values(boxes).find(b => b.take && x.type.startsWith(b.accept)); if (b) b.take([x]); else toast('This model does not take that kind of file', 'need'); } };
  F.onpaste = e => { if (e.clipboardData?.files.length) { e.preventDefault(); into(e.clipboardData.files); } };
  F.ondragover = e => { e.preventDefault(); F.classList.add('over'); }; F.ondragleave = () => F.classList.remove('over'); F.ondrop = e => { e.preventDefault(); F.classList.remove('over'); into(e.dataTransfer.files); };
  F.onsubmit = e => {
    e.preventDefault(); const v = values(), say = (t, n) => { bad.textContent = t; bad.hidden = false; const b = boxes[n]; if (b) { const d = b.closest('details'); if (d) d.open = true; b.querySelector('input:not([hidden]), textarea, select, button')?.focus(); } };
    for (const f of m.fields) if (f.need && !boxes[f.name].hidden && (f.type === 'files' ? v[f.name].length < Math.max(1, f.min || 0) : !String(v[f.name]).trim())) return say(f.type === 'files' ? `${f.label}: choose a file` : `${f.label}: fill this in`, f.name);
    if (risky && !ok.checked) { say('Allow it for this request first, or choose a model that is not dimmed in the list.'); ok.closest('.warn').scrollIntoView({ block: 'center' }); return; }
    if (!key.set) return say('Add your OpenRouter key in Settings first.');
    bad.hidden = true; make(m, v, ok.checked, false, then?.value); ok.checked = false; fold(true);
  };
  F.hidden = false; $('#comp').hidden = true; drawModel(); if (!sideOpen) toggleSide(true); setTimeout(() => F.querySelector('textarea, input:not([type=file]), select')?.focus(), 80);
}
function make(m, values, allow, over, then) {
  const id = ++makeId, said = ['prompt', 'input', 'instructions', 'query'].map(n => values[n]).find(Boolean) || Object.values(values).find(v => Array.isArray(v) && v.length)?.map(x => x.name).join(', ') || kindOf(m.kind)[1];
  add(el('div.me', { dir: 'auto' }, said.length > 400 ? said.slice(0, 400) + '…' : said)); log.scrollTop = log.scrollHeight;
  const note = el('span', {}, 'Working…'), t0 = Date.now(), x = { m, step: '', then, again: () => make(m, values, allow, true, then) };
  x.e = add(el('div.made', {}, el('small', {}, m.name), el('div.st.run', {}, el('i'), note), el('div.acts', {}, el('button.btn', { onclick: () => post('makeStop', { id }) }, 'Stop')), m.kind === 'video' ? el('small', {}, 'Takes a few minutes. You can go on using the chat. Stopping does not cancel the charge once OpenRouter has started.') : null));
  x.t = setInterval(() => note.textContent = `Working… ${Math.round((Date.now() - t0) / 1000)} s${x.step ? ', ' + x.step : ''}`, 1000);
  usedAI({ id: m.id, name: nameOf(m), kind: m.kind }); made.set(id, x); log.scrollTop = log.scrollHeight; post('make', { id, text: m.id, value: { kind: m.kind, values, allow, over } });
}
function showMade(d) {
  const x = made.get(d.id); if (!x) return; clearInterval(x.t); const o = d.out, b = atEnd();
  const kids = [el('small', {}, x.m.name + (o.cost ? ', ' + usd(o.cost) : ''))], acts = el('div.acts');
  if (d.error) { kids.push(el('div.err', {}, d.error)); if (spec?.id === x.m.id) fold(false); if (d.over) { acts.append(el('button.btn', { onclick: () => { acts.remove(); x.again(); } }, 'Go over my limit this once')); kids.push(acts); } }
  else {
    if (o.text) kids.push(el(x.m.kind === 'decisions' ? 'b' : 'div.out', { dir: 'auto' }, o.text));
    for (const r of o.rows || []) kids.push(el('div.bar', {}, el('span', { dir: 'auto' }, r.label), el('span', {}, r.value), el('i', { style: `--w: ${Math.round(r.share * 100)}%` })));
    (o.files || []).forEach((f, i) => {
      const t = f.mime.split('/')[0], n = o.files.length > 1 ? ' ' + (i + 1) : '';
      if (t === 'image') {
        const src = `data:${f.mime};base64,${f.data}`; kids.push(el('img', { src, alt: 'Result' + n }));
        if (f.mime !== 'image/svg+xml' && x.m.fields.some(y => y.name === 'pictures')) acts.append(el('button.btn', { onclick: () => { if (spec?.id !== x.m.id) openForm(x.m); fold(false); $('#form').addPicture({ name: f.name, data: src }); $('#form textarea')?.focus(); } }, 'Edit' + n));
      } else if (t === 'audio' || t === 'video') {
        const u = URL.createObjectURL(new Blob([b64(f.data)], { type: f.mime })); blobs.add(u); const pl = el(t, { src: u, controls: true, preload: 'auto' }); kids.push(pl); if (x.then === 'play' && i === 0) setTimeout(() => pl.play().catch(() => toast('Press play to listen', 'need')));
      }
      acts.prepend(el('button.btn', { onclick: () => post('makeSave', { id: d.id, value: i }) }, (t === 'application' ? 'Save numbers' : 'Save') + n));
    });
    if (x.then === 'save' && o.files?.length) post('makeSave', { id: d.id, value: 0 });
    if (o.text && ['transcription', 'music'].includes(x.m.kind)) acts.append(el('button.btn', { onclick: () => copyText(o.text) }, 'Copy'));
    const f0 = (o.files || [])[0], mime = f0?.mime.split('/')[0];
    if (mime && mime !== 'application' && f0.mime !== 'image/svg+xml') acts.append(sendTo({ name: 'Result of ' + x.m.name, file: { name: f0.name, data: `data:${f0.mime};base64,${f0.data}` } }));
    else if (o.text) acts.append(sendTo({ name: 'Result of ' + x.m.name, text: o.text }));
    if (acts.childNodes.length) kids.push(acts);
  }
  x.e.replaceChildren(...kids); if (b) { log.scrollTop = log.scrollHeight; x.e.querySelectorAll('img').forEach(i => i.onload = () => log.scrollTop = log.scrollHeight); }
}
// A result of one AI becomes the input of another.
function sendTo(r) {
  const k = r.file?.data.slice(5).split('/')[0], to = k === 'image' ? ['', 'image', 'video', 'music'] : k === 'audio' ? ['transcription', 'video'] : k === 'video' ? ['video'] : ['', 'image', 'video', 'speech', 'music', 'decisions', 'rerank', 'embeddings'];
  const s = el('select', { ariaLabel: 'Send to another AI' }, el('option', { value: '-' }, 'Send to…'), ...to.map(x => el('option', { value: x }, x ? kindOf(x)[1] : 'Chat')));
  s.onchange = () => { const v = s.value; s.value = '-'; give(v, r); }; return s;
}
function give(kind, r) {
  if (!kind) { closeForm(); post('quote', { value: { name: r.name, text: r.text || '', image: r.file?.data || '' } }); return; }
  handoff = { kind, text: r.text, file: r.file }; const a = (S.ais || []).find(x => x.kind === kind); if (a) switchAI(a); else openPicker('', kind);
}
function copyText(t) { const a = el('textarea', { value: t }); document.body.append(a); a.select(); document.execCommand('copy'); a.remove(); toast('Copied', 'good copy'); }
function dropMade() { pageAsk?.done({}); for (const x of made.values()) clearInterval(x.t); made.clear(); for (const u of blobs) URL.revokeObjectURL(u); blobs.clear(); }

