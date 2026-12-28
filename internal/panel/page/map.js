'use strict';

function release() {
  if (state.painted) send('/clear', 'POST').then(poll);
  else cover();
}

function chooseLine(f) {
  if (!f) return cover();
  const same = x => x.from === f.from && x.to === f.to && !x.shared === !f.shared;
  view = () => chooseLine(drawing.flows.find(same));
  scene.highlight([f.from, f.to], same);
  card();
}

function press(id, line) {
  if (id?.startsWith('name ')) { wantsSide = true; return showName(around, id.slice(5)); }
  const ground = id?.startsWith('ground ');
  if (ground && !$('side').hidden) id = null;
  wantsSide = !!id || line != null;
  if (ground && id) showGround(id.slice(7));
  else choose(id, line);
  if (!wantsSide) unfold(false);
  wantsSide = !$('side').hidden;
}

function reachedFrom(id) {
  const container = isIn('system', 'access') && other.data.system?.containers.find(c => `container-${c.id}` === id);
  return container ? container.reach.containers.map(c => `container-${c}`).filter(node) : [];
}

function choose(id, line) {
  if (!id && line != null) return chooseLine(drawing.flows[line]);
  if (!id) return release();
  view = () => choose(id);
  if (!node(id)) return cover();
  const area = other?.data?.areas?.find(a => a.id === id);
  if (area?.group) return openOverview(id);
  const near = drawing.flows.filter(f => !f.skips && (f.from === id || f.to === id));
  scene.highlight([id, ...near.filter(f => f.to === id || !f.wire).flatMap(f => [f.from, f.to]), ...reachedFrom(id)], f => near.includes(f));
  if (reaching()) wayTo(id);
  if (isIn('system', 'access', 'versions') && !inChecks()) return showPiece(id);
  card();
}

function showGround(name) {
  view = () => showGround(name);
  const zone = drawing.zones.find(z => z.kind === 'network' && z.name === name);
  if (!zone) return cover();
  scene.highlight(zone.nodes.filter(id => containerOf(id)), f => zone.nodes.includes(f.from) && zone.nodes.includes(f.to));
  card();
}

function follow(journey) {
  view = () => follow(drawing.path);
  if (!journey) return cover();
  const shown = journey.steps.map((p, i) => ({ ...p, n: i + 1 })), sites = shown.filter(p => p.node), stepsOf = f => shown.filter(p => p.cameFrom === f.from && p.node === f.to);
  scene.highlight([...sites.map(p => p.node), ...shown.map(p => p.cameFrom).filter(Boolean)], f => stepsOf(f).length > 0, sites.map(p => p.n),
    f => journey.trip && !journey.steps.some(p => p.ref) ? f.carries : stepsOf(f).map(p => p.fnName.split('.').at(-1)).join(', ') || f.carries);
  card();
  if (journey.trip) scene.travel(journey.steps);
}

function cover() {
  if (other && other.show !== cover) return other.show();
  view = cover;
  scene.highlight(null);
  rest();
}
