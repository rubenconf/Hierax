'use strict';

const STEP = 4.1;
const SPREAD = 2.6;
const GAP = 0.7;
const HALF = 0.85;
const EDGE = { screen: 0.16, data: 0.7, phone: 0.12, camera: 0.5 };

function stages(nodes, flows) {
  const stage = {};
  if (nodes.some(n => n.level)) {
    for (const n of nodes) stage[n.id] = n.level;
    return consecutive(stage);
  }
  for (const n of nodes) stage[n.id] = { screen: 0, backend: 1 }[n.kind] ?? 2;
  for (const f of flows) {
    if (stage[f.from] === 2 && nodes.some(n => n.id === f.from && n.kind === 'background')) stage[f.to] = Math.max(stage[f.to], 3);
  }
  return consecutive(stage);
}

function consecutive(stage) {
  const usedOnes = [...new Set(Object.values(stage))].sort((x, y) => x - y);
  for (const id in stage) stage[id] = usedOnes.indexOf(stage[id]);
  return stage;
}

function settle(row, wish) {
  row.sort((x, y) => wish.get(x) - wish.get(y));
  const between = (x, y) => (x.broad + y.broad) / 2;
  const forward = [], backward = [];
  row.forEach((x, i) => { forward[i] = i ? Math.max(wish.get(x), forward[i - 1] + between(row[i - 1], x)) : wish.get(x); });
  for (let i = row.length - 1; i >= 0; i--) {
    backward[i] = i < row.length - 1 ? Math.min(wish.get(row[i]), backward[i + 1] - between(row[i], row[i + 1])) : wish.get(row[i]);
  }
  row.forEach((x, i) => { x.b = (forward[i] + backward[i]) / 2; });
}

function arrange(nodes, flows) {
  const stage = stages(nodes, flows), rows = [], site = {};
  const put = (e, broad) => {
    const x = { broad, neighbors: [] };
    (rows[e] ??= []).push(x);
    x.b = rows[e].length * broad;
    return x;
  };
  for (const n of nodes) site[n.id] = put(stage[n.id], SPREAD);
  for (const f of flows) {
    let [from, to] = [f.from, f.to];
    if (stage[from] > stage[to]) [from, to] = [to, from];
    const chain = [site[from]];
    for (let e = stage[from] + 1; e < stage[to]; e++) chain.push(put(e, f.secondary ? GAP / 3 : GAP));
    chain.push(site[to]);
    chain.forEach((x, i) => i && (x.neighbors.push(chain[i - 1]), chain[i - 1].neighbors.push(x)));
  }
  for (let turn = 0; turn < 24; turn++) {
    for (const row of turn % 2 ? rows : rows.toReversed()) {
      settle(row, new Map(row.map(x => [x, x.neighbors.length ? average(x.neighbors.map(v => v.b)) : x.b])));
    }
  }
  return Object.fromEntries(nodes.map(n => [n.id, { column: stage[n.id], row: Math.round(site[n.id].b * 1000) / 1000 }]));
}
const average = numbers => numbers.reduce((s, x) => s + x, 0) / numbers.length;

function freeSpot(row, wish, broad) {
  const apart = x => (x.broad + broad) / 2;
  return [wish, ...row.flatMap(x => [x.b - apart(x), x.b + apart(x)])]
    .filter(b => row.every(x => Math.abs(x.b - b) > apart(x) - 0.01))
    .reduce((best, b) => Math.abs(b - wish) < Math.abs(best - wish) ? b : best);
}

function places(nodes, flows) {
  const r = {};
  for (const n of nodes) if (n.place) r[n.id] = n.place;
  if (!Object.keys(r).length) return arrange(nodes, flows);
  for (const n of nodes.filter(n => !n.place).sort((x, y) => (x.level || 0) - (y.level || 0))) {
    const before = flows.filter(f => f.to === n.id && r[f.from]).map(f => r[f.from]), after = flows.filter(f => f.from === n.id && r[f.to]).map(f => r[f.to]);
    const column = before.length ? Math.max(...before.map(p => p.column)) + 1
      : after.length ? Math.max(0, Math.min(...after.map(p => p.column)) - 1) : Math.max(...Object.values(r).map(p => p.column));
    const row = Object.values(r).filter(p => p.column === column).map(p => ({ b: p.row, broad: SPREAD }));
    const near = [...before, ...after];
    r[n.id] = { column, row: Math.round(freeSpot(row, near.length ? average(near.map(p => p.row)) : 0, SPREAD) * 1000) / 1000 };
  }
  return r;
}

