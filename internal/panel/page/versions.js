'use strict';

const WEAK = 10;
const SEVERITY = ['critical', 'high', 'moderate', 'medium', 'low'];
const rank = f => (SEVERITY.indexOf(f.severity.toLowerCase()) + 1 || SEVERITY.length + 1);
const keyOf = id => id.replace(/^container-/, '');
function weakPackages() {
  const by = new Map();
  for (const f of state.checked?.findings || []) {
    const key = `${f.package} ${f.version}`;
    if (!by.has(key)) by.set(key, [f.package, f.version, []]);
    by.get(key)[2].push(f);
  }
  const worst = ([, , found]) => Math.min(...found.map(rank));
  return [...by.values()].sort((a, b) => worst(a) - worst(b));
}
function knownIn(id) {
  const { image, packages } = other.data.software?.[id] || { image: {}, packages: [] };
  return [image, ...packages.map(i => state.packages[i])].filter(Boolean).flatMap(known);
}
function withAlerts({ drawing, software }) {
  const nodes = [], flows = [], owners = drawing.nodes.filter(n => software[keyOf(n.id)]), worst = weakPackages();
  for (const [i, [name, version, found]] of worst.slice(0, WEAK).entries()) {
    const uses = owners.filter(n => software[keyOf(n.id)].packages.some(k => state.packages[k]?.name === name && state.packages[k].version === version));
    if (!uses.length) continue;
    const fixed = found.flatMap(f => f.fixed).sort((a, b) => a.localeCompare(b, undefined, { numeric: true })).at(-1);
    nodes.push({ id: `weak-${i}`, kind: 'external', name: short(name), role: fixed ? `${version} → ${fixed}` : version, parts: [`${found.length} known`], weight: 1, refs: [], evidence: [], weak: [name, version] });
    for (const n of uses) flows.push({ from: n.id, to: `weak-${i}`, carries: 'uses', seen: true, evidence: [], sites: [], code: [] });
  }
  const said = ({ name, version, written }) => name && (version || `${written || 'latest'}, exact version not written`);
  const one = n => {
    const id = keyOf(n.id);
    if (!software[id]) return n;
    const count = knownIn(id).length;
    return { ...n, ip: '', role: said(software[id].image) || '', alert: count ? `${count} known CVE` : '' };
  };
  return { ...drawing, nodes: [...drawing.nodes.map(one), ...nodes], flows: [...drawing.flows, ...flows] };
}
async function openVersions() {
  const data = await look('/versions');
  if (!data) return;
  other = { name: 'versions', data };
  enter({ ...other, drawing: withAlerts(data), show: showVersions });
}
const foundIn = n => n.weak ? state.checked.findings.filter(f => f.package === n.weak[0] && f.version === n.weak[1]) : knownIn(keyOf(n.id));

function showVersions() {
  view = showVersions;
  scene.highlight(null);
  rest();
}
