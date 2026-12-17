// Timeline entries are display data. Never retain raw input arguments, clipboard
// contents, window titles, or native errors in the DOM or in event handlers.
const $ = id => document.getElementById(id);
const clock = new Intl.DateTimeFormat(undefined, { timeStyle: 'medium', hourCycle: 'h23' });
const actions = new Map([
  ['click', 'Click'], ['double_click', 'Double click'], ['right_click', 'Right click'],
  ['move', 'Move pointer'], ['hover', 'Hover'], ['drag', 'Drag'], ['scroll', 'Scroll'],
  ['focus', 'Focus'], ['set_text', 'Edit text'], ['type_text', 'Type text'],
  ['press_key', 'Key press'], ['hold_key', 'Hold key'], ['shortcut', 'Shortcut'],
]);
const windows = new Map([
  ['focus', 'Focus window'], ['maximize', 'Maximize window'], ['minimize', 'Minimize window'],
  ['restore', 'Restore window'], ['move', 'Move window'], ['resize', 'Resize window'],
  ['move_resize', 'Move and resize window'], ['close', 'Close window'],
]);
const controls = new Map([
  ['pause', 'Agent paused'], ['resume', 'Agent resumed'], ['takeover', 'Manual control started'],
  ['release', 'Control returned'], ['disconnect', 'Controller disconnected · Agent paused'],
]);
const reasons = new Map([
  ['stale_observation', 'Target changed'], ['paused', 'Agent paused'],
  ['invalid_target', 'Invalid target'], ['invalid_action', 'Invalid action'],
  ['native_error', 'Native action failed'], ['canceled', 'Canceled'],
]);

function eventLabel(kind, action) {
  switch (kind) {
    case 'action': return actions.get(action) || 'Desktop action';
    case 'window': return windows.get(action) || 'Window change';
    case 'control': return controls.get(action) || 'Control change';
    case 'phase': return ['working', 'idle', 'done', 'waiting', 'error'].includes(action) ? `Agent · ${action}` : 'Agent update';
    case 'capture': return 'Screen capture';
    case 'launch': return 'Launch app';
    case 'notify': return 'Notification';
    default: return 'Session event';
  }
}

function eventArea({ x, y, bounds }) {
  if (Number.isInteger(x) && Number.isInteger(y)) return { x, y, point: true };
  if (bounds && [bounds.x, bounds.y, bounds.width, bounds.height].every(Number.isInteger) &&
      bounds.width > 0 && bounds.height > 0) {
    return { x: bounds.x, y: bounds.y, width: bounds.width, height: bounds.height };
  }
}

function addText(parent, tag, value, className = '') {
  const child = document.createElement(tag);
  child.className = className;
  child.textContent = value;
  parent.appendChild(child);
  return child;
}