function layout(nodes, flows, outlines = []) {
  const place = places(nodes, flows), rows = [], site = {};
  const [step, open] = roomy(outlines, range(STEP, 2 * STEP, 0.3).flatMap(s => range(1, 2.6, 0.1).map(o => [s, o])), ([s, o]) => i => [place[nodes[i].id].column * s, place[nodes[i].id].row * o]);
  const put = (stage, b, broad) => {
    const x = { stage, a: stage * step, b, broad };
    (rows[stage] ??= []).push(x);
    return x;
  };
  for (const n of nodes) site[n.id] = Object.assign(put(place[n.id].column, place[n.id].row * open, SPREAD), { edge: EDGE[n.shape] ?? EDGE[n.kind] ?? HALF });

  const chains = flows.map(f => {
    let [from, to] = [site[f.from], site[f.to]];
    const reversed = from.stage > to.stage;
    if (reversed) [from, to] = [to, from];
    const chain = [from];
    for (let e = from.stage + 1; e < to.stage; e++) {
      const last = chain.at(-1), broad = f.secondary ? GAP / 3 : GAP;
      chain.push(put(e, freeSpot(rows[e] || [], last.b + (to.b - last.b) / (to.stage - e + 1), broad), broad));
    }
    chain.push(to);
    return { chain, reversed };
  });

  const stretches = chains.flatMap(({ chain }) => chain.slice(1).map((a, i) => ({ from: chain[i], a, same: a.stage === chain[i].stage })));
  rows.forEach((_, e) => {
    const leaving = [...new Set(stretches.filter(t => t.from.stage === e).map(t => t.from))].sort((x, y) => y.b - x.b);
    leaving.forEach((x, i) => { x.lane = x.a + HALF + 0.35 + (step - 2 * HALF - 0.85) * (i + 0.5) / leaving.length; });
  });
  for (const x of rows.flat()) {
    for (const same of [true, false]) {
      const entering = stretches.filter(t => t.a === x && t.same === same).sort((s, t) => s.from.b - t.from.b);
      entering.forEach((t, i) => { t.enters = x.b + (x.edge === undefined ? 0 : (i - (entering.length - 1) / 2) * Math.min(0.32, 1.3 / entering.length) + (same ? 0.35 : 0)); });
    }
  }
  let k = 0;
  const lines = chains.map(({ chain, reversed }) => {
    const p = [];
    for (let i = 1; i < chain.length; i++) {
      const t = stretches[k++], edge = x => x.edge ?? 0;
      p.push([t.from.a + edge(t.from), t.from.b], [t.from.lane, t.from.b], [t.from.lane, t.enters]);
      p.push([t.a.a + (t.same ? 1 : -1) * edge(t.a), t.enters]);
    }
    return reversed ? p.reverse() : p;
  });
  return { site, lines, place };
}

function nest({ nodes, flows, zones = [] }) {
  const rooms = zones.filter(z => z.place), home = {}, joined = new Map(), numbered = flows.map((f, i) => ({ ...f, i, all: [f] }));
  for (const r of rooms) for (const id of r.nodes) home[id] = r.id;
  const up = id => home[id] ?? id, isDoor = n => n.shape === 'door', doors = nodes.filter(n => isDoor(n) && home[n.id]);
  const rank = f => ['enter', 'side', 'request', 'between'].indexOf(f.kind) >>> 0;
  if (!rooms.length) return { nodes, flows: numbered, up };
  for (const f of numbered) {
    const from = up(f.from), to = up(f.to), has = joined.get(`${from}>${to}`), back = joined.get(`${to}>${from}`);
    if (from === to) continue;
    if (back && !has) back.all.push(f.all[0]);
    else if (!has) joined.set(`${from}>${to}`, { ...f, from, to });
    else Object.assign(has, rank(f) < rank(has) ? { ...f, from, to, seen: f.seen || has.seen } : { seen: f.seen || has.seen, secondary: f.secondary && has.secondary }, { all: [...has.all, f.all[0]] });
  }
  const within = r => {
    const mine = nodes.filter(n => home[n.id] === r.id && !isDoor(n)), ids = new Set(mine.map(n => n.id));
    return { nodes: mine, grounds: r.grounds || [], flows: numbered.filter(f => ids.has(f.from) && ids.has(f.to)) };
  };
  return {
    up, flows: [...joined.values()],
    nodes: [...nodes.filter(n => !home[n.id]), ...rooms.map(r => ({
      id: r.id, chooses: doors.find(n => home[n.id] === r.id)?.id, kind: r.kind, name: r.name, role: r.role || '', ip: r.ip, what: r.role || '', parts: [], weight: 1, place: r.place, within: within(r) }))],
  };
}
