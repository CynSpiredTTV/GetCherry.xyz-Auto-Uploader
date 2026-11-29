// The frontend is dumb on purpose: Go owns the state, this only draws it and calls bound methods.
// The only state kept here is which view is open.

const $ = (id) => document.getElementById(id);
let ui = null;
let inSettings = false;
let changingKey = false;
let pickingTask = false;
let recording = false;
let noticeSeen = 0;
let noticeTimer = 0;

function say(text) {
  $('message').textContent = text || '';
  $('message').hidden = !text;
}

// Every bound method returns a sentence to show, or "".
async function call(method, ...args) {
  say('');
  try {
    const error = await window.go.main.App[method](...args);
    if (error) say(error);
    return !error;
  } catch (e) {
    say(String(e));
    return false;
  }
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function button(label, className, onClick) {
  const node = el('button', className, label);
  node.type = 'button';
  node.addEventListener('click', onClick);
  return node;
}

function runRow(run) {
  const row = el('li', `run ${run.tone}`);
  const name = el('span', 'run-name', run.scenario);
  name.title = run.scenario;
  const actions = el('span', 'run-actions');
  for (const a of run.actions) {
    // "✕" keeps Dismiss small; the label still says what it does
    const b = button(a.label, 'btn small', () => call(a.method, run.id));
    b.dataset.action = a.method;
    b.setAttribute('aria-label', `${a.label}: ${run.scenario} ${run.score}`);
    actions.append(b);
  }
  row.append(el('span', 'run-time', run.time), name, el('span', 'run-score', run.score), actions, el('span', 'run-note', run.note));
  return row;
}

// Changes only the rows that changed, so screen readers hear new runs once and focus stays put.
function syncList(list, items, build) {
  const old = new Map([...list.children].map((n) => [n.dataset.id, n]));
  items.forEach((item, i) => {
    const id = item.id ?? item.key;
    const json = JSON.stringify(item);
    let node = old.get(id);
    old.delete(id);
    if (!node || node.dataset.json !== json) {
      const fresh = build(item);
      fresh.dataset.id = id;
      fresh.dataset.json = json;
      const focused = node?.contains(document.activeElement) ? document.activeElement.dataset.action : null;
      node?.replaceWith(fresh);
      node = fresh;
      if (list.children[i] !== node) list.insertBefore(node, list.children[i] ?? null);
      if (focused) node.querySelector(`[data-action="${focused}"]`)?.focus();
    } else if (list.children[i] !== node) {
      list.insertBefore(node, list.children[i] ?? null);
    }
  });
  for (const node of old.values()) node.remove();
}

function taskRow(task) {
  const li = el('li');
  const b = button('', 'task', async () => {
    pickingTask = false;
    await call('ArmTask', task.key);
    render();
  });
  b.append(el('span', '', task.scenario), el('span', 'label', task.detail));
  li.append(b);
  return li;
}

// Lets a long path wrap after a backslash instead of in the middle of a folder name.
const wrappable = (path) => path.replaceAll('\\', '\\​');

// Keeps the end of a long path visible and cuts the middle.
function showPath(node, path) {
  const parts = path.split('\\');
  const tail = parts.length > 3 ? '\\' + parts.slice(-2).join('\\') : '';
  node.querySelector('.path-head').textContent = tail ? path.slice(0, -tail.length) : path;
  node.querySelector('.path-tail').textContent = tail;
  node.title = path;
}

const setText = (id, text) => {
  if ($(id).textContent !== text) $(id).textContent = text;
};

function render() {
  if (!ui) return;
  const done = ui.setup === 'done';
  const keyScreen = ui.setup === 'key' || changingKey;
  if (!done) inSettings = false;

  $('screen-key').hidden = !keyScreen;
  $('screen-folder').hidden = keyScreen || ui.setup !== 'folder';
  $('screen-main').hidden = keyScreen || !done || inSettings;
  $('screen-settings').hidden = keyScreen || !done || !inSettings;
  $('footer').hidden = keyScreen || !done || inSettings;
  $('key-cancel').hidden = ui.setup === 'key';

  $('account').hidden = ui.setup === 'key';
  setText('bench', ui.bench);
  setText('username', ui.user.username ? `@${ui.user.username}` : '');
  $('dev-badge').hidden = !ui.devServer;
  for (const input of document.querySelectorAll('input.server')) {
    if (document.activeElement !== input) input.value = ui.server;
  }

  if (ui.notice.id !== noticeSeen) {
    noticeSeen = ui.notice.id;
    setText('notice', ui.notice.text);
    $('notice').hidden = false;
    clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => { $('notice').hidden = true; }, 8000);
  }

  // first run, folder step
  setText('connected', `Connected as @${ui.user.username}, training on ${ui.bench}.`);
  setText('found-title', ui.folder.found ? "Found your KovaaK's stats folder" : "Couldn't find KovaaK's stats folder");
  setText('found-path', ui.folder.found ? wrappable(ui.folder.path) : '');
  $('use-folder').hidden = !ui.folder.found;
  setText('other-folder', ui.folder.found ? 'Choose another' : 'Browse');

  // status
  $('status-dot').className = `dot ${ui.status.tone}`;
  setText('status-text', ui.status.text);
  const action = ui.status.action;
  $('status-action').hidden = !action;
  setText('status-action', action?.label ?? '');
  showPath($('status-folder'), ui.folder.path);

  // send runs to
  const days = ui.days;
  const focusedDay = document.activeElement?.dataset?.day;
  const dayKey = JSON.stringify([days.options, days.choice]);
  if ($('day-choices').dataset.json !== dayKey) {
    $('day-choices').dataset.json = dayKey;
    $('day-choices').replaceChildren(...days.options.map((o) => {
      const b = button('', '', () => call('SetDay', o.id));
      b.append(el('span', '', o.label), el('span', 'date', o.date));
      b.dataset.day = o.id;
      b.setAttribute('aria-pressed', String(o.id === days.choice));
      return b;
    }));
    if (focusedDay) $('day-choices').querySelector(`[data-day="${focusedDay}"]`)?.focus();
  }
  $('late').hidden = !days.late;
  setText('late-text', days.late?.text ?? '');
  setText('late-button', days.late?.button ?? '');
  setText('progress', days.progress);
  setText('up-next', days.upNext);
  $('up-next-line').hidden = !days.upNext;
  $('change-task').hidden = !days.progress;
  $('change-task').setAttribute('aria-expanded', String(pickingTask));
  $('tasks').hidden = !pickingTask;
  if (pickingTask) {
    if (days.tasks.length) syncList($('tasks'), days.tasks, taskRow);
    else $('tasks').replaceChildren(el('li', 'label', 'No tasks with free runs on this day.'));
  }
  $('armed').hidden = !days.armed;
  setText('armed-text', days.armed);

  // lists
  syncList($('session'), ui.session, runRow);
  $('session-empty').hidden = ui.session.length > 0;
  $('waiting-section').hidden = ui.waiting.length === 0;
  setText('waiting-label', `Waiting to send (${ui.waiting.length})`);
  $('send-all').hidden = !ui.sendAll;
  syncList($('waiting'), ui.waiting, runRow);

  // settings
  const s = ui.settings;
  setText('set-key', ui.keyPrefix ? `${ui.keyPrefix}…` : '');
  setText('set-connected', ui.user.username ? `Connected as @${ui.user.username}` : '');
  setText('set-folder', wrappable(ui.folder.path));
  setText('set-folder-how', ui.folder.manual ? 'Chosen by you' : 'Found automatically');
  for (const radio of document.querySelectorAll('input[name="mode"]')) radio.checked = radio.value === s.mode;
  $('shortcut').hidden = s.mode !== 'hotkey';
  setText('set-hotkey', recording ? 'Press the new shortcut (Esc cancels)' : s.hotkey);
  setText('record', recording ? 'Cancel' : 'Record');
  $('hotkey-error').hidden = !s.hotkeyError;
  setText('hotkey-error', s.hotkeyError);
  $('set-sound').checked = s.sound;
  $('set-toasts').checked = s.toasts;
  $('set-autostart').checked = s.autostart;
  setText('set-version', `Version ${ui.version}`);
}

