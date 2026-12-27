import type { Album, Track } from '../types';
import { hiResBadge } from '../utils/format';

export interface SearchViewDeps {
  openPanel: (title: string) => void;
  panelBody: HTMLElement;
  openAlbumTracks: (albumId: number) => void;
  playQueue: (tracks: Track[], index: number) => void;
  escapeHtml: (s: string) => string;
}

export function openSearchViewPanel(deps: SearchViewDeps): void {
  deps.openPanel('Rechercher');
  deps.panelBody.innerHTML = `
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
        row.innerHTML = `<div class="list-title">${deps.escapeHtml(al.title)}</div><div class="list-sub">${deps.escapeHtml(al.artist)}${al.year ? ' · ' + al.year : ''}</div>`;
        row.addEventListener('click', () => deps.openAlbumTracks(al.id));
        results.appendChild(row);
      });
    }

    if (filteredTracks.length) {
      results.innerHTML += `<div class="search-section">TITRES (${filteredTracks.length})</div>`;
      filteredTracks.forEach((t: Track, idx: number) => {
        const row = document.createElement('div');
        row.className = 'list-row';
        row.innerHTML = `<div class="list-meta"><div class="list-title">${deps.escapeHtml(t.title)}</div><div class="list-sub">${deps.escapeHtml(t.artist)} — ${deps.escapeHtml(t.album)} ${hiResBadge(t)} · ${(t.format || '').toUpperCase()}</div></div>`;
        row.addEventListener('click', () => deps.playQueue(filteredTracks, idx));
        results.appendChild(row);
      });
    }

    if (!(activeFilter === 'all' && lastData.albums?.length) && !filteredTracks.length) {
      results.innerHTML = '<div class="list-sub">Aucun résultat pour ce filtre.</div>';
    }
  };

  deps.panelBody.querySelectorAll('[data-sfilter]').forEach(btn => {
    btn.addEventListener('click', () => {
      activeFilter = (btn as HTMLElement).dataset.sfilter || 'all';
      deps.panelBody.querySelectorAll('[data-sfilter]').forEach(b => {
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
