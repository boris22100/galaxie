import { isNativeApp, getServerUrl, setServerUrl, setAuthToken, clearAuthToken, mediaUrl } from './remote';
function escapeHtml(s: string): string {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

import './style.css';
import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';

interface Album { id: number; artist_id: number; title: string; artist: string; year?: number; genre: string; cover_hash: string; artist_image_hash?: string; }
interface Track { id: number; album_id: number; title: string; artist: string; album: string; cover_hash: string; track_num: number; disc_num?: number; duration_ms: number; format: string; sample_rate?: number; bit_depth?: number; replaygain_db?: number; replaygain_album_db?: number; is_favorite: boolean; }
interface Playlist { id: number; name: string; track_count: number; }

const container = document.getElementById('canvas-container')!;
const statusLabel = document.getElementById('status-label')!;
const brandTitle = document.getElementById('brand-title')!;
const btnMenu = document.getElementById('btn-menu')!;
const btnHome = document.getElementById('btn-home')!;
const btnPlay = document.getElementById('btn-play')!;
const drawer = document.getElementById('drawer')!;
const panel = document.getElementById('panel')!;
const panelTitle = document.getElementById('panel-title')!;
const panelBody = document.getElementById('panel-body')!;

// Lecteur bas
const playerBar = document.getElementById('player-bar')!;
const playerDisc = document.getElementById('player-disc')!;
const playerCover = document.getElementById('player-cover') as HTMLImageElement;
const nowPlayingTitle = document.getElementById('now-playing-title')!;
const nowPlayingArtist = document.getElementById('now-playing-artist')!;
const playerTimeReadout = document.createElement('span');
playerTimeReadout.className = 'player-time-readout';
playerTimeReadout.textContent = '0:00 / -0:00';
nowPlayingArtist.insertAdjacentElement('afterend', playerTimeReadout);

function fmtSecClock(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '0:00';
  const total = Math.floor(sec);
  const m = Math.floor(total / 60);
  const s = String(total % 60).padStart(2, '0');
  return `${m}:${s}`;
}

function refreshTimeReadout() {
  const cur = getEffectiveTime();
  const dur = getEffectiveDuration();
  if (dur > 0) {
    const rem = Math.max(0, dur - cur);
    playerTimeReadout.textContent = `${fmtSecClock(cur)} / -${fmtSecClock(rem)}`;
  } else {
    playerTimeReadout.textContent = `${fmtSecClock(cur)}`;
  }
}
const playerSeek = document.getElementById('player-seek') as HTMLInputElement;
const btnPlayerPlay = document.getElementById('btn-player-play')!;
const btnPlayerFav = document.getElementById('btn-player-fav')!;
const deckA = document.getElementById('audio-player') as HTMLAudioElement;
deckA.crossOrigin = 'anonymous';
const deckB = new Audio();
deckB.crossOrigin = 'anonymous';
deckB.preload = 'auto';

let activeDeck: HTMLAudioElement = deckA;
let standbyDeck: HTMLAudioElement = deckB;
let preloadedTrackId = -1;
let gaplessSwapped = false;
let gaplessEnabled = localStorage.getItem('galaxie-gapless') !== '0';
let gaplessTimer: number | null = null;
let gaplessScheduledForId = -1;

function clearGaplessTimer() {
  if (gaplessTimer !== null) {
    window.clearTimeout(gaplessTimer);
    gaplessTimer = null;
  }
  gaplessScheduledForId = -1;
}
type ReplayGainMode = 'off' | 'track' | 'album';
let rgMode: ReplayGainMode = (() => {
  const saved = localStorage.getItem('galaxie-rg-mode');
  if (saved === 'off' || saved === 'track' || saved === 'album') return saved;
  return localStorage.getItem('galaxie-replaygain') === '1' ? 'track' : 'off';
})();
let rgPreampDb = Number(localStorage.getItem('galaxie-rg-preamp') || '0');

type SleepMode = 'off' | 'end-of-track' | 'countdown';
let sleepMode: SleepMode = 'off';
let sleepEndAt = 0;
let sleepTickTimer: number | null = null;

const PLAYBACK_STATE_KEY = 'galaxie-playback-state-v1';
let pendingResumePos = 0;
let lastStateSaveMs = 0;

let toastHideTimer: number | null = null;
function showToast(msg: string) {
  let el = document.getElementById('galaxie-toast');
  if (!el) {
    el = document.createElement('div');
    el.id = 'galaxie-toast';
    el.className = 'galaxie-toast';
    document.body.appendChild(el);
  }
  el.textContent = msg;
  el.classList.add('show');
  if (toastHideTimer) window.clearTimeout(toastHideTimer);
  toastHideTimer = window.setTimeout(() => el?.classList.remove('show'), 2200);
}

function savePlaybackState(force = false) {
  const now = Date.now();
  if (!force && now - lastStateSaveMs < 3000) return;
  lastStateSaveMs = now;
  if (!queue.length || queueIdx < 0 || !queue[queueIdx]) {
    localStorage.removeItem(PLAYBACK_STATE_KEY);
    return;
  }
  try {
    const pos = activeDeck.src ? getEffectiveTime() : pendingResumePos;
    localStorage.setItem(PLAYBACK_STATE_KEY, JSON.stringify({
      queue: queue.slice(0, 300),
      queueIdx: Math.min(queueIdx, Math.min(queue.length, 300) - 1),
      position: Number.isFinite(pos) && pos > 0 ? Math.floor(pos) : 0,
      updatedAt: now,
    }));
  } catch {
    // Quota localStorage dépassé
  }
}

function formatSleepBadge(): string {
  if (sleepMode === 'end-of-track') return ' <span class="sleep-badge" title="Minuteur de veille">☾ Fin du titre</span>';
  if (sleepMode === 'countdown' && sleepEndAt > Date.now()) {
    const sec = Math.max(0, Math.ceil((sleepEndAt - Date.now()) / 1000));
    const m = Math.floor(sec / 60);
    const s = String(sec % 60).padStart(2, '0');
    return ` <span class="sleep-badge" title="Minuteur de veille">☾ ${m}:${s}</span>`;
  }
  return '';
}

function clearSleepTimer(notify = false) {
  sleepMode = 'off';
  sleepEndAt = 0;
  if (sleepTickTimer) {
    window.clearInterval(sleepTickTimer);
    sleepTickTimer = null;
  }
  if (queue[queueIdx]) updateNowPlayingUI(queue[queueIdx]);
  if (notify) showToast('Minuteur de veille désactivé');
}

function triggerSleepStop() {
  activeDeck.pause();
  standbyDeck.pause();
  clearSleepTimer(false);
  activeDeck.volume = computeTargetVolume(queue[queueIdx]);
  showToast('☾ Minuteur de veille : lecture en pause');
}

function setSleepTimer(minutes: number | 'end-of-track' | 'off') {
  clearSleepTimer(false);
  if (minutes === 'off') {
    showToast('Minuteur de veille désactivé');
    return;
  }
  if (minutes === 'end-of-track') {
    sleepMode = 'end-of-track';
    if (queue[queueIdx]) updateNowPlayingUI(queue[queueIdx]);
    showToast('☾ Arrêt programmé à la fin du titre');
    return;
  }
  sleepMode = 'countdown';
  sleepEndAt = Date.now() + minutes * 60 * 1000;
  if (queue[queueIdx]) updateNowPlayingUI(queue[queueIdx]);
  showToast(`☾ Minuteur réglé sur ${minutes} min`);

  sleepTickTimer = window.setInterval(() => {
    const remMs = sleepEndAt - Date.now();
    if (remMs <= 0) {
      triggerSleepStop();
      return;
    }
    if (remMs <= 10000 && !activeDeck.paused) {
      const targetVol = computeTargetVolume(queue[queueIdx]);
      activeDeck.volume = Math.max(0.01, targetVol * (remMs / 10000));
    }
    if (queue[queueIdx]) updateNowPlayingUI(queue[queueIdx]);
  }, 1000);
}

const OFFLINE_AUDIO_CACHE = 'galaxie-offline-audio-v1';
const OFFLINE_META_KEY = 'galaxie-offline-tracks';

function getOfflineTracksMap(): Record<string, Track> {
  try {
    return JSON.parse(localStorage.getItem(OFFLINE_META_KEY) || '{}');
  } catch {
    return {};
  }
}

function saveOfflineTracksMap(map: Record<string, Track>) {
  localStorage.setItem(OFFLINE_META_KEY, JSON.stringify(map));
}

function isTrackCachedOffline(trackId: number): boolean {
  return Boolean(getOfflineTracksMap()[String(trackId)]);
}

const OFFLINE_QUALITY_KEY = 'galaxie-offline-quality';
const SYNC_QUEUE_KEY = 'galaxie-sync-queue-v1';

interface PendingSyncAction {
  type: 'play' | 'favorite';
  trackId: number;
  ts: number;
}

function getOfflineQuality(): string {
  return localStorage.getItem(OFFLINE_QUALITY_KEY) || 'original';
}

function getSyncQueue(): PendingSyncAction[] {
  try {
    return JSON.parse(localStorage.getItem(SYNC_QUEUE_KEY) || '[]');
  } catch {
    return [];
  }
}

function saveSyncQueue(items: PendingSyncAction[]) {
  localStorage.setItem(SYNC_QUEUE_KEY, JSON.stringify(items));
}

function enqueueSyncAction(type: 'play' | 'favorite', trackId: number) {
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

async function flushSyncQueue(showFeedback = true) {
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

function recordTrackPlay(trackId: number) {
  if (!navigator.onLine) {
    enqueueSyncAction('play', trackId);
    return;
  }
  fetch(`/api/v1/tracks/${trackId}/play`, { method: 'POST' })
    .then(r => { if (!r.ok) enqueueSyncAction('play', trackId); })
    .catch(() => enqueueSyncAction('play', trackId));
}

const offlineBadgeEl = document.getElementById('offline-badge');
function updateNetworkBadge() {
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

async function cacheTracksOffline(tracks: Track[], onProgress?: (done: number, total: number) => void) {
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

async function removeTracksOffline(trackIds: number[]) {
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

function getTrackGainFactor(t?: Track): number {
  if (rgMode === 'off' || !t) return 1;
  const rawDb = rgMode === 'album'
    ? (t.replaygain_album_db && Math.abs(t.replaygain_album_db) >= 0.05 ? t.replaygain_album_db : (t.replaygain_db || 0))
    : (t.replaygain_db && Math.abs(t.replaygain_db) >= 0.05 ? t.replaygain_db : (t.replaygain_album_db || 0));
  const totalDb = rawDb + rgPreampDb;
  if (Math.abs(totalDb) < 0.05) return 1;
  const linear = Math.pow(10, totalDb / 20);
  return Math.max(0.08, Math.min(1.0, linear));
}

function computeTargetVolume(t?: Track): number {
  const baseVol = Number(playerVolume?.value || localStorage.getItem('galaxie-volume') || '1');
  return Math.max(0, Math.min(1, baseVol * getTrackGainFactor(t)));
}

// --- Three.js Setup ---
const scene = new THREE.Scene();
const camera = new THREE.PerspectiveCamera(45, window.innerWidth / window.innerHeight, 0.1, 100);
camera.position.set(0, 0, 14);

const renderer = new THREE.WebGLRenderer({ antialias: true });
renderer.setSize(window.innerWidth, window.innerHeight);
renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
container.appendChild(renderer.domElement);

const controls = new OrbitControls(camera, renderer.domElement);
controls.enableDamping = true;
controls.dampingFactor = 0.06;
controls.enablePan = false;
controls.minDistance = 4;
controls.maxDistance = 26;

const globeGroup = new THREE.Group();
const orbitGroup = new THREE.Group();
scene.add(globeGroup);
scene.add(orbitGroup);

const texLoader = new THREE.TextureLoader();

// Masque circulaire lissé pour transformer les pochettes carrées en ronds
function createCircleAlphaMap(): THREE.CanvasTexture {
  const c = document.createElement('canvas');
  c.width = 256; c.height = 256;
  const ctx = c.getContext('2d')!;
  ctx.fillStyle = '#000000';
  ctx.fillRect(0, 0, 256, 256);
  ctx.beginPath();
  ctx.arc(128, 128, 122, 0, Math.PI * 2);
  ctx.fillStyle = '#ffffff';
  ctx.fill();
  return new THREE.CanvasTexture(c);
}
const circleAlphaMap = createCircleAlphaMap();
let mode: 'globe' | 'orbit' = 'globe';
let globeSprites: { sprite: THREE.Sprite; album: Album }[] = [];
let orbitNodes: { obj: THREE.Object3D; radius: number; angle: number; speed: number; onClick: () => void }[] = [];


let crossfadeSec = Number(localStorage.getItem('galaxie-crossfade') || '0');
let crossfadeTimer: number | null = null;
let isFading = false;

function getNextQueueIndex(): number {
  if (!queue.length) return -1;
  if (repeatMode === 'one') return queueIdx;
  if (shuffleMode && queue.length > 1) {
    let next = queueIdx;
    while (next === queueIdx) next = Math.floor(Math.random() * queue.length);
    return next;
  }
  if (queueIdx + 1 < queue.length) return queueIdx + 1;
  if (repeatMode === 'all') return 0;
  return -1;
}

function preloadStandbyTrack() {
  const nextIdx = getNextQueueIndex();
  if (nextIdx < 0 || !queue[nextIdx]) return;
  const nextTrack = queue[nextIdx];
  if (preloadedTrackId === nextTrack.id && standbyDeck.src) return;
  preloadedTrackId = nextTrack.id;
  standbyDeck.pause();
  standbyDeck.currentTime = 0;
  standbyDeck.src = buildStreamUrl(nextTrack, 0);
  standbyDeck.load();
}

function commitStandbyTransition(nextIdx: number, startVolume: number) {
  const nextTrack = queue[nextIdx];
  if (!nextTrack) return;
  gaplessSwapped = true;
  const prevDeck = activeDeck;
  activeDeck = standbyDeck;
  standbyDeck = prevDeck;
  preloadedTrackId = -1;

  queueIdx = nextIdx;
  seekOffset = 0;
  activeDeck.volume = startVolume;
  activeDeck.play().catch(() => {});

  recordTrackPlay(nextTrack.id);
  updateNowPlayingUI(nextTrack);
  updateMediaSession();
  refreshLyricsIfOpen();
}

function scheduleCrossfade() {
  if (crossfadeTimer) { window.clearInterval(crossfadeTimer); crossfadeTimer = null; }
  clearGaplessTimer();
  isFading = false;
  const currentTrack = queue[queueIdx];
  const baseVol = computeTargetVolume(currentTrack);
  activeDeck.volume = baseVol;

  crossfadeTimer = window.setInterval(() => {
    if (activeDeck.paused || !activeDeck.duration || !isFinite(activeDeck.duration)) {
      if (gaplessTimer !== null) clearGaplessTimer();
      return;
    }
    const rem = activeDeck.duration - activeDeck.currentTime;

    if (sleepMode === 'end-of-track') {
      clearGaplessTimer();
      return;
    }
    if (rem <= 18 && rem > 0) {
      preloadStandbyTrack();
    }

    const nextIdx = getNextQueueIndex();
    if (nextIdx < 0 || !queue[nextIdx]) return;
    const nextTrack = queue[nextIdx];

    if (crossfadeSec <= 0) {
      if (gaplessEnabled && !gaplessSwapped && standbyDeck.readyState >= 2) {
        // Armement haute précision dans les 1.5 dernières secondes (compense ~25 ms de latence audio)
        if (rem <= 1.5 && rem > 0.04 && gaplessScheduledForId !== nextTrack.id) {
          clearGaplessTimer();
          gaplessScheduledForId = nextTrack.id;
          const delayMs = Math.max(0, Math.round((rem - 0.025) * 1000));
          const expectedDeck = activeDeck;
          gaplessTimer = window.setTimeout(() => {
            gaplessTimer = null;
            if (activeDeck !== expectedDeck || activeDeck.paused || gaplessSwapped || sleepMode === 'end-of-track') return;
            const liveNextIdx = getNextQueueIndex();
            if (liveNextIdx < 0 || !queue[liveNextIdx]) return;
            const oldDeck = activeDeck;
            const nextVol = computeTargetVolume(queue[liveNextIdx]);
            commitStandbyTransition(liveNextIdx, nextVol);
            window.setTimeout(() => {
              oldDeck.pause();
              oldDeck.currentTime = 0;
              gaplessSwapped = false;
            }, 140);
          }, delayMs);
        } else if (rem <= 0.04 && rem > 0 && gaplessTimer === null) {
          const oldDeck = activeDeck;
          const nextVol = computeTargetVolume(nextTrack);
          commitStandbyTransition(nextIdx, nextVol);
          window.setTimeout(() => {
            oldDeck.pause();
            oldDeck.currentTime = 0;
            gaplessSwapped = false;
          }, 120);
        }
      }
      if (!isFading) {
        activeDeck.volume = computeTargetVolume(queue[queueIdx]);
      }
    } else {
      clearGaplessTimer();
      if (rem <= crossfadeSec && rem > 0) {
        const ratio = Math.max(0, Math.min(1, rem / crossfadeSec));
        if (!isFading && standbyDeck.readyState >= 2) {
          isFading = true;
          standbyDeck.volume = 0;
          standbyDeck.play().catch(() => {});
        }
        activeDeck.volume = Math.max(0.01, baseVol * ratio);
        if (isFading) {
          const nextVol = computeTargetVolume(nextTrack);
          standbyDeck.volume = Math.min(nextVol, nextVol * (1 - ratio));
        }
      } else if (!isFading) {
        activeDeck.volume = computeTargetVolume(queue[queueIdx]);
      }
    }
  }, 50);
}

let queue: Track[] = [];
let queueIdx = -1;
let playlistsCache: Playlist[] = [];

// --- Thèmes ---
function applyTheme(theme: string) {
  document.documentElement.setAttribute('data-theme', theme);
  localStorage.setItem('galaxie-theme', theme);
  const bgMap: Record<string, number> = { light: 0xffffff, dark: 0x0c0d10, bowiz: 0x0b222a };
  scene.background = new THREE.Color(bgMap[theme] ?? 0x0b222a);
}
applyTheme(localStorage.getItem('galaxie-theme') || 'bowiz');

// --- Textures Pochettes ---
function fallbackDataUrl(title: string, sub: string, bg = '#133542'): string {
  const c = document.createElement('canvas');
  c.width = 256; c.height = 256;
  const ctx = c.getContext('2d')!;
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, 256, 256);
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillStyle = '#e6f4f1';
  ctx.font = 'bold 20px monospace';
  ctx.fillText(title.slice(0, 16), 128, 114);
  ctx.font = '14px monospace';
  ctx.fillStyle = 'rgba(230,244,241,0.82)';
  ctx.fillText(sub.slice(0, 20), 128, 146);
  return c.toDataURL();
}

function fallbackTexture(title: string, sub: string, bg = '#133542'): THREE.CanvasTexture {
  const c = document.createElement('canvas');
  c.width = 256; c.height = 256;
  const ctx = c.getContext('2d')!;
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, 256, 256);
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillStyle = '#ffffff';
  ctx.font = 'bold 20px monospace';
  ctx.fillText(title.slice(0, 16), 128, 114);
  ctx.font = '14px monospace';
  ctx.fillStyle = 'rgba(255,255,255,0.82)';
  ctx.fillText(sub.slice(0, 20), 128, 146);
  const t = new THREE.CanvasTexture(c);
  t.colorSpace = THREE.SRGBColorSpace;
  return t;
}

function getCoverTexture(album: Album, idx: number): THREE.Texture {
  const palette = ['#133542', '#1d4452', '#0f766e', '#115e59', '#1e3a5f', '#155e75'];
  const hash = album.cover_hash || album.artist_image_hash;
  if (hash) {
    const tex = texLoader.load(mediaUrl(`/api/v1/covers/${hash}`));
    tex.colorSpace = THREE.SRGBColorSpace;
    return tex;
  }
  return fallbackTexture(album.title, album.artist, palette[idx % palette.length]);
}

// --- Mode 1 : Globe d'albums ---
async function showGlobe() {
  mode = 'globe';
  panel.classList.add('hidden');
  drawer.classList.add('hidden');
  orbitGroup.clear();
  orbitNodes = [];
  globeGroup.visible = true;
  brandTitle.textContent = 'Galaxie';
  statusLabel.textContent = 'TON UNIVERS MUSICAL';

  const albums: Album[] = await fetch('/api/v1/globe').then(r => r.json()).catch(() => []);
  globeGroup.clear();
  globeSprites = [];

  const N = albums.length;
  const radius = 4.6;
  const phi = Math.PI * (3 - Math.sqrt(5));

  albums.forEach((album, i) => {
    const y = 1 - (i / Math.max(N - 1, 1)) * 2;
    const r = Math.sqrt(Math.max(0, 1 - y * y));
    const theta = phi * i;

    const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: getCoverTexture(album, i), alphaMap: circleAlphaMap, transparent: true }));
    sprite.position.set(Math.cos(theta) * r * radius, y * radius, Math.sin(theta) * r * radius);
    sprite.scale.set(1.45, 1.45, 1);
    sprite.userData = { album };
    globeGroup.add(sprite);
    globeSprites.push({ sprite, album });
  });

  camera.position.set(0, 0, 14);
  controls.update();
}

// --- Mode 2 : Système Solaire ---
function showOrbitScene(centerLabel: string, subLabel: string, items: { title: string; sub: string; coverHash?: string; onClick: () => void }[], centerImageHash?: string) {
  mode = 'orbit';
  panel.classList.add('hidden');
  drawer.classList.add('hidden');
  globeGroup.visible = false;
  orbitGroup.clear();
  orbitNodes = [];

  brandTitle.textContent = centerLabel.toUpperCase();
  statusLabel.textContent = subLabel.toUpperCase();

  const centerTex = centerImageHash
    ? Object.assign(texLoader.load(mediaUrl(`/api/v1/covers/${centerImageHash}`)), { colorSpace: THREE.SRGBColorSpace })
    : fallbackTexture(centerLabel, `${items.length} éléments`, '#102e39');
  const centerSprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: centerTex, alphaMap: circleAlphaMap, transparent: true }));
  centerSprite.scale.set(2.0, 2.0, 1);
  orbitGroup.add(centerSprite);

  const ringColor = document.documentElement.getAttribute('data-theme') === 'light' ? 0xd0d0d0 : 0x1d4452;

  items.forEach((item, i) => {
    const orbitRadius = 2.4 + i * 0.85;
    const ring = new THREE.Mesh(
      new THREE.RingGeometry(orbitRadius - 0.015, orbitRadius + 0.015, 96),
      new THREE.MeshBasicMaterial({ color: ringColor, side: THREE.DoubleSide })
    );
    ring.rotation.x = Math.PI / 2.6;
    orbitGroup.add(ring);

    const tex = item.coverHash
      ? Object.assign(texLoader.load(mediaUrl(`/api/v1/covers/${item.coverHash}`)), { colorSpace: THREE.SRGBColorSpace })
      : fallbackTexture(item.title, item.sub, '#2dd4bf');

    const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: tex, alphaMap: circleAlphaMap, transparent: true }));
    sprite.scale.set(1.15, 1.15, 1);
    orbitGroup.add(sprite);

    const angle = (i * Math.PI * 2) / Math.max(items.length, 1);
    orbitNodes.push({ obj: sprite, radius: orbitRadius, angle, speed: 0.003 + (items.length - i) * 0.0005, onClick: item.onClick });
  });

  camera.position.set(0, 4.5, 13);
  controls.update();
}

