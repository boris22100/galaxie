package db

import (
	"database/sql"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type migration struct {
	version int
	name    string
	up      func(tx *sql.Tx) error
}

// LatestSchemaVersion est la version courante du schéma SQLite (PRAGMA user_version).
const LatestSchemaVersion = 2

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

func columnExists(tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func addColumnIfMissing(tx *sql.Tx, table, column, definition string) error {
	exists, err := columnExists(tx, table, column)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = tx.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, definition))
	return err
}

func dropColumnIfExists(tx *sql.Tx, table, column string) error {
	exists, err := columnExists(tx, table, column)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	_, err = tx.Exec(fmt.Sprintf(`ALTER TABLE %s DROP COLUMN %s`, table, column))
	return err
}

var migrations = []migration{
	{
		version: 1,
		name:    "initial_schema_and_backfill",
		up: func(tx *sql.Tx) error {
			schema := `
			CREATE TABLE IF NOT EXISTS users (
				id            INTEGER PRIMARY KEY,
				username      TEXT NOT NULL UNIQUE,
				password_hash TEXT NOT NULL,
				role          TEXT NOT NULL DEFAULT 'user',
				created_at    DATETIME DEFAULT CURRENT_TIMESTAMP
			);

			CREATE TABLE IF NOT EXISTS sessions (
				token_hash   TEXT PRIMARY KEY,
				user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				expires_at   DATETIME NOT NULL,
				created_at   DATETIME DEFAULT CURRENT_TIMESTAMP,
				user_agent   TEXT NOT NULL DEFAULT '',
				last_seen_at TEXT NOT NULL DEFAULT ''
			);

			CREATE TABLE IF NOT EXISTS artists (
				id         INTEGER PRIMARY KEY,
				name       TEXT NOT NULL UNIQUE,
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
				id                  INTEGER PRIMARY KEY,
				album_id            INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
				artist_id           INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
				title               TEXT NOT NULL,
				track_num           INTEGER NOT NULL DEFAULT 0,
				disc_num            INTEGER NOT NULL DEFAULT 1,
				duration_ms         INTEGER NOT NULL DEFAULT 0,
				file_path           TEXT NOT NULL UNIQUE,
				file_size           INTEGER NOT NULL,
				file_mtime          INTEGER NOT NULL,
				format              TEXT NOT NULL,
				sample_rate         INTEGER NOT NULL DEFAULT 0,
				bit_depth           INTEGER NOT NULL DEFAULT 0,
				replaygain_db       REAL NOT NULL DEFAULT 0,
				replaygain_album_db REAL NOT NULL DEFAULT 0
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
				endpoint TEXT NOT NULL DEFAULT '[https://api.listenbrainz.org](https://api.listenbrainz.org)',
				token    TEXT NOT NULL DEFAULT '',
				enabled  INTEGER NOT NULL DEFAULT 0
			);

			CREATE TABLE IF NOT EXISTS shares (
				token      TEXT PRIMARY KEY,
				user_id    INTEGER NOT NULL,
				kind       TEXT NOT NULL,
				target_id  INTEGER NOT NULL,
				expires_at TEXT,
				created_at TEXT NOT NULL
			);


			`
			if _, err := tx.Exec(schema); err != nil {
				return err
			}

			// Rattrapage idempotent des colonnes ajoutées avant l'introduction des migrations versionnées.
			backfills := [][3]string{
				{"sessions", "user_agent", "TEXT NOT NULL DEFAULT ''"},
				{"sessions", "last_seen_at", "TEXT NOT NULL DEFAULT ''"},
				{"tracks", "sample_rate", "INTEGER NOT NULL DEFAULT 0"},
				{"tracks", "bit_depth", "INTEGER NOT NULL DEFAULT 0"},
				{"tracks", "disc_num", "INTEGER NOT NULL DEFAULT 1"},
				{"tracks", "replaygain_db", "REAL NOT NULL DEFAULT 0"},
				{"tracks", "replaygain_album_db", "REAL NOT NULL DEFAULT 0"},
				{"albums", "year", "INTEGER DEFAULT 0"},
				{"albums", "is_custom", "INTEGER NOT NULL DEFAULT 0"},
				{"playlists", "user_id", "INTEGER NOT NULL DEFAULT 1"},
				{"artists", "image_hash", "TEXT DEFAULT ''"},
			}
			for _, b := range backfills {
				if err := addColumnIfMissing(tx, b[0], b[1], b[2]); err != nil {
					return err
				}
			}

			indexes := `
			CREATE INDEX IF NOT EXISTS idx_tracks_album ON tracks(album_id, disc_num, track_num);
			CREATE INDEX IF NOT EXISTS idx_sessions_exp ON sessions(expires_at);
			CREATE INDEX IF NOT EXISTS idx_playlists_user ON playlists(user_id);
			`
			if _, err := tx.Exec(indexes); err != nil {
				return err
			}
			return nil
		},
	},
	{
		version: 2,
		name:    "drop_legacy_track_columns",
		up: func(tx *sql.Tx) error {
			for _, col := range []string{"is_favorite", "play_count", "last_played_at"} {
				if err := dropColumnIfExists(tx, "tracks", col); err != nil {
					return err
				}
			}
			return nil
		},
	},
}

func migrate(conn *sql.DB) error {
	var current int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}

	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		tx, err := conn.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d (%s): %w", m.version, m.name, err)
		}
		if err := m.up(tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, m.version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version=%d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d (%s): %w", m.version, m.name, err)
		}
		current = m.version
	}
	return nil
}
