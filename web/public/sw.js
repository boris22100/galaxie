const CACHE_NAME = 'galaxie-v1';
const COVER_CACHE = 'galaxie-covers-v1';

self.addEventListener('install', (event) => {
  self.skipWaiting();
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) =>
      cache.addAll(['/', '/manifest.json', '/icon.svg', '/icon-192.png', '/icon-512.png']).catch(() => {})
    )
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE_NAME && k !== COVER_CACHE).map((k) => caches.delete(k)))
    )
  );
  self.clients.claim();
});

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (event.request.method !== 'GET') return;

  // Ne jamais intercepter le streaming audio (HTTP Range 206) ni les appels API dynamiques
  if (url.pathname.startsWith('/api/v1/stream/')) return;

  // Cache-first pour les pochettes (immuables par hash)
  if (url.pathname.startsWith('/api/v1/covers/')) {
    event.respondWith(
      caches.open(COVER_CACHE).then((cache) =>
        cache.match(event.request).then((cached) => {
          if (cached) return cached;
          return fetch(event.request).then((res) => {
            if (res.ok) cache.put(event.request, res.clone());
            return res;
          });
        })
      )
    );
    return;
  }

  if (url.pathname.startsWith('/api/')) return;

  // Network-first avec fallback cache pour l'interface PWA
  event.respondWith(
    fetch(event.request)
      .then((res) => {
        if (res.ok && url.origin === self.location.origin) {
          const copy = res.clone();
          caches.open(CACHE_NAME).then((c) => c.put(event.request, copy));
        }
        return res;
      })
      .catch(() => caches.match(event.request))
  );
});
