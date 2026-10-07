// Augmented Browsing content script (PE audit items 5-6). Runs on every
// page, but does nothing unless the popup has stored an Breno URL + token
// AND the organization has the feature flag enabled server-side (the
// backend fails closed with 403 otherwise — this script treats that the
// same as "no match", never surfacing an error to the page).
//
// Privacy: no page content is ever stored anywhere by this script. The
// excerpt is read once, sent in one request, and the backend discards it
// after embedding — see BrowsingHandler.Match's doc comment (apps/api).

const MAX_EXCERPT_CHARS = 4000;
const DEBOUNCE_MS = 1500; // let the page settle before reading its text

function getExcerpt() {
  const text = document.body ? document.body.innerText : '';
  return text.trim().slice(0, MAX_EXCERPT_CHARS);
}

function isOwnApp(apiBase) {
  try {
    return new URL(apiBase).origin === window.location.origin;
  } catch {
    return false;
  }
}

function renderBanner(apiBase, matches) {
  if (document.getElementById('breno-augmented-browsing-banner')) return;

  const banner = document.createElement('div');
  banner.id = 'breno-augmented-browsing-banner';
  banner.style.cssText = [
    'position:fixed', 'bottom:20px', 'right:20px', 'z-index:2147483647',
    'max-width:300px', 'background:#111', 'color:#fff',
    'font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif',
    'font-size:12px', 'border-radius:12px', 'box-shadow:0 8px 24px rgba(0,0,0,0.25)',
    'padding:14px', 'line-height:1.5',
  ].join(';');

  const title = document.createElement('div');
  title.style.cssText = 'font-weight:700;margin-bottom:8px;display:flex;justify-content:space-between;align-items:center;';
  title.innerHTML = '<span>Related in your Breno library</span>';

  const closeBtn = document.createElement('button');
  closeBtn.textContent = '×';
  closeBtn.style.cssText = 'background:none;border:none;color:#fff;opacity:0.7;cursor:pointer;font-size:16px;line-height:1;padding:0 0 0 8px;';
  closeBtn.onclick = () => banner.remove();
  title.appendChild(closeBtn);
  banner.appendChild(title);

  for (const m of matches) {
    const link = document.createElement('a');
    link.href = `${apiBase}/knowledge/${m.document_id}`;
    link.textContent = m.title;
    link.target = '_blank';
    link.rel = 'noopener noreferrer';
    link.style.cssText = 'display:block;color:#fff;text-decoration:underline;text-underline-offset:2px;opacity:0.9;margin-bottom:4px;';
    banner.appendChild(link);
  }

  document.body.appendChild(banner);
}

async function checkPage() {
  const stored = await chrome.storage.local.get(['apiBase', 'token']);
  if (!stored.apiBase || !stored.token) return; // not configured
  if (isOwnApp(stored.apiBase)) return; // never match against the app's own pages

  const excerpt = getExcerpt();
  if (!excerpt) return;

  try {
    const res = await fetch(`${stored.apiBase}/api/v1/browsing/match`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${stored.token}`,
      },
      body: JSON.stringify({ url: window.location.href, text_excerpt: excerpt }),
    });
    // 403 means the org doesn't have the feature enabled (or the token is
    // wrong) — either way, silently do nothing rather than show an error on
    // a page that isn't Breno.
    if (!res.ok) return;

    const data = await res.json();
    const matches = Array.isArray(data.data) ? data.data : [];
    if (matches.length > 0) renderBanner(stored.apiBase, matches);
  } catch {
    // Network error, offline, CORS — best-effort feature, fail silently.
  }
}

setTimeout(checkPage, DEBOUNCE_MS);
