'use strict';

const HALO_MOST = 44, ROW = 27;
const HALO_KINDS = ['public', 'private', 'gone'];

function createHalo(canvas) {
  const tints = Object.fromEntries(HALO_KINDS.map(k => {
    const e = document.createElement('i');
    e.className = `halo ${k}`;
    canvas.before(e);
    return [k, getComputedStyle(e)];
  }));
  let piece = null, key = '', stars = [], open = 0, wanted = 0, over = null, marked = null, screen = [];
  const noise = i => { const x = Math.sin(i * 127.1 + 11.7) * 43758.5; return x - Math.floor(x); };

  function arrange(names) {
    const shown = names.slice(0, HALO_MOST), rows = Math.ceil(shown.length / 2), tall = Math.max(150, rows * ROW / 2), wide = Math.max(250, tall * 1.25);
    const heights = Array.from({ length: rows }, (_, i) => -tall + (i + 0.5) * 2 * tall / rows).sort((a, b) => Math.abs(a) - Math.abs(b));
    return shown.map((n, i) => {
      const side = i % 2 ? -1 : 1, y = heights[i >> 1];
      return { ...n, side, x: side * (Math.max(130, wide * Math.sqrt(1 - (y / tall) ** 2 * 0.8)) + 46 * noise(i) + (n.kind === 'gone' ? 34 : 0)), y, turn: noise(i + 50) * 6.28, late: 0.35 * noise(i + 90) };
    });
  }

  function show(at, domain, names, opened) {
    const now = at && `${domain} ${names.length} ${at.id}`;
    if (now !== key) { key = now; stars = at ? arrange(names) : []; open = 0; over = marked = null; }
    piece = at;
    wanted = opened ? 1 : 0;
  }

  function paint(g, put, z, clock, passed, calm, dense) {
    screen = [];
    if (!piece || !stars.length) return false;
    open = calm ? wanted : wanted > open ? Math.min(1, open + passed / 900) : Math.max(0, open - passed / 450);
    const cx = piece.x, cy = piece.y - piece.tall / 2, [ox, oy] = put(cx, cy), size = Math.max(10.5, Math.min(14, 13 * z)) * dense;
    const t = clock / 1000, spring = u => u <= 0 ? 0 : 1 - (1 - u) ** 3 * Math.cos(u * 4.2);
    stars.forEach((s, i) => {
      const u = spring(Math.max(0, Math.min(1, (open - s.late) / 0.65))), turn = s.turn + t * 0.22;
      const rest = [Math.cos(turn) * (138 + 16 * noise(i)), Math.sin(turn) * (74 + 10 * noise(i))];
      const sway = [Math.sin(t * 0.7 + s.turn) * 5, Math.cos(t * 0.55 + s.turn * 2) * 4];
      const [x, y] = put(cx + rest[0] + (s.x + sway[0] - rest[0]) * u, cy + rest[1] + (s.y + sway[1] - rest[1]) * u);
      screen.push({ ...s, x, y, u });
    });
    g.globalCompositeOperation = 'source-over';
    g.setTransform(1, 0, 0, 1, 0, 0);
    g.setLineDash([]);
    g.textBaseline = 'middle';
    const sparse = ROW * z * dense >= size * 1.15;
    for (const s of screen) {
      const tint = tints[s.kind], gone = s.kind === 'gone', strong = s.name === over || s.name === marked, u = Math.max(0, Math.min(1, s.u));
      if (u > 0.02) {
        const mid = [(ox + s.x) / 2, oy + (s.y - oy) * 0.86], fade = g.createLinearGradient(ox, oy, s.x, s.y);
        fade.addColorStop(0.12, 'transparent');
        fade.addColorStop(1, tint.color);
        g.globalAlpha = u * (strong ? 1 : gone ? 0.22 : 0.6);
        g.strokeStyle = fade;
        g.lineWidth = (strong ? 2 : 1.2) * dense;
        g.beginPath();
        g.moveTo(ox, oy);
        g.quadraticCurveTo(...mid, s.x, s.y);
        g.stroke();
        if (!gone && !calm) {
          const v = (t * 0.28 + s.turn) % 1, w = 1 - v;
          g.globalAlpha = u * 0.9 * Math.sin(Math.PI * v);
          g.fillStyle = tint.color;
          g.beginPath();
          g.arc(w * w * ox + 2 * w * v * mid[0] + v * v * s.x, w * w * oy + 2 * w * v * mid[1] + v * v * s.y, 1.8 * dense, 0, 7);
          g.fill();
        }
      }
      const r = (gone ? 3 : 4.5) * dense * (0.55 + 0.45 * u) * (strong ? 1.5 : 1);
      g.fillStyle = g.strokeStyle = tint.color;
      if (!gone) { g.globalAlpha = 0.16 + 0.12 * u; g.beginPath(); g.arc(s.x, s.y, r * 2.3, 0, 7); g.fill(); }
      g.globalAlpha = gone ? 0.35 + 0.35 * u : 0.65 + 0.35 * u;
      g.beginPath();
      g.arc(s.x, s.y, r, 0, 7);
      if (gone) { g.lineWidth = 1.4 * dense; g.stroke(); } else g.fill();
      if (u < 0.6 || !strong && !sparse) continue;
      g.font = `${gone ? 500 : 600} ${size}px ${tint.fontFamily}`;
      g.textAlign = s.side > 0 ? 'left' : 'right';
      g.globalAlpha = (u - 0.6) / 0.4 * (gone && !strong ? 0.62 : 1);
      g.lineJoin = 'round';
      g.lineWidth = 4 * dense;
      g.strokeStyle = tint.backgroundColor;
      g.fillStyle = gone ? tint.color : tint.outlineColor;
      g.strokeText(s.label, s.x + s.side * 14 * dense, s.y);
      g.fillText(s.label, s.x + s.side * 14 * dense, s.y);
      s.broad = g.measureText(s.label).width;
    }
    g.textBaseline = 'alphabetic';
    g.globalAlpha = 1;
    return true;
  }

  function at(x, y) {
    const d = devicePixelRatio, near = s => s.u > 0.6 && Math.abs(y * d - s.y) < 13 * d && (x * d - s.x) * s.side > -12 * d && (x * d - s.x) * s.side < 17 * d + (s.broad || 0);
    return open > 0.6 ? screen.find(near)?.name ?? null : null;
  }
  function bounds() {
    const xs = stars.map(s => s.x), ys = stars.map(s => s.y), y = piece.y - piece.tall / 2;
    return [piece.x + Math.min(...xs) - 150, y + Math.min(...ys) - 40, piece.x + Math.max(...xs) + 150, y + Math.max(...ys) + 40];
  }
  return { show, paint, at, bounds, hover: name => name !== over && (over = name, true), mark: name => { marked = name; }, get any() { return stars.length > 0; }, get open() { return wanted === 1 && stars.length > 0; } };
}
