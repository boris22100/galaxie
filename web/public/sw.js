const CACHE_NAME = 'galaxie-v1.0.0';
const COVER_CACHE = 'galaxie-covers-v1';
const OFFLINE_AUDIO_CACHE = 'galaxie-offline-audio-v1';
const OFFLINE_API_CACHE = 'galaxie-offline-api-v1';

const KEEP_CACHES = new Set([CACHE_NAME, COVER_CACHE, OFFLINE_AUDIO_CACHE, OFFLINE_API_CACHE]);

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
      Promise.all(keys.filter((k) => !KEEP_CACHES.has(k)).map((k) => caches.delete(k)))
    )
  );
  self.clients.claim();
});

async function serveCachedAudioWithRange(request, cachedResponse) {
  const rangeHeader = request.headers.get('Range');
  const contentType = cachedResponse.headers.get('Content-Type') || 'audio/flac';
  if (!rangeHeader) {
    return cachedResponse;
  }
  const buf = await cachedResponse.arrayBuffer();
  const total = buf.byteLength;
  const match = /bytes=(\d*)-(\d*)/.exec(rangeHeader);
  if (!match) {
    return new Response(buf, {
      status: 200,
      headers: { 'Content-Type': contentType, 'Content-Length': String(total), 'Accept-Ranges': 'bytes' },
    });
  }
  const start = match[1] ? parseInt(match[1], 10) : 0;
  const end = match[2] ? Math.min(parseInt(match[2], 10), total - 1) : total - 1;
  if (start >= total || start > end) {
    return new Response(null, {
      status: 416,
      headers: { 'Content-Range': `bytes */${total}` },
    });
  }
  const chunk = buf.slice(start, end + 1);
  return new Response(chunk, {
    status: 206,
    statusText: 'Partial Content',
    headers: {
      'Content-Type': contentType,
      'Content-Range': `bytes ${start}-${end}/${total}`,
      'Content-Length': String(chunk.byteLength),
      'Accept-Ranges': 'bytes',
    },
  });
}

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (event.request.method !== 'GET') return;

  // 1. Streaming audio : servir depuis le cache hors-ligne si téléchargé (avec support Range 206)
  if (url.pathname.startsWith('/api/v1/stream/')) {
    if (url.searchParams.get('dl') === '1') return;
    event.respondWith(
      caches.open(OFFLINE_AUDIO_CACHE).then(async (cache) => {
        const canonicalReq = new Request(url.origin + url.pathname);
        const cached = await cache.match(canonicalReq) || await cache.match(event.request);
        if (cached) {
          return serveCachedAudioWithRange(event.request, cached);
        }
        return fetch(event.request);
      })
    );
    return;
  }

  // 2. Pochettes : Cache-First immuable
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

  // 3. API catalogue (globe, albums, playlists, favoris) : Network-First avec secours hors-ligne
  if (url.pathname.startsWith('/api/v1/')) {
    const cacheableApi =
      url.pathname === '/api/v1/globe' ||
      url.pathname.startsWith('/api/v1/albums/') ||
      url.pathname.startsWith('/api/v1/playlists') ||
      url.pathname === '/api/v1/tracks' ||
      url.pathname === '/api/v1/favorites' ||
      url.pathname === '/api/v1/recent' ||
      url.pathname.startsWith('/api/v1/years') ||
      url.pathname.startsWith('/api/v1/genres') ||
      url.pathname.startsWith('/api/v1/artists') ||
      url.pathname.startsWith('/api/v1/smart-playlists');
    if (!cacheableApi) return;

    event.respondWith(
      caches.open(OFFLINE_API_CACHE).then(async (cache) => {
        try {
          const res = await fetch(event.request);
          if (res.ok) cache.put(event.request, res.clone());
          return res;
        } catch {
          const cached = await cache.match(event.request);
          if (cached) return cached;
          return new Response(JSON.stringify({ error: 'offline' }), {
            status: 503,
            headers: { 'Content-Type': 'application/json' },
          });
        }
      })
    );
    return;
  }

  // 4. Interface PWA : Network-First avec fallback cache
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
