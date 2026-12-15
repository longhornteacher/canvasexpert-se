(function () {
  'use strict';
  const box = document.querySelector('[data-teams]');
  if (!box) return;
  const mode = box.querySelector('[data-teams-mode]');
  const number = box.querySelector('[data-teams-number]');
  const go = box.querySelector('[data-teams-go]');
  const copy = box.querySelector('[data-teams-copy]');
  const full = box.querySelector('[data-teams-full]');
  const note = box.querySelector('[data-teams-note]');
  const stage = box.querySelector('[data-teams-stage]');
  const board = box.querySelector('[data-teams-board]');
  const chipsEl = box.querySelector('[data-picker-chips]');
  const own = box.querySelector('[data-picker-own]');
  const useOwn = box.querySelector('[data-picker-use-own]');
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)');
  // Only class lists are remembered; a typed list is gone on reload.
  let key = box.dataset.teamsKey && box.dataset.teamsKey !== '0' ? 'cse-teams:' + box.dataset.teamsKey : '';
  let teams = [];
  // Tap-outs last for the day, so students left out for an assembly stay out after a reload.
  const today = () => new Date().toLocaleDateString('en-CA');
  const outKey = () => key ? 'cse-teams-in:' + key + ':' + today() : '';

  function chips() { return [...chipsEl.querySelectorAll('[data-picker-chip]')]; }
  function loadIn() {
    const k = outKey();
    if (!k) return;
    try {
      const saved = JSON.parse(localStorage.getItem(k) || '{}');
      for (const c of chips()) if (typeof saved[c.textContent] === 'boolean') c.setAttribute('aria-pressed', String(saved[c.textContent]));
    } catch (_) { /* start from the roster's absences */ }
  }
  function saveIn() {
    const k = outKey();
    if (!k) return;
    const state = {};
    for (const c of chips()) state[c.textContent] = c.getAttribute('aria-pressed') === 'true';
    try { localStorage.setItem(k, JSON.stringify(state)); } catch (_) { /* private window */ }
  }
  function inNames() { return chips().filter(c => c.getAttribute('aria-pressed') === 'true').map(c => c.textContent); }
  function wanted() {
    const n = parseInt(number.value, 10);
    return Number.isFinite(n) && n > 0 ? Math.min(n, 40) : 0;
  }
  // Teams of N never exceed N; the leftovers are spread so sizes differ by at most one.
  function teamCount(total) {
    const n = wanted();
    if (!n || !total) return 0;
    return Math.min(total, mode.value === 'size' ? Math.ceil(total / n) : n);
  }
  function plan() {
    const total = inNames().length;
    const count = teamCount(total);
    go.disabled = count === 0;
    if (!total) { note.textContent = ''; return; }
    if (!count) { note.textContent = 'Type a number to make teams.'; return; }
    const small = Math.floor(total / count);
    const big = count * small === total ? small : small + 1;
    const sizes = big === small ? small + ' each' : small + ' or ' + big + ' each';
    note.textContent = total + (total === 1 ? ' student' : ' students') + ' → ' + count + (count === 1 ? ' team' : ' teams') + ' of ' + sizes + '.';
  }
  function shuffle(list) {
    const a = list.slice();
    for (let i = a.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [a[i], a[j]] = [a[j], a[i]];
    }
    return a;
  }
  function render(animate) {
    if (teams.length === 0) return;
    board.replaceChildren(...teams.map((members, i) => {
      const card = document.createElement('article');
      card.className = 'team-card' + (animate && !calm.matches ? ' landed' : '');
      card.style.animationDelay = (i * 70) + 'ms';
      const h = document.createElement('h3');
      h.textContent = 'Team ' + (i + 1);
      const ul = document.createElement('ul');
      for (const m of members) {
        const li = document.createElement('li');
        li.textContent = m;
        ul.append(li);
      }
      card.append(h, ul);
      return card;
    }));
  }
  function build() {
    const names = shuffle(inNames());
    const count = teamCount(names.length);
    if (!count) return;
    teams = Array.from({length: count}, () => []);
    names.forEach((n, i) => teams[i % count].push(n));
    render(true);
    if (key) {
      try { localStorage.setItem(key, JSON.stringify(teams)); } catch (_) { /* private window */ }
    }
  }

  chipsEl.addEventListener('click', e => {
    const c = e.target.closest('[data-picker-chip]');
    if (!c) return;
    c.setAttribute('aria-pressed', c.getAttribute('aria-pressed') === 'true' ? 'false' : 'true');
    saveIn();
    plan();
  });
  mode.addEventListener('change', plan);
  number.addEventListener('input', plan);
  go.addEventListener('click', build);
  copy.addEventListener('click', async () => {
    if (teams.length === 0) return;
    const text = teams.map((m, i) => 'Team ' + (i + 1) + ': ' + m.join(', ')).join('\n');
    try {
      await navigator.clipboard.writeText(text);
      copy.textContent = 'Copied';
    } catch (_) {
      copy.textContent = "Couldn't copy";
    }
    setTimeout(() => { copy.textContent = 'Copy'; }, 1500);
  });
  useOwn.addEventListener('click', () => {
    const seen = new Set();
    const list = own.value.split('\n').map(s => s.trim()).filter(s => s && !seen.has(s) && seen.add(s));
    if (list.length === 0) return;
    key = '';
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
    plan();
  });
  if (stage.requestFullscreen) {
    full.addEventListener('click', () => {
      if (document.fullscreenElement) document.exitFullscreen();
      else stage.requestFullscreen().catch(() => {});
    });
    document.addEventListener('fullscreenchange', () => {
      full.textContent = document.fullscreenElement ? 'Exit full screen' : 'Full screen';
    });
  } else {
    full.hidden = true;
  }
  if (key) {
    try {
      const saved = JSON.parse(localStorage.getItem(key) || '[]');
      if (Array.isArray(saved) && saved.every(Array.isArray)) { teams = saved; render(false); }
    } catch (_) { /* start fresh */ }
  }
  loadIn();
  plan();
})();
