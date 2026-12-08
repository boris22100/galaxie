import { mediaUrl } from '../remote';
import type { PendingSyncAction, Track } from '../types';
import { showToast } from '../ui/toast';

export const OFFLINE_AUDIO_CACHE = 'galaxie-offline-audio-v1';
export const OFFLINE_META_KEY = 'galaxie-offline-tracks';

export function getOfflineTracksMap(): Record<string, Track> {
  try {
    return JSON.parse(localStorage.getItem(OFFLINE_META_KEY) || '{}');
  } catch {
    return {};
  }
}

export function saveOfflineTracksMap(map: Record<string, Track>) {
  localStorage.setItem(OFFLINE_META_KEY, JSON.stringify(map));
}

export function isTrackCachedOffline(trackId: number): boolean {
  return Boolean(getOfflineTracksMap()[String(trackId)]);
}

export const OFFLINE_QUALITY_KEY = 'galaxie-offline-quality';
export const SYNC_QUEUE_KEY = 'galaxie-sync-queue-v1';


export function getOfflineQuality(): string {
  return localStorage.getItem(OFFLINE_QUALITY_KEY) || 'original';
}

export function getSyncQueue(): PendingSyncAction[] {
  try {
    return JSON.parse(localStorage.getItem(SYNC_QUEUE_KEY) || '[]');
  } catch {
    return [];
  }
}

export function saveSyncQueue(items: PendingSyncAction[]) {
  localStorage.setItem(SYNC_QUEUE_KEY, JSON.stringify(items));
}

export function enqueueSyncAction(type: 'play' | 'favorite', trackId: number) {
  const items = getSyncQueue();
  if (type === 'favorite') {
    const idx = items.findIndex(x => x.type === 'favorite' && x.trackId === trackId);
    if (idx >= 0) {
      items.splice(idx, 1);
      saveSyncQueue(items);
      return;
    }
  }
  items.push({ type, trackId, ts: Date.now() });
  saveSyncQueue(items);
}

export async function flushSyncQueue(showFeedback = true) {
  if (!navigator.onLine) return;
  const items = getSyncQueue();
  if (!items.length) return;
  const remaining: PendingSyncAction[] = [];
  let synced = 0;

  for (const item of items) {
    try {
      const endpoint = item.type === 'play'
        ? `/api/v1/tracks/${item.trackId}/play`
        : `/api/v1/tracks/${item.trackId}/favorite`;
      const res = await fetch(endpoint, { method: 'POST' });
      if (res.ok) synced++;
      else remaining.push(item);
    } catch {
      remaining.push(item);
    }
  }
  saveSyncQueue(remaining);
  if (synced > 0 && showFeedback) {
    showToast(`✓ ${synced} action(s) hors-ligne synchronisée(s)`);
  }
}

export function recordTrackPlay(trackId: number) {
  if (!navigator.onLine) {
    enqueueSyncAction('play', trackId);
    return;
  }
  fetch(`/api/v1/tracks/${trackId}/play`, { method: 'POST' })
    .then(r => { if (!r.ok) enqueueSyncAction('play', trackId); })
    .catch(() => enqueueSyncAction('play', trackId));
}

const offlineBadgeEl = document.getElementById('offline-badge');
export function updateNetworkBadge() {
  const isOffline = !navigator.onLine;
  offlineBadgeEl?.classList.toggle('hidden', !isOffline);
  if (!isOffline) {
    flushSyncQueue(true);
  }
}
window.addEventListener('online', () => {
  updateNetworkBadge();
  showToast('Connexion rétablie');
});
window.addEventListener('offline', () => {
  updateNetworkBadge();
  showToast('Mode hors-ligne actif');
});
updateNetworkBadge();

export async function cacheTracksOffline(tracks: Track[], onProgress?: (done: number, total: number) => void) {
  if (!('caches' in window) || !tracks.length) return;
  const audioCache = await caches.open(OFFLINE_AUDIO_CACHE);
  const coverCache = await caches.open('galaxie-covers-v1');
  const map = getOfflineTracksMap();
  const offlineQ = getOfflineQuality();
  let done = 0;

  for (const t of tracks) {
    try {
      const canonicalUrl = mediaUrl(`/api/v1/stream/${t.id}`);
      const dlParams = new URLSearchParams({ dl: '1' });
      if (offlineQ !== 'original') {
        dlParams.set('format', 'opus');
        dlParams.set('bitrate', offlineQ);
      }
      const downloadUrl = mediaUrl(`/api/v1/stream/${t.id}?${dlParams.toString()}`);
      const res = await fetch(downloadUrl);
      if (res.ok) {
        await audioCache.put(new Request(canonicalUrl), res.clone());
        map[String(t.id)] = t;
      }
      if (t.cover_hash) {
        const cUrl = mediaUrl(`/api/v1/covers/${t.cover_hash}`);
        const cHit = await coverCache.match(cUrl);
        if (!cHit) {
          const cRes = await fetch(cUrl);
          if (cRes.ok) await coverCache.put(new Request(cUrl), cRes.clone());
        }
      }
    } catch {
      // Ignorer les échecs individuels
    }
    done++;
    onProgress?.(done, tracks.length);
  }
  saveOfflineTracksMap(map);
}

export async function removeTracksOffline(trackIds: number[]) {
  if (!('caches' in window)) return;
  const audioCache = await caches.open(OFFLINE_AUDIO_CACHE);
  const map = getOfflineTracksMap();
  for (const id of trackIds) {
    const streamUrl = mediaUrl(`/api/v1/stream/${id}`);
    await audioCache.delete(new Request(streamUrl));
    delete map[String(id)];
  }
  saveOfflineTracksMap(map);
}
