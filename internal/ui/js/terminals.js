// ---- terminals
const T = new Map(), shutTerms = new Set();
let computers = [], near = null, nearAt = 0;
// Listening for announcements starts by itself; trying every address needs a press.
function scan(every) { if (near === 'busy') return; near = 'busy'; nearAt = Date.now(); post('nearby', { text: every ? 'every' : '' }); drawRemote(); }
const b64 = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
// The user's own Terminal font and colours. Text is as large as there, unless the
// page is too narrow to hold 80 characters.
const look = { ready: false, family: 'ui-monospace, Menlo, monospace', size: 13, cursor: 'block', blink: true, theme: {} };
async function loadLook(d) {
  const f = d.font;
  if (f) {
    const ok = await Promise.all((f.files || []).map(async x => { try { document.fonts.add(await new FontFace('kc-term', b64(x.data), { weight: x.weight, style: x.style }).load()); return x.weight + x.style; } catch { return ''; } }));
    look.family = (ok.includes('normalnormal') ? 'kc-term, ' : '') + JSON.stringify(f.family) + ', ui-monospace, Menlo, monospace'; look.size = Math.min(40, Math.max(9, f.size));
  }
  look.cursor = ['block', 'underline', 'bar'][d.cursor] || 'block'; look.blink = d.blink == null || !!d.blink;
  look.theme = d.theme || {}; if (look.theme.background) $('#terms').style.setProperty('--tb', look.theme.background);
  look.ready = true;
  for (const t of T.values()) Object.assign(t.x.options, { fontFamily: look.family, fontSize: look.size, cursorStyle: look.cursor, cursorBlink: look.blink, theme: { ...t.x.options.theme, ...look.theme } });
  fitTerm();
}
function fontFor(w) {
  const c = document.createElement('canvas').getContext('2d'); c.font = `100px ${look.family}`;
  return Math.max(Math.min(13, look.size), Math.min(look.size, Math.floor((w - 16) / 80 / (c.measureText('W').width / 100) * 2) / 2));
}
function termOf(id) {
  let t = T.get(id); if (t) return t;
  const x = new Terminal({ fontFamily: look.family, fontSize: look.size, cursorStyle: look.cursor, scrollback: 5000, cols: 100, rows: 30, cursorBlink: look.blink, allowProposedApi: false,
    theme: { background: '#0b1e24', foreground: '#eaf3f1', cursor: '#ff9142', selectionBackground: '#ffffff40', black: '#173840', brightBlack: '#6d8b91', red: '#ff7b7b', brightRed: '#ff9f9f', green: '#a3d92f', brightGreen: '#c0ee5b', yellow: '#ffc21a', brightYellow: '#ffd75e', blue: '#74a9ff', brightBlue: '#9cc2ff', magenta: '#d79bff', brightMagenta: '#e6beff', cyan: '#5fd6cf', brightCyan: '#8fe9e3', white: '#dbe7e5', brightWhite: '#ffffff', ...look.theme } });
  t = { x, fit: new FitAddon.FitAddon(), e: el('div.tm'), open: false, mark: null }; x.loadAddon(t.fit);
  t.box = el('div', { hidden: true, onpointerdown: () => { if (id !== active) post('activate', { tab: id }); } }, t.e); $('#terms').append(t.box);
  x.onData(d => post('termIn', { tab: id, text: d })); x.onResize(s => post('termSize', { tab: id, value: { cols: s.cols, rows: s.rows } }));
  T.set(id, t); return t;
}
function fitTerm() {
  if (panel || !look.ready) return;
  for (const [id, t] of T) {
    if (t.box.hidden || !t.e.clientWidth) continue;
    const s = fontFor(t.e.clientWidth); if (t.x.options.fontSize !== s) t.x.options.fontSize = s;
    const first = !t.open; if (first) { t.open = true; t.x.open(t.e); }
    t.fit.fit(); if (first) { post('termSize', { tab: id, value: { cols: t.x.cols, rows: t.x.rows } }); if (!busy && id === active) t.x.focus(); }
  }
}
function termText(t, what) {
  const b = t.x.buffer.active, end = b.baseY + b.cursorY, out = [];
  if (what === 'mark') { t.mark?.dispose(); t.mark = t.x.registerMarker(0); }
  let from = what === 'mark' || what === 'last' ? end : what === 'since' && t.mark && !t.mark.isDisposed ? t.mark.line : Math.max(0, end - 300);
  const last = b.type === 'alternate' ? b.length - 1 : end;
  for (let i = from; i <= last; i++) { const l = b.getLine(i); if (!l) continue; const s = l.translateToString(true); if (l.isWrapped && out.length) out[out.length - 1] += s; else out.push(s); }
  return out.join('\n').trimEnd();
}
function drawRemote() {
  const addr = el('input', { placeholder: 'user@computer', 'aria-label': 'Computer address', autocomplete: 'off', spellcheck: false }), name = el('input', { placeholder: 'Name, to save it', 'aria-label': 'Name', autocomplete: 'off' });
  const go = () => { const a = addr.value.trim(); if (!a) return addr.focus(); if (name.value.trim()) post('computerSave', { value: { addr: a, name: name.value } }); post('term', { text: a, value: name.value.trim() ? 'address' : null }); };
  addr.onkeydown = name.onkeydown = e => { if (e.key === 'Enter') go(); };
  const screen = a => el('button.btn', { title: 'Opens the Screen Sharing app', onclick: () => post('screen', { text: a }) }, 'See screen');
  $('#remote').replaceChildren(
    el('header', {}, el('h1', {}, 'Remote computers'), el('button.btn', { onclick: () => show('remote') }, 'Done')),
    el('p', {}, 'Open a terminal on another Mac, Windows PC or Linux computer. The connection is encrypted and goes straight to that computer. You type its password in the terminal; it is never saved or shown to the AI.'),
    el('div.join', {}, addr, name, el('button.btn.pri', { onclick: go }, 'Connect')),
    ...(computers.length ? [el('h2', {}, 'Saved'), ...computers.map(c => row(c.name, c.addr, el('button.btn.pri', { onclick: () => post('term', { text: c.addr, value: 'address' }) }, 'Connect'), screen(c.addr), el('button.btn.danger', { onclick: () => post('computerDelete', { text: c.addr }) }, 'Remove')))] : []),
    el('h2', {}, 'Nearby'),
    row('Computers on your Wi-Fi or cable', near === 'busy' ? 'Looking…' : near?.error ? near.error : near && !near.list.length ? 'None found. Check that sharing is turned on there, see below.' : `${near?.list.length || 0} found.`, el('button.btn', { disabled: near === 'busy', title: 'Tries every address on your own network. Finds PCs that do not announce themselves', onclick: () => scan(true) }, 'Scan every address')),
    ...(near?.list || []).map(c => row(c.name, c.host, c.login ? el('button.btn.pri', { onclick: () => { const a = $('#remote .join input'); a.value = '@' + c.host; a.focus(); a.setSelectionRange(0, 0); $('#page').scrollTop = 0; toast('Type your user name on that computer, then press Connect', 'need remote'); } }, 'Connect') : null, c.screen ? screen(c.host) : null)),
    el('h2', {}, 'Getting the other computer ready'),
    row('Mac', 'System Settings, General, Sharing: turn on Remote Login for the terminal, and Screen Sharing to see its screen.'),
    row('Windows PC', 'Settings, System, Optional features: add OpenSSH Server, then start “OpenSSH SSH Server” in Services. See screen works with Macs, and with PCs that run a VNC server.'));
}

