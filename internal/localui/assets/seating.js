(function () {
  'use strict';
  const app = document.querySelector('[data-seating]');
  if (!app) return;
  const L = window.SeatingLayouts;
  const {W, H, SW, SH, G, P, SEATS, dims, seatsOf} = L;
  const SNAP = 10;
  const LABEL = {desk: 'My desk', door: 'Door'};
  const $ = s => app.querySelector(s);
  const room = $('[data-room]');
  const state = JSON.parse(app.dataset.chart || '{}');
  const students = state.students || [];
  const byKey = new Map(students.map(s => [s.key, s]));
  let version = state.version || '';
  let rooms = (state.rooms || []).map(r => ({...r, items: (r.items || []).map(i => ({...i}))}));
  const others = state.others || {};
  let chart = state.chart ? {room: state.chart.room, seats: {...(state.chart.seats || {})}, locked: [...(state.chart.locked || [])], rules: [...(state.chart.rules || [])]} : null;
  let mode = 'seats', view = 'board', sel = null, picked = null, dirty = false, drag = null, suppressClick = false;

  const rid = () => 'r' + Math.random().toString(36).slice(2, 10);
  function nextItemID(r) {
    let n = 0;
    for (const it of r.items) { const m = /^t(\d+)$/.exec(it.id); if (m) n = Math.max(n, +m[1]); }
    return 't' + (n + 1);
  }
  function current() { return rooms.find(r => r.id === chart.room); }
  const allSeats = () => current().items.flatMap(seatsOf);
  function clamp(it) {
    const d = dims(it);
    it.x = Math.max(0, Math.min(W - d.w, Math.round(it.x / SNAP) * SNAP));
    it.y = Math.max(0, Math.min(H - d.h, Math.round(it.y / SNAP) * SNAP));
  }

  // Starting layouts sized for this class.
  // New tables get new names, so seats other classes had on the old furniture
  // are let go rather than landing on a different table.
  function preset(name) {
    const r = {items: current() ? [...current().items] : []}, start = r.items.length;
    for (const it of L.make(name, students.length)) { it.id = nextItemID(r); r.items.push(it); }
    return r.items.slice(start);
  }

  if (!chart) {
    const r = rooms[0] || {id: rid(), name: 'My room', items: []};
    if (!rooms[0]) rooms.push(r);
    chart = {room: r.id, seats: {}, locked: [], rules: []};
    if (!r.items.length) r.items = preset('quad');
  }
  if (!current()) { const r = {id: chart.room, name: 'My room', items: []}; rooms.push(r); r.items = preset('quad'); }

  // Rules work from where seats are in the room, not from labels.
  function centers() { const m = {}; for (const s of allSeats()) m[s.id] = {x: s.x + SW / 2, y: s.y + SH / 2, t: s.it.id}; return m; }
  const near = (a, b) => a.t === b.t || Math.hypot(a.x - b.x, a.y - b.y) < SW + G + 8;
  const isFront = c => c.y < H * 0.33;
  function problems(seats) {
    const cs = centers(), at = {};
    for (const k in seats) at[seats[k]] = cs[k];
    const bad = [];
    for (const r of chart.rules) {
      const a = at[r.a], b = at[r.b];
      if (r.type === 'apart' && a && b && near(a, b)) bad.push(r);
      if (r.type === 'together' && a && b && !near(a, b)) bad.push(r);
      if (r.type === 'front' && a && !isFront(a)) bad.push(r);
    }
    return bad;
  }
  // Rules that cannot be checked yet because a student in them has no seat.
  function waitingRules() { const seated = new Set(Object.values(chart.seats)); return chart.rules.filter(r => !seated.has(r.a) || (r.type !== 'front' && !seated.has(r.b))).length; }
  function pruneSeats() {
    const ids = new Set(allSeats().map(s => s.id));
    for (const k in chart.seats) if (!ids.has(k) || !byKey.has(chart.seats[k])) delete chart.seats[k];
    chart.locked = chart.locked.filter(k => byKey.has(k));
  }
  function shuffleArray(a) { for (let i = a.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [a[i], a[j]] = [a[j], a[i]]; } return a; }
  function shuffle() {
    pruneSeats();
    const ids = allSeats().map(s => s.id), fixed = {};
    for (const k in chart.seats) if (chart.locked.includes(chart.seats[k])) fixed[k] = chart.seats[k];
    const kept = new Set(Object.values(fixed));
    const free = students.map(s => s.key).filter(k => !kept.has(k));
    const open = ids.filter(id => !(id in fixed));
    let best = null, bestBad = Infinity;
    for (let n = 0; n < 1200; n++) {
      const p = shuffleArray(free.slice()), o = shuffleArray(open.slice()), a = {...fixed};
      p.forEach((k, i) => { if (o[i]) a[o[i]] = k; });
      const b = problems(a).length;
      if (b < bestBad) { best = a; bestBad = b; if (!b) break; }
    }
    chart.seats = best;
    changed();
    draw(true);
  }

  function changed() { dirty = true; $('[data-saved]').textContent = 'Not saved yet'; }
  window.addEventListener('beforeunload', e => { if (dirty) { e.preventDefault(); e.returnValue = ''; } });

  const vx = (x, w) => view === 'desk' ? W - x - w : x;
  const vy = (y, h) => view === 'desk' ? H - y - h : y;
  function place(el, x, y, w, h) { el.style.left = x / W * 100 + '%'; el.style.top = y / H * 100 + '%'; el.style.width = w / W * 100 + '%'; el.style.height = h / H * 100 + '%'; }
  function overlaps() {
    const out = new Set(), r = current().items.map(it => ({id: it.id, x: it.x, y: it.y, ...dims(it)}));
    for (let i = 0; i < r.length; i++) for (let j = i + 1; j < r.length; j++) {
      const a = r[i], b = r[j];
      if (a.x < b.x + b.w - 2 && b.x < a.x + a.w - 2 && a.y < b.y + b.h - 2 && b.y < a.y + a.h - 2) { out.add(a.id); out.add(b.id); }
    }
    return out;
  }
  function button(text, attrs) { const b = document.createElement('button'); b.type = 'button'; b.textContent = text; for (const k in attrs) b.setAttribute(k, attrs[k]); return b; }

  function draw(animate) {
    const r = current();
    app.dataset.mode = mode;
    room.replaceChildren();
    room.classList.toggle('arrange', mode === 'arrange');
    const board = document.createElement('div');
    board.className = 'seating-board ' + (view === 'board' ? 'top' : 'bottom');
    board.textContent = view === 'board' ? '▲ Front · board ▲' : '▼ Front · board ▼';
    room.append(board);
    const ov = overlaps(), bad = problems(chart.seats);
    const badKeys = new Set(bad.flatMap(x => [x.a, x.b]).filter(Boolean));
    let k = 0;
    for (const it of r.items) {
      const d = dims(it);
      const el = document.createElement('div');
      el.dataset.id = it.id;
      el.className = (SEATS[it.type] ? 'seating-table c' + (k++ % 3) : 'seating-mark ' + it.type) + (sel === it.id ? ' sel' : '') + (ov.has(it.id) ? ' overlap' : '');
      if (mode === 'arrange') { el.tabIndex = 0; el.setAttribute('aria-label', (LABEL[it.type] || 'Table') + ', press arrow keys to move'); }
      place(el, vx(it.x, d.w), vy(it.y, d.h), d.w, d.h);
      if (LABEL[it.type]) { const s = document.createElement('span'); s.textContent = LABEL[it.type]; el.append(s); }
      for (const s of seatsOf(it)) {
        const who = chart.seats[s.id], st = who && byKey.get(who);
        const seat = document.createElement('div');
        seat.textContent = st ? st.name : '';
        seat.dataset.seat = s.id;
        seat.setAttribute('role', 'button');
        seat.setAttribute('aria-label', st ? st.name : 'Empty seat');
        seat.tabIndex = 0;
        seat.className = 'seating-seat' + (st ? '' : ' empty') + (st && chart.locked.includes(who) ? ' locked' : '') + (st && badKeys.has(who) ? ' conflict' : '') + (st && st.absent ? ' absent' : '') + (picked && picked.key === who && who ? ' picked' : '') + (animate && st ? ' landed' : '');
        if (animate) seat.style.animationDelay = (Math.random() * 280 | 0) + 'ms';
        if (mode === 'arrange') seat.tabIndex = -1;
        const lx = view === 'desk' ? d.cols - 1 - s.c : s.c, ly = view === 'desk' ? d.rows - 1 - s.r : s.r;
        seat.style.left = (P + lx * (SW + G)) / d.w * 100 + '%';
        seat.style.top = (P + ly * (SH + G)) / d.h * 100 + '%';
        seat.style.width = SW / d.w * 100 + '%';
        seat.style.height = SH / d.h * 100 + '%';
        if (st) {
          const lock = button('🔒', {'data-lock': who, 'aria-label': (chart.locked.includes(who) ? 'Let ' : 'Keep ') + st.name + (chart.locked.includes(who) ? ' move on shuffle' : ' in this seat on shuffle'), title: 'Keep in this seat when shuffling'});
          lock.className = 'seating-lock';
          seat.append(lock);
        }
        el.append(seat);
      }
      if (mode === 'arrange' && sel === it.id) {
        const ctl = document.createElement('div');
        ctl.className = 'seating-ctl';
        ctl.append(button('⟳', {'data-act': 'rot', 'aria-label': 'Turn'}), button('✕', {'data-act': 'del', 'aria-label': 'Remove'}));
        el.append(ctl);
      }
      room.append(el);
    }
    drawTray();
    drawRules(bad);
    const seatCount = allSeats().length, seated = Object.keys(chart.seats).length;
    const status = $('[data-status]');
    const waiting = waitingRules();
    status.textContent = bad.length ? bad.length + (bad.length === 1 ? ' rule not met' : ' rules not met') : waiting ? waiting + (waiting === 1 ? ' rule waits' : ' rules wait') + ' for seats' : 'All rules met';
    status.classList.toggle('bad', bad.length > 0);
    const absent = students.filter(s => s.absent).length;
    $('[data-foot]').textContent = mode === 'arrange'
      ? seatCount + ' seats for ' + students.length + ' students' + (seatCount < students.length ? ': add furniture' : '') + (ov.size ? ' · red outline means things overlap' : '')
      : (seated < students.length ? (students.length - seated) + ' not seated. ' : '') + (absent ? 'Absent today keep their seats, faded.' : '');
    for (const b of app.querySelectorAll('[data-m]')) b.setAttribute('aria-pressed', b.dataset.m === mode);
    for (const b of app.querySelectorAll('[data-v]')) b.setAttribute('aria-pressed', b.dataset.v === view);
  }
  function drawTray() {
    const tray = $('[data-tray]'), seated = new Set(Object.values(chart.seats));
    tray.replaceChildren();
    for (const s of students) {
      if (seated.has(s.key)) continue;
      const b = button(s.name, {'data-key': s.key});
      b.className = 'seating-chip' + (picked && picked.key === s.key ? ' picked' : '');
      tray.append(b);
    }
    if (!tray.children.length) { const p = document.createElement('span'); p.className = 'picker-hint'; p.textContent = 'Everyone has a seat.'; tray.append(p); }
  }
  function nameOf(k) { const s = byKey.get(k); return s ? s.name : '(left the class)'; }
  function drawRules(bad) {
    const list = $('[data-rules]');
    list.replaceChildren();
    chart.rules.forEach((r, i) => {
      const li = document.createElement('li');
      li.className = 'seating-rule' + (bad.includes(r) ? ' bad' : '');
      const tag = document.createElement('span');
      tag.className = 'seating-tag ' + r.type;
      tag.textContent = r.type === 'apart' ? 'Apart' : r.type === 'front' ? 'Front' : 'Together';
      const txt = document.createElement('span');
      txt.textContent = (r.type === 'front' ? nameOf(r.a) : nameOf(r.a) + ' · ' + nameOf(r.b)) + (r.why ? ' (' + r.why + ')' : '');
      li.append(tag, txt);
      if (bad.includes(r)) { const w = document.createElement('span'); w.textContent = '⚠'; w.title = 'Not met right now'; li.append(w); }
      const x = button('✕', {'data-rule-del': i, 'aria-label': 'Remove rule'});
      x.className = 'seating-rule-del';
      li.append(x);
      list.append(li);
    });
  }

  // Rooms
  const roomSelect = $('[data-room-select]'), roomName = $('[data-room-name]');
  function drawRoomBar() {
    roomSelect.replaceChildren();
    for (const r of rooms) { const o = document.createElement('option'); o.value = r.id; o.textContent = r.name || 'Unnamed room'; o.selected = r.id === chart.room; roomSelect.append(o); }
    const o = document.createElement('option'); o.value = '+'; o.textContent = 'New room…'; roomSelect.append(o);
    roomName.value = current().name;
    const n = others[chart.room] || 0;
    $('[data-room-shared]').textContent = n ? 'Also used by ' + n + (n === 1 ? ' other class' : ' other classes') + '. Moving furniture changes their room too.' : '';
  }
  roomSelect.addEventListener('change', () => {
    if (dirty && !confirm('Switch rooms? Changes you have not saved will be lost.')) { drawRoomBar(); return; }
    if (roomSelect.value === '+') {
      const r = {id: rid(), name: 'Room ' + (rooms.length + 1), items: []};
      rooms.push(r); chart.room = r.id; r.items = preset('quad');
    } else chart.room = roomSelect.value;
    chart.seats = {};
    sel = null; picked = null;
    changed(); drawRoomBar(); draw();
  });
  roomName.addEventListener('input', () => { current().name = roomName.value; changed(); for (const o of roomSelect.options) if (o.value === chart.room) o.textContent = roomName.value || 'Unnamed room'; });

  // Rule form
  const ruleType = $('[data-rule-type]'), ruleA = $('[data-rule-a]'), ruleB = $('[data-rule-b]'), ruleWhy = $('[data-rule-why]'), ruleErr = $('[data-rule-error]');
  for (const sel2 of [ruleA, ruleB]) {
    const blank = document.createElement('option'); blank.value = ''; blank.textContent = 'Choose a student'; sel2.append(blank);
    for (const s of [...students].sort((a, b) => a.name.localeCompare(b.name))) { const o = document.createElement('option'); o.value = s.key; o.textContent = s.name; sel2.append(o); }
  }
  function syncRuleForm() { ruleB.hidden = ruleType.value === 'front'; ruleErr.hidden = true; }
  ruleType.addEventListener('change', syncRuleForm);
  for (const el of [ruleA, ruleB, ruleWhy]) el.addEventListener('input', () => { ruleErr.hidden = true; });
  $('[data-ruleform]').addEventListener('submit', e => {
    e.preventDefault();
    const t = ruleType.value, a = ruleA.value, b = t === 'front' ? '' : ruleB.value;
    let err = '';
    if (!a || (t !== 'front' && !b)) err = t === 'front' ? 'Choose a student first.' : 'Choose two students first.';
    else if (a === b) err = 'Choose two different students.';
    else if (chart.rules.some(r => r.type === t && ((r.a === a && r.b === b) || (r.a === b && r.b === a)))) err = 'That rule is already there.';
    if (err) { ruleErr.textContent = err; ruleErr.hidden = false; return; }
    const r = {type: t, a};
    if (b) r.b = b;
    if (ruleWhy.value.trim()) r.why = ruleWhy.value.trim().slice(0, 80);
    chart.rules.push(r);
    ruleA.value = ''; ruleB.value = ''; ruleWhy.value = '';
    changed(); draw();
  });
  $('[data-rules]').addEventListener('click', e => {
    const x = e.target.closest('[data-rule-del]');
    if (!x) return;
    chart.rules.splice(+x.dataset.ruleDel, 1);
    changed(); draw();
  });

  // Seating: drag, or tap a name then a seat.
  function moveStudent(key, to) {
    const from = Object.keys(chart.seats).find(k => chart.seats[k] === key);
    if (to === null) { if (from) delete chart.seats[from]; }
    else {
      const other = chart.seats[to];
      chart.seats[to] = key;
      if (from && from !== to) { if (other) chart.seats[from] = other; else delete chart.seats[from]; }
      else if (!from && other) { /* the other student goes to Not seated */ }
    }
    changed();
  }
  function seatAt(x, y) { const el = document.elementFromPoint(x, y); return el && el.closest('[data-seat]'); }
  function startSeatDrag(e, key) { drag = {kind: 'seat', key, sx: e.clientX, sy: e.clientY, moving: false}; }
  room.addEventListener('pointerdown', e => {
    if (e.button !== 0) return;
    if (e.target.closest('[data-lock],[data-act]')) return;
    if (mode === 'arrange') {
      const el = e.target.closest('[data-id]');
      if (!el) { if (sel) { sel = null; draw(); } return; }
      const it = current().items.find(i => i.id === el.dataset.id);
      if (sel !== it.id) { sel = it.id; draw(); room.querySelector('[data-id="' + it.id + '"]').focus(); }
      const r = room.getBoundingClientRect();
      drag = {kind: 'move', it, ox: it.x, oy: it.y, sx: e.clientX, sy: e.clientY, sc: W / r.width};
      e.preventDefault();
      return;
    }
    const seat = e.target.closest('[data-seat]');
    if (seat && chart.seats[seat.dataset.seat]) startSeatDrag(e, chart.seats[seat.dataset.seat]);
  });
  $('[data-tray]').addEventListener('pointerdown', e => { const c = e.target.closest('[data-key]'); if (c && e.button === 0) startSeatDrag(e, c.dataset.key); });
  window.addEventListener('pointermove', e => {
    if (!drag) return;
    if (drag.kind === 'move') {
      let dx = (e.clientX - drag.sx) * drag.sc, dy = (e.clientY - drag.sy) * drag.sc;
      if (view === 'desk') { dx = -dx; dy = -dy; }
      if (Math.abs(dx) + Math.abs(dy) < 4 && !drag.moving) return;
      drag.moving = true;
      drag.it.x = drag.ox + dx; drag.it.y = drag.oy + dy; clamp(drag.it);
      draw();
      return;
    }
    if (!drag.moving && Math.hypot(e.clientX - drag.sx, e.clientY - drag.sy) < 6) return;
    if (!drag.moving) {
      drag.moving = true;
      drag.ghost = document.createElement('div');
      drag.ghost.className = 'seating-ghost';
      drag.ghost.textContent = byKey.get(drag.key).name;
      document.body.append(drag.ghost);
    }
    drag.ghost.style.left = e.clientX + 'px';
    drag.ghost.style.top = e.clientY + 'px';
    for (const t of room.querySelectorAll('.target')) t.classList.remove('target');
    const t = seatAt(e.clientX, e.clientY);
    if (t) t.classList.add('target');
  });
  window.addEventListener('pointerup', e => {
    if (!drag) return;
    const d = drag; drag = null;
    if (d.kind === 'move') { if (d.moving) { changed(); suppressClick = true; } const el = room.querySelector('[data-id="' + d.it.id + '"]'); if (el) el.focus(); return; }
    if (!d.moving) return;
    suppressClick = true;
    d.ghost.remove();
    const t = seatAt(e.clientX, e.clientY);
    if (t) moveStudent(d.key, t.dataset.seat);
    else if (e.target.closest && e.target.closest('[data-tray]')) moveStudent(d.key, null);
    picked = null;
    draw();
  });
  app.addEventListener('click', e => {
    if (suppressClick) { suppressClick = false; return; }
    const lock = e.target.closest('[data-lock]');
    if (lock) {
      const k = lock.dataset.lock;
      chart.locked = chart.locked.includes(k) ? chart.locked.filter(x => x !== k) : [...chart.locked, k];
      changed(); draw();
      return;
    }
    const act = e.target.closest('[data-act]');
    if (act) {
      const r = current(), it = r.items.find(i => i.id === sel);
      if (!it) return;
      if (act.dataset.act === 'del') { r.items = r.items.filter(i => i !== it); sel = null; pruneSeats(); }
      else {
        const before = seatsOf(it).map(s => chart.seats[s.id]);
        for (const s of seatsOf(it)) delete chart.seats[s.id];
        it.rot = !it.rot; clamp(it);
        seatsOf(it).forEach((s, i) => { if (before[i]) chart.seats[s.id] = before[i]; });
      }
      changed(); draw();
      return;
    }
    if (mode !== 'seats') return;
    const chip = e.target.closest('[data-key]');
    const seat = e.target.closest('[data-seat]');
    if (chip) { picked = picked && picked.key === chip.dataset.key ? null : {key: chip.dataset.key}; draw(); return; }
    if (seat) {
      const who = chart.seats[seat.dataset.seat];
      if (picked) { if (picked.key !== who) moveStudent(picked.key, seat.dataset.seat); picked = null; }
      else if (who) picked = {key: who};
      draw();
      const again = room.querySelector('[data-seat="' + seat.dataset.seat + '"]');
      if (again) again.focus();
      return;
    }
    if (picked && e.target.closest('[data-tray]')) { moveStudent(picked.key, null); picked = null; draw(); }
  });
  room.addEventListener('keydown', e => {
    if (mode === 'arrange' && sel) {
      const it = current().items.find(i => i.id === sel);
      const step = e.shiftKey ? 50 : SNAP, flip = view === 'desk' ? -1 : 1;
      const mv = {ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step]}[e.key];
      if (mv) { it.x += mv[0] * flip; it.y += mv[1] * flip; clamp(it); changed(); draw(); room.querySelector('[data-id="' + sel + '"]').focus(); e.preventDefault(); }
      if (e.key === 'Delete' || e.key === 'Backspace') { current().items = current().items.filter(i => i !== it); sel = null; pruneSeats(); changed(); draw(); e.preventDefault(); }
    }
    if (e.key === 'Escape' && picked) { picked = null; draw(); }
    if ((e.key === 'Enter' || e.key === ' ') && e.target.matches('[data-seat]')) { e.preventDefault(); e.target.click(); }
  });

  // Toolbar
  $('[data-add]').addEventListener('click', e => {
    const b = e.target.closest('[data-t]');
    if (!b) return;
    const r = current(), t = b.dataset.t;
    if (t === 'desk' && r.items.some(i => i.type === 'desk')) return;
    const it = {id: nextItemID(r), type: t, x: 0, y: 0};
    const d = dims(it), boxes = r.items.map(o => ({x: o.x, y: o.y, ...dims(o)}));
    find: for (let y = 60; y <= H - d.h; y += 20) for (let x = 30; x <= W - d.w; x += 20) {
      if (boxes.every(o => x + d.w + 12 <= o.x || o.x + o.w + 12 <= x || y + d.h + 12 <= o.y || o.y + o.h + 12 <= y)) { it.x = x; it.y = y; break find; }
    }
    r.items.push(it); sel = it.id;
    changed(); draw();
  });
  // Starting layouts as small pictures, drawn for this class's size.
  const presetBox = $('[data-presets]');
  for (const l of L.list) {
    const items = L.make(l.id, students.length), seats = items.reduce((n, it) => n + seatsOf({...it, id: 'p'}).length, 0);
    const b = document.createElement('button');
    b.type = 'button'; b.dataset.p = l.id;
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 ' + W + ' ' + H); svg.setAttribute('aria-hidden', 'true');
    const add = (x, y, w, h, cls) => { const e = document.createElementNS(svg.namespaceURI, 'rect'); e.setAttribute('x', x); e.setAttribute('y', y); e.setAttribute('width', w); e.setAttribute('height', h); e.setAttribute('rx', 8); e.setAttribute('class', cls); svg.append(e); };
    add(300, 0, 400, 22, 'pv-board');
    for (const it of items) {
      const d = dims(it);
      if (!SEATS[it.type]) { add(it.x, it.y, d.w, d.h, 'pv-mark'); continue; }
      add(it.x, it.y, d.w, d.h, 'pv-table');
      for (const st of seatsOf({...it, id: 'p'})) add(st.x, st.y, SW, SH, 'pv-seat');
    }
    const name = document.createElement('strong'); name.textContent = l.name;
    const fit = document.createElement('small');
    fit.textContent = seats + ' seats';
    if (seats < students.length) { fit.textContent = 'Only ' + seats + ' seats'; fit.className = 'short'; }
    b.setAttribute('aria-label', l.name + ', ' + fit.textContent);
    b.append(svg, name, fit);
    presetBox.append(b);
  }
  presetBox.addEventListener('click', e => {
    const b = e.target.closest('[data-p]');
    if (!b) return;
    const n = others[current().id] || 0;
    if (!confirm('Replace the furniture in ' + (current().name || 'this room') + ' with this layout and seat the class again?' + (n ? ' The ' + n + (n === 1 ? ' other class' : ' other classes') + ' using this room will need new seats too.' : ''))) return;
    current().items = preset(b.dataset.p);
    chart.seats = {}; sel = null; shuffle();
  });
  app.querySelector('.seating-mode').addEventListener('click', e => { const b = e.target.closest('[data-m]'); if (b) { mode = b.dataset.m; sel = null; picked = null; draw(); } });
  for (const b of app.querySelectorAll('[data-v]')) b.addEventListener('click', () => { view = b.dataset.v; draw(); });
  $('[data-shuffle]').addEventListener('click', shuffle);
  $('[data-print]').addEventListener('click', () => window.print());
  const show = $('[data-show]');
  if (room.requestFullscreen) {
    show.addEventListener('click', () => { room.requestFullscreen().catch(() => {}); });
  } else show.hidden = true;
  $('[data-save]').addEventListener('click', async () => {
    const saved = $('[data-saved]');
    if (!current().name.trim()) { saved.textContent = 'Give the room a name first.'; roomName.focus(); return; }
    pruneSeats();
    const body = new URLSearchParams();
    body.set('request_secret', app.dataset.secret);
    body.set('data', JSON.stringify({version, room: current(), chart}));
    saved.textContent = 'Saving…';
    try {
      const res = await fetch('/tools/seating/save?course=' + encodeURIComponent(app.dataset.course), {method: 'POST', credentials: 'same-origin', body});
      const out = await res.json().catch(() => ({}));
      if (!res.ok) { saved.textContent = out.error || 'Not saved. Your chart is still on this page.'; return; }
      version = out.version; dirty = false;
      saved.textContent = 'Saved';
    } catch (_) {
      saved.textContent = 'Not saved: CanvasExpert is not answering. Your chart is still on this page.';
    }
  });

  pruneSeats();
  syncRuleForm();
  drawRoomBar();
  if (!Object.keys(chart.seats).length && !state.chart) { shuffle(); dirty = true; $('[data-saved]').textContent = 'New chart: not saved yet'; }
  else draw();
})();
