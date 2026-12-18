import type { Track } from './types';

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
export function notifyNativeTrack(track: Track) {
  if (!document.hidden || lastNotifiedTrackId === track.id) return;
  const invoke = (window as any).__TAURI__?.core?.invoke;
  if (typeof invoke !== 'function') return;
  lastNotifiedTrackId = track.id;
  invoke('notify_track', { title: track.title, artist: `${track.artist} — ${track.album}` }).catch(() => {});
}



// --- v0.8.5 : Pont Android MediaSession (Foreground Service & écran verrouillé) ---
let lastSyncedCoverUrl = '';
export function syncAndroidMedia(track?: Track, playing?: boolean) {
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

// Filet de sécurité v1.1.1 : quand la page passe en arrière-plan (Android),
// re-synchroniser le service média natif pour garantir que le foreground
// service est bien actif avant la mise en arrière-plan, sinon l'audio
// peut être coupé.
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) return;
  try {
    syncAndroidMedia(undefined, undefined);
  } catch {}
});

window.addEventListener('galaxie-android-media', (ev: Event) => {
  const act = (ev as CustomEvent<string>).detail;
  if (act === 'play-pause') document.getElementById('btn-player-play')?.click();
  else if (act === 'next') document.getElementById('btn-player-next')?.click();
  else if (act === 'prev') document.getElementById('btn-player-prev')?.click();
});
