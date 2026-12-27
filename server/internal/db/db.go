package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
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
const LatestSchemaVersion = 4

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
	{
		// G6/G7 : AUTOINCREMENT sur users et playlists (pas de réattribution d'id),
		// clés étrangères vers users(id) ON DELETE CASCADE sur playlists, shares,
		// user_favorites et user_plays, et purge des orphelins avant reconstruction.
		version: 3,
		name:    "user_integrity_autoincrement_cascades",
		up: func(tx *sql.Tx) error {
			stmts := []string{
				`DELETE FROM playlists WHERE user_id NOT IN (SELECT id FROM users)`,
				`DELETE FROM shares WHERE user_id NOT IN (SELECT id FROM users)`,
				`DELETE FROM user_favorites WHERE user_id NOT IN (SELECT id FROM users)`,
				`DELETE FROM user_plays WHERE user_id NOT IN (SELECT id FROM users)`,
				`DELETE FROM sessions WHERE user_id NOT IN (SELECT id FROM users)`,
				`DELETE FROM shares WHERE kind = 'playlist' AND target_id NOT IN (SELECT id FROM playlists)`,
				`DELETE FROM shares WHERE kind = 'album' AND target_id NOT IN (SELECT id FROM albums)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}

			rebuilds := []string{
				`CREATE TABLE users_new (
					id            INTEGER PRIMARY KEY AUTOINCREMENT,
					username      TEXT NOT NULL UNIQUE,
					password_hash TEXT NOT NULL,
					role          TEXT NOT NULL DEFAULT 'user',
					created_at    DATETIME DEFAULT CURRENT_TIMESTAMP
				)`,
				`INSERT INTO users_new (id, username, password_hash, role, created_at)
					SELECT id, username, password_hash, role, created_at FROM users`,
				`DROP TABLE users`,
				`ALTER TABLE users_new RENAME TO users`,
				`CREATE TABLE playlists_new (
					id         INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					name       TEXT NOT NULL,
					created_at DATETIME DEFAULT CURRENT_TIMESTAMP
				)`,
				`INSERT INTO playlists_new (id, user_id, name, created_at)
					SELECT id, user_id, name, created_at FROM playlists`,
				`DROP TABLE playlists`,
				`ALTER TABLE playlists_new RENAME TO playlists`,
				`CREATE TABLE shares_new (
					token      TEXT PRIMARY KEY,
					user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					kind       TEXT NOT NULL,
					target_id  INTEGER NOT NULL,
					expires_at TEXT,
					created_at TEXT NOT NULL
				)`,
				`INSERT INTO shares_new (token, user_id, kind, target_id, expires_at, created_at)
					SELECT token, user_id, kind, target_id, expires_at, created_at FROM shares`,
				`DROP TABLE shares`,
				`ALTER TABLE shares_new RENAME TO shares`,
				`CREATE TABLE user_favorites_new (
					user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					track_id   INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
					created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
					PRIMARY KEY (user_id, track_id)
				)`,
				`INSERT INTO user_favorites_new (user_id, track_id, created_at)
					SELECT user_id, track_id, created_at FROM user_favorites`,
				`DROP TABLE user_favorites`,
				`ALTER TABLE user_favorites_new RENAME TO user_favorites`,
				`CREATE TABLE user_plays_new (
					user_id        INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					track_id       INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
					play_count     INTEGER NOT NULL DEFAULT 1,
					last_played_at DATETIME DEFAULT CURRENT_TIMESTAMP,
					PRIMARY KEY (user_id, track_id)
				)`,
				`INSERT INTO user_plays_new (user_id, track_id, play_count, last_played_at)
					SELECT user_id, track_id, play_count, last_played_at FROM user_plays`,
				`DROP TABLE user_plays`,
				`ALTER TABLE user_plays_new RENAME TO user_plays`,
				`CREATE INDEX IF NOT EXISTS idx_playlists_user ON playlists(user_id)`,
			}
			for _, q := range rebuilds {
				if _, err := tx.Exec(q); err != nil {
					return fmt.Errorf("rebuild: %w", err)
				}
			}
			return nil
		},
	},
	{
		version: 4,
		name:    "app_secrets",
		up: func(tx *sql.Tx) error {
			// Stockage des secrets serveur persistés (ex. clé de signature des
			// URL de pochettes pour les clients externes type Android Auto).
			_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS app_secrets (
				key   TEXT PRIMARY KEY,
				value TEXT NOT NULL
			)`)
			return err
		},
	},
}

func migrate(conn *sql.DB) error {
	var current int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}

	// Les reconstructions de tables (migration 3) exigent de désactiver
	// temporairement le contrôle des clés étrangères. Ce PRAGMA étant sans
	// effet à l'intérieur d'une transaction, il est géré ici, hors transaction.
	if _, err := conn.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("disable foreign_keys: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(`PRAGMA foreign_keys = ON`)
	}()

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

// GetOrCreateSecret retourne le secret persisté sous la clé donnée, en le
// générant (32 octets aléatoires, hex) au premier accès. Utilisé pour les
// secrets qui doivent survivre aux redémarrages (ex. signature des URL de
// pochettes) sans dépendre d'une variable d'environnement.
func GetOrCreateSecret(conn *sql.DB, key string) (string, error) {
	var value string
	err := conn.QueryRow(`SELECT value FROM app_secrets WHERE key = ?`, key).Scan(&value)
	if err == nil && value != "" {
		return value, nil
	}
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate secret: %w", err)
	}
	value = hex.EncodeToString(raw)
	if _, err := conn.Exec(`INSERT INTO app_secrets (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO NOTHING`, key, value); err != nil {
		return "", err
	}
	// Relit : un autre process a pu insérer en même temps.
	if err := conn.QueryRow(`SELECT value FROM app_secrets WHERE key = ?`, key).Scan(&value); err != nil {
		return "", err
	}
	return value, nil
}
