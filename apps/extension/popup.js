// Augmented Browsing popup: stores the Arvix API base + access token in
// chrome.storage.local so content.js can read them on every page load.
// Nothing here talks to the network — it's pure local config.

const apiBaseInput = document.getElementById('apiBase');
const tokenInput = document.getElementById('token');
const saveButton = document.getElementById('save');
const statusEl = document.getElementById('status');

function setStatus(message, kind) {
  statusEl.textContent = message;
  statusEl.className = kind || '';
}

chrome.storage.local.get(['apiBase', 'token'], (stored) => {
  if (stored.apiBase) apiBaseInput.value = stored.apiBase;
  if (stored.token) tokenInput.value = stored.token;
  if (stored.apiBase && stored.token) setStatus('Connected.', 'ok');
});

saveButton.addEventListener('click', () => {
  const apiBase = apiBaseInput.value.trim().replace(/\/+$/, '');
  const token = tokenInput.value.trim();

  if (!apiBase || !token) {
    setStatus('Both fields are required.', 'err');
    return;
  }
  if (!/^https?:\/\//.test(apiBase)) {
    setStatus('Arvix URL must start with http:// or https://', 'err');
    return;
  }

  chrome.storage.local.set({ apiBase, token }, () => {
    setStatus('Saved.', 'ok');
  });
});
