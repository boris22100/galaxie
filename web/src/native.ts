import type { Track } from './types';

function clickMediaButton(ids: string[]) {
  for (const id of ids) {
    const el = document.getElementById(id);
    if (el) {
      el.click();
      return;
    }
  }
}

// --- v0.8.3 : Intégration native Tauri (Tray, raccourcis média globaux, notifications) ---
(() => {
  const tauri = (window as any).__TAURI__;
  if (!tauri?.event?.listen) return;
  tauri.event.listen('galaxie://media-action', (ev: { payload?: string }) => {
    const act = ev.payload;
    if (act === 'play-pause') {
      clickMediaButton(['btn-player-play', 'btn-play']);
    } else if (act === 'next') {
      clickMediaButton(['btn-player-next', 'btn-next']);
    } else if (act === 'prev') {
      clickMediaButton(['btn-player-prev', 'btn-prev']);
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

// --- v1.1.2 : Pont Android MediaSession (Foreground Service, AudioFocus & écran verrouillé) ---
let lastSyncedTitle = '';
let lastSyncedArtist = '';
let lastSyncedCoverUrl = '';
let lastSyncedPlaying = false;

export function syncAndroidMedia(track?: Track, playing?: boolean) {
  const domTitle =
    document.getElementById('now-playing-title')?.textContent?.trim() ||
    document.getElementById('player-title')?.textContent?.trim() ||
    '';
  const domArtist =
    document.getElementById('now-playing-artist')?.textContent?.trim() ||
    document.getElementById('player-artist')?.textContent?.trim() ||
    '';

  const title = track?.title || domTitle || lastSyncedTitle || 'Galaxie';
  const artist = track
    ? `${track.artist} — ${track.album}`
    : (domArtist || lastSyncedArtist || '');

  if (title && title !== 'Galaxie') lastSyncedTitle = title;
  if (artist) lastSyncedArtist = artist;

  if (typeof playing === 'boolean') {
    lastSyncedPlaying = playing;
  } else {
    const aud = document.querySelector('audio');
    if (aud && !aud.paused) {
      lastSyncedPlaying = true;
    }
  }

  if (track?.cover_hash) {
    lastSyncedCoverUrl = `${window.location.origin}/api/v1/covers/${track.cover_hash}`;
  } else if (track?.album_id) {
    lastSyncedCoverUrl = `${window.location.origin}/api/v1/albums/${track.album_id}/cover`;
  }

  // Titre fenêtre Desktop
  const invoke = (window as any).__TAURI__?.core?.invoke;
  if (typeof invoke === 'function' && title && title !== 'Galaxie') {
    invoke('set_window_title', { title: `${title} — ${artist} · Galaxie` }).catch(() => {});
  }

  // Pont Android MediaSession
  const bridge = (window as any).GalaxieAndroid;
  if (!bridge?.updateMedia) return;
  try {
    bridge.updateMedia(title, artist, lastSyncedCoverUrl, !!lastSyncedPlaying);
  } catch {}
}

// Synchroniser Android / Desktop sur les événements play/pause natifs de <audio>
(() => {
  const bindAudioSync = () => {
    const aud = document.querySelector('audio');
    if (!aud || (aud as any).__galaxieSyncBound) return;
    (aud as any).__galaxieSyncBound = true;
    aud.addEventListener('play', () => syncAndroidMedia(undefined, true));
    aud.addEventListener('pause', () => {
      // Ne pas écraser l'état si un autre deck (gapless) a pris le relais
      setTimeout(() => {
        const current = document.querySelector('audio');
        if (current && current.paused && !document.hidden) {
          syncAndroidMedia(undefined, false);
        }
      }, 150);
    });
  };
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', bindAudioSync);
  } else {
    bindAudioSync();
  }
  setTimeout(bindAudioSync, 1500);
})();

// Filet de sécurité : au passage en arrière-plan, réaffirmer l'état connu
// sans jamais basculer à false par erreur si la lecture est active.
document.addEventListener('visibilitychange', () => {
  if (!document.hidden || !lastSyncedPlaying) return;
  try {
    syncAndroidMedia(undefined, true);
  } catch {}
});

window.addEventListener('galaxie-android-media', (ev: Event) => {
  const act = (ev as CustomEvent<string>).detail;
  if (act === 'play-pause') clickMediaButton(['btn-player-play', 'btn-play']);
  else if (act === 'next') clickMediaButton(['btn-player-next', 'btn-next']);
  else if (act === 'prev') clickMediaButton(['btn-player-prev', 'btn-prev']);
});
