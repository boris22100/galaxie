package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func hasColumn(t *testing.T, conn *sql.DB, table, col string) bool {
	t.Helper()
	rows, err := conn.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s): %v", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		if name == col {
			return true
		}
	}
	return false
}

func TestOpenAndMigrate(t *testing.T) {
	dir := t.TempDir()
	conn, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() failed: %v", err)
	}
	defer conn.Close()

	var version int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != LatestSchemaVersion {
		t.Fatalf("expected user_version=%d, got %d", LatestSchemaVersion, version)
	}

	for _, legacy := range []string{"is_favorite", "play_count", "last_played_at"} {
		if hasColumn(t, conn, "tracks", legacy) {
			t.Fatalf("legacy column tracks.%s should not exist on fresh DB", legacy)
		}
	}
}

func TestUpgradeFromLegacy095(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "galaxie.db")

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open legacy: %v", err)
	}
	legacySchema := `
	CREATE TABLE artists (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, sort_name TEXT NOT NULL);
	CREATE TABLE albums (id INTEGER PRIMARY KEY, artist_id INTEGER NOT NULL, title TEXT NOT NULL, genre TEXT DEFAULT 'Inconnu', cover_hash TEXT DEFAULT '', created_at DATETIME DEFAULT CURRENT_TIMESTAMP, UNIQUE(artist_id, title));
	CREATE TABLE tracks (
		id INTEGER PRIMARY KEY, album_id INTEGER NOT NULL, artist_id INTEGER NOT NULL,
		title TEXT NOT NULL, track_num INTEGER NOT NULL DEFAULT 0, duration_ms INTEGER NOT NULL DEFAULT 0,
		file_path TEXT NOT NULL UNIQUE, file_size INTEGER NOT NULL, file_mtime INTEGER NOT NULL, format TEXT NOT NULL,
		is_favorite INTEGER NOT NULL DEFAULT 0, play_count INTEGER NOT NULL DEFAULT 0, last_played_at DATETIME
	);
	INSERT INTO artists (id, name, sort_name) VALUES (1, 'AC/DC', 'AC/DC');
	INSERT INTO albums (id, artist_id, title) VALUES (1, 1, 'Back In Black');
	INSERT INTO tracks (id, album_id, artist_id, title, file_path, file_size, file_mtime, format, is_favorite, play_count)
	VALUES (1, 1, 1, 'Hells Bells', '/music/hells.flac', 1024, 1700000000, 'flac', 1, 5);
	`
	if _, err := raw.Exec(legacySchema); err != nil {
		t.Fatalf("seed legacy db: %v", err)
	}
	raw.Close()

	conn, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() upgrade failed: %v", err)
	}
	defer conn.Close()

	var version int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != LatestSchemaVersion {
		t.Fatalf("expected user_version=%d after upgrade, got %d", LatestSchemaVersion, version)
	}

	for _, legacy := range []string{"is_favorite", "play_count", "last_played_at"} {
		if hasColumn(t, conn, "tracks", legacy) {
			t.Fatalf("legacy column tracks.%s should be dropped after upgrade", legacy)
		}
	}

	var title string
	if err := conn.QueryRow(`SELECT title FROM tracks WHERE id = 1`).Scan(&title); err != nil || title != "Hells Bells" {
		t.Fatalf("expected existing track to be preserved, got title=%q err=%v", title, err)
	}
}