// --- Panneaux Listes ---
function openPanel(title: string) {
  drawer.classList.add('hidden');
  panelTitle.textContent = title.toUpperCase();
  panelBody.innerHTML = '';
  panel.classList.remove('hidden');
}

function renderTrackList(tracks: Track[], headerHtml = '', playlistId?: number, groupByDisc = false) {
  if (headerHtml) {
    const div = document.createElement('div');
    div.innerHTML = headerHtml;
    panelBody.appendChild(div);
  }
  if (!tracks.length) {
    panelBody.innerHTML += '<div class="list-sub">Aucun titre trouvé.</div>';
    return;
  }
  const distinctDiscs = new Set(tracks.map(t => t.disc_num || 1));
  const showDiscHeaders = groupByDisc && distinctDiscs.size > 1;
  let lastDisc = -1;

  tracks.forEach((t, idx) => {
    const disc = t.disc_num || 1;
    if (showDiscHeaders && disc !== lastDisc) {
      lastDisc = disc;
      const sep = document.createElement('div');
      sep.className = 'disc-divider';
      sep.textContent = `DISQUE ${disc}`;
      panelBody.appendChild(sep);
    }

    const row = document.createElement('div');
    row.className = 'list-row';
    const dur = t.duration_ms ? `${Math.floor(t.duration_ms / 60000)}:${String(Math.floor((t.duration_ms % 60000) / 1000)).padStart(2, '0')}` : '';
    const offlineTag = isTrackCachedOffline(t.id) ? '<span class="offline-dot" title="Disponible hors-ligne">⬇</span>' : '';
    const extraBtn = playlistId
      ? `<button class="icon-btn btn-rm-pl" title="Retirer de la playlist">✕</button>`
      : `<button class="icon-btn btn-pl" title="Ajouter à une playlist">＋</button>`;
    row.innerHTML = `
      <div class="list-meta">
        <div class="list-title">${t.track_num ? t.track_num + '. ' : ''}${escapeHtml(t.title)}${offlineTag}</div>
        <div class="list-sub">${escapeHtml(t.artist)} — ${escapeHtml(t.album)} ${dur ? '· ' + dur : ''} · ${t.format.toUpperCase()}</div>
      </div>
      <div class="queue-actions">
        <button class="icon-btn btn-play-next" title="Lire ensuite">⤴</button>
        <button class="icon-btn btn-edit-track" title="Éditer le titre / artiste">✎</button>
        <button class="icon-btn btn-fav-star ${t.is_favorite ? 'active' : ''}" data-track-fav="${t.id}" title="Favori">${t.is_favorite ? '★' : '☆'}</button>
        ${extraBtn}
      </div>
    `;
    row.querySelector('.list-meta')!.addEventListener('click', () => playQueue(tracks, idx));
    row.querySelector('.btn-play-next')?.addEventListener('click', (e) => {
      e.stopPropagation();
      enqueueTracks([t], 'next');
    });
    row.querySelector('.btn-edit-track')?.addEventListener('click', (e) => {
      e.stopPropagation();
      openEditTrackModal(t, () => {
        if (!panel.classList.contains('hidden')) {
          if (playlistId) openPlaylistTracks(playlistId);
          else openAlbumTracks(t.album_id);
        }
      });
    });
    row.querySelector('[data-track-fav]')!.addEventListener('click', async (e) => {
      e.stopPropagation();
      await toggleFavorite(t);
    });
    row.querySelector('.btn-pl')?.addEventListener('click', (e) => {
      e.stopPropagation();
      openAddToPlaylistModal(t);
    });
    if (playlistId) {
      row.draggable = true;
      row.classList.add('draggable-track');
      row.dataset.trackIndex = String(idx);
      row.addEventListener('dragstart', (e) => {
        row.classList.add('dragging');
        e.dataTransfer?.setData('text/plain', String(idx));
        if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move';
      });
      row.addEventListener('dragend', () => {
        row.classList.remove('dragging');
        panelBody.querySelectorAll('.drag-over').forEach(el => el.classList.remove('drag-over'));
      });
      row.addEventListener('dragover', (e) => {
        e.preventDefault();
        if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
        row.classList.add('drag-over');
      });
      row.addEventListener('dragleave', () => {
        row.classList.remove('drag-over');
      });
      row.addEventListener('drop', async (e) => {
        e.preventDefault();
        row.classList.remove('drag-over');
        const fromIdx = Number(e.dataTransfer?.getData('text/plain'));
        if (Number.isNaN(fromIdx) || fromIdx === idx) return;
        const ids = tracks.map(x => x.id);
        const [moved] = ids.splice(fromIdx, 1);
        ids.splice(idx, 0, moved);
        await fetch(`/api/v1/playlists/${playlistId}/reorder`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ track_ids: ids }),
        });
        openPlaylistTracks(playlistId);
      });
    }
    if (playlistId && idx > 0) {
      const upBtn = document.createElement('button');
      upBtn.className = 'icon-btn';
      upBtn.title = 'Monter dans la playlist';
      upBtn.textContent = '↑';
      upBtn.addEventListener('click', async (e) => {
        e.stopPropagation();
        const ids = tracks.map(x => x.id);
        [ids[idx - 1], ids[idx]] = [ids[idx], ids[idx - 1]];
        await fetch(`/api/v1/playlists/${playlistId}/reorder`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ track_ids: ids }),
        });
        openPlaylistTracks(playlistId);
      });
      row.querySelector('.queue-actions')?.prepend(upBtn);
    }
    row.querySelector('.btn-rm-pl')?.addEventListener('click', async (e) => {
      e.stopPropagation();
      await fetch(`/api/v1/playlists/${playlistId}/tracks/${t.id}`, { method: 'DELETE' });
      refreshPlaylists();
      openPlaylistTracks(playlistId!);
    });
    panelBody.appendChild(row);
  });
}

async function toggleFavorite(track: Track) {
  let nextState = !track.is_favorite;
  if (!navigator.onLine) {
    enqueueSyncAction('favorite', track.id);
    showToast('Favori mis en file de synchronisation');
  } else {
    try {
      const r = await fetch(`/api/v1/tracks/${track.id}/favorite`, { method: 'POST' });
      if (!r.ok) throw new Error('http');
      const res = await r.json();
      nextState = !!res.is_favorite;
    } catch {
      enqueueSyncAction('favorite', track.id);
      showToast('Favori mis en file de synchronisation');
    }
  }
  track.is_favorite = nextState;

  const offMap = getOfflineTracksMap();
  if (offMap[String(track.id)]) {
    offMap[String(track.id)].is_favorite = nextState;
    saveOfflineTracksMap(offMap);
  }

  if (queue[queueIdx]?.id === track.id) {
    queue[queueIdx].is_favorite = track.is_favorite;
    syncPlayerFavUI(track.is_favorite);
  }
  const listBtn = document.querySelector(`[data-track-fav="${track.id}"]`);
  if (listBtn) {
    listBtn.textContent = track.is_favorite ? '★' : '☆';
    listBtn.classList.toggle('active', track.is_favorite);
  }
}


function formatAudioSpecs(t: Track): string {
  const parts: string[] = [];
  if (t.format) parts.push(t.format.toUpperCase());
  if (t.bit_depth && t.bit_depth >= 16) parts.push(`${t.bit_depth}-bit`);
  if (t.sample_rate && t.sample_rate > 0) {
    const khz = t.sample_rate % 1000 === 0 ? `${t.sample_rate / 1000} kHz` : `${(t.sample_rate / 1000).toFixed(1)} kHz`;
    parts.push(khz);
  }
  const isHiRes = Boolean((t.bit_depth && t.bit_depth >= 24) || (t.sample_rate && t.sample_rate > 48000));
  const label = parts.join(' · ');
  if (!label) return '';
  return isHiRes ? `<span class="hires-badge">HI-RES</span> ${label}` : label;
}

function syncPlayerFavUI(isFav: boolean) {
  btnPlayerFav.innerHTML = isFav ? '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>' : '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>';
  btnPlayerFav.classList.toggle('active', isFav);
}

// --- Actions Navigation ---
async function openAlbumTracks(albumId: number) {
  const data = await fetch(`/api/v1/albums/${albumId}`).then(r => r.json());
  const al: Album = data.album;
  const tracks: Track[] = data.tracks || [];
  openPanel(`${al.artist} — ${al.title}`);
  const cover = al.cover_hash ? `<img src="${mediaUrl(`/api/v1/covers/${al.cover_hash}`)}" />` : '';
  const allCached = tracks.length > 0 && tracks.every(t => isTrackCachedOffline(t.id));
  const offlineLabel = allCached ? '✓ HORS-LIGNE (RETIRER)' : '⬇ HORS-LIGNE';
  const yearPart = al.year ? ` · ${al.year}` : '';
  const hero = `
    <div class="album-hero">
      ${cover}
      <div>
        <div class="list-title">${escapeHtml(al.title)}</div>
        <div class="list-sub">${escapeHtml(al.artist)} · ${escapeHtml(al.genre)}${yearPart} · ${tracks.length} titre(s)</div>
        <div class="theme-row" style="margin:8px 0 0">
          <button id="btn-album-play" class="pill pill-dark">▶ LIRE</button>
          <button id="btn-album-next" class="pill pill-light">⤴ LIRE ENSUITE</button>
          <button id="btn-album-append" class="pill pill-light">＋ FILE</button>
          <button id="btn-offline-album" class="pill ${allCached ? 'pill-dark' : 'pill-light'}">${offlineLabel}</button>
          <button id="btn-share-album" class="pill pill-light">🔗 PARTAGER</button>
        </div>
      </div>
    </div>`;
  renderTrackList(tracks, hero, undefined, true);

  document.getElementById('btn-album-play')?.addEventListener('click', () => {
    if (tracks.length) playQueue(tracks, 0);
  });
  document.getElementById('btn-album-next')?.addEventListener('click', () => enqueueTracks(tracks, 'next'));
  document.getElementById('btn-album-append')?.addEventListener('click', () => enqueueTracks(tracks, 'end'));
  document.getElementById('btn-share-album')?.addEventListener('click', () => createAndCopyShare('album', al.id));

  document.getElementById('btn-offline-album')?.addEventListener('click', async (ev) => {
    const btn = ev.currentTarget as HTMLButtonElement;
    btn.disabled = true;
    if (allCached) {
      await removeTracksOffline(tracks.map(t => t.id));
    } else {
      await cacheTracksOffline(tracks, (done, total) => {
        btn.textContent = `⬇ TÉLÉCHARGEMENT ${done}/${total}...`;
      });
    }
    openAlbumTracks(albumId);
  });
}

