// Runs in every frame, in WebKit's isolated "kc" world: pages share the DOM with
// it but cannot see, call or tamper with these functions.
(() => {
  if (globalThis.__kc) return;
  const els = new Map(), ids = new WeakMap();
  let next = 1, clickSeen = false;
  const doc = Math.random().toString(36).slice(2);

  // Letters nobody sees can hide orders to an AI or split a word.
  const UNSEEN = /[\u00ad\u034f\u061c\u115f\u1160\u180e\u200b\u202a-\u202e\u2060-\u206f\u3164\ufeff\uffa0\u{e0000}-\u{e0fff}]/gu;
  const clean = s => (s || '').replace(UNSEEN, '').replace(/\s+/g, ' ').trim();
  const cut = (s, n) => (s = clean(s), s.length > n ? s.slice(0, n) + '…' : s);
  const idOf = el => {
    let id = ids.get(el);
    if (!id) { id = next++; ids.set(el, id); els.set(id, new WeakRef(el)); }
    return id;
  };
  const get = ref => {
    const el = els.get(+ref)?.deref();
    if (!el || !el.isConnected) throw new Error(`element ${ref} is no longer on the page; read the page again`);
    return el;
  };

  const SKIP = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE', 'HEAD', 'META', 'LINK', 'SVG', 'svg', 'CANVAS', 'OBJECT', 'EMBED']);
  const ROLES = new Set(['button', 'link', 'checkbox', 'radio', 'switch', 'tab', 'menuitem', 'menuitemcheckbox', 'menuitemradio',
    'option', 'combobox', 'textbox', 'searchbox', 'slider', 'spinbutton', 'treeitem', 'gridcell']);
  const BLOCK = /^(block|flex|grid|table|list-item|table-row|flow-root)/;

  const visible = el => {
    if (el.tagName === 'INPUT' || el.tagName === 'SELECT') return el.checkVisibility({ visibilityProperty: true }); // often styled transparent
    return el.checkVisibility({ visibilityProperty: true, opacityProperty: true });
  };
  // Ways to keep text from a person while it still counts as shown. Labels for screen
  // readers do this too, so short ones are kept; the outline drops longer ones.
  const tucked = (el, c) => {
    if (c.display === 'contents' || c.display === 'inline') return false;
    const r = el.getBoundingClientRect();
    if (c.overflow !== 'visible' && (r.width <= 2 || r.height <= 2)) return true;
    return /absolute|fixed/.test(c.position) && r.width > 0 && (r.right + scrollX < -200 || parseFloat(c.top) < -500 && r.bottom + scrollY < 0) || parseFloat(c.textIndent) < -500;
  };
  const rgba = s => { const m = (s.match(/[\d.]+/g) || []).map(Number); return m.length < 3 || !s.startsWith('rgb') ? null : [m[0], m[1], m[2], m[3] ?? 1]; };
  const faint = el => { // too small, see-through, or the colour of what is behind it
    const c = getComputedStyle(el); if (parseFloat(c.fontSize) < 4) return true;
    const ink = rgba(c.webkitTextFillColor || c.color); if (!ink || /text/.test(c.webkitBackgroundClip) || c.textShadow !== 'none') return false;
    if (ink[3] < .08) return true;
    for (let e = el, n = 0; e && n < 12; e = e.parentElement, n++) {
      const b = getComputedStyle(e), bg = rgba(b.backgroundColor); if (b.backgroundImage !== 'none' || !bg || bg[3] > 0 && bg[3] < 1) return false;
      if (bg[3] === 1) return Math.max(...[0, 1, 2].map(i => Math.abs(bg[i] - ink[i]))) < 6;
      if (/absolute|fixed/.test(b.position)) return false; // it may lie over something else
    }
    return false;
  };
  const SECRET = /^(current-password|new-password|one-time-code|cc-.*)$/;
  const isSecret = el => el.type === 'password' || (el.autocomplete || '').split(/\s+/).some(t => SECRET.test(t)) ||
    (el.tagName === 'INPUT' && /card.?(num|no)|cvv|cvc|csc|\biban\b|\bssn\b|civil.?id|\botp\b/i.test(`${el.name} ${el.id} ${el.placeholder} ${el.getAttribute('aria-label') || ''}`));

  function interactive(el) {
    const t = el.tagName;
    if (t === 'A') return el.hasAttribute('href') || el.hasAttribute('onclick') || ROLES.has(el.getAttribute('role'));
    if (t === 'BUTTON' || t === 'SELECT' || t === 'TEXTAREA' || t === 'SUMMARY') return true;
    if (t === 'INPUT') return el.type !== 'hidden';
    if (ROLES.has(el.getAttribute('role'))) return true;
    if (el.isContentEditable && !el.parentElement?.isContentEditable) return true;
    if (el.hasAttribute('onclick')) return true;
    // Framework buttons: a pointer cursor that starts here.
    return t !== 'LABEL' && t !== 'HTML' && t !== 'BODY' && getComputedStyle(el).cursor === 'pointer' &&
      (!el.parentElement || getComputedStyle(el.parentElement).cursor !== 'pointer') && el.childElementCount < 12;
  }
  function role(el) {
    const r = el.getAttribute('role');
    if (r) return r;
    const t = el.tagName;
    if (t === 'A') return 'link';
    if (t === 'SELECT') return 'select';
    if (t === 'TEXTAREA' || el.isContentEditable) return 'textbox';
    if (t === 'INPUT') return { submit: 'button', button: 'button', image: 'button', reset: 'button', checkbox: 'checkbox', radio: 'radio', file: 'file picker', range: 'slider' }[el.type] || 'textbox';
    return 'button';
  }
  const labelText = l => { // without the text of the control it wraps
    if (!l.querySelector('select,textarea')) return l.innerText;
    const c = l.cloneNode(true);
    c.querySelectorAll('select,textarea').forEach(x => x.remove());
    return c.textContent;
  };
  function name(el) {
    const by = (el.getAttribute('aria-labelledby') || '').split(/\s+/).map(i => i && el.getRootNode().getElementById?.(i)?.textContent).filter(Boolean).join(' ');
    const label = el.labels?.length ? [...el.labels].map(labelText).join(' ') : '';
    const field = /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName);
    const said = by || el.getAttribute('aria-label') || '', shown = field || !said ? '' : cut(el.innerText, 80), plain = s => clean(s).toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');
    if (plain(shown).length > 2 && !plain(said).includes(plain(shown).slice(0, 40)) && !plain(shown).includes(plain(said))) return cut(`${shown} (labelled: ${cut(said, 60)})`, 150); // the label says something else than the user sees
    return cut(said || label || (field ? '' : el.innerText) || el.placeholder || el.title ||
      el.alt || el.querySelector?.('img[alt]')?.alt || el.querySelector?.('svg title')?.textContent ||
      (el.type === 'submit' ? el.value || 'Submit' : '') || el.name || '', 120);
  }
  function state(el) {
    const o = [];
    const t = el.tagName;
    if (t === 'INPUT' || t === 'TEXTAREA') {
      if (el.type === 'checkbox' || el.type === 'radio') o.push(el.checked ? 'checked' : 'unchecked');
      else if (isSecret(el)) o.push(el.value ? 'secret, filled' : 'secret, empty');
      else if (!/^(submit|button|image|reset|file)$/.test(el.type)) {
        o.push(`value=${JSON.stringify(cut(el.value, 200))}`);
        if (el.type !== 'text' && t === 'INPUT') o.push(el.type);
      }
    } else if (t === 'SELECT') {
      o.push(`selected=${JSON.stringify(clean(el.selectedOptions[0]?.text))}`);
      const op = [...el.options].map(x => clean(x.text));
      o.push(`options: ${op.slice(0, 25).join(' | ')}${op.length > 25 ? ` | … ${op.length} total` : ''}`);
    } else if (el.isContentEditable) o.push(`value=${JSON.stringify(cut(el.innerText, 200))}`);
    for (const a of ['expanded', 'selected', 'checked', 'pressed', 'current']) {
      const v = el.getAttribute('aria-' + a);
      if (v && v !== 'false') o.push(a + (v === 'true' ? '' : '=' + v)); else if (v && a === 'expanded') o.push('collapsed');
    }
    if (el.disabled || el.getAttribute('aria-disabled') === 'true') o.push('disabled');
    if (el.required) o.push('required');
    return o.length ? ` (${o.join(', ')})` : '';
  }
  function href(el) {
    if (el.tagName !== 'A' || !el.href) return '';
    try {
      const u = new URL(el.href);
      if (!/^https?:$/.test(u.protocol)) return ' → ' + cut(el.href, 80);
      return ' → ' + cut((u.origin === location.origin ? '' : u.host) + u.pathname + u.search, 100);
    } catch { return ''; }
  }

  // Text outline of everything visible, with a [ref] on each control.
  function outline(rootEl) {
    const lines = [];
    let quiet = 0, line = '', mark = ''; // mark: heading or bullet waiting for its text
    const flush = () => { const s = line.replace(/[ \t\u00a0]+/g, ' ').trim(); if (s) { lines.push(mark + s); mark = ''; } line = ''; };
    // A run of text that the user cannot see is marked, and left out once it is longer than a label.
    const put = (s, p, hid) => {
      if (!s.trim()) { line += s; return; }
      if (!hid && !(p && faint(p))) { quiet = 0; line += s; return; }
      const was = quiet; quiet += s.trim().length; if (quiet <= 80) line += ` (hard to see: ${s.trim()}) `; else if (was <= 80) line += ' (more text that is hidden from the user was left out) ';
    };
    const walk = (node, inside, hid) => {
      if (node.nodeType === 3) { put(node.data.replace(/\s+/g, ' '), node.parentElement, hid); return; }
      if (node.nodeType !== 1 || SKIP.has(node.tagName)) return;
      const css = getComputedStyle(node), contents = css.display === 'contents'; hid ||= tucked(node, css);
      if (!contents && !visible(node)) return;
      const t = node.tagName;
      const block = BLOCK.test(getComputedStyle(node).display);
      if (t === 'BR') return flush();
      if (t === 'IFRAME' || t === 'FRAME') { flush(); lines.push(`[frame: ${cut(node.title || node.name || 'embedded content', 60)}]`); return; }
      if (t === 'IMG') { if (node.alt && !inside) line += ` (image: ${cut(node.alt, 100)}) `; return; }
      if (t === 'VIDEO' || t === 'AUDIO') { flush(); lines.push(`[${idOf(node)}] ${t.toLowerCase()} player (${node.paused ? 'paused' : 'playing'}, ${Math.round(node.currentTime)}s of ${Math.round(node.duration) || '?'}s)`); return; }
      if (block) flush();
      if (!inside && interactive(node)) {
        line += ` [${idOf(node)}] ${role(node)} ${JSON.stringify(name(node))}${href(node)}${state(node)} `;
        const big = clean(node.innerText).length > 120 || node.querySelector?.('a,button,input,select,textarea');
        if (!big || /^(INPUT|SELECT|TEXTAREA)$/.test(t) || node.isContentEditable) { if (block) flush(); return; }
      }
      if (/^H[1-6]$/.test(t)) mark = '#'.repeat(+t[1]) + ' ';
      else if (t === 'LI') mark = '- ';
      else if (t === 'TD' || t === 'TH') line += ' | ';
      const kids = node.shadowRoot ? node.shadowRoot.childNodes : t === 'SLOT' && node.assignedNodes().length ? node.assignedNodes() : node.childNodes;
      for (const k of kids) walk(k, false, hid);
      if (block) { flush(); if (/^(H[1-6]|LI)$/.test(t)) mark = ''; } else if (t !== 'TD') line += /^(SPAN|B|I|EM|STRONG|A|CODE|SUP|SUB|FONT|MARK|SMALL|U)$/.test(t) ? '' : ' ';
    };
    if (rootEl) walk(rootEl, false);
    flush();
    return lines.filter((l, i) => l !== lines[i - 1]).join('\n');
  }

  // What a person would read on the page, without menus, buttons, side columns or
  // anything typed into it.
  function article() {
    const size = e => clean(e.innerText).length, whole = size(document.body);
    const biggest = (q, r) => [...r.querySelectorAll(q)].filter(visible).sort((a, b) => size(b) - size(a))[0];
    let root = biggest('main, [role=main]', document.body) || document.body;
    if (size(root) < Math.min(300, whole / 3)) root = document.body;
    const one = biggest('article, [role=article], [itemprop=articleBody]', root);
    if (one && size(one) > Math.max(300, size(root) * .5)) root = one;
    const read = strict => {
      const lines = []; let line = '';
      const flush = () => { const s = line.replace(/\s+/g, ' ').trim(); if (s && s !== lines.at(-1)) lines.push(s); line = ''; };
      const walk = n => {
        if (n.nodeType === 3) { line += n.data; return; }
        if (n.nodeType !== 1 || SKIP.has(n.tagName) || /^(INPUT|TEXTAREA|SELECT|BUTTON|IFRAME|VIDEO|AUDIO|SVG|SUP)$/i.test(n.tagName) || n.isContentEditable || n.getAttribute('aria-hidden') === 'true') return;
        const d = getComputedStyle(n).display;
        if (d !== 'contents' && !visible(n)) return;
        if (strict && n !== root) {
          if (/^(NAV|ASIDE|FOOTER|FORM|DIALOG)$/.test(n.tagName) || n.tagName === 'HEADER' && root === document.body || /^(navigation|banner|complementary|contentinfo|search|dialog|toolbar|menu|menubar|button)$/.test(n.getAttribute('role') || '')) return;
          if (/^(UL|OL|DIV|SECTION)$/.test(n.tagName)) { // a list of links is a menu
            const all = size(n), links = [...n.querySelectorAll('a')]; if (links.length > 2 && links.reduce((s, a) => s + size(a), 0) > all * .7) return;
          }
        }
        if (n.tagName === 'BR') return flush();
        const block = BLOCK.test(d); if (block) flush();
        for (const k of n.shadowRoot ? n.shadowRoot.childNodes : n.tagName === 'SLOT' && n.assignedNodes().length ? n.assignedNodes() : n.childNodes) walk(k);
        if (block) flush(); else if (/^(TD|TH)$/.test(n.tagName)) line += ' ';
      };
      walk(root); flush(); return lines.join('\n');
    };
    const s = read(true); return s.length > 200 ? s : read(false);
  }

  // ---- translating a page in place
  const swapped = new Map(), marked = new WeakMap(); // group → what it was; text → what we wrote
  let groups = new Map(), nextGroup = 1;
  const LETTER = /\p{L}/u, KEEP = new Set(['CODE', 'PRE', 'KBD', 'SAMP', 'TEXTAREA', 'INPUT', 'SELECT', 'MATH', 'IFRAME']);
  // Text that reads as one piece: the words of a block with the links and bold parts in
  // it, split where a line or another block begins.
  function pieces(max) {
    const out = []; let group = null, size = 0;
    const end = () => {
      const g = group; group = null;
      if (!g || !g.nodes.some(n => LETTER.test(n.data)) || size >= max) return;
      const t = g.nodes.map((n, i) => (i ? `⟦${i}⟧` : '') + n.data.replace(/\s+/g, ' ')).join('').trim();
      size += t.length; const id = nextGroup++; groups.set(id, g); out.push({ i: id, t });
    };
    const walk = (n, block) => {
      if (n.nodeType === 3) {
        if (!n.data.trim() || marked.get(n) === n.data) return;
        if (!group) group = { block, nodes: [] };
        group.nodes.push(n); return;
      }
      if (n.nodeType !== 1) return;
      if (n.tagName === 'BR') return end();
      if (SKIP.has(n.tagName) || KEEP.has(n.tagName) || n.isContentEditable || n.translate === false || n.classList.contains('notranslate')) return;
      const d = getComputedStyle(n).display; if (d !== 'contents' && !visible(n)) return;
      const b = BLOCK.test(d) || /^(TD|TH|LI|BUTTON|OPTION)$/.test(n.tagName) || d.startsWith('inline-'); if (b) end();
      for (const k of n.shadowRoot ? n.shadowRoot.childNodes : n.childNodes) walk(k, b ? n : block);
      if (b) end();
    };
    if (document.body) walk(document.body, document.body); end();
    return { list: out, more: size >= max };
  }

  // Finds words on the page whatever the spacing and quotation marks, and shows them.
  const same = s => s.replace(/[\u2018\u2019\u201b]/g, "'").replace(/[\u201c\u201d\u201f]/g, '"').replace(/[\u2010-\u2015]/g, '-').toLowerCase();
  function showWords(text, part) {
    let all = ''; const at = []; // for each letter kept: its text node and place
    const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n; n = w.nextNode();) {
      if (SKIP.has(n.parentElement?.tagName)) continue;
      const s = same(n.data); for (let i = 0; i < s.length; i++) if (!/\s/.test(s[i])) { all += s[i]; at.push([n, i]); }
    }
    const want = same(text).split(/\s+/).filter(Boolean), tries = [want];
    if (part && want.length > 8) tries.push(want.slice(0, 8), want.slice(-8), want.slice(0, 5)); // the AI may have left something out
    for (const t of tries) {
      const q = t.join(''), i = q ? all.indexOf(q) : -1; if (i < 0) continue;
      const r = document.createRange(), [a, x] = at[i], [b, y] = at[i + q.length - 1]; r.setStart(a, x); r.setEnd(b, y + 1);
      const e = a.parentElement; if (!visible(e)) continue;
      e.scrollIntoView({ block: 'center' });
      try {
        const s = new CSSStyleSheet(); s.replaceSync('::highlight(kc-source){background:#ffd84d;color:#1a1500}');
        document.adoptedStyleSheets = [...document.adoptedStyleSheets, s]; CSS.highlights.set('kc-source', new Highlight(r));
        addEventListener('pointerdown', () => CSS.highlights.delete('kc-source'), { once: true });
      } catch { const g = getSelection(); g.removeAllRanges(); g.addRange(r); }
      return t === want ? 'whole' : 'part';
    }
    return '';
  }

  // ---- what the user may do with a page whatever its scripts say
  let free = false, preload = false, css = null;
  for (const k of ['contextmenu', 'copy', 'cut', 'selectstart', 'dragstart', 'beforecopy']) addEventListener(k, e => { if (free) e.stopImmediatePropagation(); }, true);
  // Copying that a page only forbids, without putting anything in its place, works anyway.
  addEventListener('copy', e => {
    const s = String(getSelection()); if (!free && e.defaultPrevented && s && e.isTrusted && !e.clipboardData.types.length) e.clipboardData.setData('text/plain', s);
  });
  // ---- what the browser may offer here
  // Written in which language: by its letters, then by its most common little words.
  const LITTLE = { en: 'the and of to in is that for with was are this', fr: 'le la les des et une dans est que pour pas sur avec', es: 'el los las que una por con para del como está pero', de: 'der die und das ist nicht ein eine mit von den auf', it: 'il di che è una per non sono della con gli anche', pt: 'o que não uma os para com são mais dos como ao', tr: 've bir bu için ile da çok olarak daha olan ne gibi', nl: 'de het een van en dat niet voor zijn met op aan' };
  function tongue() {
    const said = (document.documentElement.lang || '').toLowerCase().split(/[-_]/)[0], s = clean((article() || document.body?.innerText || '').slice(0, 6000)), n = r => (s.match(r) || []).length, all = n(/\p{L}/gu);
    if (all < 120) return '';
    const part = (r, l) => n(r) > all * .5 ? l : '';
    const other = n(/[\u3040-\u30ff]/g) > all * .1 ? 'ja' : part(/[\uac00-\ud7af]/g, 'ko') || part(/[\u4e00-\u9fff]/g, 'zh') || part(/[\u0400-\u04ff]/g, said && said !== 'en' ? said : 'ru') || part(/[\u0900-\u097f]/g, 'hi') || part(/[\u0370-\u03ff]/g, 'el') || part(/[\u0590-\u05ff]/g, 'he') || part(/[\u0e00-\u0e7f]/g, 'th');
    if (other) return other;
    if (n(/[\u0600-\u06ff]/g) > all * .5) return n(/[ٹڈڑےں]/g) > all * .01 ? 'ur' : n(/[پچژگ]/g) > all * .01 ? 'fa' : 'ar';
    const words = s.toLowerCase().split(/[^\p{L}]+/u), got = Object.entries(LITTLE).map(([l, w]) => { const set = new Set(w.split(' ')); return [l, words.filter(x => set.has(x)).length / words.length]; }).sort((a, b) => b[1] - a[1]);
    return got[0][1] > .06 && got[0][1] > got[1][1] * 1.3 ? got[0][0] : said;
  }
  const WALL = /subscribe (now )?(to|and) (continue|keep|read|unlock)|(continue|keep) reading (with|by|for) |to (continue|keep) reading,? |subscribers? only|this (article|story|content) is (for|only|exclusive)|already a subscriber|create (a|your) free account to|اشترك (الآن )?(لمتابعة|لقراءة|للقراءة|لمواصلة)|للمشتركين فقط/i;
  function about() {
    if (document.contentType === 'application/pdf') return { lang: '', kind: 'pdf', wall: false };
    const ld = [...document.querySelectorAll('script[type="application/ld+json"]')].map(s => s.textContent.slice(0, 200000)).join('\n'), type = t => new RegExp(`"@type"\\s*:\\s*(\\[[^\\]]*)?"${t}"`).test(ld), og = document.querySelector('meta[property="og:type"]')?.content || '';
    const fields = [...document.querySelectorAll('input, select, textarea')].filter(e => !/^(hidden|submit|button|search|image|reset)$/.test(e.type) && visible(e)), text = article(), big = [...document.querySelectorAll('video')].some(v => { const r = v.getBoundingClientRect(); return r.width * r.height > innerWidth * innerHeight * .2; });
    const kind = type('(Product|ProductGroup)') || /^product/.test(og) || document.querySelector('[itemtype$="schema.org/Product"]') ? 'shop' : type('VideoObject') && big || /^video/.test(og) ? 'video' : type('(\\w*Article|BlogPosting|Report)') || /^article/.test(og) || document.querySelectorAll('article').length === 1 && text.length > 1500 ? 'article' : fields.length >= 4 ? 'form' : text.length > 4000 && document.querySelectorAll('p').length > 8 ? 'article' : '';
    let wall = /"isAccessibleForFree"\s*:\s*"?false/i.test(ld);
    if (!wall) for (const e of document.querySelectorAll('[class*="paywall" i], [id*="paywall" i], [class*="regwall" i], [class*="subscribe" i], [class*="piano" i], [role=dialog], dialog')) { const r = e.getBoundingClientRect(); if (r.width > 200 && r.height > 80 && visible(e) && WALL.test((e.innerText || '').slice(0, 1500))) { wall = true; break; } }
    const alts = {}; for (const l of [...document.querySelectorAll('link[rel~=alternate][hreflang]')].slice(0, 200)) if (/^https:/.test(l.href)) alts[l.hreflang.toLowerCase()] ||= l.href;
    return { lang: tongue(), kind, wall, alts, login: fields.some(e => e.type === 'password'), ident: fields.length < 4 && fields.some(e => /username|webauthn/.test(e.autocomplete || '') || /^(identifier|loginfmt|username|login|userid|user)$/i.test(e.name)), out: !!wayIn() };
  }
  // What takes the user to signing in.
  const wayIn = () => [...document.querySelectorAll('a[href], button, [role=button]')].slice(0, 3000).find(e => /^(sign ?in|log ?in|تسجيل الدخول|دخول)$/i.test((e.innerText || e.getAttribute('aria-label') || '').trim()) && visible(e));
  // Where the user selected text, for the small bubble. Only real selections count, and the
  // words themselves stay here until something in the bubble is pressed.
  let shown = false, pickT = 0;
  addEventListener('drop', e => { if (e.isTrusted && e.dataTransfer?.files.length) say('gave'); }, true);
  const unpick = () => { clearTimeout(pickT); if (shown) { shown = false; say('sel:'); } };
  const pick = () => { clearTimeout(pickT); pickT = setTimeout(() => {
    const s = getSelection(), a = deepActive(); if (!s.rangeCount || s.isCollapsed || clean(String(s)).length < 2 || a?.isContentEditable || a && /^(INPUT|TEXTAREA)$/.test(a.tagName)) return unpick();
    const r = s.getRangeAt(0).getBoundingClientRect(), x = Math.max(0, r.left), y = Math.max(0, r.top), w = Math.min(innerWidth, r.right) - x, h = Math.min(innerHeight, r.bottom) - y; if (w <= 0 || h <= 0) return unpick();
    shown = true; say('sel:' + JSON.stringify({ x: x / innerWidth, y: y / innerHeight, w: w / innerWidth, h: h / innerHeight }));
  }, 220); };
  if (parent === top && self === top) {
    addEventListener('pointerup', e => { if (e.isTrusted && !e.button) pick(); }, true);
    addEventListener('keyup', e => { if (e.isTrusted && (e.shiftKey && /^(Arrow|Home|End|Page)/.test(e.key) || e.metaKey && e.key === 'a')) pick(); }, true);
    addEventListener('pointerdown', unpick, true); addEventListener('keydown', e => { if (!e.shiftKey && !e.metaKey) unpick(); }, true); addEventListener('scroll', unpick, { capture: true, passive: true }); addEventListener('resize', unpick);
  }
  // The user tried to select or copy and the page did not let them.
  let down = null, barred = false;
  const kept = () => { if (!barred && !free) { barred = true; say('nocopy'); } };
  const prose = e => { const p = e?.closest?.('p, li, td, h1, h2, h3, blockquote, article, pre'); return p && !e.closest('button, a, input, textarea, select, label, [draggable=true], [role=button], [contenteditable]') && clean(p.textContent).length > 40 ? p : null; };
  const shut = e => getComputedStyle(e).webkitUserSelect === 'none' || getComputedStyle(e).userSelect === 'none';
  addEventListener('pointerdown', e => { down = e.isTrusted && !e.button && !free && prose(e.target) ? { x: e.clientX, y: e.clientY, e: e.target, no: false } : null; }, true);
  addEventListener('selectstart', e => { if (down) setTimeout(() => { if (down && e.defaultPrevented) down.no = true; }); }, true);
  addEventListener('pointerup', e => { const d = down; if (!d || Math.hypot(e.clientX - d.x, e.clientY - d.y) < 40) return; setTimeout(() => { if (getSelection().isCollapsed && (d.no || shut(d.e))) kept(); down = null; }, 60); }, true);
  addEventListener('keydown', e => { if (e.isTrusted && e.metaKey && (e.key === 'c' || e.key === 'a') && !/^(INPUT|TEXTAREA)$/.test(deepActive()?.tagName || '')) setTimeout(() => { if (getSelection().isCollapsed && document.body && (shut(document.body) || [...document.querySelectorAll('article, main, p')].slice(0, 5).some(shut))) kept(); }, 60); }, true);
  addEventListener('contextmenu', e => { const p = e.isTrusted && !free && (prose(e.target) || e.target.tagName === 'IMG' && e.target); if (p) setTimeout(() => { if (e.defaultPrevented && document.elementFromPoint(e.clientX + 6, e.clientY + 6)?.closest('p, li, td, h1, h2, h3, blockquote, article, pre, img') === (prose(e.target) || e.target)) kept(); }, 250); }, true);
  // A page is fetched ahead when its link is pointed at: only on the same site, and never
  // where opening a link could do something.
  const acts = /log.?out|sign.?out|delete|remove|unsubscribe|add|buy|cart|checkout|order|confirm|accept|download|print|share|vote|like|follow|\.(zip|dmg|pdf|exe|pkg|mp[34])$/i, ahead = new Set();
  let over = 0;
  addEventListener('mouseover', e => {
    if (!preload || !e.isTrusted) return; clearTimeout(over);
    const a = e.target.closest?.('a[href]'); if (!a || a.target === '_blank' && !a.href || a.hasAttribute('download') || a.hasAttribute('onclick')) return;
    over = setTimeout(() => {
      let u; try { u = new URL(a.href); } catch { return; } u.hash = '';
      if (u.origin !== location.origin || !/^https?:$/.test(u.protocol) || u.href === location.href.split('#')[0] || acts.test(u.pathname + u.search) || ahead.has(u.href) || ahead.size > 60) return;
      ahead.add(u.href); const l = document.createElement('link'); l.rel = 'prefetch'; l.href = u.href; document.head?.append(l); setTimeout(() => l.remove(), 30000);
    }, 90);
  }, true);

  // ---- sponsors
  let jumps = null;
  const jump = e => {
    const v = e.target; if (!jumps || v.tagName !== 'VIDEO' || v.paused || v.closest?.('.ad-showing') || !location.href.includes(jumps.video)) return;
    const p = jumps.parts.find(([a, b]) => v.currentTime >= a && v.currentTime < b - .4 && !jumps.done.has(a)); if (!p) return;
    jumps.done.add(p[0]); // going back to it on purpose plays it
    v.currentTime = Math.min(p[1], (v.duration || p[1]) - .1); say('skipped');
  };
  addEventListener('timeupdate', jump, true);

  // Something typed here would be lost with the page.
  let wrote = false;
  addEventListener('input', e => { if (e.isTrusted) wrote = true; }, true);
  addEventListener('submit', () => { wrote = false; }, true);

  const mutations = { last: performance.now() };
  const flashes = new WeakSet(); // our own click highlight is not page activity
  const ours = r => r.type === 'childList' ? [...r.addedNodes, ...r.removedNodes].every(n => flashes.has(n)) : flashes.has(r.target);
  const watch = () => new MutationObserver(rs => { if (!rs.every(ours)) mutations.last = performance.now(); })
    .observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
  watch();

  addEventListener('click', () => { clickSeen = true; }, true);
  // Command-click and the middle button open a link in a new tab, also where a page handles its own links.
  const beside = e => {
    if (!e.isTrusted || !(e.type === 'click' ? e.metaKey && !e.ctrlKey && !e.altKey : e.button === 1)) return;
    const a = e.composedPath().find(n => n.tagName === 'A' && n.href); let u;
    try { u = a && new URL(a.href, location.href); } catch { }
    if (!a) { if (e.type === 'click') webkit.messageHandlers.kc.postMessage('beside:' + (e.shiftKey ? '1' : '0')); return; }
    if (!u || !/^https?:$/.test(u.protocol) || a.hasAttribute('download')) return;
    if ((a.getAttribute('href') || '').startsWith('#')) return; // a button, or a place on this page
    e.preventDefault(); e.stopImmediatePropagation();
    webkit.messageHandlers.kc.postMessage('beside:' + (e.shiftKey ? '1' : '0') + u.href);
  };
  for (const k of ['click', 'auxclick']) addEventListener(k, beside, true);
  // After a sign-in, a page the AI opened is no longer what anyone could see.
  const signin = pass => webkit.messageHandlers.kc.postMessage(pass ? 'password' : 'signin');
  addEventListener('input', e => { const t = e.composedPath()[0]; if (t?.tagName === 'INPUT' && isSecret(t)) signin(t.type === 'password'); }, true);
  addEventListener('submit', e => { const l = [...(e.target.elements || [])].filter(x => x.tagName === 'INPUT' && isSecret(x) && x.value); if (l.length) signin(l.some(x => x.type === 'password')); }, true);

  let hurried = null; // the player that is being saved, and whether it was silent
  let out = null, quiet = false; // the video in a window of its own; we took it back ourselves
  const say = s => webkit.messageHandlers.kc.postMessage(s);
  const worth = v => { const r = v.getBoundingClientRect(); return (r.width * r.height || 1) * (v.paused ? 1 : 1e7); };
  const videos = () => {
    const l = [], scan = r => { for (const e of r.querySelectorAll('*')) { if (e.shadowRoot) scan(e.shadowRoot); if (e.tagName === 'VIDEO' && e.readyState > 0 && e.videoWidth) l.push(e); } };
    scan(document);
    return l.sort((a, b) => worth(b) - worth(a));
  };

  // Streams this page loaded, oldest first. The browser's own list is soon full on a long feed.
  const streams = [], heard = l => { for (const e of l) if (/\.m3u8(\?|#|$)/i.test(e.name) && !streams.includes(e.name)) { streams.push(e.name); if (streams.length > 300) streams.shift(); } };
  try { new PerformanceObserver(l => heard(l.getEntries())).observe({ type: 'resource', buffered: true }); } catch { }
  const around = e => e.parentElement || e.getRootNode?.().host || null; // the element around this one, also out of a shadow
  const films = (kinds = /^VIDEO$/) => { const l = [], scan = r => { for (const e of r.querySelectorAll('*')) { if (e.shadowRoot) scan(e.shadowRoot); if (kinds.test(e.tagName)) l.push(e); } }; scan(document); return l; };
  const START = '[data-testid=playButton], button[aria-label^="Play" i], [role=button][aria-label^="Play" i]';
  // The video under a point, also when the site laid something over it, or what stands in its
  // place until it is started. A window that merely covers it does not count.
  const filmAt = (x, y, hit) => {
    const up = []; for (let e = hit; e; e = around(e)) up.push(e);
    const near = v => { for (let e = v; e; e = around(e)) { const i = up.indexOf(e); if (i >= 0) return i; } return 1e9; }, area = e => { const r = e.getBoundingClientRect(); return r.width * r.height; };
    const v = films().filter(v => { const r = v.getBoundingClientRect(); return r.width >= 80 && r.height >= 50 && x >= r.left && x <= r.right && y >= r.top && y <= r.bottom && v.checkVisibility({ visibilityProperty: true }); })
      .filter(v => { const i = near(v); return i === 0 || i < 1e9 && area(up[i]) < area(v) * 3; }).sort((a, b) => near(a) - near(b) || worth(b) - worth(a))[0];
    if (v) return v;
    for (const e of up.slice(0, 7)) { const r = e.getBoundingClientRect(); if (r.width > innerWidth * .95 && r.height > innerHeight * .95) break; if (r.width >= 160 && r.height >= 90 && e.querySelector('img, [style*="background-image"]') && e.querySelectorAll(START).length === 1 && e.querySelectorAll('article').length === 0) return e; }
    return null;
  };
  addEventListener('contextmenu', e => {
    if (!e.isTrusted || e.shiftKey) return; // with Shift the site's own menu comes
    const hit = e.composedPath()[0], v = filmAt(e.clientX, e.clientY, hit) || hit.closest?.(WATCH);
    if (!v) { const p = pictureAt(e.clientX, e.clientY, hit); if (p) say('clip:' + JSON.stringify({ ref: String(idOf(p)), pic: true })); return; }
    e.stopImmediatePropagation();
    say('clip:' + JSON.stringify({ ref: String(idOf(v)), locked: !!(v.mediaKeys || v.webkitKeys) }));
  }, true);
  const drawn = e => e.tagName === 'IMG' || e.tagName === 'CANVAS' || e.tagName === 'image' || /url\(/.test(getComputedStyle(e).backgroundImage);
  // The picture under a point, also below a cover; one large enough to hold words.
  const pictureAt = (x, y, hit) => {
    const fits = e => { const r = e.getBoundingClientRect(); return r.width >= 50 && r.height >= 16 && x >= r.left && x <= r.right && y >= r.top && y <= r.bottom; };
    for (let e = hit, n = 0; e && e !== document.body && n < 6; e = around(e), n++) { if (drawn(e) && fits(e)) return e; const i = [...e.querySelectorAll('img, canvas')].slice(0, 40).find(fits); if (i) return i; }
    return null;
  };

  // ---- parts of pages the user wants gone
  let goneSheet = null, goneList = [], goneNow = []; // the rules in use; parts without a lasting name, for now
  const conceal = list => {
    goneList = list;
    const drop = s => document.adoptedStyleSheets = document.adoptedStyleSheets.filter(x => x !== s); if (goneSheet) drop(goneSheet);
    const s = goneSheet = new CSSStyleSheet();
    // A rule that starts with ! was a window over the page, which then also could not be scrolled.
    for (const l of list) for (const r of l[0] === '!' ? [`${l.slice(1)}{display:none!important}`, `html:has(${l.slice(1)}), body:has(${l.slice(1)}){overflow:auto!important}`] : [`${l}{display:none!important}`]) try { s.insertRule(r, s.cssRules.length); } catch { }
    const put = () => { if (goneSheet === s && !document.adoptedStyleSheets.includes(s)) document.adoptedStyleSheets = [...document.adoptedStyleSheets, s]; };
    put(); for (const t of [300, 1500, 4000, 10000]) setTimeout(put, t); // some sites set their own in place of all
  };
  const ADVERT = /(^|[-_\s])(ads?|adv|advert\w*|sponsor\w*|promo\w*|banner\w*|dfp|gpt|taboola|outbrain|newsletter|popup|modal|overlay)([-_\s\d]|$)/i;
  const advert = e => ADVERT.test((e.id || '') + ' ' + (e.getAttribute('class') || '')) || /^(iframe|ins)$/i.test(e.tagName);
  const space = e => { const r = e.getBoundingClientRect(); return Math.max(0, r.width) * Math.max(0, r.height); };
  const core = e => e === document.body || e === document.documentElement || e.matches('main, [role=main]') || !!e.querySelector('main, [role=main], h1');
  // What a person means by "this": the advert or window around the point, else the part itself
  // with the boxes that only wrap it.
  const partAt = (x, y) => {
    const hit = document.elementFromPoint(x, y); if (!hit || core(hit)) return null;
    const up = []; for (let e = hit; e && !core(e) && up.length < 12; e = e.parentElement) up.push(e);
    const all = innerWidth * innerHeight, over = up.findLast(e => /fixed|sticky/.test(getComputedStyle(e).position) && !e.matches('header, nav') && !e.querySelector('header, nav'));
    let e = up.find(e => advert(e) && space(e) < all * .7) || over || hit;
    for (let p; (p = e.parentElement) && !core(p) && (space(p) <= space(e) * 1.35 || p.children.length === 1); ) e = p;
    return e === over || space(e) < all * .7 ? e : null;
  };
  // A name that is likely to be the same tomorrow: not one made up by a program.
  const lasting = s => s.length > 2 && s.length < 50 && /^[a-z][\w-]*$/i.test(s) && !/\d{3}|\d[a-z]+\d|^(css|sc|jsx|r|emotion)-|^x[a-z0-9]{5,}$|__?[A-Za-z0-9]{5,6}$/.test(s) && !(/[a-z]/.test(s) && /[A-Z]/.test(s) && /\d/.test(s));
  const namesOf = e => {
    const t = e.tagName.toLowerCase(), l = [], q = s => s.replace(/["\\]/g, '\\$&');
    if (e.id) { if (lasting(e.id)) l.push('#' + CSS.escape(e.id)); else { const p = e.id.match(/^[a-z][a-z_-]{5,}(?=[\d/])/i)?.[0]; if (p) l.push(`${t}[id^="${p}"]`); } }
    for (const k of ['data-testid', 'data-test', 'data-component', 'data-ad', 'aria-label', 'name', 'role']) { const v = e.getAttribute(k); if (v && v.length < 60 && !/\d{3}/.test(v)) l.push(`${t}[${k}="${q(v)}"]`); }
    const c = [...e.classList].filter(lasting); if (c.length) l.push(t + c.slice(0, 4).map(x => '.' + CSS.escape(x)).join(''));
    if (t === 'iframe') try { const u = new URL(e.src); if (/^http/.test(u.protocol)) l.push(`iframe[src^="${q(u.origin)}/"]`); } catch { }
    return l;
  };
  const ruleFor = e => {
    const count = s => { try { return document.querySelectorAll(s).length; } catch { return 0; } }, many = advert(e) ? 15 : 1;
    const good = s => { const n = count(s); return n > 0 && n <= many && ![...document.querySelectorAll(s)].some(core); };
    const mine = namesOf(e), own = mine.find(good); if (own) return own;
    for (let a = e.parentElement, path = '', c = e, n = 0; a && n < 8; c = a, a = a.parentElement, n++) {
      const same = [...a.children].filter(x => x.tagName === c.tagName); // in a list, the next visit has something else in this place
      path = path === null || same.length > 4 || n > 4 ? null : ' > ' + c.tagName.toLowerCase() + (same.length > 1 ? `:nth-of-type(${same.indexOf(c) + 1})` : '') + path;
      const anchor = a === document.body ? 'body' : namesOf(a).find(s => count(s) === 1); if (!anchor) continue;
      const s = mine.map(m => anchor + ' ' + m).find(good); if (s) return s;
      if (path && good(anchor + path)) return anchor + path;
    }
    return '';
  };

  // Crumples a picture of what was removed into a ball and throws it away. It is drawn in a
  // closed shadow root, where the page cannot reach it: the picture may show a frame of
  // another site.
  function crumple(img, x0, y0, x1, y1) {
    const w = x1 - x0, h = y1 - y0, box = document.createElement('div'), c = document.createElement('canvas'), k = Math.min(2, devicePixelRatio || 1), g = c.getContext('2d');
    box.style.cssText = 'all:initial!important;position:fixed!important;inset:0!important;z-index:2147483647!important;pointer-events:none!important'; box.setAttribute('aria-hidden', 'true');
    c.width = innerWidth * k; c.height = innerHeight * k; c.style.cssText = 'position:absolute;left:0;top:0;width:100%;height:100%'; box.attachShadow({ mode: 'closed' }).append(c); document.documentElement.append(box);
    const nx = Math.max(3, Math.min(10, Math.round(w / 45))), ny = Math.max(3, Math.min(9, Math.round(h / 40))), R = Math.max(16, Math.min(58, Math.sqrt(w * h) * .13)), cx = x0 + w / 2, cy = y0 + h / 2, rnd = (a, b) => a + Math.random() * (b - a);
    const pts = [], tris = [];
    for (let j = 0; j <= ny; j++) for (let i = 0; i <= nx; i++) {
      // The edges fold in first and end on the outside of the ball.
      const u = i / nx, v = j / ny, far = Math.hypot(u - .5, v - .5) / .71, a = Math.atan2(v - .5, u - .5) + rnd(-.9, .9), q = R * Math.sqrt(rnd(.1, 1));
      pts.push({ u: u * img.width, v: v * img.height, x: u * w - w / 2, y: v * h - h / 2, bx: Math.cos(a) * q, by: Math.sin(a) * q, late: (1 - far) * .3, jx: rnd(-1, 1), jy: rnd(-1, 1) });
    }
    for (let j = 0; j < ny; j++) for (let i = 0; i < nx; i++) { const a = j * (nx + 1) + i, b = a + 1, d = a + nx + 1, e = d + 1; for (const t of (i + j) % 2 ? [[a, b, d], [b, e, d]] : [[a, b, e], [a, e, d]]) tris.push({ t, shade: rnd(-.42, .3) }); }
    const CRUSH = 430, FLY = 520, way = cx < innerWidth / 2 ? 1 : -1, began = performance.now(), ease = t => t < .5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
    const gone = () => { box.remove(); img.close(); }; setTimeout(gone, CRUSH + FLY + 1500); // also in a page that is not on screen
    (function step() {
      const ms = performance.now() - began, f = Math.max(0, Math.min(1, (ms - CRUSH) / FLY)); g.setTransform(k, 0, 0, k, 0, 0); g.clearRect(0, 0, innerWidth, innerHeight); if (f >= 1) return gone();
      const on = Math.min(1, ms / CRUSH), turn = on * .35 * way + f * 5 * way, size = 1 - f * .55, mx = cx + way * f * innerWidth * .34, my = cy - Math.sin(Math.min(1, f * 1.15) * Math.PI * .62) * Math.min(260, innerHeight * .4) - f * f * 40, cs = Math.cos(turn) * size, sn = Math.sin(turn) * size;
      for (const p of pts) { const t = ease(Math.max(0, Math.min(1, (on - p.late) / .7))), wob = Math.sin(t * Math.PI) * Math.min(w, h) * .09, x = p.x + (p.bx - p.x) * t + p.jx * wob, y = p.y + (p.by - p.y) * t + p.jy * wob; p.px = mx + x * cs - y * sn; p.py = my + x * sn + y * cs; }
      g.globalAlpha = f > .7 ? (1 - f) / .3 : 1; 
      for (const { t: [a, b, d], shade } of tris) {
        const A = pts[a], B = pts[b], D = pts[d], mxx = (A.px + B.px + D.px) / 3, myy = (A.py + B.py + D.py) / 3, out = p => { const l = Math.hypot(p.px - mxx, p.py - myy) || 1; return [p.px + (p.px - mxx) / l * .7, p.py + (p.py - myy) / l * .7]; };
        g.save(); g.beginPath(); g.moveTo(...out(A)); g.lineTo(...out(B)); g.lineTo(...out(D)); g.closePath(); g.clip();
        const q = (B.u - A.u) * (D.v - A.v) - (D.u - A.u) * (B.v - A.v), m = (s, e, z) => [((e - s) * (D.v - A.v) - (z - s) * (B.v - A.v)) / q, ((z - s) * (B.u - A.u) - (e - s) * (D.u - A.u)) / q], [ax, cx2] = m(A.px, B.px, D.px), [by, dy] = m(A.py, B.py, D.py);
        g.transform(ax, by, cx2, dy, A.px - ax * A.u - cx2 * A.v, A.py - by * A.u - dy * A.v); g.drawImage(img, 0, 0); g.restore();
        const back = (B.px - A.px) * (D.py - A.py) - (D.px - A.px) * (B.py - A.py) < 0, s = (back ? -.3 : 0) + shade * on; // folds catch the light or lie in the dark
        if (Math.abs(s) > .02) { g.fillStyle = s < 0 ? `rgba(10,20,30,${-s})` : `rgba(255,255,255,${s})`; g.beginPath(); g.moveTo(A.px, A.py); g.lineTo(B.px, B.py); g.lineTo(D.px, D.py); g.fill(); }
      }
      requestAnimationFrame(step);
    })();
  }

  // Long numbers and codes in an address, which a stream often shares with its picture.
  const codes = s => (String(s).match(/[A-Za-z0-9_-]{10,}/g) || []).filter(t => !t.startsWith('eyJ') && (t.match(/\d/g) || []).length > 3);
  const clues = v => { const l = [v.poster]; for (let e = around(v), n = 0; e && n < 5 && e.querySelectorAll('video').length < 2; e = around(e), n++) for (const i of e.querySelectorAll('img')) l.push(i.currentSrc || i.src); return new Set(l.flatMap(codes)); };
  const streamsOf = v => { const mine = clues(v), l = streams.filter(s => codes(s).some(c => mine.has(c))); return { lists: l.length ? l : streams.slice(), sure: l.length > 0 }; };
  // What to call it: who posted it, the words with it and the day, when it is in a post.
  const named = v => {
    for (let e = around(v), n = 0; e && e !== document.body && n < 16 && e.querySelectorAll('video').length < 5; e = around(e), n++) {
      const t = e.querySelector('time'), l = (e.innerText || '').split('\n').map(clean).filter(s => s.length > 1), i = l.findIndex(s => /^@\w{2,}/.test(s));
      if (e.querySelectorAll('time').length > 2 || l.filter(s => /^@\w{2,}/.test(s)).length > 2) break; // no longer one post
      if (t || i > 0) {
        const who = i > 0 ? l[i - 1] : clean(e.querySelector('[rel=author], [itemprop=author], .author')?.innerText), said = l.slice(i + 1).filter(s => s !== who && s.length > 7 && /\p{L}{2}/u.test(s) && !/^@\w+$|^\d{1,2} \p{L}+ \d{4}$/u.test(s)), what = said.find(s => s.length > 15) || said[0] || '', day = /^\d{4}-\d\d-\d\d/.exec(t?.dateTime || '')?.[0] || '';
        if (who || what) return [who && [...who].slice(0, 30).join(''), what && (what.length > 60 ? what.slice(0, 61).replace(/\s+\S*$/, '') : what).slice(0, 60), day].filter(Boolean).join(' - ');
      }
      if (/^(ARTICLE|LI|FIGURE|SECTION|MAIN)$/.test(e.tagName) && e.querySelector('p, h1, h2, h3')) break;
    }
    return '';
  };
  // The name of the page, without the site's own and a count of messages. What a page tells
  // other sites about itself can be that of the page before.
  const pageName = () => { const o = clean(document.querySelector('meta[property="og:title"]')?.content), t = clean(document.title).replace(/^\(\d+\+?\) /, ''); return o && t.includes(o) ? o : t.replace(/ [-|–] [^-|–]{2,20}$/, '') || t; };
  const WATCH = 'a[href*="youtube.com/watch?"], a[href^="/watch?"], a[href^="/shorts/"], a[href*="youtube.com/shorts/"], a[href*="youtu.be/"]';
  const sourceOf = m => { if (m.currentSrc || m.src) return m.currentSrc || m.src; const s = m.querySelector('source')?.getAttribute('src'); try { return s ? new URL(s, location.href).href : ''; } catch { return ''; } };
  const facts = m => ({ sound: m.tagName === 'AUDIO' || (m.readyState > 0 && !m.videoWidth), src: sourceOf(m), live: !!m.srcObject && !sourceOf(m) || m.duration === Infinity, secs: isFinite(m.duration) ? m.duration : 0, locked: !!(m.mediaKeys || m.webkitKeys), high: m.videoHeight || 0 });

  let declining = false;
  let selling = false;
  const NO = ['#onetrust-reject-all-handler', '#CybotCookiebotDialogBodyButtonDecline', '#CybotCookiebotDialogBodyLevelButtonLevelOptinDeclineAll', '#didomi-notice-disagree-button', '.didomi-continue-without-agreeing',
    '.cmplz-btn.cmplz-deny', '.cky-btn-reject', '.iubenda-cs-reject-btn', '.klaro .cn-decline', '.osano-cm-denyAll', '#truste-consent-required', '#axeptio_btn_dismiss', '#tarteaucitronAllDenied2', '.fc-cta-do-not-consent',
    '#cookiescript_reject', '#ccc-reject-settings', '#ccc-notify-reject', '.cc-deny', '.cc-dismiss-deny', '#cookie-decline', '#rejectAll', '#reject-all', '#btn-cookie-decline', '[data-testid="reject-all"]', '[data-testid="cookie-policy-manage-dialog-btn-reject"]', '[data-cookiefirst-action="reject"]', '[data-tid="banner-decline"]', '.evidon-banner-declinebutton', '.cookie-consent-reject', '#sp-cc-rejectall-link', '[aria-label="Reject all"]', '#consent_reject', '.moove-gdpr-infobar-reject-btn', '.sp_choice_type_13', '#wt-cli-reject-btn', '.cm__btn[data-role="necessary"]', '[data-borlabs-cookie-actions="refuse"]'].join();

  // Any other banner: a button that says no, in a box on top of the page that asks about cookies.
  const SAYS_NO = /^(no,? (thanks|thank you)|(reject|decline|refuse|deny|disagree)( (all|cookies|all cookies|optional cookies|non-essential( cookies)?|and close|optional))?|i (do not|don.t) (accept|agree|consent)|(use |accept |allow )?(only )?(strictly )?(necessary|essential|required)( cookies)?( only)?|continue without (accepting|agreeing|consent)|(alle )?ablehnen|alles ablehnen|nur (notwendige|erforderliche)( cookies)?|(tout|tous) refuser|refuser( tout)?|continuer sans accepter|rechazar( (todo|todas|todas las cookies))?|rifiuta( (tutto|tutti))?|recusar( (tudo|todos))?|alles weigeren|weigeren|رفض( (الكل|الجميع|كل ملفات تعريف الارتباط))?|لا أوافق|الضرورية فقط)$/i;
  const ASKS = /cookie|consent|gdpr|ملفات تعريف الارتباط|الكوكيز/i;
  function refusal() {
    for (const b of document.querySelectorAll('button, [role=button], a[href="#"], a:not([href]), input[type=button], input[type=submit]')) {
      const t = clean(b.innerText || b.value).replace(/[.!→›]+$/, '').trim(); if (!t || t.length > 60 || !SAYS_NO.test(t) || !visible(b)) continue;
      for (let e = b.parentElement, i = 0; e && e !== document.body && i < 9; e = e.parentElement, i++) {
        const top = /^(fixed|sticky)$/.test(getComputedStyle(e).position) || /^(dialog|alertdialog)$/.test(e.getAttribute('role') || '') || e.tagName === 'DIALOG';
        if (top && ASKS.test(e.innerText) && e.innerText.length < 6000) return b;
      }
    }
    return null;
  }

  // "You are using Safari, which doesn't … [Upgrade to Torch]": an advert that goes by the name
  // every WebKit browser has to give. Only a small part of a page with more to it is taken away.
  const SELLS = /\b(you(['’]re| are)( currently)? using|your (current )?browser( is|:)) (apple )?safari\b/i;
  const OTHER = /^(upgrade|switch|change|move)( now)? to \S+|^(get|download|try|install|use) (google )?(torch|chrome|firefox|opera|edge|brave|vivaldi|yandex|utorrent)\b/i;
  function pitch() {
    for (const b of document.querySelectorAll('a, button, [role=button], input[type=button], input[type=submit]')) {
      if (!OTHER.test(clean(b.innerText || b.value)) || !visible(b)) continue;
      for (let e = b.parentElement, i = 0; e && e !== document.body && i < 6; e = e.parentElement, i++) {
        const t = clean(e.innerText); if (t.length > 320) break;
        if (!SELLS.test(t)) continue;
        while (e.parentElement && e.parentElement !== document.body && clean(e.parentElement.innerText) === t) e = e.parentElement;
        return clean(document.body.innerText).length > t.length + 40 && !e.querySelector('input:not([type=button]):not([type=submit]):not([type=hidden]), video') ? e : null;
      }
    }
    return null;
  }

  const setNative = (el, v) => {
    const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement : HTMLInputElement;
    Object.getOwnPropertyDescriptor(proto.prototype, 'value').set.call(el, v);
    el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: v }));
  };
  const scroller = el => {
    for (; el && el !== document.body && el !== document.documentElement; el = el.parentElement || el.getRootNode().host) {
      if (el.scrollHeight > el.clientHeight + 20 && /auto|scroll|overlay/.test(getComputedStyle(el).overflowY)) return el;
    }
    return document.scrollingElement || document.documentElement;
  };
  const deepActive = () => { let a = document.activeElement; while (a?.shadowRoot?.activeElement) a = a.shadowRoot.activeElement; return a; };
  const formText = el => {
    const f = el.form || el.closest('form');
    return f ? cut([...f.querySelectorAll('button,input[type=submit]')].map(name).join(' '), 200) : '';
  };
  const describe = el => ({
    role: role(el), name: name(el), text: cut(/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) ? (/^(submit|button)$/.test(el.type) ? el.value : '') : el.innerText, 200),
    opens: el.tagName === 'SUMMARY' || el.hasAttribute('aria-expanded') || /^(true|menu|listbox|dialog|tree|grid)$/.test(el.getAttribute('aria-haspopup') || ''),
    field: /^(TEXTAREA)$/.test(el.tagName) || el.isContentEditable || (el.tagName === 'INPUT' && !/^(submit|button|image|reset|file|checkbox|radio|range|color)$/.test(el.type)), tag: el.tagName, type: el.type || '', href: el.tagName === 'A' ? el.href : '',
    secret: isSecret(el), submits: (el.tagName === 'BUTTON' || el.tagName === 'INPUT') && el.type === 'submit' && !!el.form,
    disabled: !!el.disabled, method: (el.form || el.closest('form'))?.method || '', form: formText(el),
    formSecret: !![...((el.form || el.closest('form'))?.querySelectorAll('input') || [])].some(isSecret),
    search: el.type === 'search' || role(el) === 'searchbox' || (el.form || el.closest('form'))?.getAttribute('role') === 'search' || /^(q|query|search|s)$/i.test(el.name || ''),
  });

  globalThis.__kc = {
    snapshot({ offset = 0, max = 24000 }) {
      const text = outline(document.body);
      const s = document.scrollingElement || document.documentElement;
      return {
        doc, url: location.href, title: document.title, text: text.slice(offset, offset + max), total: text.length,
        scroll: Math.round(100 * s.scrollTop / Math.max(1, s.scrollHeight - innerHeight)), tall: s.scrollHeight > innerHeight + 10,
        w: innerWidth, h: innerHeight,
      };
    },
    where: () => ({ direct: parent === top, doc, url: location.href, title: document.title, w: innerWidth, h: innerHeight }),
    // What closing the page would cost: words typed, or something that is playing.
    busy() {
      if (wrote) return 'typed';
      const all = [], scan = r => { for (const e of r.querySelectorAll('*')) { if (e.shadowRoot) scan(e.shadowRoot); if (/^(VIDEO|AUDIO)$/.test(e.tagName)) all.push(e); } }; scan(document);
      return all.some(m => !m.paused && !m.ended) || document.pictureInPictureElement ? 'playing' : '';
    },
    // Whether nothing can be read, seen or used here, apart from perhaps a logo.
    blank() {
      if (document.readyState !== 'complete' || !document.body || document.contentType !== 'text/html' || document.body.innerText.trim()) return false;
      let room = 4000; const scan = r => { for (const e of r.querySelectorAll('*')) { if (!room--) return true; if (e.shadowRoot && scan(e.shadowRoot)) return true; if (/^(IMG|VIDEO|AUDIO|CANVAS|IFRAME|EMBED|OBJECT|INPUT|TEXTAREA|SELECT)$/.test(e.tagName) && visible(e)) return true; if (e.shadowRoot && [...e.shadowRoot.children].some(c => c.innerText?.trim())) return true; } return false; };
      return !scan(document.body);
    },
    // What the site keeps in this browser besides cookies, for sites the user stays signed in to.
    storage({ max = 6e6 }) {
      const o = {}; let n = 0;
      try { for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i), v = localStorage.getItem(k); n += k.length + v.length; if (n > max) return null; o[k] = v; } } catch { return null; }
      return { origin: location.origin, items: o };
    },
    // Its databases, packed as text. One that holds files or keys that cannot leave the browser
    // is left out.
    async databases({ max = 40e6 }) {
      if (!indexedDB.databases) return null;
      const b64 = b => { const u = new Uint8Array(b); let s = ''; for (let i = 0; i < u.length; i += 8192) s += String.fromCharCode(...u.subarray(i, i + 8192)); return btoa(s); };
      let left = max; const FULL = {}, list = [];
      const pack = (v, deep = 0) => {
        if (deep > 40) throw 0; if (left < 0) throw FULL;
        if (v === null || typeof v === 'boolean') return v;
        if (typeof v === 'string') { left -= v.length; return v; }
        if (typeof v === 'number') return Number.isFinite(v) && !Object.is(v, -0) ? v : ['n', String(v)];
        if (v === undefined) return ['u']; if (typeof v === 'bigint') return ['i', String(v)];
        left -= 8; const go = x => pack(x, deep + 1);
        if (Array.isArray(v)) return ['a', Array.from(v, go)]; // an array is always tagged
        if (v instanceof Date) return ['d', +v]; if (v instanceof Map) return ['m', [...v].map(([a, b]) => [go(a), go(b)])]; if (v instanceof Set) return ['s', [...v].map(go)];
        if (v instanceof ArrayBuffer) { left -= v.byteLength; return ['b', b64(v)]; }
        if (ArrayBuffer.isView(v)) { left -= v.byteLength; return ['v', v.constructor.name, b64(v.buffer.slice(v.byteOffset, v.byteOffset + v.byteLength))]; }
        const p = Object.getPrototypeOf(v); if (p !== null && Object.getPrototypeOf(p) !== null) throw 0; // a file, a key, …
        return ['o', Object.keys(v).map(k => { left -= k.length; return [k, go(v[k])]; })];
      };
      const done = r => new Promise((ok, no) => { r.onsuccess = () => ok(r.result); r.onerror = () => no(r.error); });
      for (const { name, version } of (await indexedDB.databases()).slice(0, 30)) {
        let db; try {
          const q = indexedDB.open(name); q.onupgradeneeded = () => q.transaction.abort(); // it was deleted just now
          db = await done(q); db.onversionchange = () => db.close();
          const names = [...db.objectStoreNames], stores = []; if (names.length) {
            const tx = db.transaction(names, 'readonly');
            for (const s of names) {
              const st = tx.objectStore(s), rows = []; let from, full = false; left = max;
              try {
                for (let n = 0; ; n += 100) { // in parts, so that a huge one is never held whole
                  const after = n ? IDBKeyRange.lowerBound(from, true) : undefined, [keys, all] = await Promise.all([done(st.getAllKeys(after, 100)), done(st.getAll(after, 100))]);
                  if (!keys.length) break; if (n > 1e5) throw FULL; from = keys[keys.length - 1];
                  all.forEach((v, i) => rows.push(st.keyPath === null ? [pack(v), pack(keys[i])] : [pack(v)]));
                }
              } catch (e) { if (e !== FULL) throw e; full = true; }
              stores.push({ name: s, path: st.keyPath, auto: st.autoIncrement, index: [...st.indexNames].map(i => { const x = st.index(i); return { name: i, path: x.keyPath, unique: x.unique, multi: x.multiEntry }; }), rows, size: full ? Infinity : max - left });
            }
          }
          list.push({ name, version, stores });
        } catch { } finally { db?.close(); }
      }
      // What does not fit goes without its largest parts, such as the text of articles, which a
      // site can fetch again. What the user put there is small, and losing all would be worse.
      let room = max; for (const s of list.flatMap(d => d.stores).sort((a, b) => a.size - b.size)) { if (s.size > room) s.rows = []; else room -= s.size; delete s.size; }
      return { origin: location.origin, list: list.sort((a, b) => a.name < b.name ? -1 : 1) };
    },
    // The site's icon as a small picture, made from what the page already holds: an icon written
    // into the page or the logo it shows. Only with ask is the site asked for its icon file.
    async icon({ ask = false }) {
      const size = 48, c = document.createElement('canvas'); c.width = c.height = size; const g = c.getContext('2d', { willReadFrequently: true });
      const draw = (i, w, h) => { try { g.clearRect(0, 0, size, size); const k = Math.min(size / w, size / h); g.drawImage(i, (size - w * k) / 2, (size - h * k) / 2, w * k, h * k); const d = g.getImageData(0, 0, size, size).data; let n = 0; for (let j = 3; j < d.length; j += 4) if (d[j] > 40) n++; return n > size * size * .12 ? c.toDataURL('image/png') : ''; } catch { return ''; } };
      const load = (u, cors) => new Promise(ok => { const i = new Image(), t = setTimeout(() => ok(''), 2500); if (cors) i.crossOrigin = 'anonymous'; i.onload = () => { clearTimeout(t); ok(draw(i, i.naturalWidth || size, i.naturalHeight || size)); }; i.onerror = () => { clearTimeout(t); ok(''); }; i.src = u; });
      const links = [...document.querySelectorAll('link[rel~="icon" i], link[rel~="apple-touch-icon" i]')].filter(l => l.href).sort((a, b) => /apple/i.test(b.rel) - /apple/i.test(a.rel) || (parseInt(b.sizes?.[0]) || 0) - (parseInt(a.sizes?.[0]) || 0));
      for (const l of links.filter(l => l.href.startsWith('data:image/')).slice(0, 3)) { const s = await load(l.href); if (s) return s; }
      const named = e => { for (let x = e, n = 0; x && n < 3; x = x.parentElement, n++) if (/logo|brand|site-?icon/i.test([x.id, x.getAttribute('class'), x.getAttribute('alt'), x.getAttribute('aria-label')].join(' ')) || x.tagName === 'A' && x.origin === location.origin && x.pathname === '/' && !x.search) return true; return false; };
      for (const e of [...document.querySelectorAll('img, svg')].slice(0, 80)) {
        const r = e.getBoundingClientRect(); if (r.width < 14 || r.width > 140 || r.width / r.height > 1.3 || r.width / r.height < .77 || r.top + scrollY > 260 || !visible(e) || !named(e)) continue;
        if (e.tagName === 'IMG') { const s = e.complete && e.naturalWidth > 15 ? draw(e, e.naturalWidth, e.naturalHeight) : ''; if (s) return s; continue; }
        if (e.querySelector('use, image, foreignObject') || e.querySelectorAll('*').length > 80) continue;
        const k = e.cloneNode(true), from = [e, ...e.querySelectorAll('*')], to = [k, ...k.querySelectorAll('*')]; k.setAttribute('xmlns', 'http://www.w3.org/2000/svg'); k.setAttribute('width', r.width * 2); k.setAttribute('height', r.height * 2);
        to.forEach((n, i) => { const q = getComputedStyle(from[i]); n.setAttribute('style', `fill:${q.fill};stroke:${q.stroke};stroke-width:${q.strokeWidth};color:${q.color}`); });
        const s = await load('data:image/svg+xml,' + encodeURIComponent(new XMLSerializer().serializeToString(k))); if (s) return s;
      }
      if (!ask) return '';
      // Only from the site itself, or from a place this page has loaded something from already.
      const met = new Set([location.origin, ...performance.getEntriesByType('resource').map(e => { try { return new URL(e.name).origin; } catch { return ''; } })]);
      for (const u of [...links.map(l => l.href), location.origin + '/favicon.ico'].filter(u => { try { return met.has(new URL(u).origin); } catch { return false; } }).slice(0, 3)) { const s = await load(u, true); if (s) return s; }
      return '';
    },
    kind: () => ({ type: document.contentType, url: location.href, agent: navigator.userAgent }),
    pieces: ({ max = 60000 }) => ({ url: location.href, title: document.title, lang: document.documentElement.lang, ...pieces(max) }),
    swap({ list, rtl, lang }) {
      let done = 0;
      for (const { i, t } of list) {
        const g = groups.get(i); if (!g || !g.nodes.every(n => n.isConnected)) continue;
        const part = []; let k = 0;
        for (const x of t.split(/(⟦\s*\d+\s*⟧)/)) { const m = x.match(/^⟦\s*(\d+)\s*⟧$/); if (m) k = +m[1]; else if (x.trim() || !part[k]) part[k] = (part[k] || '') + x; }
        const was = { block: g.block, dir: g.block.getAttribute('dir'), lang: g.block.getAttribute('lang'), nodes: g.nodes.map(n => [n, n.data]) };
        g.nodes.forEach((n, j) => {
          const lead = n.data.match(/^\s*/)[0], tail = n.data.match(/\s*$/)[0], s = (part[j] || '').trim();
          n.data = s ? lead + s + tail : ' '; marked.set(n, n.data);
        });
        if (g.block !== document.body) { g.block.dir = rtl ? 'rtl' : 'ltr'; g.block.lang = lang; }
        swapped.set(i, was); groups.delete(i); done++;
      }
      return done;
    },
    unswap() {
      for (const w of [...swapped.values()].reverse()) {
        for (const [n, s] of w.nodes) if (marked.get(n) === n.data) { n.data = s; marked.delete(n); }
        for (const k of ['dir', 'lang']) w[k] == null ? w.block.removeAttribute(k) : w.block.setAttribute(k, w[k]);
      }
      swapped.clear(); groups.clear();
    },
    loosen(o) {
      if (o.preload) preload = true;
      if (!o.free || free) return;
      free = true; css = new CSSStyleSheet(); css.replaceSync('*{-webkit-user-select:auto!important;user-select:auto!important}body,body *:not(button):not(input):not(a){-webkit-user-select:text!important;user-select:text!important;-webkit-touch-callout:default!important}');
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, css];
    },
    skip({ video, parts }) { jumps = { video, parts, done: new Set() }; },
    // The largest pictures, each with every address that may hold a larger one.
    pictures() {
      const out = [], seen = new Set(), web = u => { try { const x = new URL(u, location.href); return /^https?:$/.test(x.protocol) ? x.href : ''; } catch { return ''; } };
      const set = s => (s || '').split(/,\s+/).map(x => x.trim().split(/\s+/)).filter(x => x[0]).sort((a, b) => parseFloat(b[1] || 0) - parseFloat(a[1] || 0)).map(x => x[0]);
      for (const e of document.querySelectorAll('img, [style*="background-image"]')) {
        const r = e.getBoundingClientRect(), img = e.tagName === 'IMG', w = img ? e.naturalWidth : r.width, h = img ? e.naturalHeight : r.height; if (r.width * r.height < 12000 && w * h < 60000) continue;
        const l = []; for (const k of ['data-zoom-image', 'data-zoom-src', 'data-zoom', 'data-old-hires', 'data-full', 'data-full-src', 'data-fullsize', 'data-original', 'data-large', 'data-large_image', 'data-large-image', 'data-hires', 'data-src']) { const v = e.getAttribute(k); if (v && /^(https?:)?\/|^[\w./-]+\.(jpe?g|png|webp|avif)/i.test(v)) l.push(v); }
        const a = e.closest('a[href]')?.href; if (a && /\.(jpe?g|png|webp|avif|gif)(\?|$)/i.test(a)) l.push(a);
        if (img) { l.push(...set(e.srcset).slice(0, 1), ...[...(e.parentElement?.tagName === 'PICTURE' ? e.parentElement.querySelectorAll('source') : [])].flatMap(s => set(s.srcset).slice(0, 1)), e.currentSrc, e.src); }
        else l.push(e.style.backgroundImage.match(/url\(["']?([^"')]+)/)?.[1] || '');
        const src = [...new Set(l.map(web).filter(Boolean))]; if (!src.length || seen.has(src[0])) continue; seen.add(src[0]);
        out.push({ title: cut(e.alt || e.title || '', 80), w: Math.round(w), h: Math.round(h), src: src.slice(0, 6), size: Math.max(w * h, r.width * r.height) });
      }
      return { url: location.href, title: clean(document.title), agent: navigator.userAgent, list: out.sort((a, b) => b.size - a.size).slice(0, 8) };
    },
    words: ({ text, part = true }) => showWords(text, part),
    article: () => ({ url: location.href, title: clean(document.title), text: article().slice(0, 400000) }),
    selection: () => ({ url: location.href, text: String(getSelection()) }),
    info: ({ ref }) => describe(get(ref)),
    // What a field holds, and whether it can be put back as it was.
    value({ ref }) {
      const el = get(ref), t = el.tagName; if (isSecret(el)) return { doc, value: '', plain: false };
      if (t === 'SELECT') return { doc, value: clean(el.selectedOptions[0]?.text), plain: !el.multiple && !!el.selectedOptions[0] };
      if (t === 'INPUT' || t === 'TEXTAREA') return { doc, value: el.value, plain: true };
      return { doc, value: el.innerText || '', plain: !clean(el.innerText) };
    },
    about,
    focused() { const a = deepActive(); return a && a !== document.body ? describe(a) : null; },
    at({ x, y }) {
      let el = document.elementFromPoint(x, y);
      while (el?.shadowRoot?.elementFromPoint(x, y) && el.shadowRoot.elementFromPoint(x, y) !== el) el = el.shadowRoot.elementFromPoint(x, y);
      if (!el) return null;
      return describe(el.closest('a,button,input,select,textarea,[role],[onclick],label') || el);
    },
    async aim({ ref, flash }) {
      const el = get(ref);
      el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
      await new Promise(r => setTimeout(r, 30));
      const r = [...el.getClientRects()].find(r => r.width > 1 && r.height > 1) || el.getBoundingClientRect();
      const x = r.left + r.width / 2, y = r.top + r.height / 2;
      let hit = el.getRootNode().elementFromPoint?.(x, y);
      const ok = !!hit && (hit === el || el.contains(hit) || hit.contains(el) || [...(el.labels || [])].some(l => l.contains(hit)));
      if (flash) {
        const d = document.createElement('div');
        flashes.add(d);
        d.style.cssText = `all:initial;position:fixed;pointer-events:none;z-index:2147483647;left:${r.left - 4}px;top:${r.top - 4}px;width:${r.width + 8}px;height:${r.height + 8}px;box-sizing:border-box;border:2px solid #ff7a1a;border-radius:8px;box-shadow:0 0 0 4px #ff7a1a40`;
        document.documentElement.append(d);
        d.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 900, easing: 'ease-in' }).finished.finally(() => d.remove());
        setTimeout(() => d.remove(), 1200);
      }
      clickSeen = false;
      return { doc, x, y, ok, covered: !ok && hit ? `${role(hit)} ${JSON.stringify(name(hit))}` : '' };
    },
    clicked: () => ({ seen: clickSeen, doc }),
    click({ ref, double }) {
      const el = get(ref);
      const r = el.getBoundingClientRect();
      const o = { bubbles: true, cancelable: true, composed: true, view: window, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2, button: 0 };
      for (let i = 0; i < (double ? 2 : 1); i++) {
        for (const [C, t] of [[PointerEvent, 'pointerover'], [PointerEvent, 'pointerdown'], [MouseEvent, 'mousedown']]) el.dispatchEvent(new C(t, { ...o, buttons: 1, detail: i + 1 }));
        el.focus?.({ preventScroll: true });
        el.dispatchEvent(new PointerEvent('pointerup', o));
        el.dispatchEvent(new MouseEvent('mouseup', { ...o, detail: i + 1 }));
        el.click();
      }
      if (double) el.dispatchEvent(new MouseEvent('dblclick', { ...o, detail: 2 }));
    },
    hover({ ref }) {
      const el = get(ref);
      for (const [C, t] of [[PointerEvent, 'pointerover'], [PointerEvent, 'pointerenter'], [MouseEvent, 'mouseover'], [MouseEvent, 'mouseenter'], [MouseEvent, 'mousemove']])
        el.dispatchEvent(new C(t, { bubbles: !t.endsWith('enter'), composed: true, view: window }));
    },
    type({ ref, text, append }) {
      const el = get(ref);
      if (el.disabled || el.readOnly) throw new Error('that field is read-only');
      el.focus({ preventScroll: true });
      if (el.tagName === 'INPUT' && /^(date|time|month|week|datetime-local|color|range|number)$/.test(el.type)) {
        setNative(el, text);
        el.dispatchEvent(new Event('change', { bubbles: true }));
        if (el.value !== text) throw new Error(`the field rejected ${JSON.stringify(text)}; a ${el.type} field needs e.g. ${{ date: '2027-01-31', time: '14:30', month: '2027-01', week: '2027-W05', 'datetime-local': '2027-01-31T14:30', color: '#ff7a1a' }[el.type] || '42'}`);
        return { value: el.value };
      }
      const field = el.tagName === 'INPUT' || el.tagName === 'TEXTAREA';
      if (!field && !el.isContentEditable) throw new Error('that element is not a text field');
      if (field) append ? el.setSelectionRange?.(el.value.length, el.value.length) : el.select();
      else {
        const s = getSelection();
        s.selectAllChildren(el);
        if (append) s.collapseToEnd();
      }
      const want = (append ? (field ? el.value : el.innerText) : '') + text;
      if (text) document.execCommand('insertText', false, text); else document.execCommand('delete');
      if (field && el.value !== want && !(el.maxLength > 0) && clean(el.value).replace(/\D/g, '') !== want.replace(/\D/g, '')) setNative(el, want);
      el.dispatchEvent(new Event('change', { bubbles: true }));
      return { value: isSecret(el) ? '(hidden)' : cut(field ? el.value : el.innerText, 200) };
    },
    select({ ref, option }) {
      const el = get(ref);
      if (el.tagName !== 'SELECT') throw new Error('not a dropdown list; click it to open it, then read the page');
      const want = clean(option).toLowerCase(), all = [...el.options];
      const o = all.find(x => clean(x.text).toLowerCase() === want || x.value.toLowerCase() === want) || all.find(x => clean(x.text).toLowerCase().includes(want));
      if (!o) throw new Error(`no such option. Options: ${all.map(x => clean(x.text)).slice(0, 60).join(' | ')}`);
      el.multiple ? o.selected = true : el.value = o.value;
      if (!o.selected) o.selected = true;
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
      return { value: clean(o.text) };
    },
    focus({ ref }) { get(ref).focus({ preventScroll: true }); },
    key({ key, mods = [] }) { // fallback when the tab is in the background
      const el = deepActive() || document.body;
      const names = { enter: 'Enter', tab: 'Tab', escape: 'Escape', backspace: 'Backspace', delete: 'Delete', space: ' ', arrowup: 'ArrowUp', arrowdown: 'ArrowDown', arrowleft: 'ArrowLeft', arrowright: 'ArrowRight', home: 'Home', end: 'End', pageup: 'PageUp', pagedown: 'PageDown' };
      const k = names[key.toLowerCase()] || key;
      const o = { key: k, bubbles: true, cancelable: true, composed: true, shiftKey: mods.includes('shift'), ctrlKey: mods.includes('ctrl'), altKey: mods.includes('alt'), metaKey: mods.includes('cmd') };
      const go = el.dispatchEvent(new KeyboardEvent('keydown', o));
      if (go && k === 'Enter') { if (el.tagName === 'INPUT' && el.form) el.form.requestSubmit(); else if (/^(A|BUTTON)$/.test(el.tagName)) el.click(); }
      el.dispatchEvent(new KeyboardEvent('keyup', o));
    },
    async scroll({ ref, to, pages = 1 }) {
      const c = ref ? get(ref) : document.elementFromPoint(innerWidth / 2, innerHeight / 2);
      if (ref && !to) { c.scrollIntoView({ block: 'center', behavior: 'instant' }); return { at: 'element' }; }
      const s = scroller(c), before = s.scrollTop, h = s.clientHeight;
      if (to === 'top') s.scrollTop = 0; else if (to === 'bottom') s.scrollTop = s.scrollHeight;
      else s.scrollBy({ top: (to === 'up' ? -1 : 1) * pages * h * 0.85, behavior: 'instant' });
      await new Promise(r => setTimeout(r, 250));
      return { moved: Math.round(s.scrollTop - before), percent: Math.round(100 * s.scrollTop / Math.max(1, s.scrollHeight - h)) };
    },
    find({ text }) {
      const q = text.toLowerCase(), all = outline(document.body).split('\n'), out = [];
      all.forEach((l, i) => { if (l.toLowerCase().includes(q) && out.length < 30) out.push([all[i - 1], l, all[i + 1]].filter(Boolean).map(s => s.slice(0, 400)).join('\n')); });
      return { url: location.href, title: document.title, matches: out };
    },
    media({ ref, action, seconds }) {
      const m = ref ? get(ref) : document.querySelector('video,audio');
      if (!m?.play) throw new Error('no media player found');
      if (action === 'play') m.play(); else if (action === 'pause') m.pause();
      else if (action === 'mute') m.muted = true; else if (action === 'unmute') m.muted = false; else if (action === 'seek') m.currentTime = seconds;
      return { paused: m.paused, time: m.currentTime };
    },
    // Resolves once the DOM has been quiet for a moment, or after `max` ms.
    async settle({ quiet = 350, max = 4000 }) {
      const end = performance.now() + max;
      // Apps often pause on an empty shell before their content arrives.
      const size = () => document.body?.innerText.trim().length || 0, scripted = document.scripts.length > 0, late = end + 5000;
      const empty = () => size() < 300 && document.scripts.length > 3;
      while (performance.now() < end || (scripted && !size() && performance.now() < late)) {
        if (document.readyState !== 'loading' && (size() || !scripted) && performance.now() - mutations.last > (empty() ? 2000 : quiet)) break;
        await new Promise(r => setTimeout(r, 60));
      }
      return { url: location.href, title: document.title, ready: document.readyState };
    },
    async waitFor({ text, max = 15000 }) {
      const end = performance.now() + max, q = text.toLowerCase();
      while (performance.now() < end) {
        if (document.body?.innerText.toLowerCase().includes(q)) return true;
        await new Promise(r => setTimeout(r, 200));
      }
      return false;
    },
    // Where frames of other origins are, so screenshots can leave them out. `top`
    // counts frames directly on the page; any we cannot see are in closed shadow trees.
    covers() {
      const rects = [];
      let count = 0;
      const scan = (root, dx, dy, d) => {
        for (const el of root.querySelectorAll('*')) {
          if (el.shadowRoot) scan(el.shadowRoot, dx, dy, d);
          if (!/^(IFRAME|FRAME|OBJECT|EMBED)$/.test(el.tagName)) continue;
          if (!d) count++;
          const r = el.getBoundingClientRect();
          let inner = null;
          try { inner = el.contentDocument; } catch { }
          if (inner?.documentElement) scan(inner, dx + r.x + el.clientLeft, dy + r.y + el.clientTop, d + 1);
          else if (r.width && r.height) rects.push([dx + r.x, dy + r.y, r.width, r.height]);
        }
      };
      scan(document, 0, 0, 0);
      return { rects, top: count };
    },
    // Text on screen that may hold personal details, with where it is. The browser
    // decides which of it is, and covers that in screenshots.
    personal() {
      const re = /[\w.%+-]+@[\w.-]+\.[A-Za-z]{2,}|[A-Z]{2}\d{2}[A-Z0-9 ]{11,32}|[A-Z]{0,2}\+?\(?\d[\d ().-]{5,}\d/g, out = [];
      const plain = s => s.replace(/[٠-٩]/g, c => c.charCodeAt(0) - 0x660).replace(/[۰-۹]/g, c => c.charCodeAt(0) - 0x6f0).replace(/\u00a0/g, ' ');
      const scan = (root, win, dx, dy) => {
        const add = (text, before, rects) => {
          const r = [...rects].map(r => [dx + r.x, dy + r.y, r.width, r.height]).filter(r => r[2] && r[3] && r[1] < innerHeight && r[1] + r[3] > 0 && r[0] < innerWidth && r[0] + r[2] > 0);
          if (r.length && out.length < 2000) out.push({ text, before, rects: r });
        };
        const w = win.document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
        for (let n; n = w.nextNode();) {
          if (n.nodeType === 1) {
            if (n.shadowRoot) scan(n.shadowRoot, win, dx, dy);
            if (/^(INPUT|TEXTAREA)$/.test(n.tagName) && n.type !== 'password') { const v = plain(n.value || n.placeholder || ''); re.lastIndex = 0; if (re.test(v)) add(v, (n.ariaLabel || n.name || '') + ' ', [n.getBoundingClientRect()]); }
            if (/^I?FRAME$/.test(n.tagName)) { let d = null; try { d = n.contentDocument; } catch { } if (d?.documentElement) { const r = n.getBoundingClientRect(); scan(d.documentElement, d.defaultView, dx + r.x + n.clientLeft, dy + r.y + n.clientTop); } }
            continue;
          }
          const s = plain(n.data);
          for (const m of s.matchAll(re)) { const r = win.document.createRange(); r.setStart(n, m.index); r.setEnd(n, m.index + m[0].length); add(m[0], s.slice(Math.max(0, m.index - 40), m.index), r.getClientRects()); }
        }
      };
      scan(document.documentElement, window, 0, 0);
      return out;
    },
    // Video and sound on this page, and playlists it loaded.
    players() {
      const out = [], seen = new Set();
      heard(performance.getEntriesByType('resource'));
      for (const m of films(/^(VIDEO|AUDIO)$/)) {
        const f = facts(m), src = f.src, r = m.getBoundingClientRect();
        if (!src && !m.srcObject || seen.has(src)) continue;
        seen.add(src);
        out.push({ ...f, ...(/^http/.test(src) ? {} : streamsOf(m)), size: Math.round(r.width * r.height), title: named(m) || clean(m.title || m.getAttribute('aria-label') || '') });
      }
      for (const a of document.querySelectorAll('a[href]')) if (/\.(mp3|m4a|aac|wav|flac|ogg|oga|opus|mp4|m4v|mov|webm)(\?|#|$)/i.test(a.href) && !seen.has(a.href) && out.length < 40) { seen.add(a.href); out.push({ sound: /\.(mp3|m4a|aac|wav|flac|ogg|oga|opus)(\?|#|$)/i.test(a.href), src: a.href, link: true, secs: 0, size: 0, high: 0, title: cut(a.innerText || a.title, 80) }); }
      const og = k => document.querySelector(`meta[property="og:${k}"]`)?.content || '';
      return { url: location.href, title: clean(og('title') || document.title), agent: navigator.userAgent, players: out, lists: streams.slice(-20) };
    },
    // The video the user right-clicked. One that has not begun is started, without sound, so
    // that the page says where it comes from.
    async clip({ ref }) {
      let v = get(ref); const way = v.tagName === 'A' ? v : v.closest('a[href]') || around(v)?.closest('ytd-video-preview, ytm-video-preview')?.querySelector(WATCH);
      // A preview or a picture in a list: the video has a page of its own.
      if (way && (v.tagName === 'A' || !/^(http|data)/.test(sourceOf(v))) && /^https?:/.test(way.href) && way.href.split('#')[0] !== location.href.split('#')[0]) return { link: way.href, player: {} };
      const nap = () => new Promise(r => setTimeout(r, 150)), til = Date.now() + 9000, box = v.tagName === 'VIDEO' ? null : v;
      if (box) { box.querySelector(START)?.click(); while (Date.now() < til && !(v = films().find(x => box.contains(x)) || (box.isConnected ? null : films().find(x => !x.paused)))) await nap(); if (!v) throw new Error('it did not start'); }
      heard(performance.getEntriesByType('resource'));
      const idle = v.paused, mute = v.muted, at = v.currentTime || 0, ready = () => v.readyState > 0;
      if (!ready() && !/^(http|data)/.test(sourceOf(v))) {
        if (idle) { v.muted = true; v.play().catch(() => { }); }
        while (Date.now() < til && !ready()) await nap();
        if (idle) { v.pause(); v.muted = mute; v.currentTime = at; }
      }
      const f = facts(v);
      return { url: location.href, agent: navigator.userAgent, title: named(v) || clean(v.title) || pageName(), at, player: { ...f, ...(/^http/.test(f.src) ? {} : streamsOf(v)) } };
    },
    conceal({ list, back }) { if (back) for (const [e, was] of back === 'last' ? goneNow.splice(-1) : goneNow.splice(0)) e.style.display = was; conceal(list); },
    part({ x, y }) { // what remove would take, as far as it is on screen
      const r = partAt(x, y)?.getBoundingClientRect(); if (!r || matchMedia('(prefers-reduced-motion: reduce)').matches) return {};
      const l = Math.max(0, r.left), t = Math.max(0, r.top); return { x: l, y: t, w: Math.min(innerWidth, r.right) - l, h: Math.min(innerHeight, r.bottom) - t };
    },
    async remove({ x, y, pic }) {
      const e = partAt(x, y); if (!e) return { done: false };
      const r = e.getBoundingClientRect(); let img = null;
      if (pic) try { img = await createImageBitmap(new Blob([Uint8Array.from(atob(pic), c => c.charCodeAt(0))], { type: 'image/png' })); } catch { }
      const over = /fixed/.test(getComputedStyle(e).position) && space(e) > innerWidth * innerHeight * .2, stuck = [document.body, document.documentElement].some(b => getComputedStyle(b).overflowY === 'hidden');
      let sel = ruleFor(e); if (sel && over && stuck) sel = '!' + sel;
      goneNow.push([e, e.style.display]); e.style.setProperty('display', 'none', 'important');
      if (sel) conceal([...goneList, sel]);
      if (img) crumple(img, Math.max(0, r.left), Math.max(0, r.top), Math.min(innerWidth, r.right), Math.min(innerHeight, r.bottom));
      return { done: true, sel };
    },
    picked({ ref }) {
      const e = get(ref), r = e.getBoundingClientRect(), web = u => { try { const x = new URL(u, location.href); return /^https?:$/.test(x.protocol) ? x.href : ''; } catch { return ''; } };
      const src = e.tagName === 'IMG' ? [e.currentSrc, e.src] : [getComputedStyle(e).backgroundImage.match(/url\(["']?([^"')]+)/)?.[1] || ''];
      return { url: location.href, agent: navigator.userAgent, src: [...new Set(src.map(web).filter(Boolean))], x: r.x, y: r.y, w: r.width, h: r.height, wide: e.naturalWidth || e.width || 0, whole: r.left >= -1 && r.top >= -1 && r.right <= innerWidth + 1 && r.bottom <= innerHeight + 1 };
    },
    // The video a page is about, once it has begun to load.
    async main() { for (let n = 0; n < 60; n++) { const v = videos()[0]; if (v) return String(idOf(v)); await new Promise(r => setTimeout(r, 200)); } return ''; },
    // The address of the file, where a page names it beside a player fed in parts (TikTok).
    // The best there is; a video further down the feed has its own page, which names it too.
    async given({ src, secs }) {
      const KEY = '__UNIVERSAL_DATA_FOR_REHYDRATION__', here = document.getElementById(KEY)?.textContent; if (!here) return '';
      const l = videos(), v = l.find(v => src && sourceOf(v) === src) || l.find(v => secs && Math.abs(v.duration - secs) < .5), id = (v?.closest('[id^=xgwrapper]')?.id || location.pathname).match(/\d{15,}/)?.[0]; if (!id) return '';
      const read = t => {
        let it; try { it = JSON.parse(t).__DEFAULT_SCOPE__['webapp.video-detail'].itemInfo.itemStruct; } catch { } if (it?.id !== id) return '';
        const best = (it.video?.bitrateInfo || []).map(b => b.PlayAddr).filter(p => /^https?:/.test(p?.UrlList?.[0])).sort((a, b) => b.Width * b.Height - a.Width * a.Height || b.DataSize - a.DataSize)[0];
        return best?.UrlList[0] || it.video?.playAddr || '';
      };
      const now = read(here); if (now) return now;
      try { const t = await (await fetch(`/@_/video/${id}`, { signal: AbortSignal.timeout(8000) })).text(), at = t.indexOf('>', t.indexOf(`id="${KEY}"`)) + 1; return read(t.slice(at, t.indexOf('</script>', at))); } catch { return ''; }
    },
    // Brings a player to load all it has, from the start and without sound: as soon as a part
    // is there it goes to the end of it. Another length than expected is an advertisement.
    hasten({ secs }) {
      const far = v => secs ? Math.abs(v.duration - secs) : 0, v = videos().filter(v => !/^(http|data)/.test(sourceOf(v)) && isFinite(v.duration)).sort((a, b) => far(a) - far(b))[0]; if (!v) return { end: 0, all: 0 }; // the next ones may be loading already
      if (hurried && hurried.v !== v) { hurried.v.playbackRate = 1; hurried.v.muted = hurried.mute; hurried = null; }
      if (!hurried) hurried = { v, mute: v.muted }; v.muted = true;
      if (hurried.src !== v.currentSrc) { hurried.src = v.currentSrc; if (v.currentTime > 1) v.currentTime = 0; }
      if (v.paused && !v.ended) v.play().catch(() => { });
      v.playbackRate = 2; let end = 0;
      for (let i = 0; i < v.buffered.length; i++) if (v.buffered.start(i) <= v.currentTime + .3 && v.buffered.end(i) >= v.currentTime - .3) end = v.buffered.end(i);
      const ours = !secs || Math.abs(v.duration - secs) < 3, done = ours && end > v.duration - .6;
      if (!done && !v.seeking && end - v.currentTime > 3) v.currentTime = end - 1.5;
      return { end: ours ? end : 0, all: ours ? v.duration : 0, done, src: v.currentSrc };
    },
    // Afterwards the page is as the user left it.
    rest({ at }) { const h = hurried; hurried = null; if (!h) return; h.v.pause(); h.v.playbackRate = 1; h.v.muted = h.mute; h.v.currentTime = at || 0; },
    // How good a video is for the floating window: the one that plays, then the largest.
    floatable() { const v = videos()[0]; return v ? worth(v) : 0; },
    async float() {
      const v = videos()[0];
      if (!v) throw new Error('it is gone');
      v.disablePictureInPicture = false;
      if (!v.webkitSupportsPresentationMode?.('picture-in-picture')) throw new Error('its player does not allow it');
      if (v.paused) await v.play().catch(() => { });
      if (out !== v) {
        out = v;
        v.addEventListener('webkitpresentationmodechanged', () => {
          const mode = v.webkitPresentationMode;
          if (mode === 'picture-in-picture') { out = v; say('floaton'); }
          // Closing the window pauses it; sending it back does not.
          else if (out === v) { out = null; setTimeout(() => say(v.paused || quiet ? 'floatoff' : 'floatback'), 200); }
        });
      }
      quiet = false;
      v.webkitSetPresentationMode('picture-in-picture');
    },
    // Puts a sign-in where it belongs. Only the browser's own sheet calls this.
    enter() { const e = wayIn(); e?.click(); return !!e; },
    login({ user, pass, host }) {
      if (location.host.replace(/:\d+$/, '') !== host) return 'none';
      const all = [], dig = r => { for (const e of r.querySelectorAll('*')) { if (e.tagName === 'INPUT') all.push(e); if (e.shadowRoot) dig(e.shadowRoot); } }; dig(document);
      const open = all.filter(e => visible(e) && !e.disabled && !e.readOnly && !tucked(e, getComputedStyle(e))), told = (e, r) => r.test(e.autocomplete || '');
      const secret = open.filter(e => e.type === 'password'), p = secret.find(e => told(e, /current-password/)) || secret.find(e => !told(e, /new-password|one-time/));
      const names = open.filter(e => /^(text|email|tel)$/.test(e.type) && (!p || e.form === p.form) && !/search/i.test(e.name + e.id + (e.getAttribute('role') || '')));
      const before = names.filter(e => !p || e.compareDocumentPosition(p) & 4), n = names.find(e => told(e, /username|email/)) || (p ? before.at(-1) : names.find(e => e.type === 'email' || /user|mail|login|account|phone/i.test(e.name + e.id)));
      const put = (e, v) => { e.focus(); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(e, v); for (const k of ['input', 'change']) e.dispatchEvent(new Event(k, { bubbles: true, composed: true })); };
      const a = !!(n && user), b = !!(p && pass); if (a) put(n, user); if (b) put(p, pass);
      return a && b ? 'both' : a ? 'user' : b ? 'pass' : 'none';
    },
    // Presses "reject" on the cookie banners of well-known makers, never anything else.
    decline() {
      if (declining) return;
      declining = true;
      let tries = 0, pressed = 0;
      const look = () => {
        const b = document.querySelector(NO) || refusal() || document.querySelector('#usercentrics-root')?.shadowRoot?.querySelector('[data-testid="uc-deny-all-button"]');
        if (b && document.readyState !== 'loading') { b.click(); if (++pressed === 3) return; }
        if (++tries < 24) setTimeout(look, b ? 1000 : tries < 8 ? 250 : 750);
      };
      look();
    },
    unsell() {
      if (selling) return; selling = true; let tries = 0;
      const look = () => { const e = document.body && pitch(); if (e) e.style.setProperty('display', 'none', 'important'); if (++tries < 16) setTimeout(look, tries < 8 ? 250 : 750); };
      look();
    },
    unfloat() { quiet = true; out?.webkitSetPresentationMode('inline'); },
    hosts() {
      const o = {};
      for (const e of performance.getEntriesByType('resource')) { try { const h = new URL(e.name).host; if (h) o[h] = (o[h] || 0) + 1; } catch { } }
      return o;
    },
  };
  // A password field in use on a site that is new to the user deserves a word of caution.
  let warned = false;
  addEventListener('focusin', e => { if (!warned && e.isTrusted && e.target?.type === 'password') { warned = true; webkit.messageHandlers.kc.postMessage('pass'); } }, true);
  // Pages that pretend to be a virus alarm: an alarm, and someone to call or something to install.
  const alarm = /\b(your|this) (mac|macbook|computer|pc|iphone|ipad|device|system|browser) (is|has been|may be|was|might be) (\w+ )?(infected|blocked|locked|hacked|compromised|damaged)|\b(viruses|trojans?|spyware|malware|threats) (were |was |have been |has been )?(found|detected)|\b(apple|microsoft|windows|macos|defender) (security|support|virus) (alert|warning|center)|(do not|don.t) (shut ?down|restart|turn off) (your|this)/i;
  const lure = /\(?\b8[0-9]{2}\)?[-. ]?[0-9]{3}[-. ]?[0-9]{4}\b|call (now|us|apple|microsoft|support|immediately)|(scan|clean|repair|remove) (now|virus)|(install|download|update) (now|the|your)|[0-9]+ minutes? and [0-9]+ seconds?/i;
  const look = () => { const t = document.body?.innerText || ''; if (t.length < 5000 && alarm.test(t) && lure.test(t)) { webkit.messageHandlers.kc.postMessage('scam'); return true; } };
  if (window === window.top) addEventListener('load', () => look() || setTimeout(() => look() || setTimeout(look, 4000), 1200));
  // Tell the browser this frame exists so it can be read and controlled too.
  if (window !== window.top) webkit.messageHandlers.kc.postMessage(doc);
})();
