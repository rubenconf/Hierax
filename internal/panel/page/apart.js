'use strict';

const NAME = 1.55;

function outline(n, tall, broad) {
  const ma = n.kind === 'screen' && !n.shape ? 0.16 : HALF, mb = ma === HALF ? HALF : 0.95, p = (a, b, z) => isometric(a, b, z), half = broad / 2 * NAME, y = -tall - 12;
  const name = [[-half, y - 29 * NAME], [half, y - 29 * NAME], [half, y], [-half, y]], face = [p(ma, mb, 0), p(ma, -mb, 0), p(ma, -mb, tall), p(ma, mb, tall)];
  return { takes: [[p(-ma, mb, 0), p(ma, mb, 0), p(ma, -mb, 0), p(ma, -mb, tall), p(-ma, -mb, tall), p(-ma, mb, tall)], name], read: [face, name], far: tall + half + 3 * SIDE };
}

function meet(p, q, x, y) {
  for (const [shape, dx, dy] of [[p, 0, 0], [q, x, y]]) {
    for (let i = 0; i < shape.length; i++) {
      const [a, b] = [shape[i], shape[(i + 1) % shape.length]], nx = a[1] - b[1], ny = b[0] - a[0], long = Math.hypot(nx, ny);
      let [p0, p1, q0, q1] = [1e9, -1e9, 1e9, -1e9];
      for (const v of p) { const d = v[0] * nx + v[1] * ny; p0 = Math.min(p0, d); p1 = Math.max(p1, d); }
      for (const v of q) { const d = (v[0] + x) * nx + (v[1] + y) * ny; q0 = Math.min(q0, d); q1 = Math.max(q1, d); }
      if (Math.min(p1, q1) - Math.max(p0, q0) < 3 * long) return false;
    }
  }
  return true;
}

function hides(front, behind, a, b) {
  const [x, y] = isometric(a, b);
  return Math.hypot(x, y) < front.far + behind.far && front.takes.some(t => behind.read.some(r => meet(r, t, x, y)));
}

function clash(outlines, at, first) {
  const bad = (i, j) => {
    const [a, b] = [at(j)[0] - at(i)[0], at(j)[1] - at(i)[1]];
    return a + b >= 0 ? hides(outlines[j], outlines[i], a, b) : hides(outlines[i], outlines[j], -a, -b);
  };
  if (first && bad(...first)) return first;
  for (let i = 0; i < outlines.length; i++) for (let j = i + 1; j < outlines.length; j++) if (bad(i, j)) return [i, j];
  return null;
}

function roomy(outlines, tries, at) {
  let last = null;
  return tries.sort((x, y) => x[0] * x[1] - y[0] * y[1]).find(t => !(last = clash(outlines, at(t), last))) || tries.at(-1);
}
const range = (from, to, by) => Array.from({ length: Math.round((to - from) / by) + 1 }, (_, i) => from + i * by);