async function openArtistsView() {
  const artists: { id: number; name: string; image_hash?: string; album_count: number }[] = await fetch('/api/v1/artists').then(r => r.json());
  openPanel('Artistes');
  artists.forEach(ar => {
    const row = document.createElement('div');
    row.className = 'list-row';
    const avatar = ar.image_hash
      ? `<img class="artist-avatar" src="${mediaUrl(`/api/v1/covers/${ar.image_hash}`)}" alt="" loading="lazy" />`
      : `<div class="artist-avatar-placeholder">${ar.name.slice(0, 1).toUpperCase()}</div>`;
    row.innerHTML = `<div class="artist-row-left">${avatar}<div class="list-title">${escapeHtml(ar.name)}</div></div><div class="list-sub">${ar.album_count} album(s)</div>`;
    row.addEventListener('click', async () => {
      const albums: Album[] = await fetch(`/api/v1/artists/${ar.id}/albums`).then(r => r.json());
      if (albums.length === 1) {
        openAlbumTracks(albums[0].id);
      } else {
        showOrbitScene(ar.name, 'CLIQUE SUR UN ALBUM', albums.map(al => ({
          title: al.title, sub: al.artist, coverHash: al.cover_hash || ar.image_hash,
          onClick: () => openAlbumTracks(al.id)
        })), ar.image_hash);
      }
    });
    panelBody.appendChild(row);
  });
}

async function openGenresView() {
  const genres: { name: string; album_count: number }[] = await fetch('/api/v1/genres').then(r => r.json());
  openPanel('Genres');
  genres.forEach(g => {
    const row = document.createElement('div');
    row.className = 'list-row';
    row.innerHTML = `<div class="list-title">${escapeHtml(g.name)}</div><div class="list-sub">${g.album_count} album(s)</div>`;
    row.addEventListener('click', async () => {
      const albums: Album[] = await fetch(`/api/v1/genres/${encodeURIComponent(g.name)}/albums`).then(r => r.json());
      showOrbitScene(g.name, 'ALBUMS DU GENRE', albums.map(al => ({
        title: al.title, sub: al.artist, coverHash: al.cover_hash,
        onClick: () => openAlbumTracks(al.id)
      })));
    });
    panelBody.appendChild(row);
  });
}

async function openYearsView() {
  const data: { years: { year: number; album_count: number }[]; decades: { decade: string; album_count: number }[] } =
    await fetch('/api/v1/years').then(r => r.json()).catch(() => ({ years: [], decades: [] }));
  openPanel('Années & Décennies');

  if (!data.years.length) {
    panelBody.innerHTML = '<div class="list-sub">Aucune année indexée. Lance un Scan complet dans Paramètres pour extraire les dates de sortie.</div>';
    return;
  }

  const decBar = document.createElement('div');
  decBar.className = 'theme-row';
  decBar.style.marginBottom = '12px';
  data.decades.forEach(d => {
    const b = document.createElement('button');
    b.className = 'pill pill-light';
    b.textContent = `${d.decade} (${d.album_count})`;
    b.addEventListener('click', async () => {
      const albums: Album[] = await fetch(`/api/v1/years/${encodeURIComponent(d.decade)}/albums`).then(r => r.json());
      showOrbitScene(`Années ${d.decade}`, `${albums.length} album(s)`, albums.map(al => ({
        title: al.title,
        sub: `${al.artist}${al.year ? ' · ' + al.year : ''}`,
        coverHash: al.cover_hash,
        onClick: () => openAlbumTracks(al.id),
      })));
    });
    decBar.appendChild(b);
  });
  panelBody.appendChild(decBar);

  data.years.forEach(y => {
    const row = document.createElement('div');
    row.className = 'list-row';
    row.innerHTML = `<div class="list-title">${y.year}</div><div class="list-sub">${y.album_count} album(s)</div>`;
    row.addEventListener('click', async () => {
      const albums: Album[] = await fetch(`/api/v1/years/${y.year}/albums`).then(r => r.json());
      showOrbitScene(String(y.year), `${albums.length} album(s)`, albums.map(al => ({
        title: al.title,
        sub: al.artist,
        coverHash: al.cover_hash,
        onClick: () => openAlbumTracks(al.id),
      })));
    });
    panelBody.appendChild(row);
  });
}

async function openPlaylistsOrbit() {
  await refreshPlaylists();
  if (!playlistsCache.length) {
    openPanel('Playlists');
    panelBody.innerHTML = '<div class="list-sub">Aucune playlist. Clique sur + dans le menu pour en créer une.</div>';
    return;
  }
  showOrbitScene('PLAYLISTS', 'CLIQUE SUR UNE PLANÈTE', playlistsCache.map(p => ({
    title: p.name, sub: `${p.track_count} titres`,
    onClick: () => openPlaylistTracks(p.id)
  })));
}

async function openPlaylistTracks(id: number) {
  const data = await fetch(`/api/v1/playlists/${id}`).then(r => r.json());
  const tracks: Track[] = data.tracks || [];
  openPanel(`Playlist : ${data.name}`);
  const allCached = tracks.length > 0 && tracks.every(t => isTrackCachedOffline(t.id));
  const offlineLabel = allCached ? '✓ HORS-LIGNE (RETIRER)' : '⬇ HORS-LIGNE';
  const header = `<div class="theme-row" style="margin:0 0 10px">
    <button id="btn-offline-pl" class="pill ${allCached ? 'pill-dark' : 'pill-light'}">${offlineLabel}</button>
    <button id="btn-rename-pl" class="pill pill-light">✎ RENOMMER</button>
    <button id="btn-dup-pl" class="pill pill-light">⧉ DUPLIQUER</button>
    <button id="btn-export-pl" class="pill pill-light">⬇ EXPORT .M3U8</button>
    <button id="btn-share-pl" class="pill pill-light">🔗 PARTAGER</button>
    <button id="btn-del-pl" class="pill pill-light">✕ SUPPRIMER</button>
  </div>`;
  renderTrackList(tracks, header, id);
  document.getElementById('btn-share-pl')?.addEventListener('click', () => createAndCopyShare('playlist', id));
  document.getElementById('btn-offline-pl')?.addEventListener('click', async (ev) => {
    const btn = ev.currentTarget as HTMLButtonElement;
    btn.disabled = true;
    if (allCached) {
      await removeTracksOffline(tracks.map(t => t.id));
    } else {
      await cacheTracksOffline(tracks, (done, total) => {
        btn.textContent = `⬇ TÉLÉCHARGEMENT ${done}/${total}...`;
      });
    }
    openPlaylistTracks(id);
  });
  document.getElementById('btn-rename-pl')?.addEventListener('click', () => {
    openRenamePlaylistModal(id, data.name);
  });
  document.getElementById('btn-dup-pl')?.addEventListener('click', async () => {
    const res = await fetch(`/api/v1/playlists/${id}/duplicate`, { method: 'POST' });
    if (res.ok) {
      const created = await res.json();
      await refreshPlaylists();
      showToast(`Playlist « ${created.name} » créée`);
      if (created.id) openPlaylistTracks(created.id);
    }
  });
  document.getElementById('btn-export-pl')?.addEventListener('click', async () => {
    try {
      const res = await fetch(`/api/v1/playlists/${id}/export`);
      if (!res.ok) throw new Error();
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${(data.name || 'playlist').replace(/[^a-zA-Z0-9_-]/g, '_')}.m3u8`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      showToast('Playlist exportée (.m3u8)');
    } catch {
      showToast("Erreur lors de l'export .m3u8");
    }
  });
  document.getElementById('btn-del-pl')?.addEventListener('click', () => {
    openConfirmModal(`Supprimer la playlist "${data.name}" ?`, async () => {
      await fetch(`/api/v1/playlists/${id}`, { method: 'DELETE' });
      panel.classList.add('hidden');
      refreshPlaylists();
    });
  });
}

async function openSmartPlaylistsView() {
  const lists: { key: string; name: string; description: string; track_count: number }[] =
    await fetch('/api/v1/smart-playlists').then(r => r.json()).catch(() => []);
  openPanel('Playlists intelligentes');
  if (!lists.length) {
    panelBody.innerHTML = '<div class="list-sub">Aucune playlist dynamique disponible.</div>';
    return;
  }
  lists.forEach(item => {
    const row = document.createElement('div');
    row.className = 'list-row';
    row.innerHTML = `
      <div class="list-meta">
        <div class="list-title">✨ ${escapeHtml(item.name)}</div>
        <div class="list-sub">${escapeHtml(item.description)} · ${item.track_count} titre(s)</div>
      </div>
    `;
    row.addEventListener('click', async () => {
      const data = await fetch(`/api/v1/smart-playlists/${encodeURIComponent(item.key)}`).then(r => r.json());
      openPanel(`✨ ${data.name || item.name}`);
      renderTrackList(data.tracks || []);
    });
    panelBody.appendChild(row);
  });
}

function formatListeningDuration(ms: number): string {
  const totalMin = Math.floor((ms || 0) / 60000);
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  return h > 0 ? `${h}h ${String(m).padStart(2, '0')}m` : `${m} min`;
}

async function openStatsView() {
  const s = await fetch('/api/v1/stats').then(r => r.json());
  openPanel('Statistiques');
  const totalTracks = Math.max(1, Number(s.tracks) || 1);
  const formatsHtml = (s.formats || []).map((f: { format: string; count: number }) => {
    const pct = Math.max(3, Math.round((f.count / totalTracks) * 100));
    return `
      <div class="format-bar-row">
        <span class="format-bar-label">${escapeHtml(f.format)}</span>
        <div class="format-bar-track"><div class="format-bar-fill" style="width:${pct}%"></div></div>
        <span class="list-sub">${f.count} (${pct}%)</span>
      </div>`;
  }).join('');

  panelBody.innerHTML = `
    <div class="stats-grid">
      <div class="stat-card"><div class="stat-val">${s.tracks}</div><div class="stat-lbl">TITRES</div></div>
      <div class="stat-card"><div class="stat-val">${s.albums}</div><div class="stat-lbl">ALBUMS</div></div>
      <div class="stat-card"><div class="stat-val">${s.artists}</div><div class="stat-lbl">ARTISTES</div></div>
      <div class="stat-card"><div class="stat-val">${s.genres}</div><div class="stat-lbl">GENRES</div></div>
      <div class="stat-card"><div class="stat-val">${s.total_plays}</div><div class="stat-lbl">ÉCOUTES</div></div>
      <div class="stat-card"><div class="stat-val">${formatListeningDuration(s.listening_ms)}</div><div class="stat-lbl">TEMPS D’ÉCOUTE</div></div>
      <div class="stat-card"><div class="stat-val">${s.hires_tracks || 0}</div><div class="stat-lbl">PISTES HI-RES</div></div>
    </div>
    ${formatsHtml ? `<div class="list-title" style="margin-top:16px">RÉPARTITION DES FORMATS</div>${formatsHtml}` : ''}
    <div id="stats-tops"></div>
  `;

  const topsBox = document.getElementById('stats-tops')!;
  if (Array.isArray(s.top_artists) && s.top_artists.length) {
    const h = document.createElement('div');
    h.className = 'list-title';
    h.style.marginTop = '16px';
    h.textContent = 'TOP ARTISTES';
    topsBox.appendChild(h);
    s.top_artists.forEach((ar: { id: number; name: string; plays: number }, idx: number) => {
      const row = document.createElement('div');
      row.className = 'list-row';
      row.innerHTML = `<div class="list-title">${idx + 1}. ${escapeHtml(ar.name)}</div><div class="list-sub">${ar.plays} écoute(s)</div>`;
      row.addEventListener('click', async () => {
        const albums: Album[] = await fetch(`/api/v1/artists/${ar.id}/albums`).then(r => r.json());
        showOrbitScene(ar.name, `${albums.length} album(s)`, albums.map(al => ({
          title: al.title, sub: al.genre, coverHash: al.cover_hash, onClick: () => openAlbumTracks(al.id),
        })));
      });
      topsBox.appendChild(row);
    });
  }

  if (Array.isArray(s.top_albums) && s.top_albums.length) {
    const h = document.createElement('div');
    h.className = 'list-title';
    h.style.marginTop = '16px';
    h.textContent = 'TOP ALBUMS';
    topsBox.appendChild(h);
    s.top_albums.forEach((al: { id: number; title: string; artist: string; plays: number }, idx: number) => {
      const row = document.createElement('div');
      row.className = 'list-row';
      row.innerHTML = `<div class="list-title">${idx + 1}. ${escapeHtml(al.title)}</div><div class="list-sub">${escapeHtml(al.artist)} · ${al.plays} écoute(s)</div>`;
      row.addEventListener('click', () => openAlbumTracks(al.id));
      topsBox.appendChild(row);
    });
  }
}

function openSettingsView() {
  openPanel('Paramètres');
  const curTheme = localStorage.getItem('galaxie-theme') || document.documentElement.getAttribute('data-theme') || 'bowiz';
  const curQ = localStorage.getItem('galaxie-quality') || 'original';
  panelBody.innerHTML = `
    <div class="list-title">THÈME VISUEL</div>
    <div class="settings-section-title">THÈME VISUEL</div>
<div class="theme-row">
      <button class="pill ${curTheme === 'bowiz' ? 'pill-dark' : 'pill-light'}" data-set-theme="bowiz">❖ BoWiz</button>
      <button class="pill ${curTheme === 'dark' ? 'pill-dark' : 'pill-light'}" data-set-theme="dark">☾ Sombre</button>
      <button class="pill ${curTheme === 'light' ? 'pill-dark' : 'pill-light'}" data-set-theme="light">☀ Clair</button>
    </div>

    <div class="list-title">QUALITÉ AUDIO (STREAMING)</div>
    <div class="settings-section-title">QUALITÉ AUDIO (STREAMING)</div>
<div class="theme-row">
      <button class="pill ${curQ === 'original' ? 'pill-dark' : 'pill-light'}" data-set-quality="original">Original (Direct Play)</button>
      <button class="pill ${curQ === '256' ? 'pill-dark' : 'pill-light'}" data-set-quality="256">Opus 256k</button>
      <button class="pill ${curQ === '128' ? 'pill-dark' : 'pill-light'}" data-set-quality="128">Mobile 128k</button>
    </div>

        <div class="list-title">FONDU ENCHAÎNÉ (CROSSFADE)</div>
    <div class="settings-section-title">LECTURE SANS BLANC (GAPLESS)</div>
    <div class="theme-row">
      <button class="pill ${gaplessEnabled ? 'pill-dark' : 'pill-light'}" data-gapless="1">Activé</button>
      <button class="pill ${!gaplessEnabled ? 'pill-dark' : 'pill-light'}" data-gapless="0">Désactivé</button>
    </div>
    <div class="settings-section-title">FONDU ENCHAÎNÉ (CROSSFADE)</div>
<div class="theme-row">
      <button class="pill ${(localStorage.getItem('galaxie-crossfade') || '0') === '0' ? 'pill-dark' : 'pill-light'}" data-set-crossfade="0">Désactivé</button>
      <button class="pill ${localStorage.getItem('galaxie-crossfade') === '2' ? 'pill-dark' : 'pill-light'}" data-set-crossfade="2">2s</button>
      <button class="pill ${localStorage.getItem('galaxie-crossfade') === '4' ? 'pill-dark' : 'pill-light'}" data-set-crossfade="4">4s</button>
      <button class="pill ${localStorage.getItem('galaxie-crossfade') === '6' ? 'pill-dark' : 'pill-light'}" data-set-crossfade="6">6s</button>
    </div>

    <div class="list-title">NORMALISATION AUDIO (REPLAYGAIN)</div>
    <div class="settings-section-title">NORMALISATION AUDIO (REPLAYGAIN)</div>
<div class="theme-row">
      <button class="pill ${rgMode === 'off' ? 'pill-dark' : 'pill-light'}" data-set-rg="off">Désactivé</button>
      <button class="pill ${rgMode === 'track' ? 'pill-dark' : 'pill-light'}" data-set-rg="track">Piste</button>
      <button class="pill ${rgMode === 'album' ? 'pill-dark' : 'pill-light'}" data-set-rg="album">Album</button>
    </div>
    ${rgMode !== 'off' ? `
    <div class="list-sub" style="margin-bottom:6px">Préampli ReplayGain : <strong>${rgPreampDb > 0 ? '+' : ''}${rgPreampDb} dB</strong></div>
    <div class="theme-row">
      ${[-6, -3, 0, 3, 6].map(v => `<button class="pill ${rgPreampDb === v ? 'pill-dark' : 'pill-light'}" data-set-rg-preamp="${v}">${v > 0 ? '+' + v : v} dB</button>`).join('')}
    </div>` : ''}

    <div class="list-title">MINUTEUR DE VEILLE (SLEEP TIMER)</div>
    <div class="settings-section-title">MINUTEUR DE VEILLE (SLEEP TIMER)</div>
<div class="theme-row">
      <button class="pill ${sleepMode === 'off' ? 'pill-dark' : 'pill-light'}" data-set-sleep="off">Désactivé</button>
      <button class="pill ${sleepMode === 'end-of-track' ? 'pill-dark' : 'pill-light'}" data-set-sleep="end-of-track">Fin du titre</button>
      <button class="pill pill-light" data-set-sleep="15">15 min</button>
      <button class="pill pill-light" data-set-sleep="30">30 min</button>
      <button class="pill pill-light" data-set-sleep="45">45 min</button>
      <button class="pill pill-light" data-set-sleep="60">60 min</button>
    </div>

    <div class="list-title">QUALITÉ HORS-LIGNE (TÉLÉCHARGEMENT)</div>
    <div class="settings-section-title">QUALITÉ HORS-LIGNE (TÉLÉCHARGEMENT)</div>
<div class="theme-row">
      <button class="pill ${getOfflineQuality() === 'original' ? 'pill-dark' : 'pill-light'}" data-set-off-q="original">Original (Lossless)</button>
      <button class="pill ${getOfflineQuality() === '256' ? 'pill-dark' : 'pill-light'}" data-set-off-q="256">Opus 256k</button>
      <button class="pill ${getOfflineQuality() === '128' ? 'pill-dark' : 'pill-light'}" data-set-off-q="128">Opus 128k (Compact)</button>
    </div>

    <div class="list-title">STOCKAGE HORS-LIGNE</div>
    <div class="settings-section-title">STOCKAGE HORS-LIGNE</div>
<div class="theme-row">
      <button id="btn-view-offline" class="pill pill-light">⬇ TITRES EN CACHE (${Object.keys(getOfflineTracksMap()).length})</button>
      <button id="btn-clear-offline" class="pill pill-light">✕ VIDER LE CACHE AUDIO</button>
      ${getSyncQueue().length ? `<button id="btn-flush-sync" class="pill pill-dark">↻ SYNCHRONISER (${getSyncQueue().length})</button>` : ''}
    </div>
    <div id="offline-storage-info" class="list-sub"></div>

    <div class="list-title">BIBLIOTHÈQUE</div>
    <div class="settings-section-title">BIBLIOTHÈQUE</div>
<div class="theme-row">
      <button id="btn-scan-inc" class="pill pill-dark">⚡ SCAN RAPIDE (INCRÉMENTAL)</button>
      <button id="btn-scan-full" class="pill pill-light">↻ SCAN COMPLET</button>
      <button id="btn-cleanup-orphans" class="pill pill-light">🧹 NETTOYER ORPHELINS</button>
    </div>
    <div id="scan-result" class="list-sub"></div>
    <div id="scrobble-settings-section"></div>
    <div id="user-sessions-section"></div>
    <div id="admin-users-section"></div>
  `;

  panelBody.querySelectorAll('[data-set-theme]').forEach(btn => {
    btn.addEventListener('click', () => { applyTheme((btn as HTMLElement).dataset.setTheme!); openSettingsView(); });
  });

    panelBody.querySelectorAll('[data-set-crossfade]').forEach(btn => {
    btn.addEventListener('click', () => {
      const v = (btn as HTMLElement).dataset.setCrossfade || '0';
      localStorage.setItem('galaxie-crossfade', v);
      crossfadeSec = Number(v);
      scheduleCrossfade();
      openSettingsView();
    });
  });

  panelBody.querySelectorAll('[data-set-quality]').forEach(btn => {
    btn.addEventListener('click', () => {
      const q = (btn as HTMLElement).dataset.setQuality!;
      localStorage.setItem('galaxie-quality', q);
      openSettingsView();
    });
  });

  panelBody.querySelectorAll('[data-set-rg]').forEach(btn => {
    btn.addEventListener('click', () => {
      const m = (btn as HTMLElement).dataset.setRg as ReplayGainMode;
      rgMode = m || 'off';
      localStorage.setItem('galaxie-rg-mode', rgMode);
      activeDeck.volume = computeTargetVolume(queue[queueIdx]);
      openSettingsView();
    });
  });

  panelBody.querySelectorAll('[data-set-rg-preamp]').forEach(btn => {
    btn.addEventListener('click', () => {
      rgPreampDb = Number((btn as HTMLElement).dataset.setRgPreamp || '0');
      localStorage.setItem('galaxie-rg-preamp', String(rgPreampDb));
      activeDeck.volume = computeTargetVolume(queue[queueIdx]);
      openSettingsView();
    });
  });

  panelBody.querySelectorAll('[data-set-sleep]').forEach(btn => {
    btn.addEventListener('click', () => {
      const val = (btn as HTMLElement).dataset.setSleep || 'off';
      if (val === 'off' || val === 'end-of-track') setSleepTimer(val);
      else setSleepTimer(Number(val));
      openSettingsView();
    });
  });

  const offlineInfo = document.getElementById('offline-storage-info');
  if (offlineInfo) {
    const pendingCount = getSyncQueue().length;
    const syncSuffix = pendingCount ? ` · ${pendingCount} action(s) en attente de synchro` : ' · synchro à jour';
    const baseCount = Object.keys(getOfflineTracksMap()).length;
    offlineInfo.textContent = `${baseCount} piste(s) hors-ligne${syncSuffix}`;
    if (navigator.storage?.estimate) {
      navigator.storage.estimate().then(est => {
        const mb = est.usage ? (est.usage / (1024 * 1024)).toFixed(1) : '0';
        offlineInfo.textContent = `${baseCount} piste(s) hors-ligne · ~${mb} Mo sur l'appareil${syncSuffix}`;
      }).catch(() => {});
    }
  }

  document.getElementById('btn-view-offline')?.addEventListener('click', () => {
    const cachedList = Object.values(getOfflineTracksMap());
    openPanel(`Hors-ligne (${cachedList.length})`);
    renderTrackList(cachedList);
  });

  document.getElementById('btn-clear-offline')?.addEventListener('click', async () => {
    const ids = Object.keys(getOfflineTracksMap()).map(Number);
    await removeTracksOffline(ids);
    openSettingsView();
  });

  panelBody.querySelectorAll('[data-set-off-q]').forEach(btn => {
    btn.addEventListener('click', () => {
      localStorage.setItem(OFFLINE_QUALITY_KEY, (btn as HTMLElement).dataset.setOffQ || 'original');
      openSettingsView();
    });
  });

  document.getElementById('btn-flush-sync')?.addEventListener('click', async () => {
    await flushSyncQueue(true);
    openSettingsView();
  });

  const out = document.getElementById('scan-result')!;
  let scanEs: EventSource | null = null;
  const renderScanStatus = (s: any) => {
    if (!s) return;
    out.textContent = s.running
      ? `Scan (${s.mode}) en cours... ${s.scanned} analysés · ${s.indexed} mis à jour · ${s.skipped} inchangés`
      : `Dernier scan (${s.mode || 'init'}) : ${s.scanned} analysés · ${s.indexed} indexés · ${s.skipped} inchangés · ${s.removed} supprimés`;
  };
  const pollStatus = () => {
    if (scanEs) return;
    if (typeof EventSource !== 'undefined') {
      scanEs = new EventSource('/api/v1/admin/scan/events');
      scanEs.onmessage = (ev) => {
        if (!document.body.contains(out)) {
          scanEs?.close();
          scanEs = null;
          return;
        }
        try { renderScanStatus(JSON.parse(ev.data)); } catch {}
      };
      scanEs.onerror = () => {
        scanEs?.close();
        scanEs = null;
      };
    } else {
      fetch('/api/v1/admin/scan/status').then(r => r.json()).then(renderScanStatus).catch(() => {});
    }
  };

  document.getElementById('btn-scan-inc')!.addEventListener('click', async () => {
    await fetch('/api/v1/admin/scan', { method: 'POST' });
    pollStatus();
  });
  document.getElementById('btn-scan-full')!.addEventListener('click', async () => {
    await fetch('/api/v1/admin/scan?full=1', { method: 'POST' });
    pollStatus();
  });
  document.getElementById('btn-cleanup-orphans')?.addEventListener('click', async () => {
    const res = await fetch('/api/v1/admin/cleanup-orphans', { method: 'POST' });
    if (res.ok) {
      const r = await res.json();
      showToast(`🧹 ${r.removed_albums} album(s) et ${r.removed_artists} artiste(s) orphelin(s) nettoyé(s)`);
      if (mode === 'globe') showGlobe();
    }
  });
  pollStatus();
  renderScrobbleSettings();
  renderUserSessions();
  renderAdminUsers();

  const sharesSec = document.createElement('div');
  sharesSec.style.marginTop = '20px';
  sharesSec.innerHTML = `
    <div class="settings-section-title">LIENS DE PARTAGE ACTIFS</div>
    <div id="settings-shares-list"></div>
  `;
  panelBody.appendChild(sharesSec);
  loadSettingsShares();
}

