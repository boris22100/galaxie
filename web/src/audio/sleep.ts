import type { SleepMode, Track } from '../types';

export interface SleepControllerDeps {
  getActiveDeck: () => HTMLAudioElement;
  getStandbyDeck: () => HTMLAudioElement;
  getQueue: () => Track[];
  getQueueIdx: () => number;
  computeTargetVolume: (t?: Track) => number;
  updateNowPlayingUI: (t: Track) => void;
  showToast: (msg: string) => void;
}

export class SleepController {
  mode: SleepMode = 'off';
  endAt = 0;
  private tickTimer: number | null = null;
  private readonly deps: SleepControllerDeps;

  constructor(deps: SleepControllerDeps) {
    this.deps = deps;
  }

  formatBadge(): string {
    if (this.mode === 'end-of-track') {
      return ' <span class="sleep-badge" title="Minuteur de veille">☾ Fin du titre</span>';
    }
    if (this.mode === 'countdown' && this.endAt > Date.now()) {
      const sec = Math.max(0, Math.ceil((this.endAt - Date.now()) / 1000));
      const m = Math.floor(sec / 60);
      const s = String(sec % 60).padStart(2, '0');
      return ` <span class="sleep-badge" title="Minuteur de veille">☾ ${m}:${s}</span>`;
    }
    return '';
  }

  clear(notify = false): void {
    this.mode = 'off';
    this.endAt = 0;
    if (this.tickTimer !== null) {
      window.clearInterval(this.tickTimer);
      this.tickTimer = null;
    }
    const queue = this.deps.getQueue();
    const idx = this.deps.getQueueIdx();
    if (queue[idx]) this.deps.updateNowPlayingUI(queue[idx]);
    if (notify) this.deps.showToast('Minuteur de veille désactivé');
  }

  triggerStop(): void {
    const activeDeck = this.deps.getActiveDeck();
    const standbyDeck = this.deps.getStandbyDeck();
    const queue = this.deps.getQueue();
    const idx = this.deps.getQueueIdx();

    activeDeck.pause();
    standbyDeck.pause();
    this.clear(false);
    activeDeck.volume = this.deps.computeTargetVolume(queue[idx]);
    this.deps.showToast('☾ Minuteur de veille : lecture en pause');
  }

  setTimer(minutes: number | 'end-of-track' | 'off'): void {
    this.clear(false);
    const queue = this.deps.getQueue();
    const idx = this.deps.getQueueIdx();

    if (minutes === 'off') {
      this.deps.showToast('Minuteur de veille désactivé');
      return;
    }
    if (minutes === 'end-of-track') {
      this.mode = 'end-of-track';
      if (queue[idx]) this.deps.updateNowPlayingUI(queue[idx]);
      this.deps.showToast('☾ Arrêt programmé à la fin du titre');
      return;
    }

    this.mode = 'countdown';
    this.endAt = Date.now() + minutes * 60 * 1000;
    if (queue[idx]) this.deps.updateNowPlayingUI(queue[idx]);
    this.deps.showToast(`☾ Minuteur réglé sur ${minutes} min`);

    this.tickTimer = window.setInterval(() => {
      const remMs = this.endAt - Date.now();
      if (remMs <= 0) {
        this.triggerStop();
        return;
      }
      const curDeck = this.deps.getActiveDeck();
      const curQueue = this.deps.getQueue();
      const curIdx = this.deps.getQueueIdx();
      if (remMs <= 10000 && !curDeck.paused) {
        const targetVol = this.deps.computeTargetVolume(curQueue[curIdx]);
        curDeck.volume = Math.max(0.01, targetVol * (remMs / 10000));
      }
      if (curQueue[curIdx]) this.deps.updateNowPlayingUI(curQueue[curIdx]);
    }, 1000);
  }
}
