package db

import (
	"database/sql"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func Open(dataDir string) (*sql.DB, error) {
	dbPath := filepath.Join(dataDir, "galaxie.db")
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", dbPath)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(8)
	conn.SetMaxIdleConns(4)
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func migrate(conn *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id            INTEGER PRIMARY KEY,
		username      TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		role          TEXT NOT NULL DEFAULT 'user',
		created_at    DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS sessions (
		token_hash TEXT ,
                user_agent TEXT NOT NULL DEFAULT '',
                last_seen_at TEXT NOT NULL DEFAULT ''
        PRIMARY KEY,
		user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at DATETIME NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS artists (
		id        INTEGER PRIMARY KEY,
		name      TEXT NOT NULL UNIQUE,
		sort_name  TEXT NOT NULL,
		image_hash TEXT DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS albums (
		id         INTEGER PRIMARY KEY,
		artist_id  INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
		title      TEXT NOT NULL,
		year       INTEGER DEFAULT 0,
		genre      TEXT DEFAULT 'Inconnu',
		cover_hash TEXT DEFAULT '',
		is_custom  INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(artist_id, title)
	);

	CREATE TABLE IF NOT EXISTS tracks (
		id             INTEGER PRIMARY KEY,
		album_id       INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
		artist_id      INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
		title          TEXT NOT NULL,
		track_num      INTEGER NOT NULL DEFAULT 0,
		disc_num       INTEGER NOT NULL DEFAULT 1,
		duration_ms    INTEGER NOT NULL DEFAULT 0,
		file_path      TEXT NOT NULL UNIQUE,
		file_size      INTEGER NOT NULL,
		file_mtime     INTEGER NOT NULL,
		format         TEXT NOT NULL,
                sample_rate    INTEGER NOT NULL DEFAULT 0,
                bit_depth      INTEGER NOT NULL DEFAULT 0,
		replaygain_db       REAL NOT NULL DEFAULT 0,
		replaygain_album_db REAL NOT NULL DEFAULT 0,
		is_favorite    INTEGER NOT NULL DEFAULT 0,
		play_count     INTEGER NOT NULL DEFAULT 0,
		last_played_at DATETIME
	);

	CREATE TABLE IF NOT EXISTS playlists (
		id         INTEGER PRIMARY KEY,
		user_id    INTEGER NOT NULL DEFAULT 1,
		name       TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS playlist_tracks (
		playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
		track_id    INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
		position    INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (playlist_id, track_id)
	);

	CREATE TABLE IF NOT EXISTS user_favorites (
		user_id    INTEGER NOT NULL,
		track_id   INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (user_id, track_id)
	);

	CREATE TABLE IF NOT EXISTS user_plays (
		user_id        INTEGER NOT NULL,
		track_id       INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
		play_count     INTEGER NOT NULL DEFAULT 1,
		last_played_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (user_id, track_id)
	);

	CREATE TABLE IF NOT EXISTS user_scrobble_settings (
		user_id  INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
		provider TEXT NOT NULL DEFAULT 'listenbrainz',
		endpoint TEXT NOT NULL DEFAULT 'https://api.listenbrainz.org',
		token    TEXT NOT NULL DEFAULT '',
		enabled  INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS shares (
		token TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL,
		kind TEXT NOT NULL,
		target_id INTEGER NOT NULL,
		expires_at TEXT,
		created_at TEXT NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_tracks_album ON tracks(album_id, disc_num, track_num);
	CREATE INDEX IF NOT EXISTS idx_sessions_exp ON sessions(expires_at);
	`
	if _, err := conn.Exec(schema); err != nil {
		return err
	}

	alters := []string{
		`ALTER TABLE sessions ADD COLUMN user_agent TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sessions ADD COLUMN last_seen_at TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tracks ADD COLUMN is_favorite INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN play_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN sample_rate INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN bit_depth INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN disc_num INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE tracks ADD COLUMN replaygain_db REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN replaygain_album_db REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE albums ADD COLUMN year INTEGER DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN last_played_at DATETIME`,
		`ALTER TABLE playlists ADD COLUMN user_id INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE artists ADD COLUMN image_hash TEXT DEFAULT ''`,
		`ALTER TABLE albums ADD COLUMN is_custom INTEGER NOT NULL DEFAULT 0`,
	}
	for _, q := range alters {
		_, _ = conn.Exec(q)
	}
	_, err := conn.Exec(`CREATE INDEX IF NOT EXISTS idx_playlists_user ON playlists(user_id)`)
	return err
}
