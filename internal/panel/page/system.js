'use strict';

async function openSystem(file) {
  const data = await look('/system', { file });
  if (data) enter({ name: 'system', data, drawing: data.drawing, show: showSystem });
}
async function renewSystem() {
  const was = other, data = await ask(`/${was.name}`, { file: was.data.system?.file });
  if (!data || other !== was) return;
  const before = new Set(drawing.nodes.map(n => n.id));
  other = { ...other, data };
  chooser();
  drawing = other.drawing = drawnFor(data);
  drawing.zones ||= [];
  scene.draw(drawing, true);
  scene.mark(marked(changes()), drawing.nodes.map(n => n.id).filter(id => !before.has(id)));
  keepView();
}
function showSystem() {
  view = showSystem;
  resting();
  scene.highlight(null);
  rest();
}
