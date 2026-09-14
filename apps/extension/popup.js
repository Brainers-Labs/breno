// Breno Chrome Extension — Popup Controller

let currentTab = null;
let currentSelection = '';
let selectedDepth = 'detailed';

// DOM Elements
const tabCapture = document.getElementById('tabCapture');
const tabSettings = document.getElementById('tabSettings');
const viewCapture = document.getElementById('viewCapture');
const viewSettings = document.getElementById('viewSettings');

const notConfiguredMsg = document.getElementById('notConfiguredMsg');
const captureForm = document.getElementById('captureForm');
const goToSettings = document.getElementById('goToSettings');

const pageTitle = document.getElementById('pageTitle');
const pageUrl = document.getElementById('pageUrl');
const tagsInput = document.getElementById('tagsInput');
const depthButtons = document.querySelectorAll('.depth-btn');

const capturePageBtn = document.getElementById('capturePageBtn');
const btnText = document.getElementById('btnText');
const captureStatus = document.getElementById('captureStatus');

const selectionCard = document.getElementById('selectionCard');
const selectionText = document.getElementById('selectionText');
const captureSnippetBtn = document.getElementById('captureSnippetBtn');

const apiBaseInput = document.getElementById('apiBase');
const tokenInput = document.getElementById('token');
const saveSettingsBtn = document.getElementById('saveSettingsBtn');
const settingsStatus = document.getElementById('settingsStatus');

// Tab Switching
function switchTab(view) {
  if (view === 'capture') {
    tabCapture.classList.add('active');
    tabSettings.classList.remove('active');
    viewCapture.classList.add('active');
    viewSettings.classList.remove('active');
  } else {
    tabSettings.classList.add('active');
    tabCapture.classList.remove('active');
    viewSettings.classList.add('active');
    viewCapture.classList.remove('active');
  }
}

tabCapture.addEventListener('click', () => switchTab('capture'));
tabSettings.addEventListener('click', () => switchTab('settings'));
goToSettings.addEventListener('click', () => switchTab('settings'));

// Depth Selector
depthButtons.forEach((btn) => {
  btn.addEventListener('click', () => {
    depthButtons.forEach((b) => b.classList.remove('active'));
    btn.classList.add('active');
    selectedDepth = btn.getAttribute('data-depth') || 'detailed';
  });
});

function showStatus(el, type, msg, linkUrl = null, linkText = null) {
  el.className = `status-msg ${type}`;
  el.innerHTML = '';
  const textSpan = document.createElement('span');
  textSpan.textContent = msg + (linkUrl ? ' ' : '');
  el.appendChild(textSpan);

  if (linkUrl && linkText) {
    const a = document.createElement('a');
    a.href = linkUrl;
    a.target = '_blank';
    a.textContent = linkText;
    el.appendChild(a);
  }
}

// Check configuration and active tab
async function init() {
  const stored = await chrome.storage.local.get(['apiBase', 'token']);
  if (stored.apiBase) apiBaseInput.value = stored.apiBase;
  if (stored.token) tokenInput.value = stored.token;

  if (!stored.apiBase || !stored.token) {
    notConfiguredMsg.style.display = 'block';
    captureForm.style.display = 'none';
    return;
  }

  notConfiguredMsg.style.display = 'none';
  captureForm.style.display = 'block';

  // Get active tab
  chrome.tabs.query({ active: true, currentWindow: true }, async (tabs) => {
    if (!tabs || tabs.length === 0) return;
    currentTab = tabs[0];

    pageTitle.textContent = currentTab.title || 'Untitled Page';
    pageUrl.textContent = currentTab.url || '';

    // Check if the current tab is an extension/browser page
    if (currentTab.url?.startsWith('chrome://') || currentTab.url?.startsWith('edge://')) {
      capturePageBtn.disabled = true;
      btnText.textContent = 'Cannot capture browser internal page';
      return;
    }

    // Try reading text selection on active page
    try {
      const results = await chrome.scripting.executeScript({
        target: { tabId: currentTab.id },
        func: () => window.getSelection()?.toString() || '',
      });

      if (results && results[0]?.result && results[0].result.trim().length > 0) {
        currentSelection = results[0].result.trim();
        selectionText.textContent = currentSelection.length > 200
          ? currentSelection.slice(0, 200) + '...'
          : currentSelection;
        selectionCard.style.display = 'block';
      }
    } catch {
      // Script injection not permitted on this page
    }
  });
}

