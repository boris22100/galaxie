import type { Track } from '../types';

export function calcTrackGainFactor(t: Track | undefined, rgMode: string, rgPreampDb: number): number {
  if (rgMode === 'off' || !t) return 1;
  const rawDb = rgMode === 'album'
    ? (t.replaygain_album_db && Math.abs(t.replaygain_album_db) >= 0.05 ? t.replaygain_album_db : (t.replaygain_db || 0))
    : (t.replaygain_db && Math.abs(t.replaygain_db) >= 0.05 ? t.replaygain_db : (t.replaygain_album_db || 0));
  const totalDb = rawDb + rgPreampDb;
  if (Math.abs(totalDb) < 0.05) return 1;
  const linear = Math.pow(10, totalDb / 20);
  return Math.max(0.08, Math.min(1.0, linear));
}

export function calcTargetVolume(t: Track | undefined, rgMode: string, rgPreampDb: number, playerVolume: HTMLInputElement | null): number {
  const baseVol = Number(playerVolume?.value || localStorage.getItem('galaxie-volume') || '1');
  return Math.max(0, Math.min(1, baseVol * calcTrackGainFactor(t, rgMode, rgPreampDb)));
}
