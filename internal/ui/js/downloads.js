// ---- downloads
const loads = new Map();
const torFile = el('input', { type: 'file', accept: '.torrent', hidden: true, onchange: () => { const f = torFile.files[0]; torFile.value = ''; if (!f) return; if (f.size > 10 << 20) return toast('This is not a torrent file'); const r = new FileReader(); r.onload = () => post('torrentFile', { text: r.result }); r.readAsDataURL(f); } });
function drawLoads() {
  const l = [...loads.values()].reverse(), say = d => d.state === 'going' ? [kb(d.got) + (d.size > 0 ? ' of ' + kb(d.size) : ''), d.speed ? kb(d.speed) + '/s' : '', d.note].filter(Boolean).join(' · ') : d.state === 'failed' ? 'Failed: ' + d.error : d.state === 'stopped' ? 'Stopped' : kb(d.size || d.got);
  $('#loads').replaceChildren(el('header', {}, el('h1', {}, 'Downloads'), l.some(d => d.state !== 'going') ? el('button.btn', { style: 'margin-right:8px', onclick: () => { for (const d of l) if (d.state !== 'going') loads.delete(d.id); post('loadsClear'); drawLoads(); } }, 'Clear list') : null, met('torrent') ? el('button.btn', { style: 'margin-right:8px', onclick: () => torFile.click() }, 'Open a torrent file') : null, torFile, el('button.btn', { onclick: () => show('loads') }, 'Done')),
    el('p', {}, 'This list is forgotten when you quit. The files stay.' + (met('torrent') ? ' To download a magnet link, click it or paste it in the address bar.' : '')),
    ...(l.length ? l.map(d => el('div.ld', {}, el('b', { dir: 'auto' }, d.name), el('small', {}, [d.from, say(d)].filter(Boolean).join(' · ')), d.state === 'going' ? el('button.btn', { onclick: () => post('loadDo', { id: d.id, text: 'stop' }) }, 'Cancel') : d.state === 'done' || d.state === 'saved' ? el('button.btn', { onclick: () => post('loadDo', { id: d.id, text: 'show' }) }, 'Show in Finder') : null,
      d.state === 'going' ? el('progress', d.size > 0 ? { max: d.size, value: d.got } : {}) : null)) : [el('p', {}, 'Nothing downloaded yet.')]));
}