// Capture Active Page
capturePageBtn.addEventListener('click', async () => {
  if (!currentTab || !currentTab.url) return;

  const stored = await chrome.storage.local.get(['apiBase', 'token']);
  if (!stored.apiBase || !stored.token) {
    switchTab('settings');
    return;
  }

  capturePageBtn.disabled = true;
  btnText.textContent = 'Queuing capture...';
  captureStatus.style.display = 'none';

  const tags = tagsInput.value.split(',').map((t) => t.trim()).filter(Boolean);

  try {
    const apiBase = stored.apiBase.replace(/\/+$/, '');
    const res = await fetch(`${apiBase}/api/v1/browsing/capture`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${stored.token}`,
      },
      body: JSON.stringify({
        url: currentTab.url,
        title: currentTab.title || '',
        depth: selectedDepth,
        tags,
      }),
    });

    const data = await res.json();
    if (res.ok && (data.data?.status || data.success)) {
      const docId = data.data?.document_id;
      const libraryUrl = docId ? `${apiBase}/library/${docId}` : `${apiBase}/library`;
      showStatus(captureStatus, 'success', '✓ Successfully queued capture!', libraryUrl, 'View in Breno →');
      btnText.textContent = 'Captured!';
    } else {
      const errMsg = data.error?.message || data.message || 'Capture failed';
      showStatus(captureStatus, 'error', `Failed: ${errMsg}`);
      capturePageBtn.disabled = false;
      btnText.textContent = 'Capture Page';
    }
  } catch (err) {
    showStatus(captureStatus, 'error', 'Network error. Make sure your Breno server is running.');
    capturePageBtn.disabled = false;
    btnText.textContent = 'Capture Page';
  }
});

// Capture Selected Snippet
captureSnippetBtn.addEventListener('click', async () => {
  if (!currentSelection) return;

  const stored = await chrome.storage.local.get(['apiBase', 'token']);
  if (!stored.apiBase || !stored.token) {
    switchTab('settings');
    return;
  }

  captureSnippetBtn.disabled = true;
  captureSnippetBtn.textContent = 'Saving snippet...';

  try {
    const apiBase = stored.apiBase.replace(/\/+$/, '');
    const res = await fetch(`${apiBase}/api/v1/browsing/capture`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${stored.token}`,
      },
      body: JSON.stringify({
        url: currentTab?.url || '',
        title: currentTab?.title ? `Snippet: ${currentTab.title}` : 'Web Snippet',
        snippet: currentSelection,
      }),
    });

    const data = await res.json();
    if (res.ok) {
      const docId = data.data?.document_id;
      const libraryUrl = docId ? `${apiBase}/library/${docId}` : `${apiBase}/library`;
      showStatus(captureStatus, 'success', '✓ Snippet saved to personal library!', libraryUrl, 'View note →');
      captureSnippetBtn.textContent = 'Saved!';
    } else {
      const errMsg = data.error?.message || 'Failed to save snippet';
      showStatus(captureStatus, 'error', errMsg);
      captureSnippetBtn.disabled = false;
      captureSnippetBtn.textContent = 'Save Highlighted Snippet';
    }
  } catch {
    showStatus(captureStatus, 'error', 'Network error connecting to Breno.');
    captureSnippetBtn.disabled = false;
    captureSnippetBtn.textContent = 'Save Highlighted Snippet';
  }
});

