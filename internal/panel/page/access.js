'use strict';

const WHO = { anyone: 'Without an account', account: 'With an account', checks: 'Checks' };
let who = 'anyone';
const inChecks = () => isIn('access') && who === 'checks';

const drawnFor = data => !isIn('access') ? data.drawing : who === 'checks' ? data.checks.drawing : data.strangers[who].drawing || data.drawing;

async function openAccess(asked = 'anyone') {
  const data = await look('/access');
  if (!data) return;
  who = asked;
  other = { name: 'access', data };
  chooser();
  enter({ ...other, drawing: drawnFor(data), show: showAccess });
}

function chooser() {
  const has = isIn('access') && other.data;
  $('who').hidden = !has;
  if (!has) return $('who').replaceChildren();
  if (!has.checks && who === 'checks') who = 'anyone';
  $('who').replaceChildren(...Object.keys(WHO).filter(w => w !== 'checks' || has.checks).map(w => {
    const b = button(WHO[w], '', () => { who = w; enter({ ...other, drawing: drawnFor(other.data) }); }), count = has.strangers[w]?.can.length;
    if (count) b.append(el('span', 'count', String(count)));
    b.setAttribute('aria-pressed', w === who);
    return b;
  }));
}

function showAccess() {
  view = showAccess;
  if (who !== 'checks') return showReached();
  scene.highlight(null);
  rest();
}
