'use strict';

function settings(open) {
  $('settings').hidden = !open;
  $('gear').setAttribute('aria-expanded', open);
  if (open) { fillSettings(); refreshModels(); }
  if (open && isNarrow()) unfold(wantsSide = false);
  scene.fit();
}

async function refreshModels() {
  const r = await send('/models'), fresh = r.status === 200 && await r.json();
  if (!Array.isArray(fresh) || JSON.stringify(fresh) === JSON.stringify(state.models)) return;
  state.models = fresh;
  if (!$('settings').hidden) fillSettings();
}

function fillSettings(chosenName = state.model) {
  const models = state.models || [], says = el('p', 'soft');
  const chosen = el('select', '', ...[state.chat ? 'The one of the chat' : 'Without a model', ...models.map(m => m.name)].map(name => el('option', '', name)));
  chosen.setAttribute('aria-label', 'Model');
  chosen.selectedIndex = 1 + models.findIndex(m => m.name === chosenName);
  const current = () => models[chosen.selectedIndex - 1];
  const use = button('Use', 'primary', async () => {
    const r = await send('/model', 'POST', { model: current()?.name || '' });
    if (r.status >= 400) { says.textContent = await r.text(); return; }
    await poll();
    settings(false);
  });
  chosen.onchange = () => {
    const m = current();
    says.textContent = !m ? '' : m.company ? `Sends code of each project you open to ${m.company}, with whatever looks like a key masked. It may charge.` : 'Everything stays on this computer.';
    use.hidden = (m?.name || '') === (state.model || '');
  };
  chosen.onchange();
  const keyForm = withKey(async added => { await refreshModels(); fillSettings(added[0]?.name); });
  $('settings').replaceChildren(el('label', '', 'Model', chosen), says, use, keyForm, ...[offer(), motion()].filter(Boolean));
}

let moves = true;
function motion() {
  if (still) return null;
  const box = el('input');
  box.type = 'checkbox';
  box.checked = moves;
  box.onchange = () => { moves = box.checked; scene.pause(!moves); };
  return el('label', 'check', box, 'Motion');
}

function offer() {
  const model = state.models?.find(m => m.name === state.model);
  if (!model || state.phase !== 'ready' || state.isDrawing || !state.drawing?.nodes.length || state.drawing.author) return null;
  const text = el('pre'), save = el('a', '', 'Save it to a file'), detail = folded('See what it is given', save, text);
  save.download = 'hierax-context.txt';
  detail.ontoggle = async () => {
    if (!detail.open || text.textContent) return;
    const h = await (await send('/facts')).json();
    text.textContent = h.names + (h.code ? `\n\nCODE THAT TOUCHES THE OUTSIDE\n${h.code}` : '');
    save.href = URL.createObjectURL(new Blob([text.textContent], { type: 'text/plain;charset=utf-8' }));
  };
  const box = folded('Draw the map with it', state.drawingError && el('p', 'note', state.drawingError),
    el('p', 'soft', `${model.company ? `Sends names, comments, the README and code to ${model.company}. ` : ''}The map stops following the code until it is opened again.`),
    button('Draw', '', () => { settings(false); send('/draw', 'POST', { model: model.name, code: true }).then(poll); }), detail);
  box.open = !!state.drawingError;
  return box;
}

function withKey(onConnect) {
  const service = el('select', '', ...['Claude', 'ChatGPT', 'Gemini'].map(s => el('option', '', s)));
  const accessKey = el('input'), says = el('p', 'soft');
  service.setAttribute('aria-label', 'Service');
  accessKey.type = 'password';
  accessKey.autocomplete = 'off';
  accessKey.placeholder = 'API key';
  accessKey.setAttribute('aria-label', 'API key');
  const f = el('form', '', service, accessKey, el('button', '', 'Connect'), says);
  says.textContent = 'The key is kept only in memory and is forgotten when you erase the data or close. The service may charge for its use.';
  f.onsubmit = async e => {
    e.preventDefault();
    says.textContent = 'Checking the key…';
    const r = await send('/key', 'POST', { service: service.value, accessKey: accessKey.value });
    accessKey.value = '';
    if (!r.ok) { says.textContent = await r.text(); return; }
    const added = await r.json();
    says.textContent = `Connected. There are ${added.length} models to choose from.`;
    onConnect(added);
  };
  const box = folded(state.models.length ? 'Use a Claude, ChatGPT or Gemini key' : 'Connect a model', !state.models.length && el('p', 'soft', 'There is none on this computer. Open Ollama, or type a key.'), f);
  box.open = !state.models.length;
  return box;
}