// Capture Visible Viewport Screenshot with Vision OCR perception
const captureScreenshotBtn = document.getElementById('captureScreenshotBtn');
if (captureScreenshotBtn) {
  captureScreenshotBtn.addEventListener('click', async () => {
    const { apiBase, token } = await chrome.storage.local.get(['apiBase', 'token']);
    if (!apiBase || !token) {
      showStatus(captureStatus, 'error', 'Please configure Settings first.');
      return;
    }

    captureScreenshotBtn.disabled = true;
    captureScreenshotBtn.textContent = 'Capturing viewport...';
    captureStatus.style.display = 'none';

    try {
      chrome.tabs.captureVisibleTab(null, { format: 'png' }, async (dataUrl) => {
        if (!dataUrl) {
          showStatus(captureStatus, 'error', 'Could not capture active tab viewport.');
          captureScreenshotBtn.disabled = false;
          captureScreenshotBtn.textContent = '📸 Screenshot & Vision OCR';
          return;
        }

        captureScreenshotBtn.textContent = 'Analyzing with Vision OCR...';

        const res = await fetch(dataUrl);
        const blob = await res.blob();
        const file = new File([blob], `screenshot-${Date.now()}.png`, { type: 'image/png' });

        const formData = new FormData();
        formData.append('file', file);

        const uploadRes = await fetch(`${apiBase}/api/v1/documents/upload`, {
          method: 'POST',
          headers: {
            Authorization: `Bearer ${token}`,
          },
          body: formData,
        });

        const data = await uploadRes.json();
        if (uploadRes.ok && data.success) {
          showStatus(captureStatus, 'success', '✓ Screenshot & perception committed to Personal Memory!');
          captureScreenshotBtn.textContent = 'Captured!';
        } else {
          showStatus(captureStatus, 'error', data.error?.message || 'Screenshot upload failed.');
          captureScreenshotBtn.disabled = false;
          captureScreenshotBtn.textContent = '📸 Screenshot & Vision OCR';
        }
      });
    } catch {
      showStatus(captureStatus, 'error', 'Error during screenshot capture.');
      captureScreenshotBtn.disabled = false;
      captureScreenshotBtn.textContent = '📸 Screenshot & Vision OCR';
    }
  });
}

// Save Settings
saveSettingsBtn.addEventListener('click', async () => {
  let apiBase = apiBaseInput.value.trim().replace(/\/+$/, '');
  const token = tokenInput.value.trim();

  if (!apiBase || !token) {
    showStatus(settingsStatus, 'error', 'Both Server URL and Access Token are required.');
    return;
  }

  saveSettingsBtn.disabled = true;
  saveSettingsBtn.textContent = 'Testing connection...';

  try {
    // Quick test against browsing match endpoint with empty body to verify token
    const testRes = await fetch(`${apiBase}/api/v1/browsing/match`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ url: 'https://test.breno.internal', text_excerpt: 'ping' }),
    });

    // 401 means bad token; 200, 400, or 403 (flag disabled) all mean token was authenticated
    if (testRes.status === 401) {
      showStatus(settingsStatus, 'error', 'Invalid token. Please check your MCP access token.');
      saveSettingsBtn.disabled = false;
      saveSettingsBtn.textContent = 'Save & Connect';
      return;
    }

    await chrome.storage.local.set({ apiBase, token });
    showStatus(settingsStatus, 'success', '✓ Connected and saved successfully!');
    saveSettingsBtn.disabled = false;
    saveSettingsBtn.textContent = 'Save & Connect';

    setTimeout(() => {
      switchTab('capture');
      init();
    }, 1000);
  } catch {
    // If local network test fails, still store since user might start server shortly
    await chrome.storage.local.set({ apiBase, token });
    showStatus(settingsStatus, 'success', 'Saved! (Server offline or unreachable right now)');
    saveSettingsBtn.disabled = false;
    saveSettingsBtn.textContent = 'Save & Connect';
  }
});

document.addEventListener('DOMContentLoaded', init);
