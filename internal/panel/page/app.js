'use strict';

let view = cover;
const scene = createScene($('scene'), press, covered, () => unfold(wantsSide = false));

function covered() {
  const panel = $('panel'), folded = $('side').hidden, wide = !isNarrow();
  return { top: $('start').offsetHeight + 14, bottom: 78 + $('message').offsetHeight + (wide || folded ? 0 : panel.offsetHeight + 8), right: wide && !folded ? panel.offsetWidth + 14 : 0 };
}

async function analyze() {
  const box = $('destination'), go = $('go');
  if (!box.value.trim()) return box.focus();
  go.disabled = true;
  const r = await send('/analyze', 'POST', { destination: box.value });
  go.disabled = false;
  const said = await r.text();
  if (r.status >= 400) {
    return tell(el('p', 'note', said));
  }
  box.blur();
  $('message').textContent = said;
  if (said) return tellPlace();
  poll();
}

const isFolder = place => !!place && !/^(\w+:\/\/|[\w.-]+@)/.test(place);
function tellPlace() {
  const box = $('destination'), place = state.destination || '';
  const parts = place.split(/[\\/]/).filter(Boolean);
  box.title = place;
  box.value = isFolder(place) && parts.length > 2 ? `…/${parts.slice(-2).join('/')}` : place;
}

async function chooseFolder() {
  const pick = $('pick');
  pick.disabled = true;
  const r = await send('/folder', 'POST');
  pick.disabled = false;
  const answer = await r.text();
  if (r.status >= 400) {
    return tell(el('p', 'note', answer));
  }
  if (!answer) return;
  $('destination').value = answer;
  analyze();
}

let stripIs = '';
function strip() {
  const u = state.unread, doing = state.phase === 'working' ? [state.progress] : state.isDrawing ? ['Drawing'] : u?.by ? [u.by, u.done, u.turn] : null;
  if (JSON.stringify(doing) === stripIs) return;
  stripIs = JSON.stringify(doing);
  $('strip').replaceChildren(...(doing ? progress(...doing) : []));
  $('strip').hidden = !doing;
  scene.fit();
}

function progress(text, done, total) {
  const bar = el('progress');
  bar.setAttribute('aria-label', text);
  if (total) { bar.max = total; bar.value = done; }
  return [el('span', '', text, total && soft(` ${done} of ${total}`)), bar];
}

function show(fresh) {
  const old = state, before = drawing;
  const isAnother = fresh.destination !== old.destination, isReady = fresh.phase === 'ready', wasRead = fresh.reading !== old.reading;
  const hadStayed = old.phase === 'ready' && !isAnother && !before.path;
  state = fresh;
  if (other && (isAnother || !isReady || fresh.painted)) drop();
  drawing = other?.drawing || fresh.painted || fresh.drawing || NOTHING;
  pressed();
  if (isAnother) tellPlace();
  if (fresh.phase === 'empty' && old.version === undefined) $('destination').focus();
  showButtons();
  const redrawn = redraw(before, isReady);
  scene.mark(marked(changes()), wasRead ? marked(changes().filter(c => c.fresh)) : []);
  if (drawing.path) {
    if (!equal(drawing.path, before.path)) showPath();
    else if (redrawn) keepView();
  } else if (hadStayed && isReady || state.isDrawing && drawing.author && equal(shape(drawing), shape(before))) {
    keepView();
  } else cover();
  strip();
  if (fresh.drawingError && !old.drawingError) settings(true);
  if (!isReady) return;
  const isAsked = fresh.show && fresh.show.n !== old.show?.n, wasPointing = old.show || old.painted;
  if (isAsked) obey(fresh.show);
  else if (!isAnother && !fresh.show && !fresh.painted && wasPointing) home();
  else if (!other && (isAnother || old.phase !== 'ready') && startsBySystem() && !fresh.painted) openSystem();
  else if (other && (wasRead || isIn('versions') && !equal(fresh.checked, old.checked))) renew();
}

const equal = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const shape = d => [d.nodes.map(n => n.id), d.flows.map(f => [f.from, f.to])];

