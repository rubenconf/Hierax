'use strict';

const distinct = list => [...new Set(list)];
const short = s => s.replace(/^https:\/\/(www\.)?/, '');
const known = p => (state.checked?.findings || []).filter(f => f.package === p.name && f.version === p.version);

let looking = '';
async function go(route, body, says) {
  const [before, was] = [view, other];
  looking = says;
  before();
  const r = await send(route, 'POST', body);
  looking = r.status >= 400 ? await r.text() : '';
  await poll();
  if (other === was || other?.name === was?.name) (view === before ? before : view)();
}
function asks(text, says, route, about) {
  const b = button(text, 'primary', () => go(route, undefined, says));
  b.title = about;
  b.disabled = looking.endsWith('…');
  return b;
}

const pair = (...inside) => el('li', 'pair', ...inside);
function finding(f) {
  const a = el('a', '', f.id), li = pair(bold(a), note(f.severity), el('span', 'whole', `${short(f.package)} ${f.version}${f.fixed.length ? ` → ${f.fixed.join(' or ')}` : ''}`));
  a.href = f.link; a.target = '_blank'; a.rel = 'noreferrer';
  li.title = f.summary;
  return li;
}
const listed = found => group(`Known CVEs (${found.length})`, [...found].sort((a, b) => rank(a) - rank(b)).map(finding), 5);
function everyCVE() {
  const { checked, packages } = state;
  if (checked) return checked.findings.length ? listed(checked.findings) : [el('h2', '', 'Known CVEs'), el('p', 'soft', `None in ${checked.packages} packages`)];
  return packages?.length ? [el('h2', '', 'Known CVEs'), asks('Look for known CVEs', 'Asking osv.dev…', '/cves', 'Sends the names and versions of the packages to osv.dev')] : [];
}

const ownerOf = h => h && soft(h.parties.map(p => p.name).join(', ') || h.unknown || 'not known');
function everyOwner() {
  const hosts = Object.entries(state.hosts || {});
  return hosts.length ? group('Who is behind', hosts.map(([host, h]) => pair(bold(host), ownerOf(h))), 6)
    : [el('h2', '', 'Who is behind'), asks('Look who is behind', 'Asking the DNS…', '/behind', 'Asks the DNS for the names that the project uses')];
}

const open = (port, is, ...more) => pair(bold(port), is && soft(is), ...more);
function ofScan(s) {
  const rows = s.open.map(o => open(`${o.port}`, o.is || (o.usual ? `${o.usual}?` : 'not known'), o.noPassword && note('without a password')));
  return [
    el('h2', '', `Open ports of ${s.server}${s.done ? ` (${s.open.length})` : `, ${Math.floor(100 * s.tried / s.total)}%`}`),
    ...(rows.length ? someOf(rows, 12) : []), ...s.notes.map(note),
  ];
}
const scansOf = host => (state.scans || []).filter(s => !host || s.server === host).flatMap(ofScan);
function findPorts(host = '') {
  const server = el('input'), form = el('form', '', el('h2', '', 'Find open ports'), server, el('button', 'primary', 'Find'));
  server.value = host;
  server.placeholder = 'address or name';
  server.required = true;
  server.setAttribute('aria-label', 'Server');
  form.onsubmit = e => { e.preventDefault(); go('/ports', { server: server.value }, 'Starting…'); };
  return form;
}
function portsOf(c) {
  const outer = c.ports.filter(p => p.outside), inner = c.ports.filter(p => !p.outside && !outer.some(o => (o.inside || o.outside) === p.inside));
  return group('Ports', [...outer, ...inner].map(p => open(p.outside ? `${p.outside === '?' ? 'not written' : p.outside} → ${p.inside || p.outside}` : p.inside, p.computer ? 'only this computer' : !p.outside && 'only inside')), 10);
}

function everything() {
  if (state.phase !== 'ready') return [el('p', state.phase === 'error' ? 'note' : 'soft', state.error || (state.phase === 'empty' ? 'Open a project first' : 'Reading…'))];
  return [...everyCVE(), ...everyOwner(), looking && el('p', 'note', looking), ...scansOf(), findPorts()].filter(Boolean);
}
function rest() {
  $('side').replaceChildren(...everything());
  unfold(wantsSide || isIn('versions') || state.phase === 'error');
}
function card(name, ...rows) {
  rows = rows.filter(Boolean);
  $('side').replaceChildren(...(rows.length ? [title(name), ...rows] : everything()));
  $('side').scrollTop = 0;
  unfold(rows.length > 0 && wantsSide);
}
function tell(...rows) {
  $('side').replaceChildren(...rows);
  unfold(true);
}
function ofHost(host) {
  return host ? [ownerOf(state.hosts?.[host]), looking && el('p', 'note', looking), ...scansOf(host), findPorts(host)] : [];
}

const containerOf = id => other.data.system?.containers.find(c => `container-${c.id}` === id);
const webHost = () => { try { return /^https?:/.test(state.destination) ? new URL(state.destination).hostname : ''; } catch { return ''; } };
const domainOf = host => (state.domains || []).find(d => host === d.name || host.endsWith(`.${d.name}`));
const hostOf = id => node(id)?.host || containerOf(id)?.routes?.[0]?.where.split('/')[0] || (/^(outside|exit-|server-|port-|front-|weak-)/.test(id) ? '' : webHost());
function namesAround(id, open, marked) {
  const d = domainOf(hostOf(id) || '');
  if (d) scene.around(id, d.name, d.names.map(n => ({ ...n, label: n.name.slice(0, -d.name.length - 1) })), open, marked);
  else scene.around(null);
}
function resting() {
  const p = drawing.nodes.find(n => !/^(outside|front-)/.test(n.id) && domainOf(hostOf(n.id) || '')) || drawing.nodes.find(n => domainOf(hostOf(n.id) || ''));
  if (p) namesAround(p.id, false);
}
let around = '';
function showName(id, name) {
  if (!node(id) || !domainOf(name)?.names.some(n => n.name === name)) return cover();
  view = () => showName(id, name);
  scene.highlight([id], () => false);
  namesAround(around = id, true, name);
  card(name, ...ofHost(name));
}

const lookedFor = new Set();
function findDocs(c) {
  const key = `${state.destination} ${c?.name}`;
  if (!c || c.docs || lookedFor.has(key) || !(c.kind === 'mcp' ? c.runs : c.kind === 'api' && c.host)) return;
  lookedFor.add(key);
  send('/docs', 'POST', { name: c.name, there: false }).then(poll);
}

function showPiece(id) {
  const n = node(id), c = containerOf(id);
  if (isIn('system')) {
    if (domainOf(hostOf(id) || '')) scene.highlight([id], () => false);
    namesAround(around = id, true);
  }
  card(n.name, ...listed(foundIn(n)), ...(c ? portsOf(c) : []), ...ofHost(hostOf(id)));
  findDocs(other.data.connections?.find(o => o.id === id));
}
