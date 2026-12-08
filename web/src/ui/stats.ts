import type { Album } from '../types';
import { escapeHtml, formatListeningDuration } from '../utils/format';

export interface StatsOrbitItem {
  title: string;
  sub: string;
  coverHash?: string;
  onClick: () => void;
}

export interface StatsViewDeps {
  openPanel: (title: string) => void;
  panelBody: HTMLElement;
  showOrbitScene: (centerLabel: string, subLabel: string, items: StatsOrbitItem[], centerImageHash?: string) => void;
  openAlbumTracks: (albumId: number) => Promise<void> | void;
}

export async function openStatsViewPanel(deps: StatsViewDeps) {
  const s = await fetch('/api/v1/stats').then(r => r.json());
  deps.openPanel('Statistiques');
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

  deps.panelBody.innerHTML = `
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
        deps.showOrbitScene(ar.name, `${albums.length} album(s)`, albums.map(al => ({
          title: al.title, sub: al.genre, coverHash: al.cover_hash, onClick: () => deps.openAlbumTracks(al.id),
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
      row.addEventListener('click', () => deps.openAlbumTracks(al.id));
      topsBox.appendChild(row);
    });
  }
}