// "Ctrl+Alt+C" from a key press, or "" while only modifiers are down.
function combo(e) {
  const code = e.code;
  let key = '';
  if (/^Key[A-Z]$/.test(code)) key = code.slice(3);
  else if (/^Digit\d$/.test(code)) key = code.slice(5);
  else if (/^(F\d{1,2}|Numpad\d|Space|Insert|Delete|Home|End|PageUp|PageDown)$/.test(code)) key = code;
  else if (/^Arrow/.test(code)) key = code.slice(5);
  if (!key) return '';
  const mods = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win'].filter(Boolean);
  return [...mods, key].join('+');
}

function show(view) {
  say('');
  inSettings = view === 'settings';
  changingKey = view === 'key';
  pickingTask = false;
  recording = false;
  render();
}

for (const b of document.querySelectorAll('[data-method]')) {
  b.addEventListener('click', () => call(b.dataset.method, ...(b.dataset.arg ? [b.dataset.arg] : [])));
}
for (const box of document.querySelectorAll('[data-toggle]')) {
  box.addEventListener('change', async () => {
    await call(box.dataset.toggle, box.checked);
    render();
  });
}
for (const radio of document.querySelectorAll('input[name="mode"]')) {
  radio.addEventListener('change', () => call('SetMode', radio.value));
}
for (const input of document.querySelectorAll('input.server')) {
  input.addEventListener('change', () => call('SetServer', input.value));
}
$('status-action').addEventListener('click', () => {
  const method = ui.status.action?.method;
  if (method === 'EnterKey') {
    show('key');
    $('key-input').focus();
  } else if (method) call(method);
});
$('open-settings').addEventListener('click', () => { show('settings'); $('back').focus(); });
$('back').addEventListener('click', () => { show('main'); $('open-settings').focus(); });
$('change-key').addEventListener('click', () => { show('key'); $('key-input').focus(); });
$('key-cancel').addEventListener('click', () => { $('key-input').value = ''; show('main'); });
$('change-task').addEventListener('click', () => { pickingTask = !pickingTask; render(); });
$('record').addEventListener('click', () => { recording = !recording; render(); });
window.addEventListener('keydown', (e) => {
  if (!recording) {
    if (e.key === 'Escape' && pickingTask) { pickingTask = false; render(); $('change-task').focus(); }
    return;
  }
  e.preventDefault();
  if (e.key === 'Escape') { recording = false; return render(); }
  const c = combo(e);
  if (!c) return;
  recording = false;
  call('SetHotkey', c).then(render);
}, true);
$('key-paste').addEventListener('click', async () => {
  const text = await window.runtime.ClipboardGetText();
  if (text) $('key-input').value = text.trim();
});
$('key-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  $('key-connect').disabled = true;
  const ok = await call('SaveKey', $('key-input').value);
  $('key-connect').disabled = false;
  if (ok) {
    $('key-input').value = '';
    changingKey = false;
    ui = await window.go.main.App.GetUI();
    render();
  }
});
window.addEventListener('focus', () => window.go.main.App.Focused());

window.runtime.EventsOn('ui', (next) => { ui = next; render(); });
window.go.main.App.GetUI().then((next) => {
  noticeSeen = next.notice.id;
  ui = next;
  render();
});
