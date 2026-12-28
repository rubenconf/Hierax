'use strict';

const FACES = new Set(['up', 'right', 'left', 'floor', 'plate']);
const THIN = new Set(['via', 'tip', 'zone', 'zone-name']);

const circle = (x, y, rx, ry) => `M${x - rx} ${y}a${rx} ${ry} 0 1 0 ${2 * rx} 0a${rx} ${ry} 0 1 0 ${-2 * rx} 0Z`;

function createBrush(canvas, world) {
  const layer = () => { const c = document.createElement('canvas'); c.setAttribute('aria-hidden', 'true'); canvas.before(c); return c.getContext('2d'); };
  const halo = createHalo(canvas), behind = layer(), front = layer(), colors = getComputedStyle(behind.canvas);
  let back = behind, whole = false;
  let asked = 0, dirty = true, stamp = 1, looks = new Map(), order = [], born = 0, clock = 0, last = 0, paused = false, busy = false, blink = 0, wide = 0, tall = 0, dense = 1;

  function geometry(el) {
    const at = name => +el.getAttribute(name) || 0, kind = el.tagName, along = d => Object.assign(new Path2D(d), { d });
    const around = (dots, more = 3) => { const xs = dots.map(q => q[0]), ys = dots.map(q => q[1]); return [Math.min(...xs) - more, Math.min(...ys) - more, Math.max(...xs) + more, Math.max(...ys) + more]; };
    const pairs = text => text.match(/-?[\d.]+(?:e-?\d+)?/g).map(Number).reduce((t, x, i) => (i % 2 ? t.at(-1).push(x) : t.push([x]), t), []);
    if (kind === 'text') return { text: el.textContent, x: at('x'), y: at('y') };
    if (kind === 'path') { const d = el.getAttribute('d'); return { path: along(d), box: /[a-zAHV]/.test(d.replace(/e-/g, '')) ? null : around(pairs(d), 12) }; }
    if (kind === 'polygon') { const dots = pairs(el.getAttribute('points')); return { path: along(`M${dots.join('L')}Z`), box: around(dots, 12), first: dots[0] }; }
    if (kind === 'rect') {
      const [x, y, w, h] = ['x', 'y', 'width', 'height'].map(at), r = Math.min(at('rx'), w / 2, h / 2), turn = (a, b) => `a${r} ${r} 0 0 1 ${a} ${b}`;
      return { path: along(`M${x + r} ${y}h${w - 2 * r}${turn(r, r)}v${h - 2 * r}${turn(-r, r)}h${2 * r - w}${turn(-r, -r)}v${2 * r - h}${turn(r, -r)}Z`), box: around([[x, y], [x + w, y + h]]) };
    }
    const rx = at('rx') || at('r'), ry = at('ry') || at('r');
    return { path: along(circle(at('cx'), at('cy'), rx, ry)), box: around([[at('cx') - rx, at('cy') - ry], [at('cx') + rx, at('cy') + ry]]) };
  }
  function matrix(el) {
    if (!el.hasAttribute('transform')) return null;
    const { a, b, c, d, e, f } = [...el.transform.baseVal].reduce((m, t) => m.multiply(t.matrix), new DOMMatrix());
    return [a, b, c, d, e, f];
  }

  function lookOf(el, kids) {
    const cls = el.getAttribute('class') || '', key = `${el.tagName} ${cls}`;
    let l = kids.get(key);
    if (l) return l;
    const s = getComputedStyle(el), own = cls.split(' '), seen = paint => paint === 'none' || paint === 'rgba(0, 0, 0, 0)' ? null : paint;
    l = { kids: new Map(), gone: s.display === 'none' && !el.out && el.fade !== 0, o: el.fade === undefined ? +s.opacity : 1, face: own.some(c => FACES.has(c) || c.endsWith('-box')), thin: own.some(c => THIN.has(c)), tip: own.includes('tip') };
    if (el.tagName !== 'g') {
      Object.assign(l, { fill: seen(s.fill), fillO: +s.fillOpacity, line: seen(s.stroke), lineO: +s.strokeOpacity, width: parseFloat(s.strokeWidth), cap: s.strokeLinecap, join: s.strokeLinejoin,
        dash: s.strokeDasharray === 'none' ? [] : s.strokeDasharray.split(/[ ,]+/).map(parseFloat), size: parseFloat(s.fontSize), font: `${s.fontWeight} SIZEpx ${s.fontFamily}`, align: s.textAnchor === 'middle' ? 'center' : 'left' });
    }
    kids.set(key, l);
    return l;
  }

  function walk(el, kids, a, b, c, d, e, f, o, k) {
    if (el.out || el.fade === 0) return;
    if (el.stamp !== stamp) { el.look = lookOf(el, kids); el.stamp = stamp; }
    const look = el.look;
    o *= look.o * (el.fade ?? 1);
    if (look.gone || o < 0.01) return;
    k = el.k ?? k;
    const m = el.m === undefined ? el.m = matrix(el) : el.m;
    if (m) [a, b, c, d, e, f] = [a * m[0] + c * m[1], b * m[0] + d * m[1], a * m[2] + c * m[3], b * m[2] + d * m[3], a * m[4] + c * m[5] + e, b * m[4] + d * m[5] + f];
    if (el.tagName !== 'g') return leaf(el, look, a, b, c, d, e, f, o, k);
    if (el.turn !== undefined && !whole) {
      const u = Math.min(1, (last - born - el.turn) / 500), left = (1 - u) ** 3;
      if (u < 1) busy = true;
      if (u <= 0) return;
      f += 26 * left * d;
      o *= 1 - left;
    }
    const before = blink, t = last - el.since;
    if (t < 3200) { busy = true; blink = 0.5 - 0.5 * Math.cos(Math.PI * t / 800); }
    if (el.track && !whole) order.push({ track: el.track, m: [a, b, c, d, e, f], o });
    else if (el.track && !world.classList.contains('trip')) dot(back, el.track, [a, b, c, d, e, f], o);
    for (let kid = el.firstElementChild; kid; kid = kid.nextElementSibling) walk(kid, look.kids, a, b, c, d, e, f, o, k);
    blink = before;
  }

  function leaf(el, look, a, b, c, d, e, f, o, k) {
    const g = back, { path, box, text, x, y, first } = el.shape ??= geometry(el), thin = look.thin ? k : 1;
    if (box) {
      const x0 = Math.min(a * box[0], a * box[2]) + Math.min(c * box[1], c * box[3]) + e, x1 = Math.max(a * box[0], a * box[2]) + Math.max(c * box[1], c * box[3]) + e;
      const y0 = Math.min(b * box[0], b * box[2]) + Math.min(d * box[1], d * box[3]) + f, y1 = Math.max(b * box[0], b * box[2]) + Math.max(d * box[1], d * box[3]) + f;
      if (x1 < 0 || x0 > wide || y1 < 0 || y0 > tall) return;
    }
    if (text !== undefined) {
      const size = look.size * thin;
      if (!look.fill || size * Math.hypot(c, d) < 3 * dense) return;
      g.setTransform(a, b, c, d, e, f);
      g.globalAlpha = o * look.fillO;
      g.fillStyle = look.fill;
      g.font = look.font.replace('SIZE', size);
      g.textAlign = look.align;
      if (look.line && look.width) {
        g.strokeStyle = look.line;
        g.lineWidth = look.width * thin;
        g.lineJoin = look.join;
        g.setLineDash([]);
        g.strokeText(text, x, y);
        const long = widthOf(text, 600, size);
        order.push({ path: new Path2D(`M${x} ${y - size}h${long}v${size * 1.3}h${-long}Z`), m: [a, b, c, d, e, f], o: 1 });
      }
      g.fillText(text, x, y);
      return;
    }
    if (look.tip) [a, b, c, d, e, f] = [a * k, b * k, c * k, d * k, e + (a * first[0] + c * first[1]) * (1 - k), f + (b * first[0] + d * first[1]) * (1 - k)];
    g.setTransform(a, b, c, d, e, f);
    if (look.fill) {
      g.globalAlpha = o * look.fillO;
      g.fillStyle = look.fill;
      g.fill(path);
      if (look.face) order.push({ path, m: [a, b, c, d, e, f], o: g.globalAlpha });
      if (blink && look.face) { g.globalAlpha = o * blink; g.fillStyle = colors.color; g.fill(path); }
    }
    if (look.line && look.width) {
      g.globalAlpha = o * look.lineO;
      g.strokeStyle = look.line;
      g.lineWidth = look.width * thin;
      g.lineCap = look.cap;
      g.lineJoin = look.join;
      g.setLineDash(thin === 1 ? look.dash : look.dash.map(x => x * thin));
      g.stroke(path);
    }
  }

  function clear(g) {
    g.setTransform(1, 0, 0, 1, 0, 0);
    if (g.canvas.width !== wide || g.canvas.height !== tall) { g.canvas.width = wide; g.canvas.height = tall; } else g.clearRect(0, 0, wide, tall);
  }
  function paintBack() {
    dirty = busy = false;
    order = [];
    dense = devicePixelRatio;
    wide = Math.round(canvas.clientWidth * dense);
    tall = Math.round(canvas.clientHeight * dense);
    clear(back);
    walk(world, looks, dense, 0, 0, dense, 0, 0, 1, 1);
    const end = order.findLastIndex(x => x.track);
    order.length = end < 0 ? 0 : order.length;
  }

  function dot(g, track, m, o) {
    const [x, y] = track(clock / 1000);
    g.globalAlpha = o;
    g.fillStyle = colors.color;
    g.strokeStyle = colors.outlineColor;
    g.lineWidth = 1.5 * dense;
    g.setLineDash([]);
    g.setTransform(1, 0, 0, 1, m[0] * x + m[2] * y + m[4], m[1] * x + m[3] * y + m[5]);
    g.beginPath();
    g.arc(0, 0, 4.5 * dense, 0, 7);
    g.fill();
    g.stroke();
  }

  function paintFront(packet, passed) {
    const g = front;
    clear(g);
    if (!world.classList.contains('trip')) for (const { track, path, m, o } of order) {
      if (path) {
        g.globalAlpha = o;
        g.globalCompositeOperation = 'destination-out';
        g.setTransform(...m);
        g.fill(path);
        continue;
      }
      g.globalCompositeOperation = 'source-over';
      dot(g, track, m, o);
    }
    g.globalCompositeOperation = 'source-over';
    paintOver(g, packet, passed);
  }
  function paintOver(g, packet, passed) {
    const color = colors.color, trip = world.classList.contains('trip');
    if (!world.m) return;
    const [a, , , d, e, f] = world.m;
    if (!trip) halo.paint(g, (x, y) => [(a * x + e) * dense, (d * y + f) * dense], a, clock, passed, still, dense);
    if (!packet?.spot) return;
    const size = Math.min(1, a) * dense, ring = (r, fill, o) => { g.globalAlpha = o; g.fillStyle = fill; g.beginPath(); g.arc(0, 0, r, 0, 7); g.fill(); };
    g.setTransform(size, 0, 0, size, (a * packet.spot[0] + e) * dense, (d * packet.spot[1] + f) * dense);
    g.shadowColor = color;
    g.shadowBlur = 28 * dense;
    ring(30, color, 0.275 + 0.125 * Math.cos(Math.PI * clock / 700));
    ring(15.5, color, 1);
    g.shadowBlur = 0;
    ring(10.5, '#fff', 1);
  }

  function onto(pen, scale, later = 0) {
    const now = clock;
    [back, whole, dense, wide, tall, clock] = [pen, true, scale, canvas.clientWidth * scale, canvas.clientHeight * scale, clock + later * 1000];
    walk(world, looks, scale, 0, 0, scale, 0, 0, 1, 1);
    paintOver(pen, world.querySelector(':scope > .packet'), 0);
    [back, whole, clock] = [behind, false, now];
    again();
  }

  function frame() {
    const now = performance.now(), passed = Math.min(100, now - last);
    asked = 0;
    if (!paused) clock += passed;
    last = now;
    if (dirty || busy) paintBack();
    paintFront(world.querySelector(':scope > .packet'), passed);
    if (busy || !still && !paused && (order.length || halo.any || world.classList.contains('trip'))) ask();
  }
  const ask = () => { asked ||= requestAnimationFrame(frame); };
  const again = () => { dirty = true; ask(); };
  const restyle = () => { stamp++; again(); }, forget = () => { looks = new Map(); restyle(); };

  new MutationObserver(restyle).observe(world, { subtree: true, childList: true, attributeFilter: ['class'] });
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', forget);
  document.fonts.addEventListener('loadingdone', again);
  return { halo, again, onto, rise: yes => { born = yes && !still ? performance.now() : -1e9; }, pause: yes => { paused = yes; ask(); } };
}
