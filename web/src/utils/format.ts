import type { LyricLine, Track } from '../types';

export function escapeHtml(s: string): string {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function fmtSecClock(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '0:00';
  const total = Math.floor(sec);
  const m = Math.floor(total / 60);
  const s = String(total % 60).padStart(2, '0');
  return `${m}:${s}`;
}

export function fallbackDataUrl(title: string, sub: string, bg = '#133542'): string {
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

/// Hi-Res : au moins 24 bits ou fréquence d'échantillonnage supérieure à 48 kHz
export function isHiResTrack(t: Pick<Track, 'bit_depth' | 'sample_rate'>): boolean {
  return Boolean((t.bit_depth && t.bit_depth >= 24) || (t.sample_rate && t.sample_rate > 48000));
}

/// Badge HTML « HI-RES » (chaîne vide si la piste n'est pas Hi-Res)
export function hiResBadge(t: Pick<Track, 'bit_depth' | 'sample_rate'>): string {
  return isHiResTrack(t) ? '<span class="hires-badge">HI-RES</span>' : '';
}

export function formatAudioSpecs(t: Track): string {
  const parts: string[] = [];
  if (t.format) parts.push(t.format.toUpperCase());
  if (t.bit_depth && t.bit_depth >= 16) parts.push(`${t.bit_depth}-bit`);
  if (t.sample_rate && t.sample_rate > 0) {
    const khz = t.sample_rate % 1000 === 0 ? `${t.sample_rate / 1000} kHz` : `${(t.sample_rate / 1000).toFixed(1)} kHz`;
    parts.push(khz);
  }
  const label = parts.join(' · ');
  if (!label) return '';
  return isHiResTrack(t) ? `<span class="hires-badge">HI-RES</span> ${label}` : label;
}

export function formatListeningDuration(ms: number): string {
  const totalMin = Math.floor((ms || 0) / 60000);
  const h = Math.floor(totalMin / 60);
  const m = totalMin % 60;
  return h > 0 ? `${h}h ${String(m).padStart(2, '0')}m` : `${m} min`;
}

export function parseLrc(raw: string): LyricLine[] {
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

export function describeUserAgent(ua?: string): string {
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

export function formatLastSeen(lastSeen?: string, isCurrent?: boolean): string {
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