export function mountActivity(actionTarget, highlightAction) {
  const log = $('action-log');
  const filter = $('activity-filter');
  const follow = $('activity-follow');
  const empty = $('activity-empty');
  const area = $('recorded-area');
  const caption = $('recorded-caption');
  let lastSeq = 0;
  let restoredLegacy = false;
  let hideTimer;
  let scrolling;

  function clearLocation() {
    clearTimeout(hideTimer);
    area.hidden = caption.hidden = true;
  }

  // This is a local outline at the original framebuffer coordinates. It sends
  // no input and deliberately does not resolve a possibly recycled node ID.
  function locate({ x, y, width, height, point }, label) {
    clearLocation();
    area.classList.toggle('point', !!point);
    area.style.left = `${x}px`;
    area.style.top = `${y}px`;
    area.style.width = point ? '' : `${width}px`;
    area.style.height = point ? '' : `${height}px`;
    caption.textContent = `Recorded at (${x}, ${y}) · ${label} · The desktop may have changed.`;
    area.hidden = caption.hidden = false;
    caption.scrollIntoView({ block: 'nearest' });
    hideTimer = setTimeout(clearLocation, 4500);
  }

  function applyFilter(row) {
    const value = filter.value;
    row.hidden = !(value === 'all' || value === row.dataset.kind || value === row.dataset.source ||
      (value === 'failed' && row.classList.contains('failed')));
  }

  function scrollToLatest() {
    if (!follow.checked || scrolling) return;
    scrolling = requestAnimationFrame(() => {
      scrolling = 0;
      if (follow.checked) log.scrollTop = log.scrollHeight;
    });
  }

  function refresh() {
    empty.textContent = !log.childElementCount ? 'No actions yet.' : 'No matching events.';
    empty.hidden = !!log.querySelector('li:not([hidden])');
    scrollToLatest();
  }

  filter.addEventListener('change', () => {
    for (const row of log.children) applyFilter(row);
    refresh();
  });
  follow.addEventListener('change', scrollToLatest);
  log.addEventListener('scroll', () => {
    if (!scrolling && log.scrollHeight - log.scrollTop - log.clientHeight > 12) follow.checked = false;
  });

  function render(entry, parent) {
    if (Number.isSafeInteger(entry.seq)) {
      if (entry.seq <= lastSeq) return false;
      if (lastSeq && entry.seq > lastSeq + 1) {
        $('activity-gap').textContent = 'Some events were missed. Check the session report.';
        $('activity-gap').hidden = false;
      }
      lastSeq = entry.seq;
    }
    const kind = entry.kind || 'action';
    const failed = entry.ok === false || (kind === 'phase' && entry.action === 'error');
    const label = eventLabel(kind, entry.action) + (entry.ok === false ? ' failed' : '');
    const reason = failed && reasons.get(entry.code);
    const location = eventArea(entry);
    const details = [];
    if (kind === 'action') details.push(actionTarget(entry));
    if (kind === 'launch' && /^[\w.+-]{1,96}$/.test(entry.detail || '')) details.push(entry.detail);
    if (kind === 'capture' && /^\d+ frame\(s\) \d+x\d+$/.test(entry.detail)) details.push(entry.detail);
    if (Number.isInteger(entry.window) && entry.window > 0) details.push(`Window #${entry.window}`);
    if (location?.point) details.push(`(${location.x}, ${location.y})`);
    const target = details.filter(Boolean).join(' · ');
    const description = [label, target, reason].filter(Boolean).join(' · ');
    $('latest-action').hidden = false;
    $('latest-action').classList.toggle('failed', failed);
    $('latest-action-text').textContent = description;

    const row = document.createElement('li');
    row.classList.toggle('failed', failed);
    row.dataset.kind = kind;
    if (actions.has(entry.action)) row.dataset.action = entry.action;
    if (entry.source === 'api' || entry.source === 'viewer') row.dataset.source = entry.source;
    addText(row, 'strong', label);
    const date = new Date(entry.time);
    const timestamp = Number.isFinite(date.getTime()) ? clock.format(date) : '';
    if (timestamp) addText(row, 'time', timestamp).dateTime = date.toISOString();
    if (target) addText(row, 'span', target, 'activity-target');
    if (reason) addText(row, 'span', reason, 'activity-reason');
    const meta = [];
    if (Number.isSafeInteger(entry.seq)) meta.push(`#${entry.seq}`);
    if (row.dataset.source) meta.push(entry.source === 'api' ? 'API' : 'Viewer');
    if (Number.isSafeInteger(entry.duration_ms) && entry.duration_ms > 0) meta.push(`${entry.duration_ms} ms`);
    if (meta.length) addText(row, 'span', meta.join(' · '), 'activity-meta');
    if (location) {
      const button = addText(row, 'button', 'Locate', 'small-button');
      button.type = 'button';
      button.setAttribute('aria-label', `Locate recorded area for ${description} ${timestamp}`.trim());
      button.addEventListener('click', () => locate(location, [label, timestamp].filter(Boolean).join(' · ')));
    }
    applyFilter(row);
    parent.appendChild(row);
    return true;
  }

  function trimAndRefresh() {
    while (log.childElementCount > 200) log.firstElementChild.remove();
    refresh();
  }

  function restore(history) {
    if (!Array.isArray(history) || !history.length) return;
    // Snapshots overlap on reconnect and after revision gaps. Append only new
    // events in one batch, without replaying old highlights or browser cues.
    const batch = document.createDocumentFragment();
    for (const entry of history) {
      if (restoredLegacy && !entry.seq) continue;
      render(entry, batch);
    }
    restoredLegacy = true;
    if (!batch.childElementCount) return;
    log.appendChild(batch);
    trimAndRefresh();
  }

  function append(entry) {
    if (!render(entry, log)) return false;
    trimAndRefresh();
    if (!entry.kind || entry.kind === 'action') highlightAction(entry.node, entry.ok === false, entry.x, entry.y);
    return true;
  }

  return { append, restore, clearLocation };
}
