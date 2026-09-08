// Breno service worker — installability + static-asset speed only.
//
// Deliberately narrow scope: this is a knowledge app where library/chat
// content changes constantly, so caching API responses or navigations for
// offline use risks showing stale answers as if they were current. Nothing
// dynamic is ever cached here — only Next.js's own hashed, immutable build
// assets (safe: a given filename's content never changes for a build) get a
// cache-first strategy. Everything else — HTML navigations, /api/* — is
// network-only, falling back to a small offline page only when there's no
// connection at all.
//
// Hand-rolled rather than next-pwa/serwist: this narrow a scope doesn't need
// a build-time precache manifest, and a plain file is trivial to delete
// later if a Capacitor (or similar) wrapper supersedes it.

const CACHE_NAME = "breno-static-v1";
const OFFLINE_URL = "/offline.html";

const PRECACHE_URLS = [
  OFFLINE_URL,
  "/icons/icon-192.png",
  "/icons/icon-512.png",
  "/favicon.png",
];

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(PRECACHE_URLS))
  );
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys.filter((key) => key !== CACHE_NAME).map((key) => caches.delete(key))
        )
      )
      .then(() => self.clients.claim())
  );
});

function isImmutableBuildAsset(url) {
  // Next.js content-hashes everything under /_next/static/ — a given path's
  // bytes never change for a build, so cache-first is safe and fast.
  return url.pathname.startsWith("/_next/static/");
}

self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.method !== "GET") return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return; // never intercept cross-origin (APIs, CDNs)

  if (isImmutableBuildAsset(url)) {
    event.respondWith(
      caches.open(CACHE_NAME).then(async (cache) => {
        const cached = await cache.match(request);
        if (cached) return cached;
        const response = await fetch(request);
        if (response.ok) cache.put(request, response.clone());
        return response;
      })
    );
    return;
  }

  if (request.mode === "navigate") {
    event.respondWith(
      fetch(request).catch(() => caches.match(OFFLINE_URL))
    );
    return;
  }

  // Everything else (API calls, dynamic data) — network-only, untouched.
});
