(function () {
  'use strict';
  const button = document.querySelector('[data-appearance-toggle]');
  const skin = document.querySelector('[data-skin-select]');
  if (!button && !skin) return;
  const root = document.documentElement;
  const system = window.matchMedia('(prefers-color-scheme: dark)');
  const label = button?.querySelector('[data-appearance-label]');
  const modeStatus = button?.parentElement.querySelector('[role="status"]');
  const skinStatus = document.querySelector('[data-skin-status]');

  function effectiveMode() {
    return root.dataset.appearance || (system.matches ? 'dark' : 'light');
  }
  function update() {
    if (button) {
      const mode = effectiveMode();
      button.setAttribute('aria-checked', String(mode === 'dark'));
      if (label) label.textContent = mode === 'dark' ? 'Dark' : 'Light';
    }
    if (skin) skin.value = root.dataset.skin || 'studio';
  }
  function disabled(value) {
    if (button) button.disabled = value;
    if (skin) skin.disabled = value;
  }
  async function save(field, value, secret, status) {
    disabled(true);
    if (status) status.textContent = 'Saving.';
    try {
      const body = new URLSearchParams();
      body.set('request_secret', secret);
      body.set(field, value);
      const response = await fetch('/_cse/appearance', {method: 'POST', credentials: 'same-origin', body});
      if (!response.ok) throw new Error('save failed');
      const saved = await response.json();
      if (saved[field] !== value) throw new Error('unexpected response');
      if (field === 'mode') root.dataset.appearance = value;
      else root.dataset.skin = value;
      update();
      if (status) status.textContent = 'Saved';
    } catch (_) {
      update();
      if (status) status.textContent = 'This appearance could not be saved. Your work is still here.';
    } finally {
      disabled(false);
    }
  }
  system.addEventListener('change', update);
  update();
  if (button) button.addEventListener('click', () => save('mode', effectiveMode() === 'dark' ? 'light' : 'dark', button.dataset.requestSecret, modeStatus));
  if (skin) skin.addEventListener('change', () => save('skin', skin.value, skin.dataset.requestSecret, skinStatus));
})();
