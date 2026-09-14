// Breno Chrome Extension — Background Service Worker
// Manages right-click context menus and background page/selection captures.

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.create({
    id: 'breno-capture-page',
    title: 'Capture Page to Breno',
    contexts: ['page'],
  });

  chrome.contextMenus.create({
    id: 'breno-capture-selection',
    title: 'Save Selection to Breno Note',
    contexts: ['selection'],
  });

  chrome.contextMenus.create({
    id: 'breno-capture-link',
    title: 'Capture Link to Breno',
    contexts: ['link'],
  });
});

async function flashBadge(tabId, text, color) {
  try {
    await chrome.action.setBadgeText({ text, tabId });
    await chrome.action.setBadgeBackgroundColor({ color, tabId });
    setTimeout(() => {
      chrome.action.setBadgeText({ text: '', tabId });
    }, 3500);
  } catch {
    // Tab might have been closed
  }
}

chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  const stored = await chrome.storage.local.get(['apiBase', 'token']);
  if (!stored.apiBase || !stored.token) {
    if (tab?.id) {
      await flashBadge(tab.id, '!', '#ef4444');
    }
    return;
  }

  let payload = null;

  if (info.menuItemId === 'breno-capture-page' && tab?.url) {
    payload = {
      url: tab.url,
      title: tab.title || '',
      depth: 'detailed',
    };
  } else if (info.menuItemId === 'breno-capture-link' && info.linkUrl) {
    payload = {
      url: info.linkUrl,
      title: 'Link from ' + (tab?.title || 'web'),
      depth: 'detailed',
    };
  } else if (info.menuItemId === 'breno-capture-selection' && info.selectionText) {
    payload = {
      url: tab?.url || '',
      title: tab?.title ? `Snippet: ${tab.title}` : 'Web Snippet',
      snippet: info.selectionText,
    };
  }

  if (!payload) return;

  try {
    const res = await fetch(`${stored.apiBase}/api/v1/browsing/capture`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${stored.token}`,
      },
      body: JSON.stringify(payload),
    });

    if (res.ok && tab?.id) {
      await flashBadge(tab.id, '✓', '#16a34a');
    } else if (tab?.id) {
      await flashBadge(tab.id, '!', '#ef4444');
    }
  } catch {
    if (tab?.id) {
      await flashBadge(tab.id, 'ERR', '#ef4444');
    }
  }
});
