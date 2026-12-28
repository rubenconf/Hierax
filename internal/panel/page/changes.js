'use strict';

const changes = () => state.changes || [];

function showChanges() {
  if (other) leave();
  if (!changes().length) return cover();
  view = showChanges;
  const pieces = distinct(changes().map(c => c.node).filter(Boolean));
  scene.highlight(pieces.length ? pieces : null, () => false, []);
  tell(title($('changes').textContent), button('Mark as seen', 'primary', () => send('/seen', 'POST').then(poll)));
}
