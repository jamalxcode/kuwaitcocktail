// Runs in every frame, in WebKit's isolated "kc" world: pages share the DOM with
// it but cannot see, call or tamper with these functions.
(() => {
  if (globalThis.__kc) return;
  const els = new Map(), ids = new WeakMap();
  let next = 1, clickSeen = false;
  const doc = Math.random().toString(36).slice(2);

  const clean = s => (s || '').replace(/\s+/g, ' ').trim();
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
    return cut(by || el.getAttribute('aria-label') || label || (field ? '' : el.innerText) || el.placeholder || el.title ||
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
    let line = '', mark = ''; // mark: heading or bullet waiting for its text
    const flush = () => { const s = line.replace(/[ \t\u00a0]+/g, ' ').trim(); if (s) { lines.push(mark + s); mark = ''; } line = ''; };
    const walk = (node, inside) => {
      if (node.nodeType === 3) { line += node.data.replace(/\s+/g, ' '); return; }
      if (node.nodeType !== 1 || SKIP.has(node.tagName)) return;
      const contents = getComputedStyle(node).display === 'contents';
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
      for (const k of kids) walk(k, false);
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

  const mutations = { last: performance.now() };
  const flashes = new WeakSet(); // our own click highlight is not page activity
  const ours = r => r.type === 'childList' ? [...r.addedNodes, ...r.removedNodes].every(n => flashes.has(n)) : flashes.has(r.target);
  const watch = () => new MutationObserver(rs => { if (!rs.every(ours)) mutations.last = performance.now(); })
    .observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
  watch();

  addEventListener('click', () => { clickSeen = true; }, true);
  // After a sign-in, a page the AI opened is no longer what anyone could see.
  const signin = () => webkit.messageHandlers.kc.postMessage('signin');
  addEventListener('input', e => { const t = e.composedPath()[0]; if (t?.tagName === 'INPUT' && isSecret(t)) signin(); }, true);
  addEventListener('submit', e => { if ([...(e.target.elements || [])].some(x => x.tagName === 'INPUT' && isSecret(x) && x.value)) signin(); }, true);

  let out = null, quiet = false; // the video in a window of its own; we took it back ourselves
  const say = s => webkit.messageHandlers.kc.postMessage(s);
  const worth = v => { const r = v.getBoundingClientRect(); return (r.width * r.height || 1) * (v.paused ? 1 : 1e7); };
  const videos = () => {
    const l = [], scan = r => { for (const e of r.querySelectorAll('*')) { if (e.shadowRoot) scan(e.shadowRoot); if (e.tagName === 'VIDEO' && e.readyState > 0 && e.videoWidth) l.push(e); } };
    scan(document);
    return l.sort((a, b) => worth(b) - worth(a));
  };

  let declining = false;
  const NO = ['#onetrust-reject-all-handler', '#CybotCookiebotDialogBodyButtonDecline', '#CybotCookiebotDialogBodyLevelButtonLevelOptinDeclineAll', '#didomi-notice-disagree-button', '.didomi-continue-without-agreeing',
    '.cmplz-btn.cmplz-deny', '.cky-btn-reject', '.iubenda-cs-reject-btn', '.klaro .cn-decline', '.osano-cm-denyAll', '#truste-consent-required', '#axeptio_btn_dismiss', '#tarteaucitronAllDenied2', '.fc-cta-do-not-consent',
    '#cookiescript_reject', '.moove-gdpr-infobar-reject-btn', '.sp_choice_type_13', '#wt-cli-reject-btn', '.cm__btn[data-role="necessary"]', '[data-borlabs-cookie-actions="refuse"]'].join();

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
    article: () => ({ url: location.href, title: clean(document.title), text: article().slice(0, 400000) }),
    selection: () => ({ url: location.href, text: String(getSelection()) }),
    info: ({ ref }) => describe(get(ref)),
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
      const out = [], lists = [], all = [], seen = new Set();
      const scan = r => { for (const e of r.querySelectorAll('*')) { if (e.shadowRoot) scan(e.shadowRoot); if (/^(VIDEO|AUDIO)$/.test(e.tagName)) all.push(e); } };
      scan(document);
      const web = u => { try { return new URL(u, location.href).href; } catch { return ''; } };
      for (const m of all) {
        const src = m.currentSrc || m.src || web(m.querySelector('source')?.getAttribute('src') || ''), r = m.getBoundingClientRect();
        if (!src && !m.srcObject || seen.has(src)) continue;
        seen.add(src);
        out.push({ sound: m.tagName === 'AUDIO' || (m.readyState > 0 && !m.videoWidth), src, live: !!m.srcObject && !src || m.duration === Infinity, secs: isFinite(m.duration) ? m.duration : 0, locked: !!(m.mediaKeys || m.webkitKeys), size: Math.round(r.width * r.height), high: m.videoHeight || 0, title: clean(m.title || m.getAttribute('aria-label') || '') });
      }
      for (const e of performance.getEntriesByType('resource')) if (/\.m3u8(\?|#|$)/i.test(e.name) && !lists.includes(e.name)) lists.push(e.name);
      for (const a of document.querySelectorAll('a[href]')) if (/\.(mp3|m4a|aac|wav|flac|ogg|oga|opus|mp4|m4v|mov|webm)(\?|#|$)/i.test(a.href) && !seen.has(a.href) && out.length < 40) { seen.add(a.href); out.push({ sound: /\.(mp3|m4a|aac|wav|flac|ogg|oga|opus)(\?|#|$)/i.test(a.href), src: a.href, link: true, secs: 0, size: 0, high: 0, title: cut(a.innerText || a.title, 80) }); }
      const og = k => document.querySelector(`meta[property="og:${k}"]`)?.content || '';
      return { url: location.href, title: clean(og('title') || document.title), agent: navigator.userAgent, players: out, lists: lists.slice(-20) };
    },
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
    // Presses "reject" on the cookie banners of well-known makers, never anything else.
    decline() {
      if (declining) return;
      declining = true;
      let tries = 0, pressed = 0;
      const look = () => {
        const b = document.querySelector(NO) || document.querySelector('#usercentrics-root')?.shadowRoot?.querySelector('[data-testid="uc-deny-all-button"]');
        if (b && document.readyState !== 'loading') { b.click(); if (++pressed === 3) return; }
        if (++tries < 24) setTimeout(look, b ? 1000 : tries < 8 ? 250 : 750);
      };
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
