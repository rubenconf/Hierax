'use strict';

const SIDE = 62;
const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
const isometric = (a, b, tall = 0) => [(a - b) * SIDE, (a + b) * SIDE / 2 - tall];

function svg(kind, attributes = {}, ...inside) {
  const e = document.createElementNS('http://www.w3.org/2000/svg', kind);
  for (const k in attributes) e.setAttribute(k, attributes[k]);
  e.append(...inside);
  return e;
}
const polygon = (cls, dots, ground) => svg('polygon', { class: cls, points: dots.map(p => p.join()).join(' '), ...(ground ? { 'data-ground': ground } : {}) });
const where = network => network.address.replace(/^\w+:\/\//, '').split('/')[0];
const crop = (text, n) => text.length > n ? text.slice(0, n - 1) + '…' : text;
const pen = document.createElement('canvas').getContext('2d');
function widthOf(text, weight, size) {
  pen.font = `${weight} ${size}px Inter, "Segoe UI Variable Text", "Segoe UI", sans-serif`;
  return pen.measureText(text).width;
}

function fit(text, room, size = 9.5) {
  if (widthOf(text, 400, size) <= room) return text;
  while (text && widthOf(text + '…', 400, size) > room) text = text.slice(0, -1);
  return text + '…';
}

function box(ma, mb, low, tall) {
  const p = (a, b, z) => isometric(a, b, z);
  return [
    polygon('left', [p(-ma, mb, low), p(ma, mb, low), p(ma, mb, tall), p(-ma, mb, tall)]),
    polygon('right', [p(ma, mb, low), p(ma, -mb, low), p(ma, -mb, tall), p(ma, mb, tall)]),
    polygon('up', [p(-ma, -mb, tall), p(ma, -mb, tall), p(ma, mb, tall), p(-ma, mb, tall)]),
  ];
}

function face(ma, mb, tall, ...inside) {
  const [x, y] = isometric(ma, mb, tall);
  return svg('g', { transform: `matrix(1 -.5 0 1 ${x} ${y})` }, ...inside);
}

const shapes = {
  screen(n) {
    const tall = 46 + 17 * Math.max(2, Math.min(5, n.parts.length)), mb = 0.95, broad = 2 * mb * SIDE;
    const inside = [svg('rect', { class: 'glass', x: 4, y: 20, width: broad - 8, height: tall - 25 })];
    for (let i = 0; i < 3; i++) inside.push(svg('circle', { class: 'dot', cx: 11 + i * 9, cy: 10.5, r: 2.6 }));
    n.parts.slice(0, 5).forEach((part, i) => inside.push(
      svg('rect', { class: 'stroke', x: 10, y: 28 + i * 17, width: 8, height: 8, rx: 2 }),
      svg('text', { class: 'detail', x: 23, y: 36 + i * 17 }, crop(part, 19))));
    return { tall, pieces: [...box(0.16, mb, 0, tall), face(0.16, mb, tall, ...inside)] };
  },
  backend(n) {
    const tall = 46 + n.weight * 9, inside = [];
    n.parts.slice(0, Math.floor((tall - 10) / 17)).forEach((part, i) => inside.push(
      svg('rect', { class: 'line-row', x: 5, y: 7 + i * 17, width: 2 * HALF * SIDE - 10, height: 14, rx: 2 }),
      svg('text', { class: 'detail', x: 9, y: 17.5 + i * 17 }, crop(part, 21))));
    return { tall, pieces: [...box(HALF, HALF, 0, tall), face(HALF, HALF, tall, ...inside)] };
  },
  address(n, most = 6) {
    const rows = n.parts.slice(0, most), tall = 16 + 17 * Math.max(2, rows.length), inside = [];
    rows.forEach((part, i) => {
      const [, method, rest] = part.match(/^(\S+) ?(.*)$/), y = 8 + i * 17, broad = method === '-' ? 0 : Math.max(41, method.length * 6.5);
      if (broad) inside.push(svg('rect', { class: `method ${method.toLowerCase()}`, x: 5, y, width: broad, height: 14, rx: 2 }), svg('text', { class: 'verb', x: 5 + broad / 2, y: y + 10.5 }, method));
      inside.push(svg('text', { class: 'detail', x: 9 + broad, y: y + 10.5 }, fit(rest, 2 * HALF * SIDE - 14 - broad)));
    });
    return { tall, pieces: [...box(HALF, HALF, 0, tall), face(HALF, HALF, tall, ...inside)] };
  },
  class: n => shapes.address(n, 10),
  addresses(n) {
    const f = shapes.address(n), low = -f.tall - 5;
    f.pieces.push(svg('g', { transform: `translate(0 ${low + f.tall})` }, ...box(HALF, HALF, f.tall, f.tall + 7)));
    return { tall: f.tall + 12, pieces: f.pieces };
  },
  start(n) {
    const f = shapes.backend({ ...n, weight: 1 }), y = -f.tall;
    f.pieces.push(svg('path', { class: 'sign', d: `M-16 ${y - 9}L20 ${y}L-16 ${y + 9}Z` }));
    return f;
  },
  external(n) {
    const f = shapes.backend({ parts: n.parts.slice(0, 2), weight: 0 });
    f.pieces.at(-1).querySelectorAll('.line-row').forEach(e => e.remove());
    return f;
  },
  machine(n) {
    const tall = 92, broad = 2 * HALF * SIDE, inside = [];
    for (let i = 0; i < 4; i++) inside.push(svg('rect', { class: 'line-row', x: 6, y: 8 + i * 20, width: broad - 12, height: 15, rx: 3 }), ...(n.parts[i] ? [] : [svg('path', { class: 'slot', d: `M14 ${15.5 + i * 20}h${broad * 0.45}` })]), svg('circle', { class: i % 3 ? 'dot' : 'rec', cx: broad - 14, cy: 15.5 + i * 20, r: 2.6 }));
    n.parts.slice(0, 4).forEach((part, i) => inside.push(svg('text', { class: 'detail', x: 11, y: 19 + i * 20 }, fit(part, broad - 34))));
    return { tall, pieces: [...box(HALF, HALF, 0, tall), face(HALF, HALF, tall, ...inside)] };
  },
  internet() {
    const r = 52, cy = -r - 6;
    return { tall: 2 * r + 6, pieces: [svg('circle', { class: 'right', r, cy }), svg('path', { class: 'ring', d: `M${-r} ${cy}h${2 * r}M0 ${cy - r}v${2 * r}` }),
      svg('ellipse', { class: 'ring', rx: r * 0.5, ry: r, cy }), svg('ellipse', { class: 'ring', rx: r, ry: r * 0.45, cy })] };
  },
  plate: n => ({ tall: 14, pieces: [...box(HALF, 0.5, 0, 14)] }),
  door: n => ({ tall: 22, pieces: [...box(HALF, HALF, 0, 22)] }),
  router() {
    const tall = 24, rod = b => { const [x, y] = isometric(-0.5, b, tall); return svg('path', { class: 'rod', d: `M${x} ${y}v-40` }); };
    return { tall: tall + 34, pieces: [rod(-0.4), rod(0.4), ...box(0.6, 0.8, 0, tall)] };
  },
  phone() {
    const tall = 112, mb = 0.46, broad = 2 * mb * SIDE;
    return { tall, pieces: [...box(0.12, mb, 0, tall), face(0.12, mb, tall,
      svg('rect', { class: 'glass', x: 4, y: 9, width: broad - 8, height: tall - 22, rx: 4 }),
      svg('circle', { class: 'rec', cx: broad / 2, cy: 46, r: 9 }),
      svg('circle', { class: 'dot', cx: broad / 2, cy: tall - 7, r: 3 }))] };
  },
  camera() {
    const tall = 60, m = 0.5, middle = m * SIDE;
    return { tall, pieces: [...box(m, m, 0, tall), face(m, m, tall,
      svg('circle', { class: 'glass', cx: middle, cy: 30, r: 20 }), svg('circle', { class: 'lens', cx: middle, cy: 30, r: 11 }))] };
  },
  data(n) {
    const disks = Math.max(2, Math.min(5, n.parts.length)), tall = 14 + disks * 17, rx = 62, ry = 31;
    const pieces = [svg('path', { class: 'right', d: `M${-rx} ${-tall}V0A${rx} ${ry} 0 0 0 ${rx} 0V${-tall}Z` })];
    for (let i = 1; i < disks; i++) {
      const y = -tall + i * tall / disks;
      pieces.push(svg('path', { class: 'ring', d: `M${-rx} ${y}A${rx} ${ry} 0 0 0 ${rx} ${y}` }));
    }
    n.parts.slice(0, disks).forEach((part, i) => pieces.push(
      svg('text', { class: 'detail', 'text-anchor': 'middle', y: -tall + ry + 13 + i * tall / disks }, crop(part, 20))));
    pieces.push(svg('ellipse', { class: 'up', cy: -tall, rx, ry }));
    return { tall: tall + 4, pieces };
  },
  table(n) {
    const tall = 14 + 17 * Math.max(1, n.parts.length), inside = [];
    n.parts.forEach((part, i) => {
      const sign = part[0], y = 7 + i * 17;
      inside.push(svg('rect', { class: 'line-row', x: 5, y, width: 2 * HALF * SIDE - 10, height: 14, rx: 2 }),
        svg('text', { class: `detail${sign === '#' ? ' mark-key' : ''}`, x: 9, y: y + 10.5 }, fit((sign === '>' ? '→ ' : '') + part.slice(2), 2 * HALF * SIDE - 18)));
    });
    return { tall, pieces: [...box(HALF, HALF, 0, tall), face(HALF, HALF, tall, ...inside)] };
  },
  background(n) {
    const pieces = [];
    for (let i = 0; i < 4; i++) pieces.push(...box(HALF, HALF, i * 19, i * 19 + 12));
    n.parts.slice(0, 4).forEach((part, i) => pieces.push(
      face(HALF, HALF, (3 - i) * 19 + 12, svg('text', { class: 'detail', x: 6, y: 9.6 }, crop(part, 21)))));
    return { tall: 69, pieces };
  },
};

const under = n => [n.role, n.ip].filter(Boolean).join(' · ');
const outlineOf = (n, { tall } = (shapes[n.shape] || shapes[n.kind])(n)) => outline(n, tall, Math.max(widthOf(crop(n.name, 30), 600, 15), widthOf(under(n), 500, 12)) + 26);

const AWAY = 14, SLANT = { right: '1 -.5 1 .5', left: '1 .5 -1 .5' };
function awayFrom([x, y], [[x0, y0], [x1, y1]]) {
  const [w, h] = [x1 - x0, y1 - y0], u = Math.max(0, Math.min(1, ((x - x0) * w + (y - y0) * h) / (w * w + h * h || 1)));
  return Math.hypot(x - x0 - u * w, y - y0 - u * h);
}
const isCovered = ([x, y], { segments, boxes }) => boxes.some(([x0, y0, x1, y1]) => x > x0 && x < x1 && y > y0 && y < y1) || segments.some(s => awayFrom([x, y], s) < AWAY);
function quietSpot([a0, a1, b0, b1], long, rows, onWay) {
  const base = i => rows > 1 ? 0.02 + 0.38 * (i + 1) : -0.12;
  const at = (side, s, i, up = 0) => side === 'right' ? isometric(a1 + base(i) - up, b1 - 0.15 - s) : isometric(a0 + 0.15 + s, b1 + base(i) - up);
  let best = null;
  for (const side of ['right', 'left']) {
    const room = (side === 'right' ? b1 - b0 : a1 - a0) - 0.3 - long;
    for (let s = 0; !s || s <= room; s += 0.25) {
      const seen = range(0, rows - 1, 1).flatMap(i => range(0, long, 0.15).map(t => at(side, s + t, i, 0.12)));
      const cost = seen.filter(p => isCovered(p, onWay)).length + s * 0.1 + (side === 'left' ? 0.5 : 0);
      if (!best || cost < best.cost) best = { cost, side, room: room - s, dots: range(0, rows - 1, 1).map(i => at(side, s, i)), seen };
    }
  }
  return { ...best, crossed: best.seen.some(p => isCovered(p, { segments: onWay.segments, boxes: [] })) };
}

const asNetwork = name => /network$/i.test(name) ? name : `${name} network`;

function createScene(canvas, onChoose, covered, onDrag) {
  const world = canvas.appendChild(svg('g')), brush = createBrush(canvas, world);
  let view = canvas.getBoundingClientRect();
  let nodes = {}, cables = [], box0 = [0, 0, 1, 1], touched = false, up = id => id;
  let openers = [], signs = [], edges = [], fits = 1, most = 4;
  let camera = { x: 0, y: 0, z: 1 }, asked = 0;
  const get = id => nodes[id] || nodes[up(id)];

  function tag(text, cls, x, y, big, below) {
    const broad = Math.max(widthOf(text, big ? 600 : 500, big ? 15 : 13), below ? widthOf(below, 500, 12) : 0) + (big ? 26 : 20), tall = below ? 42 : big ? 28 : 24;
    return svg('g', {},
      svg('rect', { class: cls === 'name' ? 'plate' : `${cls}-box`, x: x - broad / 2, y: y - tall / 2, width: broad, height: tall, rx: Math.min(14, tall / 2) }),
      svg('text', { class: cls, x, y: y + (below ? -2 : 5) }, text), ...(below ? [svg('text', { class: 'role', x, y: y + 14 }, below)] : []));
  }

  function path(dots) {
    const p = dots.map(([a, b]) => isometric(a, b)).filter((q, i, t) => !i || Math.hypot(q[0] - t[i - 1][0], q[1] - t[i - 1][1]) > 1);
    let d = `M${p[0]}`;
    const points = [p[0]];
    for (let i = 1; i < p.length - 1; i++) {
      const towards = q => {
        const span = Math.hypot(q[0] - p[i][0], q[1] - p[i][1]), r = Math.min(13, span / 2) / span;
        return [p[i][0] + (q[0] - p[i][0]) * r, p[i][1] + (q[1] - p[i][1]) * r];
      };
      const from = towards(p[i - 1]), to = towards(p[i + 1]);
      d += `L${from}Q${p[i]} ${to}`;
      points.push(from, [0, 1].map(j => (from[j] + 2 * p[i][j] + to[j]) / 4), to);
    }
    points.push(p.at(-1));
    return { d: d + `L${p.at(-1)}`, points };
  }
  function along(points, lasts, ahead) {
    const spans = points.slice(1).map((q, i) => Math.hypot(q[0] - points[i][0], q[1] - points[i][1])), whole = spans.reduce((t, x) => t + x, 0);
    return seconds => {
      let left = (seconds + ahead) % lasts / lasts * whole, i = 0;
      while (i < spans.length - 1 && left > spans[i]) left -= spans[i++];
      const [p, q] = [points[i], points[i + 1] || points[i]], u = left / (spans[i] || 1);
      return [p[0] + (q[0] - p[0]) * u, p[1] + (q[1] - p[1]) * u];
    };
  }

  function socket(flow, dots, i) {
    const [x, y] = isometric(...dots.at(-1)), text = flow.network ? where(flow.network) : flow.port === 'free' ? 'free port' : `port ${flow.port}`;
    return svg('g', { class: 'port', 'data-i': i, transform: `translate(${x} ${y})` }, ...box(0.09, 0.3, 0, 26), tag(text, 'socket', 0, -44, false));
  }

  function cable(flow, dots, i) {
    const { d, points } = path(dots);
    const tip = ([a, b], [before]) => {
      const s = Math.sign(a - before) || 1;
      return polygon('tip', [[a, b], [a - s * 0.26, b - 0.15], [a - s * 0.26, b + 0.15]].map(q => isometric(...q)));
    };
    const g = svg('g', { class: `cable${flow.seen ? '' : ' inferred'}${flow.secondary ? ' secondary' : ''}${flow.shared ? ' shared' : ''}${flow.against ? ' against' : ''}${flow.wire ? ' wire' : ''}${flow.kind ? ` k-${flow.kind}` : ''}`, 'data-i': i },
      svg('path', { class: 'via', d }),
      svg('path', { class: 'touch', d }),
      tip(dots.at(-1), dots.at(-2)), ...(flow.both ? [tip(dots[0], dots[1])] : []));
    if (flow.closed) {
      g.classList.add('closed');
    } else if (!still && !flow.wire) {
      const span = dots.reduce((t, q, j) => j ? t + Math.abs(q[0] - dots[j - 1][0]) + Math.abs(q[1] - dots[j - 1][1]) : 0, 0);
      g.track = along(points, 1.5 + span * 0.35, i * 0.7);
    }
    return g;
  }

  const depth = ([z, ...rest]) => Math.max(0, ...rest.map((o, i) => o.nodes.every(id => z.nodes.includes(id)) ? 1 + depth(rest.slice(i)) : 0));
  function zone({ name, nodes: ids, nets = [], says = [], ranges = [], ip }, site, holds, onWay) {
    const network = nets.length > 0, onDocker = name === 'DOCKER' || name === 'KUBERNETES', edge = network ? onDocker ? 1.2 : 1.5 : 1.45 + holds * 0.6, as = ids.map(id => site[id].a), bs = ids.map(id => site[id].b);
    const [a0, a1, b0, b1] = [Math.min(...as) - edge, Math.max(...as) + edge, Math.min(...bs) - edge, Math.max(...bs) + edge];
    const plain = name === name.toUpperCase() && !network ? (name[0] + name.slice(1).toLowerCase()).replace(/^Mcp/, 'MCP') : name, title = [network && !onDocker ? asNetwork(plain) : plain, ...(network ? says.slice(0, -1) : []), ...(ip ? [ip] : [])].join(' · ');
    const edgeLong = (b1 - b0) * SIDE - 20, several = nets.length > 1 && name.split(' + ').length === nets.length, rows = several ? name.split(' + ').map((n, i) => [asNetwork(n), ranges[i], i === nets.length - 1 && says.slice(0, -1).filter(s => !ranges.some(r => r.split(', ').includes(s))).join(' · ')].filter(Boolean).join(' · ')) : [title];
    const corners = [[a0, b0], [a1, b0], [a1, b1], [a0, b1]].map(q => isometric(...q));
    const long = Math.max(...rows.map(text => widthOf(text, 600, 17))), small = Math.max(0.72, Math.min(1, edgeLong / long)), most = several ? Math.min(0.9, small) : small < 1 ? small : Math.max(1, edgeLong / 2.6 / long);
    const spot = quietSpot([a0, a1, b0, b1], long * Math.min(most, 1.4) / SIDE, rows.length, onWay);
    onWay.boxes.push(...spot.seen.map(([x, y]) => [x - 12, y - 12, x + 12, y + 12]));
    return { corners, title, pieces: [
      ...nets.map((n, i) => polygon(`zone net net-${n % 6}`, [[a0, b0], [a1, b0], [a1, b1], [a0, b1]].map(([a, b], j) => isometric(a + (j % 3 ? -i : i) * 0.12, b + (j < 2 ? i : -i) * 0.12)), onDocker ? '' : `ground ${name}`)),
      ...(network ? [] : [polygon(`zone ${name.toLowerCase().replaceAll(' ', '-')}`, corners)]),
      ], names: rows.map((text, i) => {
        const [x, y] = spot.dots[i];
        const t = svg('text', { class: `zone-name${spot.crossed ? ' crossed' : ''}${network && !onDocker ? ` of-net net-${nets[i] % 6}` : ''}`, transform: `matrix(${SLANT[spot.side]} ${x} ${y})`, ...(network && !onDocker ? { 'data-ground': `ground ${name}` } : {}) }, text);
        t.most = Math.min(most, Math.max(several ? Math.min(0.9, small) : small, (long * Math.min(most, 1.4) + spot.room * SIDE) / long));
        edges.push(t);
        return t;
      }) };
  }

  function stage(...inside) {
    const ground = [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([a, b]) => [a * HALF, b * HALF]), high = q => isometric(...q, 34);
    return svg('g', { class: 'within' }, polygon('floor', ground.map(q => isometric(...q))),
      ...[[0, 1], [0, 3]].map(([p, q]) => polygon('wall', [isometric(...ground[p]), isometric(...ground[q]), high(ground[q]), high(ground[p])])), ...inside);
  }
  function tiles(all, opener) {
    const drawn = all.map(n => (shapes[n.shape] || shapes[n.kind])(n)), outlines = all.map((n, i) => outlineOf(n, drawn[i])), columnsFor = ([right, front]) => Math.ceil(Math.sqrt(all.length * front / right));
    const [right, front] = roomy(outlines, range(2.2, 7, 0.4).flatMap(r => range(2.2, 7, 0.4).map(f => [r, f])), t => i => [i % columnsFor(t) * t[0], Math.floor(i / columnsFor(t)) * t[1]]);
    const columns = columnsFor([right, front]), rows = Math.ceil(all.length / columns), small = 2 * HALF / Math.max(columns * right, rows * front, 2 * right);
    opener.small = opener.e * small;
    return stage(svg('g', { transform: `scale(${small})` }, ...all.map((n, i) => {
      const [x, y] = isometric((i % columns - (columns - 1) / 2) * right, (Math.floor(i / columns) - (rows - 1) / 2) * front), { tall, pieces } = drawn[i];
      return svg('g', { class: `tile ${n.kind} ${n.shape || ''}`, transform: `translate(${x} ${y})` }, ...pieces, tag(crop(n.name, 22), 'name', 0, -tall - 40, true));
    })));
  }
  function sign(parent, x, y, e, part, ...label) {
    const g = tag(label[0], 'name', 0, label[1] ? -22 : -15, true, label[1]);
    if (part.port) g.lastChild.classList.add('port-name');
    const box = g.firstChild, at = name => +box.getAttribute(name);
    signs.push({ g, x, y, e, broad: at('width'), high: at('height'), up: at('y') + at('height') / 2, ...part });
    parent.append(g);
  }

  function plot(all, flows, into, at) {
    const made = new Map(all.map(n => [n, (shapes[n.shape] || shapes[n.kind])(n)])), { site, lines, place: places } = layout(all, flows, all.map(n => outlineOf(n, made.get(n)))), cableLayer = svg('g'), nodeLayer = svg('g'), nested = openers.length > 0 || all.some(n => n.within);
    const map = ([x, y]) => [at.x + (x - at.cx) * at.e, at.y + (y - at.cy) * at.e];
    flows.forEach((flow, i) => {
      const g = cableLayer.appendChild(cable(flow, lines[i], flow.i)), [p, q] = longStretch(lines[i]);
      const dots = lines[i].map(q => map(isometric(...q))), xs = dots.map(d => d[0]), ys = dots.map(d => d[1]);
      cables.push({ ...flow, g, map, bounds: [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)], e: at.e, dots: lines[i], arrives: isometric(...lines[i].at(-1)), middle: map(isometric((p[0] + q[0]) / 2, (p[1] + q[1]) / 2)) });
    });
    for (const n of all.toSorted((n, m) => site[n.id].a + site[n.id].b - site[m.id].a - site[m.id].b)) {
      const { a, b, stage: turn } = site[n.id], [x, y] = isometric(a, b), { tall, pieces } = made.get(n), [wx, wy] = map([x, y]);
      const shadow = polygon('shadow', [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([s, t]) => isometric(s * (HALF + 0.14), t * (HALF + 0.14))));
      const solid = svg('g', { class: 'solid' }, ...pieces), rise = svg('g', { class: 'rise' }, solid);
      rise.turn = turn * 90;
      const g = svg('g', { class: `node ${n.kind} ${n.shape || ''}`, transform: `translate(${x} ${y})`, tabindex: 0, role: 'button', 'aria-label': `${n.name}. ${n.alert ? `${n.alert}. ` : ''}${n.what}`, 'data-id': n.chooses || n.id }, shadow, rise);
      nodeLayer.append(g);
      let own = null;
      nodes[n.id] = { ...n, g, x: wx, y: wy, tall: tall * at.e, e: at.e, room: at.room };
      if (n.inside || n.within?.nodes.length) {
        const opener = own = { solid, x: wx, y: wy, e: at.e, small: at.e, parent: at.opener, open: -1 };
        openers.push(opener);
        opener.inner = n.inside ? tiles(n.inside, opener) : inside(n, opener);
        rise.append(opener.inner);
      }
      if (nested) sign(rise, 0, -tall - 12, at.e, { room: at.opener, own, wx, wy }, crop(n.name, at.room ? 26 : 30), under(n));
      else rise.append(tag(n.name, 'name', 0, -tall - (under(n) ? 50 : 44), true, under(n)), ...(n.alert ? [tag(n.alert, 'alert', 0, -tall - 88, false)] : []));
    }
    const names = svg('g');
    into.append(cableLayer, names, nodeLayer);
    return { site, lines, place: places, names };
  }
  function inside(n, opener) {
    const g = svg('g'), { site, lines } = layout(n.within.nodes, n.within.flows, n.within.nodes.map(m => outlineOf(m))), dots = [...Object.values(site).map(s => [s.a, s.b]), ...lines.flat()];
    const [as, bs] = [dots.map(d => d[0]), dots.map(d => d[1])], span = v => Math.max(...v) - Math.min(...v) + 3.4, middle = v => (Math.max(...v) + Math.min(...v)) / 2;
    const small = Math.min(0.42, 2 * HALF / Math.max(span(as), span(bs))), [cx, cy] = isometric(middle(as), middle(bs));
    g.setAttribute('transform', `scale(${small}) translate(${-cx} ${-cy})`);
    opener.small = opener.e * small;
    const names = [], onWay = inTheWay(n.within.nodes.map(m => ({ name: '', x: isometric(site[m.id].a, site[m.id].b)[0], y: isometric(site[m.id].a, site[m.id].b)[1], tall: 60 })), lines);
    for (const { name, kind, nodes: ids } of n.within.grounds) {
      const a = ids.map(id => site[id].a), b = ids.map(id => site[id].b), [a0, a1, b0, b1] = [Math.min(...a) - 1.4, Math.max(...a) + 1.4, Math.min(...b) - 1.45, Math.max(...b) + 1.45], spot = quietSpot([a0, a1, b0, b1], widthOf(name, 600, 17) / SIDE, 1, onWay), [x, y] = spot.dots[0];
      g.append(polygon(`zone side-${kind}`, [[a0, b0], [a1, b0], [a1, b1], [a0, b1]].map(q => isometric(...q))));
      names.push(svg('text', { class: `zone-name side-${kind}${spot.crossed ? ' crossed' : ''}`, transform: `matrix(${SLANT[spot.side]} ${x} ${y})` }, name));
    }
    plot(n.within.nodes, n.within.flows, g, { x: opener.x, y: opener.y, cx, cy, e: opener.e * small, room: n.id, opener }).names.append(...names);
    return stage(g);
  }

  function inTheWay(all, lines, labels = []) {
    return {
      segments: lines.flatMap(dots => path(dots).points.map((p, i, points) => [points[i - 1], p]).slice(1)),
      boxes: [
        ...all.flatMap(({ x, y, tall, name }) => {
          const wide = HALF * 2 * SIDE, plate = Math.max(wide, widthOf(name, 600, 15) + 26) / 2 + 10;
          return [[x - wide, y - tall - wide / 2, x + wide, y + wide / 4], [x - plate, y - tall - 74, x + plate, y - tall]];
        }),
        ...labels.map(([x, y]) => [x - 50, y - 22, x + 50, y + 22]),
      ],
    };
  }

  function draw(drawing, same) {
    const outer = nest(drawing);
    up = outer.up;
    world.replaceChildren();
    [nodes, cables, signs, openers, edges] = [{}, [], [], [], []];
    brush.halo.show(null);
    const ground = svg('g'), body = svg('g'), { site, lines, place: places, names: titles } = plot(outer.nodes, outer.flows, body, { x: 0, y: 0, cx: 0, cy: 0, e: 1 });
    const own = cables.filter(c => c.e === 1), bounds = [1e9, 1e9, -1e9, -1e9];
    const stretchTo = (x, y) => {
      bounds[0] = Math.min(bounds[0], x); bounds[1] = Math.min(bounds[1], y);
      bounds[2] = Math.max(bounds[2], x); bounds[3] = Math.max(bounds[3], y);
    };
    const as = Object.values(site).map(s => s.a), bs = Object.values(site).map(s => s.b);
    const [a0, a1, b0, b1] = [Math.min(...as) - 2, Math.max(...as) + 2, Math.floor(Math.min(...bs)) - 2, Math.ceil(Math.max(...bs)) + 2];
    for (let a = a0; a <= a1 + 0.01; a++) ground.append(svg('path', { class: 'mesh', d: `M${isometric(a, b0)}L${isometric(a, b1)}` }));
    for (let b = b0; b <= b1 + 0.01; b++) ground.append(svg('path', { class: 'mesh', d: `M${isometric(a0, b)}L${isometric(a1, b)}` }));
    const above = svg('g'), ports = own.filter(c => openers.length && c.all.some(f => f.ports)).map(c => c.middle), onWay = inTheWay(outer.nodes.map(n => nodes[n.id]), lines, ports);
    (drawing.zones || []).filter(z => !z.place).map(z => ({ ...z, nodes: [...new Set(z.nodes.map(up))] })).forEach((z, i, all) => {
      const { corners, pieces, names, title } = zone(z, site, depth(all.slice(i)), onWay);
      corners.forEach(q => stretchTo(...q));
      ground.append(...pieces);
      titles.append(...names);
      if (openers.length && z.nets) sign(above, (corners[0][0] + corners[2][0]) / 2, (corners[0][1] + corners[2][1]) / 2, 1, { far: true, wx: 0, wy: 0 }, title);
    });
    lines.flat().forEach(q => stretchTo(...isometric(...q)));
    for (const n of outer.nodes) {
      const { x, y, tall } = nodes[n.id], middle = Math.max(n.name.length * 4.6 + 14, 2 * HALF * SIDE + 4);
      stretchTo(x - middle, y - tall - (n.alert ? 110 : 86));
      stretchTo(x + middle, y + 66);
    }
    for (const c of own) {
      const same = c.all.filter(f => f.ports && up(f.from) === c.from), ports = [...new Set((same.length ? same : c.all.filter(f => f.ports)).map(f => f.ports + (f.usual ? ' usual' : '')))];
      if (ports.length && openers.length) sign(above, ...c.middle, 1, { wx: 0, wy: 0, port: true }, crop(ports.join(', '), 24));
    }
    for (const c of own) c.socket = c.port ? socket(c, c.dots, c.i) : null;
    const crosses = own.filter(c => c.closed).map(c => svg('path', { class: 'cross', d: `M${c.middle[0] - 12} ${c.middle[1] - 12}l24 24m0 -24l-24 24` }));
    world.append(ground, body, svg('g', {}, ...own.map(c => c.socket).filter(Boolean), ...crosses), above, svg('g', { id: 'above' }));
    box0 = bounds;
    most = openers.length ? Math.max(4, 1.5 / Math.min(...openers.map(o => o.small))) : 4;
    signs.sort((s, t) => t.e - s.e || !!s.port - !!t.port || t.y - s.y);
    brush.rise(!same);
    if (!same) touched = false;
    if (!touched) full(true); else paint();
    return places;
  }

  function longStretch(dots) {
    let best = [dots[0], dots[1]], span = -1;
    for (let i = 1; i < dots.length; i++) {
      const l = Math.abs(dots[i][0] - dots[i - 1][0]) + Math.abs(dots[i][1] - dots[i - 1][1]);
      if (l > span) [best, span] = [[dots[i - 1], dots[i]], l];
    }
    return best;
  }

  function freeLabel(c, taken) {
    const [x, y0] = c.middle, middle = c.carries.length * 3.7 + 11;
    const free = y => taken.every(o => Math.abs(o.y - y) > 27 || Math.abs(o.x - x) > o.middle + middle);
    const y = y0 + ([0, 28, -28, 56, -56, 84].find(d => free(y0 + d)) ?? 0);
    taken.push({ x, y, middle });
    return tag(c.carries, 'carries', x, y, false);
  }

  function highlight(ids, connect, numbers, label = c => c.carries) {
    stopTrip();
    const above = world.querySelector('#above');
    above?.replaceChildren();
    const lit = new Set(ids?.map(up)), of = room => ids.some(id => nodes[id]?.room === room);
    for (const id in nodes) {
      const n = nodes[id];
      n.g.classList.toggle('off', !!ids && (n.room ? of(n.room) && !ids.includes(id) : !lit.has(id)));
      n.g.classList.toggle('chosen', !!ids && !numbers && (nodes[ids[0]] ? ids[0] : up(ids[0])) === id);
    }
    const taken = (ids || []).map(get).filter(n => n?.e === 1).map(n => ({ x: n.x, y: n.y - n.tall - 44, middle: n.name.length * 4.6 + 11 }));
    cables.forEach((c, i) => { if (c.socket && ids && c.all.some(connect)) taken.push({ x: c.arrives[0], y: c.arrives[1] - 44, middle: 90 }); });
    for (const c of cables) {
      const lit = !!ids && c.all.some(connect);
      c.g.classList.toggle('lit', lit);
      c.g.classList.toggle('off', !!ids && !lit);
      c.socket?.classList.toggle('off', !!ids && !lit);
      if (lit) {
        c.g.parentNode.append(c.g);
        const carries = crop(label(c.all.find(connect)) || '', 48);
        if (carries && !openers.length) above.append(freeLabel({ middle: c.middle, carries }, taken));
      }
    }
    if (numbers) {
      ids.slice(0, numbers.length).forEach((id, i) => {
        const { x, y, tall, e } = get(id), howMany = ids.slice(0, i).filter(other => other === id).length;
        const total = ids.slice(0, numbers.length).filter(other => other === id).length;
        const number = above.appendChild(tag(String(numbers[i]), 'number', (howMany - (total - 1) / 2) * 32, -71, false));
        number.setAttribute('transform', `translate(${x} ${y - tall}) scale(${e})`);
      });
    }
  }

  let trip = 0, paused = false;
  function stopTrip() {
    trip++;
    world.classList.remove('trip');
    world.querySelector('.packet')?.remove();
    for (const e of world.querySelectorAll('.ahead, .here')) e.classList.remove('ahead', 'here');
  }
  function travel(steps) {
    stopTrip();
    if (still) return;
    const mine = trip, joins = (c, a, b) => c.all.some(f => !f.wire && f.from === a && f.to === b);
    const legs = steps.map(p => {
      const cable = cables.find(c => joins(c, p.cameFrom, p.node)) || cables.find(c => joins(c, p.node, p.cameFrom));
      const via = cable?.g.querySelector('.via'), span = via?.getTotalLength() || 0, back = cable && !joins(cable, p.cameFrom, p.node);
      return { node: get(p.node), cable, at: u => { const q = via.getPointAtLength(span * (back ? 1 - u : u)); return cable.map([q.x, q.y]); }, lasts: via ? Math.max(800, Math.min(2400, span * 3.2)) : 0 };
    });
    const packet = world.appendChild(svg('g', { class: 'packet' }));
    world.classList.add('trip');
    const put = spot => { packet.spot = spot; };
    const between = ([x, y], [z, w], u) => [x + (z - x) * u, y + (w - y) * u];
    const top = n => [n.x, n.y - n.tall / 2];
    let i, spent, before = performance.now(), arrived;
    const arrive = () => {
      arrived = true;
      spent = 0;
      for (const l of legs) l.node.g.classList.toggle('here', l.node === legs[i].node);
      legs[i].node.g.classList.remove('ahead');
    };
    const begin = () => {
      for (const l of legs.slice(1)) { l.node.g.classList.add('ahead'); l.cable?.g.classList.add('ahead'); }
      i = 0;
      arrive();
    };
    const frame = () => {
      if (mine !== trip || !packet.isConnected) return;
      const now = performance.now(), leg = legs[i], next = legs[i + 1];
      if (!paused) spent += Math.min(60, now - before);
      before = now;
      if (!arrived) {
        const u = Math.min(1, spent / leg.lasts);
        put(leg.at(u * u * (3 - 2 * u)));
        if (u === 1) arrive();
      } else {
        const u = Math.min(1, spent / (next ? 900 : 2000)), enters = leg.cable ? leg.at(1) : top(leg.node), leaves = next?.cable ? next.at(0) : top(leg.node);
        put(u < 0.5 ? between(enters, top(leg.node), Math.min(1, u * 4)) : between(top(leg.node), leaves, Math.max(0, u * 4 - 3)));
        if (u === 1 && !next) begin();
        else if (u === 1) {
          i++;
          next.cable?.g.classList.remove('ahead');
          if (next.cable) { arrived = false; spent = 0; } else arrive();
        }
      }
      requestAnimationFrame(frame);
    };
    begin();
    frame();
  }

  function mark(ids, justNow) {
    brush.again();
    for (const id in nodes) {
      const { g } = nodes[id];
      g.classList.toggle('changed', ids.includes(id));
      if (justNow.includes(id)) g.since = performance.now();
    }
  }

  const WIDE = 4 * HALF * SIDE, between = (x, from, to) => { const u = Math.max(0, Math.min(1, (x - from) / (to - from))); return u * u * (3 - 2 * u); };
  function fade(g, x) {
    g.style.opacity = g.fade = x;
    g.style.display = x ? '' : 'none';
  }
  function place(g, x, y, scale) {
    g.m = [scale, 0, 0, scale, x, y];
    g.setAttribute('transform', `translate(${x} ${y}) scale(${scale})`);
  }
  function cull() {
    const { x, y, z } = camera, { width: w, height: h } = view, edge = 120;
    const show = (o, x0, y0, x1, y1) => {
      const out = x + x1 * z < -edge || x + x0 * z > w + edge || y + y1 * z < -edge || y + y0 * z > h + edge;
      if (out !== o.out) o.g.style.display = (o.out = o.g.out = out) ? 'none' : '';
    };
    for (const n of Object.values(nodes)) {
      const half = WIDE * n.e;
      show(n, n.x - half, n.y - n.tall - half, n.x + half, n.y + half);
    }
    for (const c of cables) show(c, ...c.bounds);
  }
  function paint() {
    const { x, y, z } = camera, { width: w, height: h } = view;
    brush.again();
    place(world, x, y, z);
    world.k = Math.min(1, 1.2 / z);
    for (const t of edges) t.k = z < 0.95 ? Math.min(t.most, 2.4, 0.95 / z) : Math.min(world.k, t.most);
    for (const o of openers) {
      const wide = WIDE * o.e * z, far = Math.abs(x + o.x * z - w / 2) > w / 2 + wide || Math.abs(y + o.y * z - h / 2) > h / 2 + wide;
      const open = far || o.parent && !o.parent.open ? 0 : between(wide, 300, 520);
      o.inner.k = Math.min(2.2, 1.2 / (z * o.small));
      if (open === o.open) continue;
      o.open = open;
      fade(o.inner, between(open, 0.35, 1));
      if (open) o.top ??= o.inner.getBBox().y;
      fade(o.solid, 1 - between(open, 0, 0.65));
    }
    cull();
    if (!signs.length) return;
    const away = between(z, Math.min(0.34, fits * 0.55), Math.min(0.46, fits * 0.8));
    for (const s of signs) {
      if (s.room && !s.room.open) continue;
      const e = s.e * z, shown = s.far ? 1 - away : s.room ? between(WIDE * e, 46, 84) : away;
      s.wants = shown;
      const y = s.own?.open ? s.y + (Math.min(s.y, s.own.top) - s.y) * s.own.open : s.y;
      const size = Math.min(NAME * e, Math.max(s.room ? 0.72 : 0.84, Math.min(1, e)));
      if (shown) place(s.g, s.x, y, size / e);
      s.at = [camera.x + (s.wx + s.x * s.e) * z, camera.y + (s.wy + y * s.e) * z + s.up * size, s.broad * size / 2, s.high * size / 2];
    }
    const kept = [];
    for (const s of signs) {
      const [sx, sy, w2, h2] = s.at || [];
      if (s.room && !s.room.open) continue;
      if (s.wants && kept.some(k => Math.abs(k[0] - sx) < k[2] + w2 - 3 && Math.abs(k[1] - sy) < k[3] + h2 - 3)) s.wants = 0;
      if (s.wants) kept.push(s.at);
      if (s.wants !== s.shown) fade(s.g, s.shown = s.wants);
    }
  }
  function move(atOnce) {
    if (atOnce) return paint();
    if (!asked) asked = requestAnimationFrame(() => { asked = 0; paint(); });
  }
  function look([x0, y0, x1, y1], limit, atOnce) {
    const { width: w, height: h } = view = canvas.getBoundingClientRect(), { top, right, bottom } = covered(), wide = Math.max(120, w - right), tall = Math.max(120, h - top - bottom);
    const z = Math.min((wide - 40) / (x1 - x0), (tall - 20) / (y1 - y0), limit);
    camera = { z, x: wide / 2 - z * (x0 + x1) / 2, y: top + tall / 2 - z * (y0 + y1) / 2 };
    move(atOnce);
    return z;
  }
  function uncover() {
    const n = Object.values(nodes).find(n => n.g.classList.contains('chosen'));
    if (!n) return false;
    const { width: w, height: h } = canvas.getBoundingClientRect(), { right, bottom } = covered(), half = WIDE / 2 * n.e * camera.z + 20;
    const x = Math.min(0, w - right - half - camera.x - n.x * camera.z), y = Math.min(0, h - bottom - half * 0.6 - camera.y - n.y * camera.z);
    if (x || y) { camera = { ...camera, x: camera.x + x, y: camera.y + y }; move(); }
    return true;
  }
  function full(atOnce) { fits = look(box0, 1.3, atOnce); }
  function around(id, domain, names, open, marked) {
    let n = get(id);
    while (n?.room) n = nodes[n.room];
    const { halo } = brush, before = halo.open;
    halo.show(n && { ...n, id: n.id }, domain, names, open);
    halo.mark(marked);
    if (halo.open && !before) { touched = true; look(halo.bounds(), 1.1); }
    brush.again();
  }
  function close(n) {
    const inner = Object.values(nodes).filter(m => m.room === n.id), all = inner.length ? inner : [n], half = 2 * HALF * SIDE * all[0].e;
    const xs = all.map(m => m.x), ys = all.map(m => m.y);
    touched = true;
    if (n.inside) return look([n.x - half, n.y - half * 0.95, n.x + half, n.y + half * 0.55], 1500 / (WIDE * n.e));
    look([Math.min(...xs) - half * 1.4, Math.min(...ys.map((y, i) => y - all[i].tall)) - half, Math.max(...xs) + half * 1.4, Math.max(...ys) + half], 290 / (WIDE * all[0].e));
  }
  function into({ id, nodes: ids }) {
    if (nodes[id]) return close(nodes[id]);
    const all = ids.map(get), xs = all.map(n => n.x), ys = all.map(n => n.y);
    touched = true;
    look([Math.min(...xs) - 190, Math.min(...ys) - 190, Math.max(...xs) + 190, Math.max(...ys) + 120], 1.3);
  }
  function zoom(factor, x, y) {
    const r = view = canvas.getBoundingClientRect(), px = x ?? r.width / 2, py = y ?? r.height / 2;
    const z = Math.min(most, Math.max(Math.min(0.15, fits * 0.4), camera.z * factor)), f = z / camera.z;
    camera = { z, x: px - (px - camera.x) * f, y: py - (py - camera.y) * f };
    touched = true;
    move();
  }
  canvas.addEventListener('wheel', e => {
    e.preventDefault();
    const r = canvas.getBoundingClientRect();
    zoom(Math.exp(-Math.max(-120, Math.min(120, e.deltaY * (e.deltaMode ? 30 : 1))) * 0.0022), e.clientX - r.left, e.clientY - r.top);
  }, { passive: false });
  canvas.addEventListener('dblclick', e => { if (!e.target.closest('.node, .cable')) { touched = false; full(); } });
  let grip = null;
  canvas.addEventListener('pointerdown', e => { grip = { x: e.clientX, y: e.clientY, mx: camera.x, my: camera.y, moved: false }; });
  addEventListener('pointermove', e => {
    if (!grip && brush.halo.any) {
      const r = canvas.getBoundingClientRect(), name = canvas.contains(e.target) ? brush.halo.at(e.clientX - r.left, e.clientY - r.top) : null;
      if (brush.halo.hover(name)) { canvas.style.cursor = name ? 'pointer' : ''; brush.again(); }
    }
    if (!grip) return;
    const dx = e.clientX - grip.x, dy = e.clientY - grip.y;
    if (!grip.moved && Math.hypot(dx, dy) > 4) { grip.moved = touched = true; onDrag(); }
    if (grip.moved) { camera = { ...camera, x: grip.mx + dx, y: grip.my + dy }; move(); }
  });
  addEventListener('pointerup', e => {
    const dragged = grip?.moved, inside = grip && canvas.contains(e.target);
    grip = null;
    if (!inside || dragged) return;
    const r = canvas.getBoundingClientRect(), name = brush.halo.at(e.clientX - r.left, e.clientY - r.top);
    if (name) return onChoose(`name ${name}`);
    const g = e.target.closest('.node'), n = Object.values(nodes).find(n => n.g === g);
    if (n?.inside && g.classList.contains('chosen')) close(n);
    if (n?.within?.nodes.length && (g.classList.contains('chosen') || n.chooses === undefined)) close(n);
    else onChoose(g?.dataset.id ?? (e.target.closest('[data-i]') ? null : e.target.dataset.ground ?? null), e.target.closest('[data-i]')?.dataset.i);
  });
  canvas.addEventListener('keydown', e => {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    e.preventDefault();
    onChoose(e.target.closest('.node')?.dataset.id ?? null);
  });
  const over = (g, seen) => { for (const e of world.querySelectorAll('.over')) if (e !== g) e.classList.remove('over'); if (seen) g?.classList.add('over'); };
  canvas.addEventListener('pointerover', e => over(e.target.closest('.node, .cable'), true));
  canvas.addEventListener('pointerleave', () => over(null));
  canvas.addEventListener('focusin', e => over(e.target, e.target.matches('.node:focus-visible')));
  canvas.addEventListener('focusout', () => over(null));
  new ResizeObserver(() => {
    view = canvas.getBoundingClientRect();
    if (touched) paint(); else full(true);
  }).observe(canvas);

  return {
    draw, highlight, mark, zoom, travel, into, around, uncover, onto: brush.onto,
    fit: () => { if (!touched) full(); },
    full: () => { touched = false; full(); },
    pause: yes => { paused = yes; brush.pause(yes); },
  };
}
