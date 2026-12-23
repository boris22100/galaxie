async function renderStoryPng(title: string, artist: string, coverSrc: string): Promise<Blob | null> {
  const w = 1080;
  const h = 1920;
  const canvas = document.createElement('canvas');
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext('2d');
  if (!ctx) return null;

  const img = await new Promise<HTMLImageElement | null>((resolve) => {
    if (!coverSrc) return resolve(null);
    const el = new Image();
    el.crossOrigin = 'anonymous';
    el.onload = () => resolve(el);
    el.onerror = () => resolve(null);
    el.src = coverSrc;
  });

  if (img) {
    ctx.save();
    ctx.filter = 'blur(42px) brightness(0.55)';
    ctx.drawImage(img, -80, -80, w + 160, h + 160);
    ctx.restore();
  } else {
    ctx.fillStyle = '#0a2026';
    ctx.fillRect(0, 0, w, h);
  }

  ctx.fillStyle = '#ffffff';
  ctx.font = 'bold 44px system-ui, -apple-system, sans-serif';
  ctx.fillText('GALAXIE', 130, 430);

  // Carte blanche arrondie
  const r = 28;
  const x = 120, y = 470, cw = 840, ch = 1050;
  ctx.fillStyle = '#ffffff';
  ctx.beginPath();
  ctx.roundRect(x, y, cw, ch, r);
  ctx.fill();

  // Pochette nette
  const ax = 156, ay = 506, as = 768;
  ctx.save();
  ctx.beginPath();
  ctx.roundRect(ax, ay, as, as, 18);
  ctx.clip();
  if (img) {
    ctx.drawImage(img, ax, ay, as, as);
  } else {
    ctx.fillStyle = '#142d34';
    ctx.fillRect(ax, ay, as, as);
  }
  ctx.restore();

  // Titre & artiste
  ctx.textAlign = 'center';
  ctx.fillStyle = '#12161a';
  ctx.font = 'bold 46px system-ui, -apple-system, sans-serif';
  const safeTitle = title.length > 28 ? `${title.slice(0, 27)}…` : title;
  ctx.fillText(safeTitle, w / 2, 1375);

  ctx.fillStyle = '#5a626a';
  ctx.font = '34px system-ui, -apple-system, sans-serif';
  const sub = artist ? `Titre par ${artist}` : 'Galaxie';
  ctx.fillText(sub.length > 36 ? `${sub.slice(0, 35)}…` : sub, w / 2, 1445);

  return new Promise((resolve) => canvas.toBlob((b) => resolve(b), 'image/png', 0.95));
}

export function initWebStoryShare(): void {
  document.addEventListener('click', async (ev) => {
    const target = ev.target as HTMLElement | null;
    if (!target) return;
    const cover = target.closest('.player-cover, .mini-cover, #player-cover, [data-share-cover]') as HTMLElement | null;
    if (!cover) return;

    const imgEl = cover.tagName === 'IMG' ? (cover as HTMLImageElement) : cover.querySelector('img');
    const coverSrc = imgEl?.currentSrc || imgEl?.src || '';
    const title =
      document.querySelector('#player-title, .player-title, .track-title')?.textContent?.trim() || 'Galaxie';
    const artist =
      document.querySelector('#player-artist, .player-artist, .track-artist')?.textContent?.trim() || '';

    const blob = await renderStoryPng(title, artist, coverSrc);
    if (!blob) return;

    const file = new File([blob], 'galaxie-story.png', { type: 'image/png' });
    if (navigator.canShare && navigator.canShare({ files: [file] })) {
      try {
        await navigator.share({ title, text: `${title} — ${artist}`, files: [file] });
        return;
      } catch {
        // Repli sur téléchargement si annulé/refusé
      }
    }

    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'galaxie-story.png';
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  });
}
