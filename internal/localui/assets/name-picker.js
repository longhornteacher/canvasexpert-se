(function () {
  'use strict';
  const box = document.querySelector('[data-picker]');
  if (!box) return;
  const nameEl = box.querySelector('[data-picker-name]');
  const leftEl = box.querySelector('[data-picker-left]');
  const go = box.querySelector('[data-picker-go]');
  const stage = box.querySelector('[data-picker-stage]');
  const full = box.querySelector('[data-picker-full]');
  const noRepeat = box.querySelector('[data-picker-norepeat]');
  const chipsEl = box.querySelector('[data-picker-chips]');
  const own = box.querySelector('[data-picker-own]');
  const useOwn = box.querySelector('[data-picker-use-own]');
  const reset = box.querySelector('[data-picker-reset]');
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)');
  let key = 'cse-picker:' + (box.dataset.pickerKey || '0');
  let picked = new Set();
  let spinning = false;
  let usingOwn = false;
  // Picks and tap-outs last for the day, so yesterday's round and exclusions do not carry over.
  const today = () => new Date().toLocaleDateString('en-CA');
  const dayKey = () => key + ':' + today();
  const outKey = () => 'cse-picker-in:' + key + ':' + today();

  function load() {
    try { picked = new Set(JSON.parse(localStorage.getItem(dayKey()) || '[]')); } catch (_) { picked = new Set(); }
    try {
      const saved = JSON.parse(localStorage.getItem(outKey()) || '{}');
      for (const c of chips()) if (typeof saved[c.textContent] === 'boolean') c.setAttribute('aria-pressed', String(saved[c.textContent]));
    } catch (_) { /* start from the roster's absences */ }
  }
  function save() {
    try { localStorage.setItem(dayKey(), JSON.stringify([...picked])); } catch (_) { /* private window: keep it in memory */ }
  }
  // Remembers every name's in/out state for today, so tapped-out students stay out after a reload.
  function saveIn() {
    if (usingOwn) return;
    const state = {};
    for (const c of chips()) state[c.textContent] = c.getAttribute('aria-pressed') === 'true';
    try { localStorage.setItem(outKey(), JSON.stringify(state)); } catch (_) { /* private window */ }
  }
  function chips() { return [...chipsEl.querySelectorAll('[data-picker-chip]')]; }
  function inNames() { return chips().filter(c => c.getAttribute('aria-pressed') === 'true').map(c => c.textContent); }
  function pool() {
    const names = inNames();
    if (!noRepeat.checked) return names;
    return names.filter(n => !picked.has(n));
  }
  function refresh() {
    for (const c of chips()) c.classList.toggle('picked', noRepeat.checked && picked.has(c.textContent));
    const total = inNames().length;
    go.disabled = total === 0 || spinning;
    if (total === 0) { leftEl.textContent = ''; return; }
    if (!noRepeat.checked) { leftEl.textContent = total + (total === 1 ? ' name' : ' names') + ' in'; return; }
    const left = pool().length;
    leftEl.textContent = left === 0 ? "Everyone's had a turn. The next pick starts a new round." : left + ' of ' + total + ' still to go';
  }
  function land(name) {
    nameEl.textContent = name;
    nameEl.classList.remove('landed');
    void nameEl.offsetWidth;
    nameEl.classList.add('landed');
    picked.add(name);
    save();
    spinning = false;
    refresh();
    go.focus();
  }
  function pick() {
    if (spinning) return;
    let choices = pool();
    if (choices.length === 0 && noRepeat.checked) { picked.clear(); choices = pool(); }
    if (choices.length === 0) return;
    const winner = choices[Math.floor(Math.random() * choices.length)];
    const all = inNames();
    nameEl.classList.remove('landed');
    if (calm.matches || all.length < 2) { land(winner); return; }
    spinning = true;
    go.disabled = true;
    nameEl.classList.add('spinning');
    let delay = 45;
    let last = '';
    (function tick() {
      if (delay > 260) { nameEl.classList.remove('spinning'); land(winner); return; }
      let next;
      do { next = all[Math.floor(Math.random() * all.length)]; } while (next === last && all.length > 1);
      last = next;
      nameEl.textContent = next;
      delay *= 1.16;
      setTimeout(tick, delay);
    })();
  }
  function setNames(list) {
    chipsEl.replaceChildren(...list.map(n => {
      const li = document.createElement('li');
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'picker-chip';
      b.dataset.pickerChip = '';
      b.setAttribute('aria-pressed', 'true');
      b.textContent = n;
      li.append(b);
      return li;
    }));
  }

  chipsEl.addEventListener('click', e => {
    const c = e.target.closest('[data-picker-chip]');
    if (!c) return;
    c.setAttribute('aria-pressed', c.getAttribute('aria-pressed') === 'true' ? 'false' : 'true');
    saveIn();
    refresh();
  });
  go.addEventListener('click', pick);
  noRepeat.addEventListener('change', refresh);
  reset.addEventListener('click', () => {
    picked.clear();
    save();
    for (const c of chips()) c.setAttribute('aria-pressed', 'true');
    saveIn();
    nameEl.textContent = 'Ready?';
    refresh();
  });
  useOwn.addEventListener('click', () => {
    const seen = new Set();
    const list = own.value.split('\n').map(s => s.trim()).filter(s => s && !seen.has(s) && seen.add(s));
    if (list.length === 0) return;
    key = 'cse-picker:own';
    usingOwn = true;
    picked.clear();
    save();
    setNames(list);
    nameEl.textContent = 'Ready?';
    refresh();
  });
  if (stage.requestFullscreen) {
    full.addEventListener('click', () => {
      if (document.fullscreenElement) document.exitFullscreen();
      else stage.requestFullscreen().catch(() => {});
    });
    document.addEventListener('fullscreenchange', () => {
      full.textContent = document.fullscreenElement ? 'Exit full screen' : 'Full screen';
    });
    document.addEventListener('keydown', e => {
      if (document.fullscreenElement === stage && (e.key === ' ' || e.key === 'Enter') && e.target === document.body) {
        e.preventDefault();
        pick();
      }
    });
  } else {
    full.hidden = true;
  }
  load();
  refresh();
})();
