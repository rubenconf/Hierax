'use strict';

const EXAMPLE = (() => {
  const node = (id, kind, name, what, parts, weight = 1) => ({ id, kind, name, what, parts, weight, evidence: [] });
  const flow = (from, to, carries, seen = true) => ({ from, to, carries, seen, evidence: [] });
  const journey = (name, summary, steps) => ({
    name, summary, kind: '',
    steps: steps.map(([node, what, cameFrom], i) => ({ node, what, cameFrom: cameFrom ?? (i ? steps[i - 1][0] : ''), via: [], fnName: '', site: '' })),
  });
  return {
    title: 'An example shop',
    tagline: 'It is invented. This is how an application looks: its screens, what they ask of the backend and where each thing ends.',
    author: '',
    nodes: [
      node('catalog', 'screen', 'Catalog', 'Where products are searched and compared.', ['Home', 'Search box', 'Product page', 'Reviews']),
      node('basket', 'screen', 'Basket and payment', 'The steps to pay for an order.', ['Basket', 'Address', 'Payment']),
      node('account', 'screen', 'My account', 'What each customer sees of their purchases.', ['My orders', 'My details']),
      node('management', 'screen', 'Management', 'The internal part, for whoever runs the shop.', ['Products', 'Stock', 'Orders of the day']),
      node('search', 'backend', 'Search products', 'Filters and sorts the catalog by what is typed.', ['Filters', 'Order'], 2),
      node('buy', 'backend', 'Charge an order', 'Checks the stock, works out the total and asks for the payment.', ['Reserve stock', 'Work out shipping', 'Charge', 'Create order'], 5),
      node('clients', 'backend', 'Customer accounts', 'Identifies each customer and shows them only what is theirs.', ['Log in', 'Change details'], 2),
      node('products', 'data', 'Products', 'What is sold and how much is left.', ['products', 'stock', 'reviews']),
      node('orders', 'data', 'Orders and customers', 'Who bought what.', ['orders', 'clients']),
      node('notices', 'background', 'Notices', 'Sent later, without keeping the buyer waiting.', ['Order paid', 'Order sent']),
      node('bank', 'external', 'Payment gateway', 'Another company that takes the payment.', ['Payments']),
      node('mail', 'external', 'Mail', 'Another company that delivers the messages.', ['Deliveries']),
    ],
    flows: [
      flow('catalog', 'search', 'text and filters'), flow('basket', 'buy', 'basket, address and card'),
      flow('account', 'clients', 'mail and password'), flow('management', 'search', 'product changes'),
      flow('search', 'products', 'which products to show'), flow('buy', 'products', 'units sold'),
      flow('buy', 'orders', 'new order'), flow('buy', 'bank', 'amount and card', false),
      flow('buy', 'notices', 'paid order', false), flow('clients', 'orders', 'orders of the customer'),
      flow('notices', 'mail', 'message to the customer', false),
    ],
    journeys: [
      journey('Someone buys', 'The stock is checked, payment is taken and the order is saved.', [
        ['basket', 'The purchase is confirmed.'], ['buy', 'Checks the stock and works out the total.'],
        ['bank', 'Charges the card.'], ['orders', 'Saves the order.', 'buy']]),
      journey('The customer is told', 'The message goes out later, without keeping the buyer waiting.', [
        ['buy', 'Leaves the notice noted.'], ['notices', 'Prepares the message.'], ['mail', 'Delivers it.']]),
    ],
  };
})();

const sent = [];
let VERSIONS = null, NETWORK = {}, OVERVIEW = {}, CONTAINERS = {}, TABLES = {}, ACCESS = {}, STRUCTURE = {}, SYSTEM = {};
let response = { version: 1, phase: 'empty' };
window.fetch = async (route, options) => {
  if (route === 'inter.woff2') return { arrayBuffer: async () => new ArrayBuffer(3) };
  sent.push(`${options.method} ${route} ${options.body || ''}`);
  if (route === '/draw') response = { ...response, version: 3, isDrawing: true };
  return { status: 200, text: async () => route === '/folder' ? 'C:/invented/shop' : route === '/analyze' && options.body.includes('?') ? 'Asked in the chat' : '', json: async () => route === '/network' ? NETWORK : route === '/versions' ? (VERSIONS || CONTAINERS) : route === '/system' ? SYSTEM : route === '/overview' ? OVERVIEW : route === '/tables' ? TABLES : route === '/access' ? ACCESS : route === '/structure' ? STRUCTURE : route === '/inside' ? OVERVIEW.inside : route === '/facts' ? 'R1 GET /orders' : structuredClone(response) };
};
window.requestAnimationFrame = f => setTimeout(f, 16);
const EVIL = '<img src=x onerror="window.leaked=1">';
const wait = ms => new Promise(r => setTimeout(r, ms));