async function refreshPlaylists() {
  playlistsCache = await fetch('/api/v1/playlists').then(r => r.json()).catch(() => []);
  const box = document.getElementById('drawer-playlists-list')!;
  box.innerHTML = '';
  playlistsCache.forEach(p => {
    const b = document.createElement('button');
    b.className = 'nav-item';
    b.textContent = `  • ${p.name} (${p.track_count})`;
    b.addEventListener('click', () => openPlaylistTracks(p.id));
    box.appendChild(b);
  });
}

// --- Lecteur Audio (Double-Platine Gapless A/B + ReplayGain) ---
function updateNowPlayingUI(t: Track) {
  nowPlayingTitle.textContent = t.title;
  const specs = formatAudioSpecs(t);
  nowPlayingArtist.innerHTML = `${escapeHtml(t.artist)} — ${escapeHtml(t.album)}${specs ? ` <span class="audio-specs">· ${specs}</span>` : ''}${formatSleepBadge()}`;
  playerCover.src = t.cover_hash ? mediaUrl(`/api/v1/covers/${t.cover_hash}`) : fallbackDataUrl(t.album, t.artist);
  syncPlayerFavUI(t.is_favorite);
  statusLabel.classList.add('hidden');
  playerBar.classList.remove('hidden');
}

function playQueue(tracks: Track[], index: number) {
  queue = tracks;
  queueIdx = index;
  const t = queue[queueIdx];
  if (!t) return;

  standbyDeck.pause();
  standbyDeck.removeAttribute('src');
  preloadedTrackId = -1;
  gaplessSwapped = false;

  seekOffset = 0;
  activeDeck.src = buildStreamUrl(t, 0);
  const targetVol = computeTargetVolume(t);
  activeDeck.volume = targetVol;
  activeDeck.play().then(() => {
    if (crossfadeSec > 0) {
      activeDeck.volume = 0.02;
      let step = 0;
      const steps = Math.max(4, Math.round((crossfadeSec * 1000) / 80));
      const iv = window.setInterval(() => {
        step++;
        activeDeck.volume = Math.min(targetVol, targetVol * (step / steps));
        if (step >= steps) window.clearInterval(iv);
      }, 80);
    }
  }).catch(() => {});
  scheduleCrossfade();
  recordTrackPlay(t.id);

  pendingResumePos = 0;
  updateNowPlayingUI(t);
  refreshTimeReadout();
  updateMediaSession();
  refreshLyricsIfOpen();
  savePlaybackState(true);
}

async function togglePlayPause() {
  if (!activeDeck.src) {
    const restored = queue[queueIdx];
    if (restored) {
      const resumeAt = pendingResumePos;
      pendingResumePos = 0;
      if (resumeAt > 0 && isCurrentTrackTranscoded()) {
        seekOffset = resumeAt;
        activeDeck.src = buildStreamUrl(restored, resumeAt);
      } else {
        seekOffset = 0;
        activeDeck.src = buildStreamUrl(restored, 0);
        if (resumeAt > 0) {
          activeDeck.addEventListener('loadedmetadata', () => {
            if (activeDeck.duration && resumeAt < activeDeck.duration - 1) {
              activeDeck.currentTime = resumeAt;
            }
          }, { once: true });
        }
      }
      activeDeck.volume = computeTargetVolume(restored);
      activeDeck.play().catch(() => {});
      scheduleCrossfade();
      return;
    }
    const tracks: Track[] = await fetch('/api/v1/tracks/random').then(r => r.json()).catch(() => []);
    if (tracks.length) playQueue(tracks, 0);
    return;
  }
  if (activeDeck.paused) activeDeck.play().catch(() => {});
  else activeDeck.pause();
}

let lastMediaPosSync = 0;

function bindDeckEvents(deck: HTMLAudioElement) {
  deck.addEventListener('play', () => {
    if (deck !== activeDeck) return;
    btnPlay.textContent = 'PAUSE ❚❚';
    btnPlayerPlay.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" stroke="none"><rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/></svg>';
    playerDisc.classList.add('spinning');
    if (hasActiveEq() || audioCtx) ensureAudioGraph();
    updateMediaSession();
    if ('mediaSession' in navigator) navigator.mediaSession.playbackState = 'playing';
  });

  deck.addEventListener('pause', () => {
    if (deck !== activeDeck) return;
    btnPlay.textContent = 'ÉCOUTER ▶';
    btnPlayerPlay.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" stroke="none"><polygon points="6 4 20 12 6 20 6 4"/></svg>';
    playerDisc.classList.remove('spinning');
    if ('mediaSession' in navigator) navigator.mediaSession.playbackState = 'paused';
    savePlaybackState(true);
  });

  deck.addEventListener('timeupdate', () => {
    if (deck !== activeDeck) return;
    const dur = getEffectiveDuration();
    const cur = getEffectiveTime();
    if (dur > 0) {
      playerSeek.value = String(Math.min(100, (cur / dur) * 100));
    }
    refreshTimeReadout();
    syncActiveLyric();
    savePlaybackState(false);

    const nowMs = Date.now();
    if (nowMs - lastMediaPosSync > 1000 && 'mediaSession' in navigator && 'setPositionState' in navigator.mediaSession && dur > 0) {
      lastMediaPosSync = nowMs;
      try {
        navigator.mediaSession.setPositionState({
          duration: dur,
          playbackRate: activeDeck.playbackRate || 1,
          position: Math.max(0, Math.min(cur, dur)),
        });
      } catch {
        // Ignorer une position transitoire
      }
    }
  });

  deck.addEventListener('loadedmetadata', () => {
    if (deck !== activeDeck) return;
    updateMediaSession();
    const dur = getEffectiveDuration();
    if ('mediaSession' in navigator && 'setPositionState' in navigator.mediaSession && dur > 0) {
      try {
        navigator.mediaSession.setPositionState({
          duration: dur,
          playbackRate: activeDeck.playbackRate || 1,
          position: Math.max(0, Math.min(getEffectiveTime(), dur)),
        });
      } catch {}
    }
  });

  deck.addEventListener('ended', () => {
    if (deck !== activeDeck) return;
    if (sleepMode === 'end-of-track') {
      triggerSleepStop();
      return;
    }
    if (!queue.length) return;
    if (repeatMode === 'one') {
      seekOffset = 0;
      activeDeck.currentTime = 0;
      activeDeck.play().catch(() => {});
      return;
    }
    const nextIdx = getNextQueueIndex();
    if (nextIdx >= 0 && queue[nextIdx]) {
      if (preloadedTrackId === queue[nextIdx].id && standbyDeck.src) {
        commitStandbyTransition(nextIdx, computeTargetVolume(queue[nextIdx]));
        gaplessSwapped = false;
      } else {
        playQueue(queue, nextIdx);
      }
    }
  });
}

