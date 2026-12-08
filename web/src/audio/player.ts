import type { Track } from '../types';

export type RepeatMode = 'off' | 'all' | 'one';

export interface PlayerDeps {
  getQueue: () => Track[];
  setQueue: (tracks: Track[]) => void;
  getQueueIdx: () => number;
  setQueueIdx: (idx: number) => void;
  getRepeatMode: () => RepeatMode;
  getShuffleMode: () => boolean;
  getActiveDeck: () => HTMLAudioElement;
  getStandbyDeck: () => HTMLAudioElement;
  setPreloadedTrackId: (id: number) => void;
  setGaplessSwapped: (v: boolean) => void;
  setSeekOffset: (sec: number) => void;
  getPendingResumePos: () => number;
  setPendingResumePos: (sec: number) => void;
  getCrossfadeSec: () => number;
  isCurrentTrackTranscoded: () => boolean;
  buildStreamUrl: (t: Track, startSec: number) => string;
  computeTargetVolume: (t?: Track) => number;
  scheduleCrossfade: () => void;
  recordTrackPlay: (trackId: number) => void;
  updateNowPlayingUI: (t: Track) => void;
  refreshTimeReadout: () => void;
  updateMediaSession: () => void;
  refreshLyricsIfOpen: () => void;
  savePlaybackState: (force?: boolean) => void;
  showToast: (msg: string) => void;
}

export function getNextQueueIndexFrom(deps: PlayerDeps): number {
  const queue = deps.getQueue();
  const queueIdx = deps.getQueueIdx();
  const repeatMode = deps.getRepeatMode();
  if (!queue.length) return -1;
  if (repeatMode === 'one') return queueIdx;
  if (deps.getShuffleMode() && queue.length > 1) {
    let next = queueIdx;
    while (next === queueIdx) next = Math.floor(Math.random() * queue.length);
    return next;
  }
  if (queueIdx + 1 < queue.length) return queueIdx + 1;
  if (repeatMode === 'all') return 0;
  return -1;
}

export function playQueueWith(deps: PlayerDeps, tracks: Track[], index: number): void {
  deps.setQueue(tracks);
  deps.setQueueIdx(index);
  const t = tracks[index];
  if (!t) return;

  const standbyDeck = deps.getStandbyDeck();
  const activeDeck = deps.getActiveDeck();

  standbyDeck.pause();
  standbyDeck.removeAttribute('src');
  deps.setPreloadedTrackId(-1);
  deps.setGaplessSwapped(false);

  deps.setSeekOffset(0);
  activeDeck.src = deps.buildStreamUrl(t, 0);
  const targetVol = deps.computeTargetVolume(t);
  activeDeck.volume = targetVol;
  const crossfadeSec = deps.getCrossfadeSec();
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
  deps.scheduleCrossfade();
  deps.recordTrackPlay(t.id);

  deps.setPendingResumePos(0);
  deps.updateNowPlayingUI(t);
  deps.refreshTimeReadout();
  deps.updateMediaSession();
  deps.refreshLyricsIfOpen();
  deps.savePlaybackState(true);
}

export async function togglePlayPauseWith(deps: PlayerDeps): Promise<void> {
  const activeDeck = deps.getActiveDeck();
  if (!activeDeck.src) {
    const queue = deps.getQueue();
    const restored = queue[deps.getQueueIdx()];
    if (restored) {
      const resumeAt = deps.getPendingResumePos();
      deps.setPendingResumePos(0);
      if (resumeAt > 0 && deps.isCurrentTrackTranscoded()) {
        deps.setSeekOffset(resumeAt);
        activeDeck.src = deps.buildStreamUrl(restored, resumeAt);
      } else {
        deps.setSeekOffset(0);
        activeDeck.src = deps.buildStreamUrl(restored, 0);
        if (resumeAt > 0) {
          activeDeck.addEventListener('loadedmetadata', () => {
            if (activeDeck.duration && resumeAt < activeDeck.duration - 1) {
              activeDeck.currentTime = resumeAt;
            }
          }, { once: true });
        }
      }
      activeDeck.volume = deps.computeTargetVolume(restored);
      activeDeck.play().catch(() => {});
      deps.scheduleCrossfade();
      return;
    }
    const tracks: Track[] = await fetch('/api/v1/tracks/random').then(r => r.json()).catch(() => []);
    if (tracks.length) playQueueWith(deps, tracks, 0);
    return;
  }
  if (activeDeck.paused) activeDeck.play().catch(() => {});
  else activeDeck.pause();
}

export function enqueueTracksWith(deps: PlayerDeps, tracks: Track[], where: 'next' | 'end'): void {
  if (!tracks.length) return;
  const queue = deps.getQueue();
  if (!queue.length) {
    playQueueWith(deps, [...tracks], 0);
    deps.showToast(`Lecture lancée (${tracks.length} titre${tracks.length > 1 ? 's' : ''})`);
    return;
  }
  const copy = [...queue];
  if (where === 'next') {
    const pos = Math.max(0, deps.getQueueIdx() + 1);
    copy.splice(pos, 0, ...tracks);
    deps.setQueue(copy);
    deps.setPreloadedTrackId(-1);
    deps.showToast(tracks.length === 1 ? `« ${tracks[0].title} » lu ensuite` : `${tracks.length} titres ajoutés à la suite`);
  } else {
    copy.push(...tracks);
    deps.setQueue(copy);
    deps.showToast(tracks.length === 1 ? `« ${tracks[0].title} » ajouté à la file` : `${tracks.length} titres ajoutés à la file`);
  }
  deps.savePlaybackState(true);
}
