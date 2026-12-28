'use strict';

let other = null;
const isIn = (...names) => names.includes(other?.name);

const leftOut = () => [drawing.note, drawing.missing?.length && `${drawing.missing.length} parts outside the map, of ${drawing.total}`].filter(Boolean).join(' ');
function pressed() {
  const lit = !other || isIn('inside') ? state.whole ? 'system' : 'structure' : isIn('overview') && state.overview !== 'api' ? 'structure' : other.name;
  for (const n of Object.keys(OPENS)) {
    $(n).setAttribute('aria-pressed', n === lit);
    $(n).title = n === lit ? leftOut() : '';
  }
  chooser();
}
let turn = 0, isGoing = false;
async function look(route, body) {
  const mine = ++turn;
  isGoing = true;
  const data = await ask(route, body);
  if (mine !== turn) return;
  isGoing = false;
  return data;
}
function drop() {
  turn++;
  isGoing = false;
  other = null;
}
function enter(view) {
  drop();
  other = view;
  drawing = view.drawing;
  drawing.zones ||= [];
  pressed();
  scene.draw(drawing);
  scene.mark(marked(changes()), []);
  view.show();
}
function leave(then) {
  drop();
  drawing = state.painted || state.drawing || NOTHING;
  pressed();
  const place = scene.draw(drawing);
  for (const n of drawing.nodes) n.place = place[n.id];
  scene.mark(marked(changes()), []);
  then?.();
}
function marked(list) {
  if (isIn('system', 'structure', 'access', 'data', 'versions')) return [];
  if (!isIn('overview')) return list.map(c => c.node);
  const isTouched = (area, change) => area.requests.length ? area.requests.some(q => change.usedBy?.includes(q.text)) : area.classes.includes(change.name.split('.')[0]);
  return other.data.areas.filter(a => list.some(c => isTouched(a, c))).map(a => a.id);
}

const startsBySystem = () => state.system && !state.whole;
const home = () => startsBySystem() ? openSystem() : leave(cover);
const OPENS = {
  system: home,
  access: () => openAccess(),
  overview: () => openOverview(),
  structure: () => !state.whole ? leave(cover) : state.structure ? openStructure() : openOverview(),
  data: () => openTables(),
  versions: () => openVersions(),
};

async function openOverview(area = '') {
  const data = await look('/overview', { area });
  if (data?.drawing) enter({ name: 'overview', area, data, drawing: data.drawing, show: cover });
}
async function openStructure() {
  const data = await look('/structure');
  if (data) enter({ name: 'structure', data, drawing: data.drawing, show: cover });
}
async function openTables(around = '') {
  const data = await look('/tables', { around });
  if (data) enter({ name: 'data', around, data, drawing: data.drawing, show: cover });
}
async function openPlaces(places) {
  const inside = await look('/inside', { places });
  if (inside) enter({ name: 'inside', places, drawing: inside, show: cover });
}

async function obey({ view: name, places: [first] = [], places }) {
  if (name === 'code') return openPlaces(places);
  if (name === 'api' || name === 'overview') return openOverview(first ? `under /${first.replace(/^\/|\/$/g, '')}` : '');
  if (name === 'structure') return openStructure();
  if (name === 'access') return openAccess();
  if (name === 'system') return home();
  if (name === 'stranger') return openAccess();
  if (name === 'account' || name === 'checks') return openAccess(name);
  if (name === 'data') {
    await openTables(first);
    return first && isIn('data') && choose(`model-${first}`);
  }
  if (name === 'versions') return openVersions();
  leave(cover);
  if (name === 'changes') showChanges();
}
