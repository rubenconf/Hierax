'use strict';

const $ = id => document.getElementById(id);
const accessKey = location.hash.slice(1);
const send = (route, method = 'GET', payload) =>
  fetch(route, { method, headers: { 'X-Hierax': accessKey }, body: payload && JSON.stringify(payload) });

let state = { phase: 'empty' };
const NOTHING = { title: '', nodes: [], flows: [], journeys: [] };
let drawing = NOTHING;

let wantsSide = false;
let clock = 0, closed = false;

function el(kind, cls, ...inside) {
  const e = document.createElement(kind);
  if (cls) e.className = cls;
  e.append(...inside.filter(x => x != null && x !== false));
  return e;
}
function button(text, cls, action) {
  const b = el('button', cls, text);
  b.onclick = action;
  return b;
}
const folded = (title, ...inside) => el('details', '', el('summary', '', title), ...inside);

const node = id => drawing.nodes.find(n => n.id === id);
const note = text => el('span', 'note', text);
const soft = text => el('span', 'soft', text);
const bold = text => el('b', '', text);
const title = text => el('h1', '', text);
const list = rows => el('ul', 'list', ...rows);

function someOf(rows, shown = 6) {
  if (rows.length <= shown + 1) return [list(rows)];
  return [list(rows.slice(0, shown)), folded(`${rows.length - shown} more`, list(rows.slice(shown)))];
}
const group = (title, rows, shown) => rows.length ? [el('h2', '', title), ...someOf(rows, shown)] : [];

const isNarrow = () => matchMedia('(max-width: 820px)').matches;

function unfold(open) {
  const same = $('side').hidden === !open;
  $('side').hidden = !open;
  $('unfold').setAttribute('aria-expanded', open);
  if (same) return;
  if (open && isNarrow() && !$('settings').hidden) settings(false);
  if (!open || !scene.uncover()) scene.fit();
}

async function ask(route, body) {
  const r = await send(route, 'POST', body);
  if (r.status < 400) return r.json();
  $('message').textContent = await r.text();
}