bindDeckEvents(deckA);
bindDeckEvents(deckB);

playerSeek.addEventListener('input', () => {
  const dur = getEffectiveDuration();
  if (dur > 0) {
    seekTo((Number(playerSeek.value) / 100) * dur);
  }
});

document.getElementById('btn-prev')!.addEventListener('click', () => {
  if (getEffectiveTime() > 3) {
    seekTo(0);
    return;
  }
  if (queueIdx > 0) playQueue(queue, queueIdx - 1);
});
document.getElementById('btn-next')!.addEventListener('click', () => {
  const nextIdx = getNextQueueIndex();
  if (nextIdx >= 0) playQueue(queue, nextIdx);
});
btnPlay.addEventListener('click', togglePlayPause);
btnPlayerPlay.addEventListener('click', togglePlayPause);
btnPlayerFav.addEventListener('click', () => {
  const current = queue[queueIdx];
  if (current) toggleFavorite(current);
});

// --- Événements Menu & Drawer ---
btnMenu.addEventListener('click', () => drawer.classList.toggle('hidden'));
btnHome.addEventListener('click', showGlobe);
document.getElementById('btn-close-drawer')!.addEventListener('click', () => drawer.classList.add('hidden'));
document.getElementById('btn-close-panel')!.addEventListener('click', () => panel.classList.add('hidden'));

document.getElementById('btn-new-playlist')!.addEventListener('click', () => {
  openCreatePlaylistModal();
});

document.getElementById('btn-import-playlist')?.addEventListener('click', () => {
  openImportPlaylistModal();
});

function openImportPlaylistModal() {
  modalTitle.textContent = 'IMPORTER UNE PLAYLIST (.M3U8)';
  modalBody.innerHTML = `
    <label class="list-sub">Nom (optionnel, détecté depuis #PLAYLIST sinon)</label>
    <input id="m-imp-name" class="search-input" type="text" placeholder="Ex : Roadtrip Bretagne" />
    <label class="list-sub">Fichier .m3u / .m3u8</label>
    <input id="m-imp-file" type="file" accept=".m3u,.m3u8,audio/x-mpegurl,text/plain" class="list-sub" />
    <div id="m-imp-err" class="auth-error"></div>
  `;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">IMPORTER</button>
  `;
  modalOverlay.classList.remove('hidden');

  const nameIn = document.getElementById('m-imp-name') as HTMLInputElement;
  const fileIn = document.getElementById('m-imp-file') as HTMLInputElement;
  const errEl = document.getElementById('m-imp-err')!;

  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    errEl.textContent = '';
    const file = fileIn.files?.[0];
    if (!file) {
      errEl.textContent = 'Sélectionne un fichier .m3u ou .m3u8.';
      return;
    }
    const content = await file.text();
    const fallbackName = file.name.replace(/\.(m3u8?|txt)$/i, '');
    const res = await fetch('/api/v1/playlists/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: nameIn.value.trim() || fallbackName, content }),
    });
    if (!res.ok) {
      errEl.textContent = await res.text();
      return;
    }
    const data = await res.json();
    closeModal();
    await refreshPlaylists();
    showToast(`Playlist « ${data.name} » : ${data.matched}/${data.total} titre(s) reconnus`);
    if (data.id) openPlaylistTracks(data.id);
  });
}

drawer.querySelectorAll('[data-nav]').forEach(btn => {
  btn.addEventListener('click', async () => {
    const nav = (btn as HTMLElement).dataset.nav;
    if (nav === 'albums') showGlobe();
    else if (nav === 'all-songs') { openPanel('Tous les titres'); renderTrackList(await fetch('/api/v1/tracks').then(r => r.json())); }
    else if (nav === 'artists') openArtistsView();
    else if (nav === 'genres') openGenresView();
    else if (nav === 'years') openYearsView();
    else if (nav === 'playlists-orbit') openPlaylistsOrbit();
    else if (nav === 'smart-playlists') openSmartPlaylistsView();
    else if (nav === 'favorites') { openPanel('Favoris'); renderTrackList(await fetch('/api/v1/favorites').then(r => r.json())); }
    else if (nav === 'recent') { openPanel('Écoutés récemment'); renderTrackList(await fetch('/api/v1/recent').then(r => r.json())); }
    else if (nav === 'offline') {
      const cachedList = Object.values(getOfflineTracksMap());
      openPanel(`Hors-ligne (${cachedList.length})`);
      renderTrackList(cachedList);
    }
    else if (nav === 'stats') openStatsView();
    else if (nav === 'settings') openSettingsView();
  });
});

// --- Raycasting 3D ---
const raycaster = new THREE.Raycaster();
const pointer = new THREE.Vector2();
let downPos = { x: 0, y: 0 };

renderer.domElement.addEventListener('pointerdown', e => { downPos = { x: e.clientX, y: e.clientY }; });
renderer.domElement.addEventListener('pointerup', e => {
  if (Math.hypot(e.clientX - downPos.x, e.clientY - downPos.y) > 6) return;
  pointer.x = (e.clientX / window.innerWidth) * 2 - 1;
  pointer.y = -(e.clientY / window.innerHeight) * 2 + 1;
  raycaster.setFromCamera(pointer, camera);

  if (mode === 'globe') {
    const hits = raycaster.intersectObjects(globeSprites.map(s => s.sprite));
    if (hits.length > 0) openAlbumTracks(hits[0].object.userData.album.id);
  } else {
    const hits = raycaster.intersectObjects(orbitNodes.map(n => n.obj));
    if (hits.length > 0) {
      const node = orbitNodes.find(n => n.obj === hits[0].object);
      node?.onClick();
    }
  }
});

window.addEventListener('resize', () => {
  camera.aspect = window.innerWidth / window.innerHeight;
  camera.updateProjectionMatrix();
  renderer.setSize(window.innerWidth, window.innerHeight);
});

function animate() {
  requestAnimationFrame(animate);
  if (mode === 'globe') {
    // Le globe s'arrête de tourner pendant la lecture
    if (activeDeck.paused) {
      globeGroup.rotation.y += 0.0015;
    }
  } else {
    orbitNodes.forEach(n => {
      n.angle += n.speed;
      n.obj.position.set(
        Math.cos(n.angle) * n.radius,
        Math.sin(n.angle) * n.radius * Math.sin(Math.PI / 2.6 - Math.PI / 2),
        Math.sin(n.angle) * n.radius * Math.cos(Math.PI / 2.6 - Math.PI / 2)
      );
    });
  }
  controls.update();
  renderer.render(scene, camera);
}

bootAuth();
animate();

// --- PWA : Service Worker & Invitation d'installation ---
if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    (isNativeApp() ? navigator.serviceWorker.getRegistrations().then(rs => rs.forEach(r => r.unregister())) : navigator.serviceWorker.register('/sw.js')).catch(() => {});
  });
}

let deferredPrompt: any = null;
const btnInstallPwa = document.getElementById('btn-install-pwa');
window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault();
  deferredPrompt = e;
  btnInstallPwa?.classList.remove('hidden');
});
btnInstallPwa?.addEventListener('click', async () => {
  if (!deferredPrompt) return;
  deferredPrompt.prompt();
  await deferredPrompt.userChoice;
  deferredPrompt = null;
  btnInstallPwa.classList.add('hidden');
});

// --- Media Session API (Écran verrouillé, Android Auto, Bluetooth, Casque) ---
function updateMediaSession() {
  if (!('mediaSession' in navigator)) return;
  const t = queue[queueIdx];
  if (!t) return;

  const artworkUrl = t.cover_hash
    ? mediaUrl(`/api/v1/covers/${t.cover_hash}`)
    : mediaUrl('/icon-512.png');
  const imgType = t.cover_hash ? 'image/jpeg' : 'image/png';

  navigator.mediaSession.metadata = new MediaMetadata({
    title: t.title,
    artist: t.artist,
    album: t.album,
    artwork: [
      { src: artworkUrl, sizes: '96x96', type: imgType },
      { src: artworkUrl, sizes: '256x256', type: imgType },
      { src: artworkUrl, sizes: '512x512', type: imgType },
    ],
  });
}

if ('mediaSession' in navigator) {
  navigator.mediaSession.setActionHandler('play', () => activeDeck.play().catch(() => {}));
  navigator.mediaSession.setActionHandler('pause', () => activeDeck.pause());
  navigator.mediaSession.setActionHandler('stop', () => {
    activeDeck.pause();
    seekTo(0);
  });
  navigator.mediaSession.setActionHandler('previoustrack', () => {
    if (getEffectiveTime() > 3) seekTo(0);
    else if (queueIdx > 0) playQueue(queue, queueIdx - 1);
  });
  navigator.mediaSession.setActionHandler('nexttrack', () => {
    const nextIdx = getNextQueueIndex();
    if (nextIdx >= 0) playQueue(queue, nextIdx);
  });
  navigator.mediaSession.setActionHandler('seekto', (details) => {
    if (details.seekTime != null) seekTo(details.seekTime);
  });
  navigator.mediaSession.setActionHandler('seekbackward', (details) => {
    seekTo(getEffectiveTime() - (details.seekOffset || 10));
  });
  navigator.mediaSession.setActionHandler('seekforward', (details) => {
    seekTo(getEffectiveTime() + (details.seekOffset || 10));
  });
}

// --- Phase 2 : Recherche, Shuffle, Repeat, Volume, Queue & Raccourcis ---
let shuffleMode = false;
let repeatMode: 'off' | 'all' | 'one' = 'off';

const btnShuffle = document.getElementById('btn-shuffle')!;
const btnRepeat = document.getElementById('btn-repeat')!;
const btnQueue = document.getElementById('btn-queue')!;
const btnSearchOpen = document.getElementById('btn-search-open')!;
const playerVolume = document.getElementById('player-volume') as HTMLInputElement;

// Volume persisté (avec prise en compte ReplayGain)
const savedVol = localStorage.getItem('galaxie-volume');
if (savedVol !== null) {
  playerVolume.value = savedVol;
  activeDeck.volume = computeTargetVolume(queue[queueIdx]);
}
playerVolume.addEventListener('input', () => {
  localStorage.setItem('galaxie-volume', playerVolume.value);
  activeDeck.volume = computeTargetVolume(queue[queueIdx]);
});

btnShuffle.addEventListener('click', () => {
  shuffleMode = !shuffleMode;
  btnShuffle.classList.toggle('active', shuffleMode);
});

btnRepeat.addEventListener('click', () => {
  repeatMode = repeatMode === 'off' ? 'all' : repeatMode === 'all' ? 'one' : 'off';
  btnRepeat.innerHTML = repeatMode === 'one' ? '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/><path d="M11 10h1v4"/></svg>' : '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/></svg>';
  btnRepeat.classList.toggle('active', repeatMode !== 'off');
});

// File d'attente interactive (Lire ensuite, réordonner, supprimer, mélanger)
function enqueueTracks(tracks: Track[], where: 'next' | 'end') {
  if (!tracks.length) return;
  if (!queue.length) {
    playQueue([...tracks], 0);
    showToast(`Lecture lancée (${tracks.length} titre${tracks.length > 1 ? 's' : ''})`);
    return;
  }
  const copy = [...queue];
  if (where === 'next') {
    const pos = Math.max(0, queueIdx + 1);
    copy.splice(pos, 0, ...tracks);
    queue = copy;
    preloadedTrackId = -1;
    showToast(tracks.length === 1 ? `« ${tracks[0].title} » lu ensuite` : `${tracks.length} titres ajoutés à la suite`);
  } else {
    copy.push(...tracks);
    queue = copy;
    showToast(tracks.length === 1 ? `« ${tracks[0].title} » ajouté à la file` : `${tracks.length} titres ajoutés à la file`);
  }
  savePlaybackState(true);
}

function openQueueView() {
  openPanel(`File d'attente (${queue.length})`);
  const header = document.createElement('div');
  header.className = 'theme-row';
  header.style.margin = '0 0 10px';
  header.innerHTML = `
    <button id="btn-q-shuffle" class="pill pill-light">🔀 MÉLANGER LA SUITE</button>
    <button id="btn-q-clear" class="pill pill-light">✕ VIDER</button>
    <button id="btn-q-sleep" class="pill ${sleepMode !== 'off' ? 'pill-dark' : 'pill-light'}">☾ VEILLE</button>
  `;
  panelBody.appendChild(header);

  header.querySelector('#btn-q-shuffle')?.addEventListener('click', () => {
    if (queue.length - queueIdx <= 2) return;
    const head = queue.slice(0, queueIdx + 1);
    const tail = queue.slice(queueIdx + 1);
    for (let i = tail.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [tail[i], tail[j]] = [tail[j], tail[i]];
    }
    queue = [...head, ...tail];
    preloadedTrackId = -1;
    savePlaybackState(true);
    openQueueView();
  });

  header.querySelector('#btn-q-clear')?.addEventListener('click', () => {
    if (queueIdx >= 0 && queue[queueIdx]) {
      queue = [queue[queueIdx]];
      queueIdx = 0;
    } else {
      queue = [];
      queueIdx = -1;
    }
    preloadedTrackId = -1;
    savePlaybackState(true);
    openQueueView();
  });

  header.querySelector('#btn-q-sleep')?.addEventListener('click', () => {
    if (sleepMode === 'off') setSleepTimer(30);
    else if (sleepMode === 'countdown') setSleepTimer('end-of-track');
    else setSleepTimer('off');
    openQueueView();
  });

  if (!queue.length) {
    const empty = document.createElement('div');
    empty.className = 'list-sub';
    empty.textContent = "La file d'attente est vide.";
    panelBody.appendChild(empty);
    return;
  }

  queue.forEach((t, idx) => {
    const row = document.createElement('div');
    row.className = `list-row ${idx === queueIdx ? 'queue-current' : ''}`;
    const dur = t.duration_ms ? `${Math.floor(t.duration_ms / 60000)}:${String(Math.floor((t.duration_ms % 60000) / 1000)).padStart(2, '0')}` : '';
    const prefix = idx === queueIdx ? '▶ ' : `${idx + 1}. `;
    row.innerHTML = `
      <div class="list-meta">
        <div class="list-title">${prefix}${escapeHtml(t.title)}</div>
        <div class="list-sub">${escapeHtml(t.artist)} — ${escapeHtml(t.album)} ${dur ? '· ' + dur : ''}</div>
      </div>
      <div class="queue-actions">
        ${idx > 0 ? '<button class="icon-btn btn-q-up" title="Monter">↑</button>' : ''}
        ${idx < queue.length - 1 ? '<button class="icon-btn btn-q-down" title="Descendre">↓</button>' : ''}
        <button class="icon-btn btn-q-rm" title="Retirer de la file">✕</button>
      </div>
    `;
    row.querySelector('.list-meta')!.addEventListener('click', () => {
      playQueue(queue, idx);
      openQueueView();
    });
    row.querySelector('.btn-q-up')?.addEventListener('click', (e) => {
      e.stopPropagation();
      const copy = [...queue];
      [copy[idx - 1], copy[idx]] = [copy[idx], copy[idx - 1]];
      if (queueIdx === idx) queueIdx = idx - 1;
      else if (queueIdx === idx - 1) queueIdx = idx;
      queue = copy;
      preloadedTrackId = -1;
      savePlaybackState(true);
      openQueueView();
    });
    row.querySelector('.btn-q-down')?.addEventListener('click', (e) => {
      e.stopPropagation();
      const copy = [...queue];
      [copy[idx + 1], copy[idx]] = [copy[idx], copy[idx + 1]];
      if (queueIdx === idx) queueIdx = idx + 1;
      else if (queueIdx === idx + 1) queueIdx = idx;
      queue = copy;
      preloadedTrackId = -1;
      savePlaybackState(true);
      openQueueView();
    });
    row.querySelector('.btn-q-rm')?.addEventListener('click', (e) => {
      e.stopPropagation();
      const copy = [...queue];
      copy.splice(idx, 1);
      if (!copy.length) {
        queue = [];
        queueIdx = -1;
        activeDeck.pause();
      } else if (idx < queueIdx) {
        queue = copy;
        queueIdx--;
      } else if (idx === queueIdx) {
        queue = copy;
        queueIdx = Math.min(queueIdx, queue.length - 1);
        playQueue(queue, queueIdx);
      } else {
        queue = copy;
      }
      preloadedTrackId = -1;
      savePlaybackState(true);
      openQueueView();
    });
    panelBody.appendChild(row);
  });
}

btnQueue.addEventListener('click', openQueueView);

