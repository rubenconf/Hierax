'use strict';

const MOVES = { frames: 40, each: 0.08, wide: 1200 };

const FORMATS = {
  PNG: async () => blobOf(paper(2).canvas, 'image/png'),
  JPEG: async () => blobOf(paper(2).canvas, 'image/jpeg'),
  SVG: asSVG,
  PDF: asPDF,
  GIF: asGIF,
};

const ground = () => getComputedStyle(document.body).backgroundColor;
const blobOf = (canvas, type) => new Promise(done => canvas.toBlob(done, type, 0.94));

function paper(scale, later, canvas = document.createElement('canvas')) {
  const g = canvas.getContext('2d', { willReadFrequently: true });
  canvas.width = Math.round(innerWidth * scale);
  canvas.height = Math.round(innerHeight * scale);
  g.fillStyle = ground();
  g.fillRect(0, 0, canvas.width, canvas.height);
  scene.onto(g, scale, later);
  return g;
}

async function asSVG() {
  const out = [], safe = t => String(t).replace(/[&<>"]/g, c => `&#${c.charCodeAt()};`), dot = document.createElement('canvas').getContext('2d', { willReadFrequently: true }), known = new Map();
  const color = c => {
    if (!known.has(c)) {
      dot.clearRect(0, 0, 1, 1);
      dot.fillStyle = c;
      dot.fillRect(0, 0, 1, 1);
      const [r, g, b, a] = dot.getImageData(0, 0, 1, 1).data;
      known.set(c, [`rgb(${r},${g},${b})`, a / 255]);
    }
    return known.get(c);
  };
  let at = '', dash = [], own = '';
  const round = x => +x.toFixed(3), put = (tag, attributes, inside = '') => out.push(`<${tag} ${Object.entries({ transform: at, ...attributes }).map(([k, v]) => `${k}="${safe(v)}"`).join(' ')}>${safe(inside)}</${tag}>`);
  const ink = (name, paint) => { const [c, a] = color(paint.last || paint); return { [name]: c, [`${name}-opacity`]: round(a * pen.globalAlpha) }; };
  const line = () => ({ fill: 'none', ...ink('stroke', pen.strokeStyle), 'stroke-width': round(pen.lineWidth), 'stroke-linecap': pen.lineCap, 'stroke-linejoin': pen.lineJoin, ...(dash.length ? { 'stroke-dasharray': dash.map(round).join(' ') } : {}) });
  const letters = (text, x, y, paint) => {
    const [, weight, size, family] = /^(\S+) ([\d.]+)px (.*)$/.exec(pen.font);
    put('text', { x: round(x), y: round(y), 'font-family': family, 'font-size': round(+size), 'font-weight': weight, 'text-anchor': { center: 'middle', right: 'end' }[pen.textAlign] || 'start', ...(pen.textBaseline === 'middle' ? { dy: '.35em' } : {}), ...paint }, text);
  };
  const pen = {
    globalAlpha: 1, fillStyle: '#000', strokeStyle: '#000', lineWidth: 1, lineCap: 'butt', lineJoin: 'miter', textAlign: 'left', textBaseline: 'alphabetic', font: '',
    setTransform: (...m) => { at = `matrix(${m.map(round)})`; }, setLineDash: d => { dash = d; },
    beginPath: () => { own = ''; }, moveTo: (x, y) => { own += `M${round(x)} ${round(y)}`; }, quadraticCurveTo: (...q) => { own += `Q${q.map(round)}`; }, arc: (x, y, r) => { own += circle(round(x), round(y), round(r), round(r)); },
    fill: path => put('path', { d: path?.d || own, ...ink('fill', pen.fillStyle) }), stroke: path => put('path', { d: path?.d || own, ...line() }),
    fillText: (text, x, y) => letters(text, x, y, ink('fill', pen.fillStyle)), strokeText: (text, x, y) => letters(text, x, y, line()),
    measureText: () => ({ width: 0 }), createLinearGradient: () => ({ addColorStop(_, c) { this.last = c; } }),
  };
  scene.onto(pen, 1);
  const bytes = new Uint8Array(await (await fetch('inter.woff2')).arrayBuffer()), letter = btoa(bytes.reduce((t, b) => t + String.fromCharCode(b), ''));
  return new Blob([`<svg xmlns="http://www.w3.org/2000/svg" width="${innerWidth}" height="${innerHeight}" viewBox="0 0 ${innerWidth} ${innerHeight}"><style>@font-face{font-family:Inter;font-weight:400 700;src:url(data:font/woff2;base64,${letter})}</style><rect width="100%" height="100%" fill="${color(ground())[0]}"/>\n${out.join('\n')}\n</svg>`], { type: 'image/svg+xml' });
}

async function asPDF() {
  const { canvas } = paper(2), picture = new Uint8Array(await (await blobOf(canvas, 'image/jpeg')).arrayBuffer()), [w, h] = [innerWidth * 0.75, innerHeight * 0.75], draws = `q ${w} 0 0 ${h} 0 0 cm /P Do Q`;
  const objects = [
    ['<</Type/Catalog/Pages 2 0 R>>'], ['<</Type/Pages/Kids[3 0 R]/Count 1>>'],
    [`<</Type/Page/Parent 2 0 R/MediaBox[0 0 ${w} ${h}]/Resources<</XObject<</P 5 0 R>>>>/Contents 4 0 R>>`],
    [`<</Length ${draws.length}>>stream\n${draws}\nendstream`],
    [`<</Type/XObject/Subtype/Image/Width ${canvas.width}/Height ${canvas.height}/ColorSpace/DeviceRGB/BitsPerComponent 8/Filter/DCTDecode/Length ${picture.length}>>stream\n`, picture, '\nendstream'],
  ];
  const parts = ['%PDF-1.4\n'], places = [];
  const length = () => parts.reduce((t, p) => t + p.length, 0);
  objects.forEach((o, i) => { places.push(length()); parts.push(`${i + 1} 0 obj\n`, ...o, '\nendobj\n'); });
  const table = length();
  parts.push(`xref\n0 ${objects.length + 1}\n0000000000 65535 f \n${places.map(p => `${String(p).padStart(10, '0')} 00000 n \n`).join('')}trailer\n<</Size ${objects.length + 1}/Root 1 0 R>>\nstartxref\n${table}\n%%EOF`);
  return new Blob(parts, { type: 'application/pdf' });
}

async function asGIF(says) {
  const scale = Math.min(1, MOVES.wide / innerWidth), canvas = document.createElement('canvas'), SAME = 255, bytes = [], two = n => [n & 255, n >> 8];
  let nearest, colors, before, w, h;
  for (let i = 0; i < MOVES.frames; i++) {
    const { data } = paper(scale, i * MOVES.each, canvas).getImageData(0, 0, canvas.width, canvas.height), key = p => data[p] >> 2 << 12 | data[p + 1] >> 2 << 6 | data[p + 2] >> 2;
    if (!i) {
      [w, h] = [canvas.width, canvas.height];
      colors = commonest(data, key);
      nearest = new Int16Array(1 << 18).fill(-1);
      bytes.push(...text('GIF89a'), ...two(w), ...two(h), 0xf7, 0, 0, ...colors.flat(), ...Array(768 - colors.length * 3).fill(0), 0x21, 0xff, 11, ...text('NETSCAPE2.0'), 3, 1, 0, 0, 0);
    }
    const now = new Uint8Array(w * h);
    let [x0, y0, x1, y1] = [w, h, 0, 0];
    for (let n = 0, p = 0; n < now.length; n++, p += 4) {
      const k = key(p);
      if (nearest[k] < 0) nearest[k] = closest(colors, data[p], data[p + 1], data[p + 2]);
      now[n] = nearest[k];
      if (before?.[n] === now[n]) continue;
      const x = n % w, y = (n - x) / w;
      x0 = Math.min(x0, x), x1 = Math.max(x1, x), y0 = Math.min(y0, y), y1 = Math.max(y1, y);
    }
    if (x1 < x0) x0 = x1 = y0 = y1 = 0;
    const wide = x1 - x0 + 1, tall = y1 - y0 + 1, dots = new Uint8Array(wide * tall);
    for (let n = 0; n < dots.length; n++) { const at = (y0 + Math.floor(n / wide)) * w + x0 + n % wide; dots[n] = before?.[at] === now[at] ? SAME : now[at]; }
    bytes.push(0x21, 0xf9, 4, 5, ...two(Math.round(MOVES.each * 100)), SAME, 0, 0x2c, ...two(x0), ...two(y0), ...two(wide), ...two(tall), 0, 8);
    const packed = squeeze(dots);
    for (let n = 0; n < packed.length; n += 255) { const some = packed.slice(n, n + 255); bytes.push(some.length, ...some); }
    bytes.push(0);
    before = now;
    says?.(Math.round(100 * (i + 1) / MOVES.frames));
    await new Promise(done => setTimeout(done));
  }
  bytes.push(0x3b);
  return new Blob([new Uint8Array(bytes)], { type: 'image/gif' });
}
const text = t => [...t].map(c => c.charCodeAt());

function commonest(data, key) {
  const seen = new Map();
  for (let p = 0; p < data.length; p += 4) {
    const k = key(p), c = seen.get(k);
    if (c) c[3]++; else seen.set(k, [data[p], data[p + 1], data[p + 2], 1]);
  }
  return [...seen.values()].sort((a, b) => b[3] - a[3]).slice(0, 255).map(c => c.slice(0, 3));
}
function closest(colors, r, g, b) {
  let best = 0, least = Infinity;
  colors.forEach((c, i) => { const far = (c[0] - r) ** 2 + (c[1] - g) ** 2 + (c[2] - b) ** 2; if (far < least) [best, least] = [i, far]; });
  return best;
}
function squeeze(dots) {
  const out = [], known = new Map(), CLEAR = 256, END = 257;
  let held = 0, bits = 0, size = 9, next = 258, run = dots[0];
  const put = code => { held |= code << bits; bits += size; while (bits > 7) { out.push(held & 255); held >>>= 8; bits -= 8; } };
  put(CLEAR);
  for (let i = 1; i < dots.length; i++) {
    const key = run << 8 | dots[i], longer = known.get(key);
    if (longer !== undefined) { run = longer; continue; }
    put(run);
    if (next === 4096) { put(CLEAR); known.clear(); [size, next] = [9, 258]; } else { if (next >= 1 << size) size++; known.set(key, next++); }
    run = dots[i];
  }
  put(run);
  put(END);
  if (bits) out.push(held & 255);
  return out;
}

function exports(open) {
  const b = $('export').getBoundingClientRect(), menu = $('formats');
  menu.hidden = !open;
  $('export').setAttribute('aria-expanded', open);
  if (!open) return;
  menu.replaceChildren(...Object.keys(FORMATS).filter(f => f !== 'GIF' || !still).map(f => button(f, '', async e => {
    const its = e.currentTarget;
    for (const o of menu.children) o.disabled = true;
    try {
      const a = el('a'), file = await FORMATS[f](done => { its.textContent = `${f} · ${done}%`; });
      a.href = URL.createObjectURL(file);
      a.download = `${drawing.title.replace(/[^\p{L}\p{N}.-]+/gu, '-').replace(/^[-.]+|-+$/g, '') || 'hierax'}.${f === 'JPEG' ? 'jpg' : f.toLowerCase()}`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 60000);
    } catch { $('message').textContent = `The ${f} could not be made.`; }
    exports(false);
  })));
  menu.style.left = `${Math.max(14, Math.min(b.left, innerWidth - menu.offsetWidth - 14))}px`;
  menu.style.bottom = `${innerHeight - b.top + 14}px`;
  menu.firstChild.focus();
}