addEventListener('load', async () => {
  const lines = [], say = (good, what) => lines.push(`${good ? 'OK   ' : 'FAIL '} ${what}`);
  const clickOn = e => {
    e.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, clientX: 300, clientY: 300 }));
    e.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, clientX: 300, clientY: 300 }));
  };
  const world = document.querySelector('#scene > g'), scaleNow = () => +/scale\((.*)\)/.exec(world.getAttribute('transform'))[1];
  const side = document.getElementById('side'), strip = document.getElementById('strip'), howMany = s => document.querySelectorAll(s).length;
  try {
    await wait(300);
    say(!howMany('.node') && !howMany('.zone') && !side.querySelector('li') && document.activeElement === document.getElementById('destination'), 'without a project nothing is drawn, and the bar waits for one');
    response = { version: 1.5, phase: 'ready', destination: 'invented', drawing: EXAMPLE };
    await poll();
    await wait(900);
    say(howMany('.node') === EXAMPLE.nodes.length && howMany('.cable') === EXAMPLE.flows.length, 'a project appears whole');
    const canvas = document.getElementById('scene').getBoundingClientRect();
    say([...document.querySelectorAll('.node')].every(n => {
      const r = n.getBoundingClientRect();
      return r.left >= 0 && r.top >= canvas.top && r.right <= canvas.right && r.bottom <= canvas.bottom;
    }), 'everything fits in view');

    const before = scaleNow();
    document.getElementById('scene').dispatchEvent(new WheelEvent('wheel', { deltaY: -100, clientX: 400, clientY: 400, cancelable: true }));
    await wait(40);
    const after = scaleNow();
    await wait(300);
    say(after > before && after === scaleNow() && after < before * 1.4, 'the wheel zooms in at once, without passing through sizes in between');
    document.getElementById('scene').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await wait(900);
    say(Math.abs(scaleNow() - before) < 0.01, 'a double click on the ground goes back to the whole view');

    clickOn(document.querySelector('[data-id=buy] .up'));
    say(side.hidden, 'a piece without CVEs, owner or ports lights up, and the panel has nothing to say');
    say(howMany('.cable.lit') === 5 && document.querySelector('[data-id=account]').classList.contains('off'), 'only its connections light up');
    dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    say(howMany('.off') === 0, 'Escape releases it');
    follow(EXAMPLE.journeys[1]);
    say(howMany('.number') === 3 && howMany('.cable.lit') === 2, 'a journey numbers its steps');

    response = {
      version: 2, phase: 'ready', destination: 'shop', models: [{ name: 'Test', company: 'Anthropic' }],
      report: { summary: [], problems: [{ title: EVIL, reason: '', fix: '', site: '' }], routes: [], notices: [] },
      drawing: { title: EVIL, tagline: '', journeys: [], flows: [], nodes: [{ id: EVIL, kind: 'backend', name: EVIL, what: EVIL, parts: [EVIL], evidence: [], weight: 9 }] },
    };
    await poll();
    say(!sent.some(x => /\/(draw|model|interpret)/.test(x)), 'nothing is sent by itself from the page');
    clickOn(document.querySelector('.node .up'));
    await wait(100);
    say(!window.leaked && !howMany('#side img'), 'text from a project is not executed');
    choose(null);
    const itsPlace = state.destination;
    state.destination = 'C:\\invented\\work\\shop';
    tellPlace();
    const folded = $('destination').value;
    $('destination').onfocus();
    say(folded === '…/work/shop' && $('destination').value === state.destination, 'the bar shows the name of the project, and its whole path to write in it');
    state.destination = itsPlace;
    say($('pick').nextElementSibling === $('go') && $('pick').getBoundingClientRect().width > 30 && getComputedStyle($('pick')).opacity === '1', 'the button of the folder is in the bar, next to the arrow');
    $('pick').click();
    await wait(50);
    say(sent.includes('POST /folder ') && $('destination').value === 'C:/invented/shop' && sent.some(s => s.startsWith('POST /analyze') && s.includes('C:/invented/shop')), 'choosing a folder writes it in the bar and opens it');
    $('destination').value = 'who can delete an order?';
    await analyze();
    say($('message').textContent === 'Asked in the chat' && !$('destination').value.includes('?'), 'a question in the bar goes to the chat, and the bar goes back to the project');
    $('message').textContent = '';
    state.model = 'Test';
    $('gear').click();
    say($('settings').textContent.includes('README and code to Anthropic'), 'the settings say what is sent to draw');
    const mover = () => $('settings').querySelector('.check input');
    mover()?.click();
    fillSettings();
    say(still ? !mover() : !mover().checked && !$('zoom').textContent.includes('motion'), 'the motion is stopped in the settings, and it stays so');
    mover()?.click();
    [...$('settings').querySelectorAll('button')].find(b => b.textContent === 'Draw').click();
    await wait(50);
    say(sent.some(x => x === 'POST /draw {"model":"Test","code":true}'), 'draws when accepted');

    const piece = (id, kind, shape, level) => ({ id, kind, shape, level, name: id, what: '', parts: [], evidence: [], weight: 1 });
    response = {
      ...response, version: 3,
      drawing: {
        title: 'Camera', tagline: '', total: 3, missing: [{ id: 'C9', text: 'Forgotten', site: 'forgotten.cpp:4' }], journeys: [], author: 'Test', nodes: [piece('start', 'start', '', 0), piece('network', 'backend', '', 1), piece('tel', 'external', 'phone', 0), piece('web', 'external', 'camera', 0)],
        flows: [{ from: 'start', to: 'network', carries: 'open()', seen: true, evidence: [], via: '', port: '', code: [] },
          { from: 'tel', to: 'network', carries: 'video', seen: true, evidence: [], via: 'HTTPS', port: '8443', what: 'Sends video.', network: {
            template: 'https://{ip}:8443/?k={key}', address: 'https://10.0.0.7:8443/?k={key}', visible: ['The IPs'], concealed: ['The key'],
            requests: [{ method: 'POST', path: '/api/video', what: '', site: 'net.cpp:5' }], traits: [{ topic: 'Access key', says: 'Asks for it.', site: 'net.cpp:3', found: true }] }, code: [
            { side: 'outside', what: 'Records.', file: 'phone.html', line: 7, text: EVIL }, { side: 'inside', what: 'Receives.', file: 'net.cpp', line: 9, text: 'receive();' }] }],
      },
    };
    await poll();
    say(document.querySelector('#zoom [aria-pressed=true]').title === '1 parts outside the map, of 3', 'the button of the view says what is in the code and not in the drawing');
    say(howMany('.node.phone') === 1 && document.querySelector('.port')?.textContent.includes('8443'), 'a phone enters through its port');
    clickOn(document.querySelector('.port'));
    say(howMany('.cable.lit') === 1 && side.hidden, 'pressing the connection lights it, without text');


    const step = (node, cameFrom, fnName) => ({ node, cameFrom, fnName, site: 'net.cpp:9', via: [] });
    response = { ...response, version: 4, painted: { ...response.drawing, path: { name: 'tel → network', steps: [step('tel', '', ''), step('network', 'tel', 'Net.receive()')] } } };
    await poll();
    say(howMany('.number') === 2 && howMany('.cable.lit') === 1  && side.hidden, 'what the chat asks lights up by itself');

    const standing = () => Object.fromEntries([...document.querySelectorAll('.node')].map(n => [n.dataset.id, n.getAttribute('transform')]));
    const was = standing(), placed = response.drawing.nodes.map(n => ({ ...n, place: drawing.nodes.find(o => o.id === n.id).place }));
    say(sent.some(x => x.startsWith('POST /places') && x.includes('"column"')), 'the place of each piece is remembered');
    const wider = { ...response.drawing, nodes: [...placed, piece('queue', 'backend', '', 1), piece('disk', 'data', '', 2)], flows: [...response.drawing.flows, { from: 'start', to: 'queue', carries: '', seen: true, evidence: [] }, { from: 'queue', to: 'disk', carries: '', seen: true, evidence: [] }] };
    response = { ...response, version: 5, drawing: wider, painted: { ...wider, path: { name: 'queue', steps: [step('queue', '', 'Queue.push()'), step('disk', 'queue', 'Disk.write()')] } } };
    await poll();
    const now = standing();
    say(howMany('.node') === 6 && Object.keys(was).every(id => was[id] === now[id]) && new Set(Object.values(now)).size === 6, 'a new piece moves nothing');

    clickOn($('scene'));
    await poll();
    choose('queue');
    say(side.hidden, 'what the chat points at does not open the panel');
    choose(null);
    say(sent.some(x => x.startsWith('POST /clear')), 'pressing outside removes what is marked');

    response = { ...response, version: 6, painted: undefined, drawing: { ...response.drawing, path: undefined, flows: [
      { from: 'start', to: 'network', carries: 'open()', seen: true, evidence: ['open()'], sites: ['a.cpp:1'] },
      { from: 'start', to: 'network', carries: 'Tap.frames', seen: true, shared: true, both: true, evidence: ['receive() puts in Tap.frames'], sites: ['net.cpp:4'] }] } };
    await poll();
    choose(null);
    const starts = side.hidden;
    document.getElementById('unfold').click();
    choose('start'); choose(null);
    const wanted = !side.hidden;
    document.getElementById('unfold').click();
    say(starts && wanted && side.hidden, 'the panel starts folded, and stays as the person leaves it');
    const panel = document.getElementById('panel'), last = [...document.querySelectorAll('.node')].sort((a, b) => b.getBoundingClientRect().right - a.getBoundingClientRect().right)[0], size = () => Math.round(last.getBoundingClientRect().width);
    last.classList.add('chosen');
    const wideBefore = size();
    wantsSide = true;
    $('unfold').click();
    await wait(100);
    say(!side.hidden && size() === wideBefore && last.querySelector('.up').getBoundingClientRect().right <= panel.getBoundingClientRect().left, 'choosing a piece neither resizes the drawing nor leaves the piece under the panel');
    const corner = document.getElementById('unfold').getBoundingClientRect(), whole = panel.getBoundingClientRect();
    say(corner.top >= whole.top && corner.right <= whole.right && whole.right <= innerWidth && whole.bottom <= innerHeight, 'the arrow is inside the panel, and the panel inside the window');
    last.classList.remove('chosen');
    press(null);
    clickOn(document.querySelector('.cable.shared .touch'));
    say(howMany('.cable.lit') === 1 && howMany('.cable.lit .tip') === 2, 'a queue is another kind of line, apart from the calls');

    choose('network');
    response = { ...response, version: 7, reading: 1, editor: true, changes: [
      { what: 'changed', name: 'Net.receive()', site: 'net.cpp:3', node: 'network', fresh: true }, { what: 'removed', name: 'Old.go()', site: 'old.cpp:1', node: '' }] };
    await poll();
    const lit = s => document.querySelector(`[data-id=network].${s}`);
    say(lit('changed')?.since > 0 && lit('chosen') && howMany('.node.changed') === 1, 'what has just changed blinks, without losing what was being looked at');
    document.getElementById('changes').click();
    say(side.textContent === '2 changesMark as seen' && document.getElementById('changes').textContent === '2 changes' && lit('changed'), 'the changes light up on the map, and can be marked as seen');
    response = { ...response, since: 'the last commit (abc)', effects: [{ what: 'removed', kind: 'access', subject: 'GET /x', text: 'asks for auth', site: 'web.php:3', look: true }] };
    await poll();
    say(document.getElementById('changes').classList.contains('look'), 'the button of the changes warns when the application does something else');
    response = { ...response, version: 8 };
    await poll();
    say(lit('changed') && !lit('fresh'), 'it does not blink again for something else');

    response = { ...response, version: 9, packages: [{ name: 'cart', version: '1.0', direct: true, site: 'x.lock:3' }] };
    await poll();
    VERSIONS = { system: null, software: { 'packages .': { image: { name: '' }, packages: [0] } }, drawing: { title: 'shop', journeys: [], flows: [], nodes: [{ ...piece('packages .', 'backend', '', 0), name: 'shop', place: { column: 0, row: 0 } }] } };
    document.getElementById('versions').click();
    await wait(60);
    say(isIn('versions') && howMany('.node') === 1, 'without containers, CVE draws the folders that have packages');
    say(!document.getElementById('versions').classList.contains('live') && [...side.querySelectorAll('button')][0].title.includes('Sends the names') && !sent.some(x => x.includes('/cves')), 'nobody is asked about the CVEs without saying what is sent');
    response = { ...response, version: 10, checked: { packages: 1, findings: [{ id: 'CVE-2025-1', link: 'https://osv.dev/x', package: 'cart', version: '1.0', severity: 'high', fixed: ['1.1', '1.0.9'], summary: EVIL, site: 'x.lock:3' }] } };
    [...side.querySelectorAll('button')].find(b => b.textContent === 'Look for known CVEs').click();
    await wait(100);
    say(sent.some(x => x.startsWith('POST /cves')) && side.textContent.includes('CVE-2025-1') && side.textContent.includes('→ 1.1 or 1.0.9') && !howMany('#side img'), 'the known CVEs appear when asked for');
    await wait(100);
    say(howMany('.node') === 2 && drawing.flows.length === 1 && drawing.nodes[1].name === 'cart' && drawing.nodes[1].role === '1.0 → 1.1', 'and the package that has them is drawn next to who uses it');
    choose('weak-0');
    say(side.textContent.includes('CVE-2025-1') && !howMany('#side img'), 'pressing it lists them');
    VERSIONS = null;
    leave(cover);

    const pieces = howMany('.node');
    const isPressed = id => document.getElementById(id).getAttribute('aria-pressed') === 'true';
    const GIVEN = { powers: [{ text: 'privileged', site: '' }], limits: [], keys: [], fixed: [], mounts: [] };
    CONTAINERS = { files: [], software: { web: { image: {}, packages: [] }, db: { image: {}, packages: [] } }, system: { file: 'compose.yml', apps: [], networks: [{ name: 'back', internal: true, ranges: ['10.0.0.0/24'] }], stores: [{ kind: 'volume', name: 'data', users: [{ id: 'db', to: '/var/lib', readOnly: true }] }], others: ['compose.test.yml'], containers: [
      { id: 'web', name: 'web', networks: ['back'], routes: [{ where: 'shop.example.org', site: '' }], ...GIVEN, reach: { containers: ['db'], unused: ['db'], internet: 'no', path: ['web'] }, image: 'php:8', site: 'compose.yml:2', ports: [{ outside: '80', inside: '80', site: 'compose.yml:9' }], links: [] }, { id: 'db', name: 'db', networks: [], routes: [], ...GIVEN, reach: { containers: [], unused: [], internet: 'no', path: [] }, image: 'postgres:16', site: 'compose.yml:12', ports: [], links: [] }] },
      drawing: { title: 'x', journeys: [], nodes: [{ ...piece('container-web', 'backend', '', 0), parts: ['php:8', 'port 80'], place: { column: 0, row: 0 } }, { ...piece('container-db', 'data', '', 0), place: { column: 1, row: 0 } }, { ...piece('store-data', 'background', '', 0), shape: 'plate', place: { column: 2, row: 0 } }],
        flows: [{ from: 'container-web', to: 'container-db', carries: 'DB_HOST', seen: true, evidence: ['DB_HOST'], sites: ['compose.yml:5'] }], zones: [{ name: 'DOCKER', nodes: ['container-web', 'container-db'] }] } };
    SYSTEM = CONTAINERS;
    response = { ...response, version: 11.5, system: true };
    await poll();
    document.getElementById('system').click();
    await wait(60);
    say(other.name === 'system' && howMany('.zone') === 1, 'the containers are in System');
    choose('container-web');
    say(['Ports', '80 → 80', 'Find open ports'].every(x => side.textContent.includes(x)) && side.querySelector('input').value === 'shop.example.org' && !['privileged', 'php:8', 'compose.yml'].some(x => side.textContent.includes(x)), 'a container tells its ports and offers to look for more at its name, and nothing else');
    CONTAINERS.software = { web: { image: { name: 'nginx', version: '1.20.0', written: '1.20.0', ecosystem: 'Bitnami' }, packages: [0] }, db: { image: { name: 'postgresql', version: '', written: '16', ecosystem: 'Bitnami' }, packages: [] } };
    const alerts = () => [...document.querySelectorAll('text.alert')].map(x => x.textContent).join();
    await openSystem();
    say(alerts() === '', 'System has no alerts');
    document.getElementById('versions').click();
    await wait(60);
    say(isIn('versions') && document.getElementById('versions').textContent === 'CVE' && document.getElementById('versions').classList.contains('live') && alerts() === '1 known CVE' && [...document.querySelectorAll('text.role')].some(x => x.textContent.includes('exact version not written')), 'Versions marks on the map the piece with known CVEs, and says which version cannot be checked');
    response = { ...response, version: 11.7, checked: { packages: 2, findings: [...response.checked.findings, { ...response.checked.findings[0], id: 'CVE-2025-2', package: 'nginx', version: '1.20.0' }] } };
    await poll();
    await wait(60);
    say(alerts() === '2 known CVE', 'and the mark arrives by itself when the answer does');
    choose('container-web');
    say(side.textContent.includes('CVE-2025-2') && side.textContent.includes('CVE-2025-1'), 'pressing it lists them');
    await openSystem();
    say(alerts() === '', 'leaving Versions takes the marks away');
    leave(cover);

    response = { ...response, version: 12, models: [{ name: 'Ollama (small)', company: '' }, { name: 'Claude (big)', company: 'Anthropic' }],
      unread: { languages: ['Rust'], left: 2, total: 3, by: '', done: 0, turn: 0, discarded: 1, error: '', found: [{ kind: 'port', what: '3000', site: 'main.rs:5', by: 'Ollama (small)' }] } };
    await poll();
    leave(cover);
    $('gear').click();
    await wait(60);
    const models = $('settings').querySelector('select'), use = $('settings').querySelector('.primary');
    say(!$('settings').hidden && models.selectedIndex === 0 && use.hidden, 'the model is chosen in the settings');
    models.selectedIndex = 2;
    models.onchange();
    say(!use.hidden && $('settings').textContent.includes('to Anthropic') && !sent.some(x => x.startsWith('POST /model')), 'it is said where the code goes before sending it');
    use.click();
    await wait(100);
    say(sent.some(x => x === 'POST /model {"model":"Claude (big)"}') && $('settings').hidden, 'and it is used from then on');
    cover();

    const area = (name, requests) => ({ id: 'area-' + name, name, requests, classes: [], group: name === 'songs' });
    const asks = (method, path, more) => ({ text: `${method} ${path}`, method, path, site: 'web.php:3', action: '', access: [], reads: [], writes: [], outside: [], from: [], says: '', ...more });
    OVERVIEW = { areas: [area('songs', [asks('GET', '/x'), asks('POST', '/x', { writes: ['songs'] })]), area('albums', [asks('GET', '/y', { access: ['auth'] })])],
      drawing: { title: EVIL, journeys: [], nodes: [{ ...piece('area-songs', 'backend', 'addresses', 0), parts: ['GET 1', 'POST 1'] }, piece('area-albums', 'backend', '', 0)], flows: [] },
      inside: { title: 'songs', journeys: [], nodes: [piece('Disk', 'data', '', 0)], flows: [] } };
    response = { ...response, version: 12, classes: true, overview: 'api', changes: [{ what: 'changed', name: 'Net.receive()', site: 'net.cpp:3', node: 'network', usedBy: ['GET /x'] }] };
    await poll();
    const savedNow = sent.filter(x => x.includes('/places')).length;
    document.getElementById('overview').click();
    await wait(60);
    say(document.querySelector('[data-id=area-songs].changed') && !document.querySelector('[data-id=area-albums].changed') && !howMany('#side img'), 'seen from above, what has changed lights up the areas that use it');
    say(howMany('.node .method') === 2, 'an address shows each method it accepts');
    press('area-songs');
    await wait(60);
    say(sent.at(-1).includes('area-songs') && side.hidden, 'pressing a group of addresses opens it');
    response = { ...response, version: 12.1, show: { n: 1, view: 'code', places: ['src/disk'] } };
    await poll();
    await wait(60);
    say(howMany('.node') === 1 && sent.some(x => x.startsWith('POST /inside') && x.includes('src/disk')), 'what is chosen in the chat is what the page shows');
    document.getElementById('overview').click();
    await wait(60);
    response = { ...response, version: 12.2 };
    await poll();
    await wait(60);
    say(other.name === 'overview', 'and pressing another view is not undone');
    response = { ...response, version: 12.3, show: { n: 2, view: 'map', places: [] } };
    await poll();
    say(howMany('.node') === pieces && sent.filter(x => x.includes('/places')).length === savedNow, 'and the map is as it was');

    const column = (name, more) => ({ name, type: 'int', key: false, to: '', many: false, inferred: false, site: 'a.sql:2', ...more });
    TABLES = { tables: [{ name: 'users', site: 'a.sql:1', columns: [column('id', { key: true })] }, { name: 'orders', site: 'a.sql:5', columns: [column('user_id', { to: 'users', inferred: true })] }],
      uses: { orders: { writes: ['POST /orders'], reads: [] } },
      drawing: { title: EVIL, journeys: [], flows: [{ from: 'model-orders', to: 'model-users', carries: 'user_id', evidence: ['user_id'], sites: ['a.sql:6'], seen: false }],
        nodes: [{ ...piece('model-users', 'data', 'table', 2), parts: ['# id'] }, { ...piece('model-orders', 'data', 'table', 1), parts: ['> user_id'] }] } };
    response = { ...response, version: 13, data: true, overview: '', show: undefined };
    await poll();
    document.getElementById('data').click();
    await wait(60);
    say(howMany('.node.table') === 2 && howMany('.mark-key') === 1 && howMany('.cable.inferred') === 1 && !howMany('#side img'), 'the tables show their columns and how they point at each other');
    response = { ...response, version: 13.1, show: { n: 3, view: 'data', places: ['orders'] } };
    await poll();
    await wait(60);
    say(document.querySelector('[data-id=model-orders]').classList.contains('chosen'), 'the chat points at a table');

    ACCESS = { ...SYSTEM, strangers: { note: '', anyone: { nodes: [], lines: [], can: [] }, account: { nodes: [], lines: [], can: [] } }, checks: { gates: [{ id: 'gate-in', name: 'authenticated()', kind: 'asks', site: 'S.java:3', requests: [asks('GET', '/a', { access: ['authenticated()'] })] }], also: [{ text: '/actuator/**', site: '' }],
      signIn: { gives: [{ who: 'POST /login', by: 'Tokens.give()' }], checks: [] },
      drawing: { title: EVIL, journeys: [], nodes: [piece('asker', 'screen', '', 0), piece('gate-in', 'background', '', 1)], flows: [{ from: 'asker', to: 'gate-in', carries: '', seen: true, evidence: [], sites: [] }] } } };
    response = { ...response, version: 13.5, show: { n: 4, view: 'checks', places: [] } };
    await poll();
    await wait(60);
    say(isPressed('access') && document.querySelector('[data-id=gate-in]') && !howMany('#side img'), 'the checks are drawn in Access');

    STRUCTURE = { structure: { style: 'MVC', features: [], against: [{ from: 'a/A.php', to: 'v/v.html', site: '' }],
      layers: [{ id: 'model', name: 'Models', files: ['a/A.php'], folders: ['a'] }, { id: 'view', name: 'Views', files: ['v/v.html'], folders: ['v'] }] },
      drawing: { title: EVIL, journeys: [], nodes: [piece('layer-model', 'backend', '', 0), piece('layer-view', 'screen', '', 1)], flows: [{ from: 'layer-model', to: 'layer-view', carries: '', seen: true, against: true, evidence: [], sites: [] }] } };
    response = { ...response, version: 13.7, structure: true, show: { n: 5, view: 'structure', places: [] } };
    await poll();
    await wait(60);
    say(howMany('.cable.against') === 1, 'the layers mark what does not follow the style');
    leave(cover);
    say(!other && isPressed('structure'), 'and going back leads to Structure, the code piece by piece');

    response = { ...response, version: 14, phase: 'working', progress: 'Reading the code', destination: 'big', drawing: null, data: false };
    await poll();
    say(!howMany('.node') && strip.textContent.includes('Reading the code') && strip.querySelector('progress') && !strip.hidden, 'while it reads, it says so and shows no other drawing');
    response = { ...response, version: 14.5, phase: 'ready', destination: 'stacks', overview: '', drawing: null, show: null, changes: [] };
    await poll();
    await wait(60);
    say(isPressed('system') && howMany('.node') > 1, 'a folder with only containers starts by them');
    response = { ...response, version: 15, phase: 'ready', destination: 'one', overview: 'api', drawing: { title: 'one', journeys: [], flows: [], nodes: [piece('one', 'backend', '', 0)] } };
    await poll();
    await wait(60);
    const box = document.getElementById('destination'), go = () => document.getElementById('where').requestSubmit();
    say(box.value === 'one', 'the box at the top says what is being looked at');
    leave(cover);
    openOverview();
    await wait(60);
    box.value = 'https://far.example.org';
    response = { ...response, version: 15.2 };
    await poll();
    say(box.value === 'https://far.example.org', 'and what is being typed is not lost');
    go();
    await wait(60);
    say(sent.some(x => x.startsWith('POST /analyze') && x.includes('far.example.org')), 'it asks to analyze it');
    response = { ...response, version: 15.6, phase: 'ready', destination: 'one' };
    await poll();
    await wait(60);
    response = { ...response, version: 15.85, isDrawing: false, unread: { languages: [], left: 4, total: 4, by: 'Small', done: 1, turn: 4, discarded: 0, error: '', found: [] } };
    await poll();
    say(strip.textContent.includes('Small 1 of 4') && strip.querySelector('progress').value === 1, 'the bar says how much is done');
    response = { ...response, version: 15.9, unread: null };
    await poll();
    say(strip.hidden, 'and goes away at the end');
    const asked = sent.filter(x => x.includes('/system')).length;

    response = { ...response, version: 16, destination: 'two' };
    await poll();
    await wait(60);
    say(!strip.querySelector('progress') && sent.filter(x => x.includes('/system')).length === asked + 1, 'another project read in an instant replaces the one in view');

    {
    const goes = (from, to) => ({ from, to, carries: 'app.py', seen: true, evidence: [], sites: [], code: [] }), stop = (node, cameFrom, back) => ({ node, cameFrom, back, via: [], fnName: '', site: '' });
    const trip = { title: 'two', journeys: [], nodes: [piece('user', 'external', '', 0), piece('web', 'backend', '', 0), piece('db', 'data', '', 0), piece('idle', 'backend', '', 0)], flows: [goes('user', 'web'), goes('web', 'db')],
      path: { name: 'user → web → db → web', trip: true, steps: [stop('user', ''), stop('web', 'user'), stop('db', 'web'), stop('web', 'db', true)] } };
      trip.nodes.forEach((n, i) => { n.place = { column: i, row: 0 }; });
    response = { ...response, version: 17, painted: trip };
    await poll();
    const one = id => document.querySelector(`[data-id=${id}]`).classList, visited = [];
    say(howMany('.packet') === 1 && one('user').contains('here') && one('web').contains('ahead') && one('idle').contains('off'), 'a simulated request starts at the first place, with the rest dimmed');
    for (let i = 0; i < 60 && !one('web').contains('here'); i++) await wait(100);
    say(one('web').contains('here') && !one('web').contains('ahead') && one('db').contains('ahead'), 'and lights up what it reaches, one after another');
    for (let i = 0; i < 90 && !(visited.includes('db') && one('web').contains('here')); i++) { if (one('db').contains('here')) visited.push('db'); await wait(100); }
    say(visited.includes('db') && one('web').contains('here'), 'the answer comes back by the same line');
    response = { ...response, version: 18, painted: undefined };
    await poll();
    await wait(60);
    say(!howMany('.packet, .ahead, .here'), 'and nothing of it stays when it is removed');
    }

    {
      const crowd = Array.from({ length: 24 }, (_, i) => ({ ...piece(`p${i}`, ['backend', 'screen', 'data'][i % 3], '', 0), shape: i % 3 ? '' : 'address', name: 'a name of a piece'.slice(0, 4 + i * 5 % 14), parts: Array(i * 7 % 6).fill('GET something'), place: { column: i % 4, row: Math.floor(i / 4) * 1.6 } }));
      const outlines = crowd.map(n => outlineOf(n)), { site } = layout(crowd, [], outlines), before = clash(outlines, i => [crowd[i].place.column * STEP, crowd[i].place.row]);
      say(before && !clash(outlines, i => [site[crowd[i].id].a, site[crowd[i].id].b]), 'the drawing opens until no piece covers the text or the name of another');
      const rows = [0, 1, 2, 3].map(c => crowd.filter(n => n.place.column === c).map(n => site[n.id].b));
      say(rows.every(r => r.every((b, i) => !i || b > r[i - 1])), 'and each one keeps its place among the others');
    }
    {
      const two = (id, node) => ({ id, name: id, nodes: [id + '-door', node], place: { column: 0, row: 0 } }), joins = (from, to, kind) => ({ from, to, kind, seen: true });
      const apart = nest({ nodes: ['web-door', 'form', 'api-door', 'orders'].map(id => ({ id })), flows: [joins('web-door', 'api-door', 'between'), joins('form', 'orders', 'request')], zones: [two('web', 'form'), two('api', 'orders')] });
      say(apart.flows.length === 1 && apart.flows[0].kind === 'request' && apart.flows[0].all.length === 2, 'if the frontend is in another container, the line between them says that it asks the API');
      const line = (from, to, kind) => ({ from, to, kind, carries: 'x', seen: true, evidence: [], sites: [], code: [] }), at = (id, shape, column, row) => ({ ...piece(id, 'backend', '', 0), shape, place: { column, row } });
      const room = (id, column, nodes) => ({ id, name: id, kind: 'backend', role: 'Backend', nodes, grounds: id === 'web' ? [{ name: 'Frontend', kind: 'front', nodes: ['api'] }, { name: 'API', kind: 'api', nodes: ['orders'] }] : [], place: { column, row: 0 } });
      const one = id => document.querySelector(`#scene [data-id=${id}]`), solid = id => one(id).querySelector('.solid').style, opened = id => one(id).querySelector('.within').style;
      const drawn = { nodes: [at('user', 'external', 0, 0), at('door', 'door', 0, 0), at('api', '', 1, 0), { ...at('orders', '', 2, 0), inside: [{ kind: 'backend', shape: 'class', name: 'Orders', parts: ['POST add'], weight: 1, evidence: [] }] }, at('table', '', 0, 0)],
        flows: [line('user', 'door', 'enter'), line('user', 'api', 'enter'), line('api', 'orders', 'request'), line('orders', 'table', 'data'), line('door', 'table', 'between')],
        zones: [{ name: 'back', kind: 'network', nets: [0], says: ['2 containers'], nodes: ['door', 'api', 'orders', 'table'] }, room('web', 1, ['door', 'api', 'orders']), room('db', 2, ['table'])] };
      scene.draw(drawn);
      await wait(600);
      const outer = [...document.querySelectorAll('#scene .cable')].filter(c => !c.closest('.within'));
      say(outer.length === 2 && outer[1].classList.contains('k-between') && solid('door').opacity === '1' && !document.querySelector('.within [data-id=door]'), 'from far, each container is one piece, with one line between two of them');
      const steps = async factor => {
        const seen = [];
        for (let i = 0; i < 14; i++) { scene.zoom(factor); await wait(400); seen.push(+solid('door').opacity); }
        return seen;
      };
      const wayIn = await steps(1.15), wayOut = await steps(1 / 1.15);
      say(wayIn.every((x, i) => !i || x <= wayIn[i - 1]) && wayIn.some(x => x > 0 && x < 1) && wayIn.at(-1) === 0, 'it opens little by little as one gets close');
      say(wayOut.every((x, i) => !i || x >= wayOut[i - 1]) && wayOut.at(-1) === 1, 'and closes the same way');
      scene.into(drawn.zones[1]);
      await wait(1500);
      say(solid('door').display === 'none' && +opened('door').opacity === 1 && one('api') && solid('orders').display !== 'none', 'going to a container opens it, with its pieces inside');
      const front = document.querySelectorAll('canvas')[1], inked = c => c.getContext('2d').getImageData(0, 0, c.width, c.height).data.filter((x, i) => i % 4 === 3 && x > 0).length;
      const most = async () => { let n = 0; for (let i = 0; i < 12; i++) { await wait(130); n = Math.max(n, inked(front)); } return n; };
      const near = await most();
      say(inked(document.querySelector('canvas')) > 5000 && near > 40, 'the canvas has the drawing, and another one the dots that move');
      for (let i = 0; i < 9; i++) scene.zoom(1.35);
      await wait(1500);
      say(await most() < near * 8, 'the dots do not grow with the zoom');
      say(document.querySelector('.tile').textContent.includes('Orders'), 'and each piece has its classes inside');
      scene.full();
      await wait(1500);
      say(solid('door').opacity === '1', 'and it closes again from far');
      const ground = [...document.querySelectorAll('.zone-name.side-front, .zone-name.side-api')].map(e => e.textContent);
      say(ground.join() === 'Frontend,API', 'inside a container, what is seen goes apart from the API');
      const box = (id, more) => ({ id, name: id, image: `${id}:1`, base: '', networks: ['back'], ports: [], fixed: id === 'web' ? [{ network: 'back', address: '10.5.0.7', now: true }] : [], reach: { containers: [], unused: [], path: [] }, powers: [], limits: [], keys: [], mounts: [], routes: [], ...more }), q = { ...asks('POST', '/orders', { from: ['Form.js'] }), query: [], in: { kind: 'object', fields: [{ name: EVIL, kind: 'text' }, { name: 'lines', many: true, may: true, fields: [{ name: 'id', kind: 'number' }] }] }, out: { kind: 'object', fields: [{ name: 'total', kind: 'number' }] } };
      const nodes = [at('outside', 'external', 0, 0), at('container-web', 'door', 0, 0), { ...at('orders', 'address', 1, 0), evidence: [{ text: 'POST /orders', site: 'secret.js:1' }] }, at('container-db', 'door', 0, 0)];
      SYSTEM = { files: ['compose.yml'], requests: [q], tables: [], system: { file: 'compose.yml', networks: [{ name: 'back', ranges: ['10.5.0.0/24'], internal: true }], containers: [box('web', { ports: [{ outside: '80', inside: '8080' }] }), box('db')] },
        software: { web: { image: { ecosystem: '', name: '', version: '', written: '1' }, packages: [0] }, db: { image: { ecosystem: 'Bitnami', name: 'postgresql', version: '9.6.24', written: '9.6.24' }, packages: [] } },
        drawing: { title: 'shop', note: '', journeys: [], nodes, flows: [{ ...line('outside', 'container-web', 'enter'), ports: '80' }, { ...line('container-web', 'container-db', 'between'), ports: '5432', usual: true }],
          zones: [{ name: 'back', kind: 'network', nets: [0], says: ['10.5.0.0/24', '2 containers'], nodes: ['container-web', 'orders', 'container-db'] }, { ...room('web', 1, ['container-web', 'orders']), ip: '10.5.0.7', grounds: [] }, room('db', 2, ['container-db'])] } };
      response = { ...response, version: 19, system: true, packages: [{ ecosystem: 'npm', name: 'cart', version: '1.0', range: '^1.0', direct: true, site: 'web/package.json:3' }], checked: { packages: 2, findings: [{ id: 'CVE-2025-9', link: 'https://osv.dev/y', package: 'postgresql', version: '9.6.24', severity: 'high', fixed: [], summary: EVIL, site: 'secret.yml:3' }] } };
      await poll();
      leave(cover);
      await home();
      say(other?.name === 'system', 'a project starts by everything together');
      const pressButton = id => document.getElementById(id).click();
      pressButton('structure');
      say(!other && howMany('.node') > 0 && document.getElementById('structure').getAttribute('aria-pressed') === 'true', 'Structure draws the code');
      pressButton('system');
      await wait(60);
      pressButton('system');
      await wait(60);
      say(other?.name === 'system', 'and System always draws the system, however many times it is pressed');
      const labels = [...document.querySelectorAll('.port-name')].map(e => e.textContent), press = s => clickOn(document.querySelector(`#scene ${s}`));
      say(labels.includes('80') && labels.includes('5432 usual'), 'each line between containers has its port, and says if nobody wrote it');
      say([...document.querySelectorAll('.node .role, .role')].some(e => e.textContent.includes('10.5.0.7')) && [...document.querySelectorAll('.zone-name')].some(e => e.textContent.includes('10.5.0.0/24')), 'the address of a container is under its name, and the one of a network in its border');
      release();
      side.hidden = true;
      const covered = [...document.querySelectorAll('.zone-name')].filter(t => document.querySelector('#scene .cable:not(.within *)').compareDocumentPosition(t) & Node.DOCUMENT_POSITION_PRECEDING && !t.closest('.within'));
      say(howMany('.zone-name') && !covered.length, 'the name of a ground is over the lines');
      const edge = [0, 6, 0, 6], free = { segments: [], boxes: [] }, onSpot = quietSpot(edge, 2, 1, free), blocked = { boxes: [], segments: [[isometric(5.8, 5), isometric(9, 5)]] }, moved = quietSpot(edge, 2, 1, blocked);
      say(!onSpot.crossed && onSpot.side === 'right' && !moved.crossed && `${moved.dots}` !== `${onSpot.dots}`, 'and it goes where no line passes');
      say(quietSpot([0, 1, 0, 1], 2, 1, { boxes: [], segments: [[isometric(-3, 0.9), isometric(5, 0.9)], [isometric(0.9, -3), isometric(0.9, 5)]] }).crossed, 'if a line passes everywhere, the line is cut around the letters');
      say(side.hidden, 'opening the system does not open the panel');
      press('[data-id="container-db"]');
      say(!side.hidden && side.textContent === 'container-dbKnown CVEs (1)CVE-2025-9highpostgresql 9.6.24', 'pressing a container opens the panel with its CVEs, and nothing else');
      press('[data-id="container-web"]');
      say(!side.hidden && side.textContent === 'container-webPorts80 → 8080', 'pressing another one changes it');
      clickOn($('scene'));
      say(side.hidden, 'pressing outside folds it');
      const bar = ['system', 'access', 'overview', 'structure', 'data', 'versions'], lit = () => bar.filter(isPressed).join(), names = { overview: 'overview', structure: undefined };
      ACCESS = { ...ACCESS, ...SYSTEM, drawing: SYSTEM.drawing };
      response = { ...response, version: 19.1, overview: 'api', data: true };
      await poll();
      const visits = [];
      for (const name of [...bar, ...bar.flatMap(n => [n, n])]) {
        pressButton(name);
        await wait(40);
        visits.push(!$(name).hidden && lit() === name && other?.name === (name in names ? names[name] : name));
      }
      say(visits.every(Boolean), `each button opens its view, pressed once or twice, and only it is lit (${visits})`);
      const answers = window.fetch;
      window.fetch = async (route, options) => { if (route === '/system') await wait(120); return answers(route, options); };
      pressButton('system');
      pressButton('data');
      await wait(300);
      say(lit() === 'data' && other.name === 'data', 'with two in a row, the last one stays, even if the first answers later');
      pressButton('system');
      pressButton('structure');
      await wait(300);
      say(lit() === 'structure' && !other, 'also when the last one asks for nothing');
      window.fetch = answers;
      pressButton('system');
      await wait(60);
      const can = { text: `Delete ${EVIL}`, kind: 'sure', requests: ['POST /orders'], nodes: ['orders'], ask: 'Close it' };
      ACCESS = { ...SYSTEM, strangers: { note: '', anyone: { nodes: ['outside', 'container-web', 'orders'], lines: [0], can: [can] }, account: { nodes: ['outside'], lines: [], can: [] } } };
      say($('who').hidden, 'System has no choices');
      await openAccess();
      const each = () => [...$('who').querySelectorAll('button')], unlit = id => document.querySelector(`#scene [data-id="${id}"]`).classList.contains('off');
      say(!$('who').hidden && each().map(b => b.textContent).join() === 'Without an account1,With an account' && isPressed('access'), 'Access begins by who has no account, and has no checks to choose if none was read');
      if (side.hidden) $('unfold').click();
      say(unlit('container-db') && !unlit('container-web') && !side.hidden && !side.textContent.includes('Delete'), 'without an account, what is not reached goes off');
      const drags = (kind, x) => $('scene').dispatchEvent(new PointerEvent(kind, { bubbles: true, clientX: x, clientY: 300 }));
      drags('pointerdown', 300), drags('pointermove', 340), drags('pointerup', 340);
      say(side.hidden && unlit('container-db'), 'dragging the map folds the panel, and what was lit stays');
      each()[0].click();
      const place = (column, row) => ({ column, row }), reached = (id, kind, at) => ({ id, kind, name: id, what: '', parts: [], refs: [], weight: 1, shape: '', level: 0, place: at, evidence: [{ text: 'POST /orders', site: 'a.js:1' }] });
      const way = (from, to) => ({ from, to, carries: 'reads', seen: true, kind: 'open', evidence: ['POST /orders'], sites: ['a.js:1'], code: [] });
      ACCESS.strangers.anyone.drawing = { ...EXAMPLE, note: '', nodes: [reached('outside', 'screen', place(0, 0)), reached('way-orders', 'backend', place(1, 0)), reached('table-people', 'data', place(2, 0))], flows: [way('outside', 'way-orders'), way('way-orders', 'table-people')] };
      await openAccess();
      say(howMany('.node') === 3 && howMany('.cable.k-open') === 2, 'without an account there is a drawing of its own, from who connects to what is reached');
      press('[data-id="table-people"]');
      say(!howMany('#scene .off') && side.hidden, 'pressing what is reached lights the whole way to it');
      delete ACCESS.strangers.anyone.drawing;
      await openAccess();
      await openSystem();
      say($('who').hidden && !howMany('#scene .off'), 'and System brings everything back');
      $('unfold').click();
      if (!side.hidden) $('unfold').click();
      const starts = async (format, n = 6) => { const file = await FORMATS[format](), bytes = new Uint8Array(await file.arrayBuffer()); return [bytes.slice(0, n), bytes.slice(-n)].map(b => String.fromCharCode(...b)); };
      $('export').click();
      say(!$('formats').hidden && ['PNG', 'JPEG', 'SVG', 'PDF', 'GIF'].every(f => $('formats').textContent.includes(f)), 'the button of the bar offers the formats');
      clickOn($('scene'));
      say($('formats').hidden, 'and pressing outside closes them');
      const written = new DOMParser().parseFromString(await (await asSVG()).text(), 'image/svg+xml');
      say(!written.querySelector('parsererror, img, script') && [...written.querySelectorAll('text')].some(e => e.textContent === 'web') && written.querySelectorAll('path').length > 20, 'the SVG holds the drawing with its names, and nothing that runs');
      MOVES.frames = 3;
      const [png, jpeg, pdf, gif] = [await starts('PNG'), await starts('JPEG'), await starts('PDF'), await starts('GIF')];
      say(png[0].startsWith('\x89PNG') && jpeg[0].startsWith('\xff\xd8') && pdf[0] === '%PDF-1' && pdf[1].endsWith('%%EOF') && gif[0] === 'GIF89a' && gif[1].endsWith('\x00;'), 'and the others are files of their kind');
      const film = await createImageBitmap(await asGIF()), seen = document.createElement('canvas').getContext('2d');
      seen.drawImage(film, 0, 0);
      const plain = paper(film.width / innerWidth).getImageData(0, 0, film.width, film.height).data, shown = seen.getImageData(0, 0, 300, 150).data;
      let wrong = 0;
      for (let y = 0; y < 150; y++) for (let x = 0; x < 300; x++) if (Math.abs(plain[(y * film.width + x) * 4] - shown[(y * 300 + x) * 4]) > 40) wrong++;
      say(film.width === Math.min(1200, innerWidth) && wrong < 450, `the GIF looks like the drawing (${wrong})`);
      press('.zone.net');
      say(side.hidden && howMany('#scene .off'), 'pressing a network lights who is on it');
      press('.zone.net');
      choose(null);
      state.hosts = { 'pay.example': { ips: ['104.16.0.1'], parties: [{ name: 'Cloudflare', why: EVIL }], unknown: '' } };
      state.scans = [{ server: 'pay.example', done: true, tried: 65535, total: 65535, notes: [], open: [{ port: 3399, is: 'MySQL', noPassword: true }, { port: 6379, is: '', usual: 'Redis' }, { port: 7000, is: EVIL }] }];
      other.data.connections = [{ id: 'orders', name: 'api.maps.example', kind: 'api', host: 'api.maps.example', asks: [], sites: [] }];
      showSystem();
      const told = side.textContent;
      say(['Known CVEs (1)', 'pay.exampleCloudflare', 'Open ports of pay.example (3)', '3399MySQLwithout a password', '6379Redis?', 'Find open ports'].every(x => told.includes(x)) && !howMany('#side img'), 'the panel has the known CVEs, who is behind each name and the open ports');
      say([...side.querySelectorAll('h2')].length === 4 && !told.includes('api.maps.example') && !told.includes('104.16'), 'and nothing else');
      side.querySelector('input').value = 'half writ';
      keepView();
      say(side.querySelector('input').value === 'half writ', 'what is being typed there stays when the page renews');
      side.querySelector('form').requestSubmit();
      await wait(50);
      say(sent.some(x => x === 'POST /ports {"server":"half writ"}'), 'and its button looks for the ports of that server');
      const asksDocs = () => sent.filter(s => s.startsWith('POST /docs'));
      choose('orders');
      choose('orders');
      say(asksDocs().length === 1 && asksDocs()[0].includes('api.maps.example'), 'pressing an API looks for its documentation by itself, once');
      delete state.scans;
      const named = drawing.nodes.find(n => n.id.startsWith("container-"));
      named.host = "www.pay.example";
      state.domains = [{ name: "pay.example", notes: [], names: [{ name: "api.pay.example", ips: ["8.8.8.8"], kind: "public" }, { name: `${EVIL}.pay.example`, ips: [], kind: "gone" }] }];
      choose(named.id);
      say(side.querySelector('input').value === 'www.pay.example' && !howMany('#side img'), 'a piece with a name offers to look for its ports');
      showName(named.id, "api.pay.example");
      say(side.querySelector('h1').textContent === 'api.pay.example' && side.querySelector('input').value === 'api.pay.example', 'and so does each name of its domain');
      delete named.host;
      delete state.domains;
      showSystem();
      say(side.querySelector('form input').required && !side.querySelector('input[type=checkbox]'), 'the ports of a server need its name, and nothing else');
    }

    response = { version: 90, reading: 90, phase: 'ready', destination: 'desktop', system: true, whole: true, drawing: EXAMPLE };
    const askedSystem = () => sent.filter(x => x.includes('/system')).length, times = askedSystem(), itsButton = document.getElementById('system');
    await poll();
    say(!other && howMany('.node') === EXAMPLE.nodes.length && itsButton.getAttribute('aria-pressed') === 'true' && !itsButton.hidden, 'a desktop program opens in System, with all its pieces');
    leave(cover);
    itsButton.click();
    await wait(60);
    say(!other && howMany('.node') === EXAMPLE.nodes.length && askedSystem() === times, 'and its button goes back to them, not only to what it answers');

    const nodes = [], flows = [];
    for (let i = 0; i < 24; i++) nodes.push({ id: `n${i}`, kind: ['screen', 'backend', 'data', 'background', 'external'][i % 5] });
    for (let i = 0; i < 24; i++) for (const j of [3, 7, 11]) flows.push({ from: `n${i}`, to: `n${(i + j) % 24}` });
    const { site, lines: paths } = layout(nodes, flows), s = Object.values(site);
    say(s.every((x, i) => s.every((y, j) => i === j || Math.abs(x.a - y.a) > 2 || Math.abs(x.b - y.b) > 2.5)), 'with 24 tangled pieces none overlap');
    say(paths.flat(2).every(Number.isFinite) && paths.length === flows.length, 'all the lines have a path');
  } catch (e) {
    say(false, e.stack);
  }
  const pre = document.createElement('pre');
  pre.id = 'result';
  pre.textContent = lines.join('\n');
  document.body.append(pre);
});