// Recherche instantanée
function openSearchView() {
  openPanel('Rechercher');
  panelBody.innerHTML = `
    <input id="search-input" class="search-input" type="search" placeholder="Artiste, album ou titre..." autofocus />
    <div id="search-filters" class="filter-pills">
      <button class="pill pill-dark" data-sfilter="all">Tout</button>
      <button class="pill pill-light" data-sfilter="hires">Hi-Res</button>
      <button class="pill pill-light" data-sfilter="flac">FLAC</button>
      <button class="pill pill-light" data-sfilter="opus">OPUS</button>
      <button class="pill pill-light" data-sfilter="mp3">MP3</button>
    </div>
    <div id="search-results"></div>
  `;
  const input = document.getElementById('search-input') as HTMLInputElement;
  const results = document.getElementById('search-results')!;
  let activeFilter = 'all';
  let lastData: { albums?: Album[]; tracks?: Track[] } = {};
  let timer: number | undefined;

  const renderFiltered = () => {
    results.innerHTML = '';
    const rawTracks: Track[] = lastData.tracks || [];
    const filteredTracks = rawTracks.filter(t => {
      if (activeFilter === 'all') return true;
      if (activeFilter === 'hires') return Boolean((t.bit_depth && t.bit_depth >= 24) || (t.sample_rate && t.sample_rate > 48000));
      return (t.format || '').toLowerCase() === activeFilter;
    });

    if (activeFilter === 'all' && lastData.albums?.length) {
      results.innerHTML += '<div class="search-section">ALBUMS</div>';
      lastData.albums.forEach((al: Album) => {
        const row = document.createElement('div');
        row.className = 'list-row';
        row.innerHTML = `<div class="list-title">${escapeHtml(al.title)}</div><div class="list-sub">${escapeHtml(al.artist)}${al.year ? ' · ' + al.year : ''}</div>`;
        row.addEventListener('click', () => openAlbumTracks(al.id));
        results.appendChild(row);
      });
    }

    if (filteredTracks.length) {
      results.innerHTML += `<div class="search-section">TITRES (${filteredTracks.length})</div>`;
      filteredTracks.forEach((t: Track, idx: number) => {
        const row = document.createElement('div');
        row.className = 'list-row';
        row.innerHTML = `<div class="list-meta"><div class="list-title">${escapeHtml(t.title)}</div><div class="list-sub">${escapeHtml(t.artist)} — ${escapeHtml(t.album)} · ${(t.format || '').toUpperCase()}</div></div>`;
        row.addEventListener('click', () => playQueue(filteredTracks, idx));
        results.appendChild(row);
      });
    }

    if (!(activeFilter === 'all' && lastData.albums?.length) && !filteredTracks.length) {
      results.innerHTML = '<div class="list-sub">Aucun résultat pour ce filtre.</div>';
    }
  };

  panelBody.querySelectorAll('[data-sfilter]').forEach(btn => {
    btn.addEventListener('click', () => {
      activeFilter = (btn as HTMLElement).dataset.sfilter || 'all';
      panelBody.querySelectorAll('[data-sfilter]').forEach(b => {
        const isSel = (b as HTMLElement).dataset.sfilter === activeFilter;
        b.classList.toggle('pill-dark', isSel);
        b.classList.toggle('pill-light', !isSel);
      });
      renderFiltered();
    });
  });

  input.addEventListener('input', () => {
    clearTimeout(timer);
    timer = window.setTimeout(async () => {
      const q = input.value.trim();
      if (!q) { lastData = {}; results.innerHTML = ''; return; }
      lastData = await fetch(`/api/v1/search?q=${encodeURIComponent(q)}`).then(r => r.json());
      renderFiltered();
    }, 180);
  });
  setTimeout(() => input.focus(), 50);
}

btnSearchOpen.addEventListener('click', openSearchView);
drawer.querySelector('[data-nav="search"]')?.addEventListener('click', openSearchView);

// Raccourcis clavier
window.addEventListener('keydown', (e) => {
  const tag = (e.target as HTMLElement)?.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA') return;

  if (e.key === '/' || ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k')) {
    e.preventDefault();
    openSearchView();
  } else if (e.code === 'Space') {
    e.preventDefault();
    togglePlayPause();
  } else if (e.key === 'ArrowRight') {
    if (e.shiftKey && queueIdx + 1 < queue.length) playQueue(queue, queueIdx + 1);
    else if (activeDeck.duration) activeDeck.currentTime = Math.min(activeDeck.duration, activeDeck.currentTime + 10);
  } else if (e.key === 'ArrowLeft') {
    if (e.shiftKey && queueIdx > 0) playQueue(queue, queueIdx - 1);
    else seekTo(getEffectiveTime() - 10);
  }
});

// --- Phase 4 : Authentification & Gestion des utilisateurs ---
interface AuthUser { id: number; username: string; role: string; }
let currentUser: AuthUser | null = null;
let authSetupMode = false;

const authOverlay = document.getElementById('auth-overlay')!;
const authForm = document.getElementById('auth-form') as HTMLFormElement;
const authTitle = document.getElementById('auth-title')!;
const authSubtitle = document.getElementById('auth-subtitle')!;
const authUserInput = document.getElementById('auth-user') as HTMLInputElement;
const authPassInput = document.getElementById('auth-pass') as HTMLInputElement;
const authError = document.getElementById('auth-error')!;
const authSubmit = document.getElementById('auth-submit')!;
const btnLogout = document.getElementById('btn-logout')!;

function showNativeServerPrompt(errMsg = '') {
  const srvInput = document.getElementById('auth-server') as HTMLInputElement | null;
  if (srvInput) {
    srvInput.classList.remove('hidden');
    srvInput.value = getServerUrl();
  }
  authSetupMode = false;
  authTitle.textContent = 'Galaxie';
  authSubtitle.textContent = 'Renseigne ton serveur Galaxie et connecte-toi';
  authSubmit.textContent = 'SE CONNECTER';
  authError.textContent = errMsg;
  authOverlay.classList.remove('hidden');
  (srvInput || authUserInput).focus();
}

async function bootAuth() {
  await Promise.resolve();
  if (isNativeApp() && !getServerUrl()) {
    showNativeServerPrompt();
    return;
  }
  try {
    const resp = await fetch('/api/v1/auth/status');
    if (!resp.ok) throw new Error('HTTP ' + resp.status);
    const res = await resp.json();
    if (res.authenticated && res.user) {
      currentUser = res.user;
      authOverlay.classList.add('hidden');
      btnLogout.classList.remove('hidden');
      refreshPlaylists();
      showGlobe();
      return;
    }
    if (isNativeApp()) {
      const srvInput = document.getElementById('auth-server') as HTMLInputElement | null;
      if (srvInput) {
        srvInput.classList.remove('hidden');
        srvInput.value = getServerUrl();
      }
    }
    authSetupMode = !!res.setup_required;
    authTitle.textContent = authSetupMode ? 'INITIALISATION' : 'Galaxie';
    authSubtitle.textContent = authSetupMode
      ? 'Crée le compte administrateur (mot de passe 8 caractères min.)'
      : 'Connecte-toi pour accéder à ta bibliothèque';
    authSubmit.textContent = authSetupMode ? 'CRÉER LE COMPTE ADMIN' : 'SE CONNECTER';
    authOverlay.classList.remove('hidden');
    authUserInput.focus();
  } catch {
    if (isNativeApp()) {
      showNativeServerPrompt("Serveur injoignable. Vérifie l'URL du serveur.");
      return;
    }
    refreshPlaylists();
    showGlobe();
  }
}

authForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  authError.textContent = '';
  if (isNativeApp()) {
    const srvInput = document.getElementById('auth-server') as HTMLInputElement | null;
    if (srvInput) setServerUrl(srvInput.value);
    if (!getServerUrl()) {
      authError.textContent = "Renseigne l'URL de ton serveur Galaxie.";
      return;
    }
  }
  const endpoint = authSetupMode ? '/api/v1/auth/setup' : '/api/v1/auth/login';
  let resp: Response;
  try {
    resp = await fetch(endpoint, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: authUserInput.value, password: authPassInput.value })
    });
  } catch {
    authError.textContent = "Serveur injoignable. Vérifie l'URL du serveur.";
    return;
  }
  if (!resp.ok) {
    authError.textContent = (await resp.text()) || 'Erreur d’authentification';
    return;
  }
  const data = await resp.json();
  if (data.token) setAuthToken(data.token);
  currentUser = data.user;
  authPassInput.value = '';
  authOverlay.classList.add('hidden');
  btnLogout.classList.remove('hidden');
  refreshPlaylists();
  showGlobe();
});

btnLogout.addEventListener('click', async () => {
  await fetch('/api/v1/auth/logout', { method: 'POST' }).catch(() => {});
  clearAuthToken();
  activeDeck.pause();
  currentUser = null;
  drawer.classList.add('hidden');
  panel.classList.add('hidden');
  bootAuth();
});

async function renderAdminUsers() {
  const box = document.getElementById('admin-users-section');
  if (!box || currentUser?.role !== 'admin') return;

  const users: AuthUser[] = await fetch('/api/v1/auth/users').then(r => r.json()).catch(() => []);
  box.innerHTML = `
    <div class="list-title" style="margin-top:20px">UTILISATEURS</div>
    <div class="theme-row">
      <button id="btn-add-user" class="pill pill-light">＋ AJOUTER UN UTILISATEUR</button>
    </div>
    <div id="users-list" style="display:flex;flex-direction:column;gap:6px"></div>
  `;

  const list = document.getElementById('users-list')!;
  users.forEach(u => {
    const row = document.createElement('div');
    row.className = 'list-row';
    const delBtn = u.id !== currentUser?.id ? `<button class="icon-btn" data-del-uid="${u.id}" title="Supprimer">✕</button>` : '';
    row.innerHTML = `<div class="list-title">${escapeHtml(u.username)} <span class="list-sub">(${u.role})</span></div>${delBtn}`;
    row.querySelector('[data-del-uid]')?.addEventListener('click', async () => {
      openConfirmModal(`Supprimer l'utilisateur "${u.username}" ?`, async () => {
        await fetch(`/api/v1/auth/users/${u.id}`, { method: 'DELETE' });
        renderUserSessions();
  renderAdminUsers();
      });
    });
    list.appendChild(row);
  });

  document.getElementById('btn-add-user')?.addEventListener('click', () => {
    openCreateUserModal();
  });
}

// --- v0.2.0 : Modales intégrées au thème ---
const modalOverlay = document.getElementById('modal-overlay')!;
const modalTitle = document.getElementById('modal-title')!;
const modalBody = document.getElementById('modal-body')!;
const modalActions = document.getElementById('modal-actions')!;

function closeModal() {
  modalOverlay.classList.add('hidden');
  modalBody.innerHTML = '';
  modalActions.innerHTML = '';
}
document.getElementById('modal-close')!.addEventListener('click', closeModal);
modalOverlay.addEventListener('click', (e) => { if (e.target === modalOverlay) closeModal(); });

function openConfirmModal(message: string, onConfirm: () => Promise<void> | void) {
  modalTitle.textContent = 'CONFIRMATION';
  modalBody.innerHTML = `<div class="list-title">${escapeHtml(message)}</div>`;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">CONFIRMER</button>
  `;
  modalOverlay.classList.remove('hidden');
  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    await onConfirm();
    closeModal();
  });
}

function openCreatePlaylistModal() {
  modalTitle.textContent = 'NOUVELLE PLAYLIST';
  modalBody.innerHTML = `<input id="m-pl-name" class="search-input" type="text" placeholder="Nom de la playlist..." />`;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">CRÉER</button>
  `;
  modalOverlay.classList.remove('hidden');
  const input = document.getElementById('m-pl-name') as HTMLInputElement;
  input.focus();
  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    const name = input.value.trim();
    if (!name) return;
    await fetch('/api/v1/playlists', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name })
    });
    await refreshPlaylists();
    closeModal();
  });
}

function openAddToPlaylistModal(track: Track) {
  modalTitle.textContent = 'AJOUTER À UNE PLAYLIST';
  if (!playlistsCache.length) {
    modalBody.innerHTML = `<div class="list-sub">Aucune playlist pour le moment.</div>`;
    modalActions.innerHTML = `<button id="m-new" class="pill pill-dark">＋ CRÉER UNE PLAYLIST</button>`;
    modalOverlay.classList.remove('hidden');
    document.getElementById('m-new')!.addEventListener('click', () => { closeModal(); openCreatePlaylistModal(); });
    return;
  }
  modalBody.innerHTML = `<div class="list-sub">${escapeHtml(track.artist)} — ${escapeHtml(track.title)}</div>`;
  playlistsCache.forEach(p => {
    const row = document.createElement('div');
    row.className = 'list-row';
    row.innerHTML = `<div class="list-title">${escapeHtml(p.name)}</div><div class="list-sub">${p.track_count} titres</div>`;
    row.addEventListener('click', async () => {
      await fetch(`/api/v1/playlists/${p.id}/tracks`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ track_id: track.id })
      });
      await refreshPlaylists();
      closeModal();
    });
    modalBody.appendChild(row);
  });
  modalActions.innerHTML = `<button id="m-cancel" class="pill pill-light">FERMER</button>`;
  modalOverlay.classList.remove('hidden');
  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
}

