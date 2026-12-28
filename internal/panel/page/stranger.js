'use strict';

const reaching = () => isIn('access') && !inChecks() && drawing === other.data.strangers[who].drawing;

function wayTo(id) {
  const near = drawing.flows.filter(f => f.from === id || f.to === id), ends = new Set(near.flatMap(f => [f.from, f.to]));
  const lines = drawing.flows.filter(f => near.includes(f) || f.from === 'outside' && near.some(n => n.from === f.to));
  scene.highlight(['outside', ...ends], f => lines.includes(f));
}

function showReached() {
  const { [who]: r } = other.data.strangers;
  if (reaching()) scene.highlight(null);
  else scene.highlight(r.nodes, f => r.lines.includes(drawing.flows.indexOf(f)), [], () => '');
  rest();
}
