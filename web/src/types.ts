export interface Album { id: number; artist_id: number; title: string; artist: string; year?: number; genre: string; cover_hash: string; artist_image_hash?: string; }

export interface Track { id: number; album_id: number; title: string; artist: string; album: string; cover_hash: string; track_num: number; disc_num?: number; duration_ms: number; format: string; sample_rate?: number; bit_depth?: number; replaygain_db?: number; replaygain_album_db?: number; is_favorite: boolean; }

export interface Playlist { id: number; name: string; track_count: number; }

export type ReplayGainMode = 'off' | 'track' | 'album';

export type SleepMode = 'off' | 'end-of-track' | 'countdown';

export interface PendingSyncAction {
  type: 'play' | 'favorite';
  trackId: number;
  ts: number;
}

export interface AuthUser { id: number; username: string; role: string; }

export interface LyricLine { time: number; text: string; }