function openCreateUserModal() {
  modalTitle.textContent = 'NOUVEL UTILISATEUR';
  modalBody.innerHTML = `
    <input id="m-u-name" class="search-input" type="text" placeholder="Identifiant" />
    <input id="m-u-pass" class="search-input" type="password" placeholder="Mot de passe (8 caractères min.)" />
    <div id="m-u-err" class="auth-error"></div>
  `;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">CRÉER</button>
  `;
  modalOverlay.classList.remove('hidden');
  const uIn = document.getElementById('m-u-name') as HTMLInputElement;
  const pIn = document.getElementById('m-u-pass') as HTMLInputElement;
  const errEl = document.getElementById('m-u-err')!;
  uIn.focus();
  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    errEl.textContent = '';
    if (uIn.value.trim().length < 2 || pIn.value.length < 8) {
      errEl.textContent = 'Identifiant (min 2) et mot de passe (min 8) requis.';
      return;
    }
    const resp = await fetch('/api/v1/auth/users', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: uIn.value.trim(), password: pIn.value, role: 'user' })
    });
    if (!resp.ok) {
      errEl.textContent = await resp.text();
      return;
    }
    closeModal();
    renderUserSessions();
  renderAdminUsers();
  });
}

// --- v0.3.2 : Infobulle 3D au survol ---
const globeTooltip = document.getElementById('globe-tooltip')!;

renderer.domElement.addEventListener('pointermove', (e) => {
  if (e.pointerType === 'touch') return;
  pointer.x = (e.clientX / window.innerWidth) * 2 - 1;
  pointer.y = -(e.clientY / window.innerHeight) * 2 + 1;
  raycaster.setFromCamera(pointer, camera);

  if (mode === 'globe') {
    const hits = raycaster.intersectObjects(globeSprites.map(s => s.sprite));
    if (hits.length > 0) {
      const al: Album = hits[0].object.userData.album;
      globeTooltip.textContent = `${al.artist} — ${al.title}`;
      globeTooltip.style.left = `${e.clientX}px`;
      globeTooltip.style.top = `${e.clientY}px`;
      globeTooltip.classList.remove('hidden');
      renderer.domElement.style.cursor = 'pointer';
      return;
    }
  }
  globeTooltip.classList.add('hidden');
  renderer.domElement.style.cursor = 'grab';
});

renderer.domElement.addEventListener('pointerleave', () => {
  globeTooltip.classList.add('hidden');
});

// --- v0.3.2 : Paroles synchronisées (.lrc + LRCLIB) ---
interface LyricLine { time: number; text: string; }
let activeLyrics: LyricLine[] = [];
let lyricsTrackId = -1;

function parseLrc(raw: string): LyricLine[] {
  const lines: LyricLine[] = [];
  const tagRegex = /\[(\d+):(\d+(?:\.\d+)?)\]/g;
  for (const rawLine of raw.split('\n')) {
    const matches = [...rawLine.matchAll(tagRegex)];
    if (!matches.length) continue;
    const text = rawLine.replace(tagRegex, '').trim();
    if (!text) continue;
    for (const m of matches) {
      const time = Number(m[1]) * 60 + Number(m[2]);
      lines.push({ time, text });
    }
  }
  return lines.sort((a, b) => a.time - b.time);
}

function refreshLyricsIfOpen() {
  if (!panel.classList.contains('hidden') && (document.getElementById('lyrics-box') || document.getElementById('lyrics-plain-box'))) {
    openLyricsView();
  }
}

async function openLyricsView() {
  const t = queue[queueIdx];
  if (!t) return;
  openPanel(`Paroles — ${t.title}`);
  panelBody.innerHTML = '<div id="lyrics-plain-box" class="list-sub" style="text-align:center">Recherche des paroles...</div>';
  lyricsTrackId = t.id;
  activeLyrics = [];

  const data = await fetch(`/api/v1/tracks/${t.id}/lyrics`).then(r => r.json()).catch(() => ({ lyrics: '' }));
  if (lyricsTrackId !== t.id) return;

  if (!data.lyrics) {
    panelBody.innerHTML = '<div id="lyrics-plain-box" class="list-sub" style="text-align:center">Aucune parole trouvée pour ce titre.</div>';
    return;
  }

  const srcBadge = data.source === 'local' ? 'Synchronisées · .lrc' : data.synced ? 'Synchronisées · LRCLIB' : 'Paroles · LRCLIB';

  if (data.synced) {
    activeLyrics = parseLrc(data.lyrics);
    const box = document.createElement('div');
    box.className = 'lyrics-container';
    box.id = 'lyrics-box';
    const badge = document.createElement('div');
    badge.className = 'list-sub';
    badge.style.marginBottom = '10px';
    badge.textContent = `${srcBadge} (clique sur une ligne pour aller au passage)`;
    box.appendChild(badge);
    activeLyrics.forEach((l, i) => {
      const p = document.createElement('div');
      p.className = 'lyric-line';
      p.dataset.lidx = String(i);
      p.textContent = l.text;
      p.addEventListener('click', () => { seekTo(l.time); });
      box.appendChild(p);
    });
    panelBody.innerHTML = '';
    panelBody.appendChild(box);
    syncActiveLyric();
  } else {
    panelBody.innerHTML = `<div id="lyrics-plain-box"><div class="list-sub" style="margin-bottom:10px">${srcBadge}</div><div class="lyrics-plain"></div></div>`;
    panelBody.querySelector('.lyrics-plain')!.textContent = data.lyrics;
  }
}

function syncActiveLyric() {
  if (!activeLyrics.length || !document.getElementById('lyrics-box')) return;
  const now = getEffectiveTime();
  let activeIdx = -1;
  for (let i = 0; i < activeLyrics.length; i++) {
    if (activeLyrics[i].time <= now) activeIdx = i;
    else break;
  }
  document.querySelectorAll('.lyric-line').forEach((el, i) => {
    const isAct = i === activeIdx;
    el.classList.toggle('active', isAct);
    if (isAct) el.scrollIntoView({ behavior: 'smooth', block: 'center' });
  });
}
document.getElementById('btn-lyrics')?.addEventListener('click', openLyricsView);

// --- v0.3.2 : Égaliseur 5 bandes (Web Audio API) ---
const EQ_FREQS = [60, 230, 910, 3600, 14000];
const EQ_LABELS = ['60 Hz', '230 Hz', '910 Hz', '3.6 kHz', '14 kHz'];
const EQ_PRESETS: Record<string, number[]> = {
  'Plat': [0, 0, 0, 0, 0],
  'Chaleureux': [5, 3, 0, 1.5, 2],
  'Rock': [4, 2, -1, 3, 4],
  'Vocal': [-2, 1, 4, 3, 1]
};

let audioCtx: AudioContext | null = null;
let eqFilters: BiquadFilterNode[] = [];
let eqGains: number[] = JSON.parse(localStorage.getItem('galaxie-eq') || '[0,0,0,0,0]');

function ensureAudioGraph() {
  if (audioCtx) {
    if (audioCtx.state === 'suspended') audioCtx.resume().catch(() => {});
    return;
  }
  const Ctx = window.AudioContext || (window as any).webkitAudioContext;
  if (!Ctx) return;
  audioCtx = new Ctx();
  const srcA = audioCtx.createMediaElementSource(deckA);
  const srcB = audioCtx.createMediaElementSource(deckB);
  eqFilters = EQ_FREQS.map((freq, i) => {
    const f = audioCtx!.createBiquadFilter();
    f.type = i === 0 ? 'lowshelf' : i === EQ_FREQS.length - 1 ? 'highshelf' : 'peaking';
    f.frequency.value = freq;
    f.Q.value = 1.1;
    f.gain.value = eqGains[i] || 0;
    return f;
  });
  srcA.connect(eqFilters[0]);
  srcB.connect(eqFilters[0]);
  let prev: AudioNode = eqFilters[0];
  for (let i = 1; i < eqFilters.length; i++) {
    prev.connect(eqFilters[i]);
    prev = eqFilters[i];
  }
  prev.connect(audioCtx.destination);
}

function hasActiveEq(): boolean {
  return eqGains.some(g => Math.abs(g) > 0.01);
}

function applyEqGains(gains: number[]) {
  eqGains = [...gains];
  localStorage.setItem('galaxie-eq', JSON.stringify(eqGains));
  eqFilters.forEach((f, i) => { f.gain.value = eqGains[i] || 0; });
}

function openEqualizerView() {
  ensureAudioGraph();
  openPanel('Égaliseur');
  const presetsHtml = Object.keys(EQ_PRESETS)
    .map(name => `<button class="pill pill-light" data-eq-preset="${name}">${name}</button>`)
    .join('');

  const bandsHtml = EQ_LABELS.map((lbl, i) => `
    <div class="eq-band">
      <div class="eq-val" id="eq-val-${i}">${eqGains[i] > 0 ? '+' : ''}${eqGains[i]} dB</div>
      <input class="eq-slider" type="range" min="-12" max="12" step="0.5" value="${eqGains[i]}" data-eq-band="${i}" />
      <div class="eq-freq">${lbl}</div>
    </div>
  `).join('');

  panelBody.innerHTML = `
    <div class="list-title">PRÉRÉGLAGES</div>
    <div class="theme-row">${presetsHtml}</div>
    <div class="list-title">BANDES DE FRÉQUENCES</div>
    <div class="eq-grid">${bandsHtml}</div>
  `;

  panelBody.querySelectorAll('[data-eq-preset]').forEach(btn => {
    btn.addEventListener('click', () => {
      const preset = EQ_PRESETS[(btn as HTMLElement).dataset.eqPreset!];
      if (preset) {
        applyEqGains(preset);
        openEqualizerView();
      }
    });
  });

  panelBody.querySelectorAll('[data-eq-band]').forEach(slider => {
    slider.addEventListener('input', () => {
      const idx = Number((slider as HTMLElement).dataset.eqBand);
      const val = Number((slider as HTMLInputElement).value);
      eqGains[idx] = val;
      applyEqGains(eqGains);
      const lbl = document.getElementById(`eq-val-${idx}`);
      if (lbl) lbl.textContent = `${val > 0 ? '+' : ''}${val} dB`;
    });
  });
}

document.getElementById('btn-eq')?.addEventListener('click', openEqualizerView);

// --- v0.3.3 : Édition manuelle d'album (admin) ---
function openEditAlbumModal(album: Album) {
  modalTitle.textContent = 'ÉDITER L’ALBUM';
  modalBody.innerHTML = `
    <label class="list-sub">Titre de l’album</label>
    <input id="m-al-title" class="search-input" type="text" value="${album.title.replace(/"/g, '&quot;')}" />
    <label class="list-sub">Genre</label>
    <input id="m-al-genre" class="search-input" type="text" value="${(album.genre || '').replace(/"/g, '&quot;')}" />
    <label class="list-sub">Année</label>
    <input id="m-al-year" class="search-input" type="number" min="1900" max="2100" placeholder="ex : 1997" value="${album.year || ''}" />
    <label class="list-sub">Nouvelle pochette (URL ou fichier local)</label>
    <input id="m-al-url" class="search-input" type="url" placeholder="https://..." />
    <input id="m-al-file" type="file" accept="image/*" class="list-sub" />
    <div id="m-al-err" class="auth-error"></div>
  `;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">ENREGISTRER</button>
  `;
  modalOverlay.classList.remove('hidden');

  const titleIn = document.getElementById('m-al-title') as HTMLInputElement;
  const genreIn = document.getElementById('m-al-genre') as HTMLInputElement;
  const yearIn = document.getElementById('m-al-year') as HTMLInputElement;
  const urlIn = document.getElementById('m-al-url') as HTMLInputElement;
  const fileIn = document.getElementById('m-al-file') as HTMLInputElement;
  const errEl = document.getElementById('m-al-err')!;

  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    errEl.textContent = '';
    const r1 = await fetch(`/api/v1/admin/albums/${album.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ title: titleIn.value.trim(), genre: genreIn.value.trim(), year: yearIn.value.trim() ? Number(yearIn.value.trim()) : 0 })
    });
    if (!r1.ok) {
      errEl.textContent = await r1.text();
      return;
    }

    if (fileIn.files && fileIn.files[0]) {
      const fd = new FormData();
      fd.append('cover', fileIn.files[0]);
      const r2 = await fetch(`/api/v1/admin/albums/${album.id}/cover`, { method: 'POST', body: fd });
      if (!r2.ok) { errEl.textContent = await r2.text(); return; }
    } else if (urlIn.value.trim()) {
      const r2 = await fetch(`/api/v1/admin/albums/${album.id}/cover`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: urlIn.value.trim() })
      });
      if (!r2.ok) { errEl.textContent = await r2.text(); return; }
    }

    closeModal();
    openAlbumTracks(album.id);
    if (mode === 'globe') showGlobe();
  });
}

// --- v0.3.6 : Gestion des sessions actives ---
function describeUserAgent(ua?: string): string {
  if (!ua) return 'Appareil inconnu';
  const s = ua.toLowerCase();
  const isTauri = s.includes('tauri') || s.includes('wry');
  let os = 'Appareil';
  if (s.includes('android')) os = 'Android';
  else if (s.includes('iphone') || s.includes('ipad') || s.includes('ios')) os = 'iOS';
  else if (s.includes('windows')) os = 'Windows';
  else if (s.includes('mac os') || s.includes('macintosh')) os = 'macOS';
  else if (s.includes('linux')) os = 'Linux';

  let client = 'Navigateur';
  if (isTauri) client = 'App Galaxie (Tauri)';
  else if (s.includes('edg/')) client = 'Edge';
  else if (s.includes('firefox/')) client = 'Firefox';
  else if (s.includes('chrome/') && !s.includes('chromium')) client = 'Chrome';
  else if (s.includes('safari/') && !s.includes('chrome')) client = 'Safari';

  return `${os} · ${client}`;
}

function formatLastSeen(lastSeen?: string, isCurrent?: boolean): string {
  if (isCurrent) return 'En cours d’utilisation (cette session)';
  if (!lastSeen) return 'Activité récente non horodatée';
  const dt = new Date(lastSeen);
  if (Number.isNaN(dt.getTime())) return lastSeen;
  const diffMin = Math.max(0, Math.round((Date.now() - dt.getTime()) / 60000));
  if (diffMin < 2) return 'Actif à l’instant';
  if (diffMin < 60) return `Actif il y a ${diffMin} min`;
  const diffH = Math.round(diffMin / 60);
  if (diffH < 24) return `Actif il y a ${diffH} h`;
  return `Dernière activité : ${dt.toLocaleDateString('fr-FR')} ${dt.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' })}`;
}

async function renderUserSessions() {
  const box = document.getElementById('user-sessions-section');
  if (!box || !currentUser) return;
  const sessions: { id: string; created_at: string; expires_at: string; user_agent?: string; last_seen_at?: string; current: boolean }[] =
    await fetch('/api/v1/auth/sessions').then(r => r.json()).catch(() => []);

  const hasOtherSessions = sessions.some(s => !s.current);
  box.innerHTML = `
    <div class="list-title row-between" style="margin-top:20px">
      <span>SESSIONS ACTIVES (${sessions.length})</span>
      ${hasOtherSessions ? '<button id="btn-revoke-others" class="pill pill-light" style="font-size:0.75rem;padding:4px 10px">Déconnecter les autres</button>' : ''}
    </div>
    <div id="sessions-list" style="display:flex;flex-direction:column;gap:6px"></div>
  `;

  document.getElementById('btn-revoke-others')?.addEventListener('click', async () => {
    await fetch('/api/v1/auth/sessions', { method: 'DELETE' });
    renderUserSessions();
  });

  const list = document.getElementById('sessions-list')!;
  sessions.forEach(sess => {
    const row = document.createElement('div');
    row.className = 'list-row';
    const created = sess.created_at ? new Date(sess.created_at).toLocaleDateString('fr-FR') : '';
    const deviceLabel = describeUserAgent(sess.user_agent);
    const activityLabel = formatLastSeen(sess.last_seen_at, sess.current);
    const badge = sess.current ? ' <span class="hires-badge">ACTUELLE</span>' : '';
    const btn = sess.current ? '' : `<button class="icon-btn" data-rev="${sess.id}" title="Révoquer">✕</button>`;
    const rawUa = sess.user_agent ? ` · <span title="${escapeHtml(sess.user_agent)}">${escapeHtml(sess.user_agent.slice(0, 48))}${sess.user_agent.length > 48 ? '…' : ''}</span>` : '';
    row.innerHTML = `
      <div class="list-title">
        ${escapeHtml(deviceLabel)}${badge}
        <div class="list-sub">${escapeHtml(activityLabel)} · Créée le ${escapeHtml(created)}${rawUa}</div>
      </div>
      ${btn}
    `;
    row.querySelector('[data-rev]')?.addEventListener('click', async () => {
      await fetch(`/api/v1/auth/sessions/${sess.id}`, { method: 'DELETE' });
      renderUserSessions();
    });
    list.appendChild(row);
  });
}


// --- v0.3.8 : Seek avec offset sur piste transcodée ---
const TRANSCODED_EXTS = new Set(['dsf', 'wma', 'ape', 'aiff']);
let seekOffset = 0;

function isCurrentTrackTranscoded(): boolean {
  const t = queue[queueIdx];
  if (!t) return false;
  if (isTrackCachedOffline(t.id)) return false;
  const q = localStorage.getItem('galaxie-quality') || 'original';
  return q !== 'original' || TRANSCODED_EXTS.has((t.format || '').toLowerCase());
}

function getEffectiveDuration(): number {
  const t = queue[queueIdx];
  if (isCurrentTrackTranscoded() && t && t.duration_ms > 0) {
    return t.duration_ms / 1000;
  }
  if (Number.isFinite(activeDeck.duration) && activeDeck.duration > 0) {
    return activeDeck.duration;
  }
  return t && t.duration_ms > 0 ? t.duration_ms / 1000 : 0;
}

function getEffectiveTime(): number {
  return seekOffset + (activeDeck.currentTime || 0);
}

function buildStreamUrl(track: Track, startSec = 0): string {
  if (isTrackCachedOffline(track.id) && startSec === 0) {
    return mediaUrl(`/api/v1/stream/${track.id}`);
  }
  const q = localStorage.getItem('galaxie-quality') || 'original';
  const params = new URLSearchParams();
  if (q !== 'original') {
    params.set('format', 'opus');
    params.set('bitrate', q);
  }
  if (startSec > 0) {
    params.set('start', startSec.toFixed(2));
  }
  const qs = params.toString();
  return mediaUrl(`/api/v1/stream/${track.id}${qs ? '?' + qs : ''}`);
}

function seekTo(targetSec: number) {
  const t = queue[queueIdx];
  if (!t) return;
  const dur = getEffectiveDuration();
  const clamped = Math.max(0, dur > 0 ? Math.min(targetSec, dur - 0.5) : targetSec);
  if (isCurrentTrackTranscoded()) {
    const wasPaused = activeDeck.paused;
    seekOffset = clamped;
    activeDeck.src = buildStreamUrl(t, clamped);
    if (!wasPaused) activeDeck.play().catch(() => {});
  } else {
    seekOffset = 0;
    activeDeck.currentTime = clamped;
  }
}

// --- v0.4.0 : Configuration serveur distant (Tauri Desktop / Mobile) ---
const authServerInput = document.getElementById('auth-server') as HTMLInputElement | null;
if (authServerInput && isNativeApp()) {
  authServerInput.classList.remove('hidden');
  authServerInput.value = getServerUrl();
}


// --- v0.7.1 : Restauration automatique de la file & position de lecture ---
(function restorePlaybackState() {
  try {
    const raw = localStorage.getItem(PLAYBACK_STATE_KEY);
    if (!raw) return;
    const saved = JSON.parse(raw);
    if (!Array.isArray(saved.queue) || !saved.queue.length) return;
    const idx = Math.max(0, Math.min(Number(saved.queueIdx) || 0, saved.queue.length - 1));
    const t: Track = saved.queue[idx];
    if (!t || !t.id) return;
    queue = saved.queue;
    queueIdx = idx;
    pendingResumePos = Math.max(0, Number(saved.position) || 0);
    updateNowPlayingUI(t);
    if (t.duration_ms > 0 && pendingResumePos > 0) {
      playerSeek.value = String(Math.min(100, (pendingResumePos / (t.duration_ms / 1000)) * 100));
    }
  } catch {
    // Ignorer un état corrompu
  }
})();

window.addEventListener('beforeunload', () => savePlaybackState(true));


// --- v0.7.3 : Configuration Scrobbling côté serveur (ListenBrainz / Maloja) ---
async function renderScrobbleSettings() {
  const box = document.getElementById('scrobble-settings-section');
  if (!box) return;
  const cfg = await fetch('/api/v1/scrobble/settings').then(r => r.json()).catch(() => ({
    provider: 'listenbrainz', endpoint: 'https://api.listenbrainz.org', has_token: false, enabled: false,
  }));

  box.innerHTML = `
    <div class="list-title" style="margin-top:20px">SCROBBLING SERVEUR (LISTENBRAINZ / MALOJA)</div>
    <div class="theme-row">
      <button class="pill ${cfg.provider === 'listenbrainz' ? 'pill-dark' : 'pill-light'}" data-scrob-prov="listenbrainz">ListenBrainz</button>
      <button class="pill ${cfg.provider === 'maloja' ? 'pill-dark' : 'pill-light'}" data-scrob-prov="maloja">Maloja (Auto-hébergé)</button>
      <button class="pill ${cfg.enabled ? 'pill-dark' : 'pill-light'}" id="btn-scrob-toggle">${cfg.enabled ? '✓ Activé' : 'Désactivé'}</button>
    </div>
    <input id="scrob-endpoint" class="search-input" type="url" placeholder="https://api.listenbrainz.org" value="${escapeHtml(cfg.endpoint || '')}" />
    <input id="scrob-token" class="search-input" type="password" placeholder="${cfg.has_token ? 'Token enregistré (laisser vide pour conserver)' : 'Token API ListenBrainz / Maloja'}" />
    <div class="theme-row">
      <button id="btn-scrob-save" class="pill pill-dark">ENREGISTRER SCROBBLING</button>
    </div>
  `;

  let selectedProvider = cfg.provider || 'listenbrainz';
  let enabled = !!cfg.enabled;
  const epInput = document.getElementById('scrob-endpoint') as HTMLInputElement;
  const tokInput = document.getElementById('scrob-token') as HTMLInputElement;
  const toggleBtn = document.getElementById('btn-scrob-toggle')!;

  box.querySelectorAll('[data-scrob-prov]').forEach(btn => {
    btn.addEventListener('click', () => {
      selectedProvider = (btn as HTMLElement).dataset.scrobProv || 'listenbrainz';
      if (selectedProvider === 'listenbrainz' && !epInput.value.trim()) {
        epInput.value = 'https://api.listenbrainz.org';
      }
      box.querySelectorAll('[data-scrob-prov]').forEach(b => {
        const active = (b as HTMLElement).dataset.scrobProv === selectedProvider;
        b.classList.toggle('pill-dark', active);
        b.classList.toggle('pill-light', !active);
      });
    });
  });

  toggleBtn.addEventListener('click', () => {
    enabled = !enabled;
    toggleBtn.textContent = enabled ? '✓ Activé' : 'Désactivé';
    toggleBtn.classList.toggle('pill-dark', enabled);
    toggleBtn.classList.toggle('pill-light', !enabled);
  });

  document.getElementById('btn-scrob-save')?.addEventListener('click', async () => {
    const res = await fetch('/api/v1/scrobble/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        provider: selectedProvider,
        endpoint: epInput.value.trim(),
        token: tokInput.value.trim(),
        enabled,
      }),
    });
    if (res.ok) {
      showToast('Configuration Scrobbling enregistrée');
      renderScrobbleSettings();
    } else {
      showToast('Erreur sauvegarde Scrobbling');
    }
  });
}


