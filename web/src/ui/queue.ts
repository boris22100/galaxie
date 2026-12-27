import type { Track } from '../types';
import { hiResBadge } from '../utils/format';

export interface QueueViewDeps {
  openPanel: (title: string) => void;
  panelBody: HTMLElement;
  getQueue: () => Track[];
  setQueue: (tracks: Track[]) => void;
  getQueueIdx: () => number;
  setQueueIdx: (idx: number) => void;
  getSleepMode: () => 'off' | 'countdown' | 'end-of-track';
  setSleepTimer: (mode: number | 'end-of-track' | 'off') => void;
  setPreloadedTrackId: (id: number) => void;
  getActiveDeck: () => HTMLAudioElement;
  playQueue: (tracks: Track[], index: number) => void;
  savePlaybackState: (force?: boolean) => void;
  escapeHtml: (s: string) => string;
}

export function openQueueViewPanel(deps: QueueViewDeps): void {
  const queue = deps.getQueue();
  const queueIdx = deps.getQueueIdx();

  deps.openPanel(`File d'attente (${queue.length})`);
  const header = document.createElement('div');
  header.className = 'theme-row';
  header.style.margin = '0 0 10px';
  header.innerHTML = `
    <button id="btn-q-shuffle" class="pill pill-light">🔀 MÉLANGER LA SUITE</button>
    <button id="btn-q-clear" class="pill pill-light">✕ VIDER</button>
    <button id="btn-q-sleep" class="pill ${deps.getSleepMode() !== 'off' ? 'pill-dark' : 'pill-light'}">☾ VEILLE</button>
  `;
  deps.panelBody.appendChild(header);

  header.querySelector('#btn-q-shuffle')?.addEventListener('click', () => {
    const q = deps.getQueue();
    const idx = deps.getQueueIdx();
    if (q.length - idx <= 2) return;
    const head = q.slice(0, idx + 1);
    const tail = q.slice(idx + 1);
    for (let i = tail.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [tail[i], tail[j]] = [tail[j], tail[i]];
    }
    deps.setQueue([...head, ...tail]);
    deps.setPreloadedTrackId(-1);
    deps.savePlaybackState(true);
    openQueueViewPanel(deps);
  });

  header.querySelector('#btn-q-clear')?.addEventListener('click', () => {
    const q = deps.getQueue();
    const idx = deps.getQueueIdx();
    if (idx >= 0 && q[idx]) {
      deps.setQueue([q[idx]]);
      deps.setQueueIdx(0);
    } else {
      deps.setQueue([]);
      deps.setQueueIdx(-1);
    }
    deps.setPreloadedTrackId(-1);
    deps.savePlaybackState(true);
    openQueueViewPanel(deps);
  });

  header.querySelector('#btn-q-sleep')?.addEventListener('click', () => {
    const mode = deps.getSleepMode();
    if (mode === 'off') deps.setSleepTimer(30);
    else if (mode === 'countdown') deps.setSleepTimer('end-of-track');
    else deps.setSleepTimer('off');
    openQueueViewPanel(deps);
  });

  if (!queue.length) {
    const empty = document.createElement('div');
    empty.className = 'list-sub';
    empty.textContent = "La file d'attente est vide.";
    deps.panelBody.appendChild(empty);
    return;
  }

  queue.forEach((t, idx) => {
    const row = document.createElement('div');
    row.className = `list-row ${idx === queueIdx ? 'queue-current' : ''}`;
    const dur = t.duration_ms
      ? `${Math.floor(t.duration_ms / 60000)}:${String(Math.floor((t.duration_ms % 60000) / 1000)).padStart(2, '0')}`
      : '';
    const prefix = idx === queueIdx ? '▶ ' : `${idx + 1}. `;
    row.innerHTML = `
      <div class="list-meta">
        <div class="list-title">${prefix}${deps.escapeHtml(t.title)}</div>
        <div class="list-sub">${deps.escapeHtml(t.artist)} — ${deps.escapeHtml(t.album)} ${hiResBadge(t)} ${dur ? '· ' + dur : ''}</div>
      </div>
      <div class="queue-actions">
        ${idx > 0 ? '<button class="icon-btn btn-q-up" title="Monter">↑</button>' : ''}
        ${idx < queue.length - 1 ? '<button class="icon-btn btn-q-down" title="Descendre">↓</button>' : ''}
        <button class="icon-btn btn-q-rm" title="Retirer de la file">✕</button>
      </div>
    `;
    row.querySelector('.list-meta')!.addEventListener('click', () => {
      deps.playQueue(deps.getQueue(), idx);
      openQueueViewPanel(deps);
    });
    row.querySelector('.btn-q-up')?.addEventListener('click', (e) => {
      e.stopPropagation();
      const copy = [...deps.getQueue()];
      const cur = deps.getQueueIdx();
      [copy[idx - 1], copy[idx]] = [copy[idx], copy[idx - 1]];
      if (cur === idx) deps.setQueueIdx(idx - 1);
      else if (cur === idx - 1) deps.setQueueIdx(idx);
      deps.setQueue(copy);
      deps.setPreloadedTrackId(-1);
      deps.savePlaybackState(true);
      openQueueViewPanel(deps);
    });
    row.querySelector('.btn-q-down')?.addEventListener('click', (e) => {
      e.stopPropagation();
      const copy = [...deps.getQueue()];
      const cur = deps.getQueueIdx();
      [copy[idx + 1], copy[idx]] = [copy[idx], copy[idx + 1]];
      if (cur === idx) deps.setQueueIdx(idx + 1);
      else if (cur === idx + 1) deps.setQueueIdx(idx);
      deps.setQueue(copy);
      deps.setPreloadedTrackId(-1);
      deps.savePlaybackState(true);
      openQueueViewPanel(deps);
    });
    row.querySelector('.btn-q-rm')?.addEventListener('click', (e) => {
      e.stopPropagation();
      const copy = [...deps.getQueue()];
      const cur = deps.getQueueIdx();
      copy.splice(idx, 1);
      if (!copy.length) {
        deps.setQueue([]);
        deps.setQueueIdx(-1);
        deps.getActiveDeck().pause();
      } else if (idx < cur) {
        deps.setQueue(copy);
        deps.setQueueIdx(cur - 1);
      } else if (idx === cur) {
        deps.setQueue(copy);
        const nextIdx = Math.min(cur, copy.length - 1);
        deps.setQueueIdx(nextIdx);
        deps.playQueue(copy, nextIdx);
      } else {
        deps.setQueue(copy);
      }
      deps.setPreloadedTrackId(-1);
      deps.savePlaybackState(true);
      openQueueViewPanel(deps);
    });
    deps.panelBody.appendChild(row);
  });
}