function showButtons() {
  $('access').hidden = !state.system;
  $('data').hidden = !state.data;
  $('overview').hidden = state.overview !== 'api';
  $('system').hidden = !state.system && !state.whole;
  $('structure').hidden = state.whole ? !state.structure && state.overview !== 'folders' : !state.drawing?.nodes.length;
  const count = changes().length;
  $('versions').hidden = !state.packages?.length;
  $('versions').classList.toggle('live', !!state.checked?.findings.length);
  $('changes').hidden = !count;
  $('changes').classList.toggle('look', (state.effects || []).some(e => e.look));
  $('changes').textContent = `${count} ${count === 1 ? 'change' : 'changes'}`;
}

function redraw(before, isReady) {
  if (equal(drawing, before)) return false;
  const place = scene.draw(drawing, drawing.nodes.some(n => before.nodes.some(o => o.id === n.id)));
  if (isReady && !other && drawing.nodes.some(n => !n.place)) send('/places', 'POST', place);
  for (const n of drawing.nodes) n.place = place[n.id];
  return true;
}

function renew() {
  if (isGoing) return void setTimeout(renew, 200);
  switch (other?.name) {
    case 'overview': return openOverview(other.area);
    case 'versions': return state.packages?.length ? openVersions() : leave(cover);
    case 'system':
    case 'access': return state.system ? renewSystem() : leave(cover);
    case 'structure': return openStructure();
    case 'inside': return openPlaces(other.places);
    case 'data': return state.data ? openTables(other.around) : leave(cover);
  }
}

function keepView() {
  const box = $('side'), tall = box.scrollTop, open = !box.hidden, wasOpen = box.querySelector('details')?.open, typed = box.querySelector('input'), isTyping = typed && document.activeElement === typed, wanted = wantsSide;
  wantsSide = open;
  view();
  wantsSide = wanted;
  const fold = box.querySelector('details'), input = box.querySelector('input');
  if (fold) fold.open = wasOpen;
  if (typed && input) input.value = typed.value;
  if (isTyping) input?.focus();
  box.scrollTop = tall;
  unfold(open);
}

function showPath() {
  const { steps } = drawing.path;
  if (steps.length === 1 && steps[0].node) choose(steps[0].node);
  else follow(drawing.path);
}

async function poll() {
  clearTimeout(clock);
  if (closed) return;
  const r = await send(`/state?version=${state.version ?? -1}`).catch(() => null);
  if (r?.status === 200) {
    show(await r.json());
  } else if (r?.status !== 204) {
    closed = true;
    return tell(title('Hierax is closed'), el('p', '', 'Open the program again and use the address shown in the terminal.'));
  }
  clock = setTimeout(poll, 700);
}

$('where').onsubmit = e => { e.preventDefault(); analyze(); };
$('go').onpointerdown = e => e.preventDefault();
$('destination').onfocus = () => {
  if ($('destination').value.startsWith('…/')) $('destination').value = state.destination;
  $('destination').select();
};
$('destination').onblur = () => { if ($('destination').value === state.destination) tellPlace(); };
$('pick').onpointerdown = e => e.preventDefault();
$('pick').onclick = chooseFolder;
$('gear').onclick = () => settings($('settings').hidden);
$('unfold').onclick = () => unfold(wantsSide = $('side').hidden);
for (const [name, open] of Object.entries(OPENS)) $(name).onclick = () => { wantsSide = false; return open(); };
$('changes').onclick = showChanges;
$('export').onclick = () => exports($('formats').hidden);
addEventListener('pointerdown', e => { if (!e.target.closest('#formats, #export')) exports(false); });
$('more').onclick = () => scene.zoom(1.35);
$('less').onclick = () => scene.zoom(1 / 1.35);
addEventListener('keydown', e => {
  if (e.key !== 'Escape') return;
  if (!$('formats').hidden) exports(false);
  else if (!$('settings').hidden) settings(false);
  else press(null);
});

document.fonts.load('600 15px Inter').then(() => scene.draw(drawing, true));
scene.draw(drawing);
cover();
poll();