// --- v0.7.4 : Édition de piste, Renommage playlist & Raccourcis clavier ---
function openEditTrackModal(track: Track, onSaved?: () => void) {
  modalTitle.textContent = 'ÉDITER LA PISTE';
  modalBody.innerHTML = `
    <label class="list-sub">Titre</label>
    <input id="m-tr-title" class="search-input" type="text" value="${track.title.replace(/"/g, '&quot;')}" />
    <label class="list-sub">Artiste</label>
    <input id="m-tr-artist" class="search-input" type="text" value="${track.artist.replace(/"/g, '&quot;')}" />
    <div id="m-tr-err" class="auth-error"></div>
  `;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">ENREGISTRER</button>
  `;
  modalOverlay.classList.remove('hidden');

  const titleIn = document.getElementById('m-tr-title') as HTMLInputElement;
  const artistIn = document.getElementById('m-tr-artist') as HTMLInputElement;
  const errEl = document.getElementById('m-tr-err')!;

  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    errEl.textContent = '';
    const res = await fetch(`/api/v1/admin/tracks/${track.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ title: titleIn.value.trim(), artist: artistIn.value.trim() }),
    });
    if (!res.ok) {
      errEl.textContent = await res.text();
      return;
    }
    const upd = await res.json();
    track.title = upd.title || titleIn.value.trim();
    if (upd.artist) track.artist = upd.artist;
    if (queue[queueIdx]?.id === track.id) {
      queue[queueIdx].title = track.title;
      queue[queueIdx].artist = track.artist;
      updateNowPlayingUI(queue[queueIdx]);
      updateMediaSession();
    }
    closeModal();
    showToast('Piste mise à jour');
    onSaved?.();
  });
}

function openRenamePlaylistModal(playlistId: number, currentName: string) {
  modalTitle.textContent = 'RENOMMER LA PLAYLIST';
  modalBody.innerHTML = `
    <label class="list-sub">Nouveau nom</label>
    <input id="m-pl-rename" class="search-input" type="text" value="${currentName.replace(/"/g, '&quot;')}" />
    <div id="m-pl-err" class="auth-error"></div>
  `;
  modalActions.innerHTML = `
    <button id="m-cancel" class="pill pill-light">ANNULER</button>
    <button id="m-ok" class="pill pill-dark">ENREGISTRER</button>
  `;
  modalOverlay.classList.remove('hidden');

  const inp = document.getElementById('m-pl-rename') as HTMLInputElement;
  const errEl = document.getElementById('m-pl-err')!;

  document.getElementById('m-cancel')!.addEventListener('click', closeModal);
  document.getElementById('m-ok')!.addEventListener('click', async () => {
    errEl.textContent = '';
    const res = await fetch(`/api/v1/playlists/${playlistId}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: inp.value.trim() }),
    });
    if (!res.ok) {
      errEl.textContent = await res.text();
      return;
    }
    closeModal();
    await refreshPlaylists();
    showToast('Playlist renommée');
    openPlaylistTracks(playlistId);
  });
}

document.addEventListener('keydown', (e) => {
  const target = e.target as HTMLElement | null;
  const tag = target?.tagName?.toLowerCase();
  const isTyping = tag === 'input' || tag === 'textarea' || tag === 'select' || target?.isContentEditable;

  if (e.key === 'Escape') {
    if (!modalOverlay.classList.contains('hidden')) { closeModal(); return; }
    if (!panel.classList.contains('hidden')) { panel.classList.add('hidden'); return; }
    if (!drawer.classList.contains('hidden')) { drawer.classList.add('hidden'); return; }
    return;
  }

  if (isTyping) return;

  if (e.code === 'Space') {
    e.preventDefault();
    togglePlayPause();
  } else if (e.key === '/') {
    e.preventDefault();
    openSearchView();
  } else if (e.key === 'm' || e.key === 'M') {
    activeDeck.muted = !activeDeck.muted;
    standbyDeck.muted = activeDeck.muted;
    showToast(activeDeck.muted ? 'Son coupé' : 'Son rétabli');
  } else if (e.key === 'l' || e.key === 'L') {
    if (queue[queueIdx]) openLyricsView();
  } else if (e.key === 'q' || e.key === 'Q') {
    openQueueView();
  } else if (e.key === 'ArrowRight' && e.shiftKey) {
    const nextIdx = getNextQueueIndex();
    if (nextIdx >= 0) playQueue(queue, nextIdx);
  } else if (e.key === 'ArrowLeft' && e.shiftKey) {
    if (queueIdx > 0) playQueue(queue, queueIdx - 1);
  } else if (e.key === 'ArrowRight') {
    seekTo(getEffectiveTime() + 10);
  } else if (e.key === 'ArrowLeft') {
    seekTo(getEffectiveTime() - 10);
  }
});


// --- v0.7.5 : Lecteur réduit / agrandi ---
(() => {
  const bar = document.getElementById('player-bar');
  const btn = document.getElementById('btn-player-toggle');
  const panel = document.getElementById('panel');
  if (!bar || !btn) return;

  const KEY = 'galaxie-player-compact';
  const stored = localStorage.getItem(KEY);
  let userCompact = stored !== null ? stored === '1' : window.innerWidth <= 640;
  let effectiveCompact = userCompact;

  const isPanelOpen = () => Boolean(panel && !panel.classList.contains('hidden'));

  const renderPlayerMode = (compact: boolean) => {
    effectiveCompact = compact;
    bar.classList.toggle('player-compact', compact);
    bar.classList.toggle('player-expanded', !compact);
    btn.title = compact ? 'Agrandir le lecteur' : 'Réduire le lecteur';
    btn.setAttribute('aria-label', btn.title);
    btn.innerHTML = compact
      ? '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="18 15 12 9 6 15"/></svg>'
      : '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>';
  };

  const syncWithPanel = () => {
    // Si une liste est ouverte : toujours réduit. Sinon : respecte la préférence utilisateur.
    renderPlayerMode(isPanelOpen() ? true : userCompact);
  };

  syncWithPanel();

  if (panel) {
    new MutationObserver(() => syncWithPanel()).observe(panel, {
      attributes: true,
      attributeFilter: ['class'],
    });
  }

  btn.addEventListener('click', (e) => {
    e.stopPropagation();
    const nextCompact = !effectiveCompact;
    userCompact = nextCompact;
    localStorage.setItem(KEY, userCompact ? '1' : '0');
    renderPlayerMode(nextCompact);
  });
})();


// --- v0.8.2 : Partage externe (liens publics avec expiration) ---
async function createAndCopyShare(kind: 'album' | 'playlist', targetId: number) {
  const raw = window.prompt('Expiration en heures (ex: 24, 168 pour 7 jours, 0 = sans expiration) :', '168');
  if (raw === null) return;
  const hours = Math.max(0, parseInt(raw.trim() || '0', 10) || 0);
  const res = await fetch('/api/v1/shares', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind, target_id: targetId, expires_in_hours: hours }),
  });
  if (!res.ok) {
    showToast('Impossible de créer le lien de partage');
    return;
  }
  const data = await res.json();
  const fullUrl = `${window.location.origin}${data.url}`;
  try {
    await navigator.clipboard.writeText(fullUrl);
    showToast('🔗 Lien de partage copié dans le presse-papiers');
  } catch {
    window.prompt('Lien de partage public :', fullUrl);
  }
}


// --- v0.8.3 : Intégration native Tauri (Tray, raccourcis média globaux, notifications) ---
(() => {
  const tauri = (window as any).__TAURI__;
  if (!tauri?.event?.listen) return;
  tauri.event.listen('galaxie://media-action', (ev: { payload?: string }) => {
    const act = ev.payload;
    if (act === 'play-pause') {
      document.getElementById('btn-player-play')?.click();
    } else if (act === 'next') {
      document.getElementById('btn-player-next')?.click();
    } else if (act === 'prev') {
      document.getElementById('btn-player-prev')?.click();
    }
  });
})();

let lastNotifiedTrackId = -1;
function notifyNativeTrack(track: Track) {
  if (!document.hidden || lastNotifiedTrackId === track.id) return;
  const invoke = (window as any).__TAURI__?.core?.invoke;
  if (typeof invoke !== 'function') return;
  lastNotifiedTrackId = track.id;
  invoke('notify_track', { title: track.title, artist: `${track.artist} — ${track.album}` }).catch(() => {});
}


// --- v0.8.5 : Gestion des liens de partage dans Paramètres ---
async function loadSettingsShares() {
  const box = document.getElementById('settings-shares-list');
  if (!box) return;
  box.innerHTML = '<div class="list-sub">Chargement des liens…</div>';
  try {
    const res = await fetch('/api/v1/shares');
    if (!res.ok) throw new Error('HTTP ' + res.status);
    const shares: { token: string; kind: string; target_id: number; title: string; expires_at?: string; created_at: string }[] = await res.json();
    if (!shares.length) {
      box.innerHTML = '<div class="list-sub">Aucun lien de partage actif.</div>';
      return;
    }
    box.innerHTML = shares.map((sh) => {
      const exp = sh.expires_at ? `Expire le ${new Date(sh.expires_at).toLocaleString('fr-FR')}` : 'Sans expiration';
      const kindLabel = sh.kind === 'album' ? 'Album' : 'Playlist';
      return `
        <div class="list-row" style="justify-content:space-between;align-items:center;gap:8px;">
          <div style="min-width:0;flex:1;">
            <div class="list-title" style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${escapeHtml(sh.title)}</div>
            <div class="list-sub">${kindLabel} · ${exp}</div>
          </div>
          <div style="display:flex;gap:6px;flex-shrink:0;">
            <button class="pill pill-light btn-copy-share" data-token="${sh.token}">📋 Copier</button>
            <button class="pill pill-dark btn-revoke-share" data-token="${sh.token}">🗑️ Révoquer</button>
          </div>
        </div>
      `;
    }).join('');

    box.querySelectorAll<HTMLButtonElement>('.btn-copy-share').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const url = `${window.location.origin}/share/${btn.dataset.token}`;
        try {
          await navigator.clipboard.writeText(url);
          showToast('🔗 Lien copié dans le presse-papiers');
        } catch {
          window.prompt('Lien de partage public :', url);
        }
      });
    });

    box.querySelectorAll<HTMLButtonElement>('.btn-revoke-share').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const token = btn.dataset.token;
        if (!token) return;
        const del = await fetch(`/api/v1/shares/${encodeURIComponent(token)}`, { method: 'DELETE' });
        if (del.ok) {
          showToast('🗑️ Lien de partage révoqué');
          loadSettingsShares();
        } else {
          showToast('Erreur lors de la révocation');
        }
      });
    });
  } catch {
    box.innerHTML = '<div class="list-sub">Impossible de charger les liens de partage.</div>';
  }
}

// --- v0.8.5 : Pont Android MediaSession (Foreground Service & écran verrouillé) ---
let lastSyncedCoverUrl = '';
function syncAndroidMedia(track?: Track, playing?: boolean) {
  const title = track?.title || (document.getElementById('player-title')?.textContent ?? 'Galaxie');
  const artist = track ? `${track.artist} — ${track.album}` : (document.getElementById('player-artist')?.textContent ?? '');
  const isPlaying = typeof playing === 'boolean' ? playing : !document.querySelector('audio')?.paused;
  if (track?.album_id) {
    lastSyncedCoverUrl = `${window.location.origin}/api/v1/albums/${track.album_id}/cover`;
  }

  // Titre fenêtre Desktop (comme Tidal dans la miniature Windows)
  const invoke = (window as any).__TAURI__?.core?.invoke;
  if (typeof invoke === 'function' && title && title !== 'Galaxie') {
    invoke('set_window_title', { title: `${title} — ${artist} · Galaxie` }).catch(() => {});
  }

  // Pont Android MediaSession
  const bridge = (window as any).GalaxieAndroid;
  if (!bridge?.updateMedia) return;
  try {
    bridge.updateMedia(title, artist, lastSyncedCoverUrl, !!isPlaying);
  } catch {}
}

// Synchroniser Android / Desktop sur les événements play/pause natifs de <audio>
(() => {
  const bindAudioSync = () => {
    const aud = document.querySelector('audio');
    if (!aud || (aud as any).__galaxieSyncBound) return;
    (aud as any).__galaxieSyncBound = true;
    aud.addEventListener('play', () => syncAndroidMedia(undefined, true));
    aud.addEventListener('pause', () => syncAndroidMedia(undefined, false));
  };
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', bindAudioSync);
  } else {
    bindAudioSync();
  }
  setTimeout(bindAudioSync, 1500);
})();

window.addEventListener('galaxie-android-media', (ev: Event) => {
  const act = (ev as CustomEvent<string>).detail;
  if (act === 'play-pause') document.getElementById('btn-player-play')?.click();
  else if (act === 'next') document.getElementById('btn-player-next')?.click();
  else if (act === 'prev') document.getElementById('btn-player-prev')?.click();
});
