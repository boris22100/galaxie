package scanner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

// G1 : si le dossier musique est vide ou non monté alors que la base
// contient des pistes, le scan ne doit RIEN supprimer.
func TestScanDoesNotWipeOnEmptyMusicDir(t *testing.T) {
	dataDir := t.TempDir()
	musicDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	// Base peuplée manuellement (comme après un premier scan réussi).
	if _, err := conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('A', 'a')`); err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (1, 'AL', 2020, 'Rock')`); err != nil {
		t.Fatalf("insert album: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO tracks (album_id, artist_id, title, file_path, file_size, file_mtime, format) VALUES (1, 1, 'T1', '/music/a.flac', 100, 100, 'flac')`); err != nil {
		t.Fatalf("insert track: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO playlists (user_id, name) VALUES (1, 'P')`); err != nil {
		t.Fatalf("insert playlist: %v", err)
	}

	// Dossier musique vide (volume non monté simulé) : le scan ne doit
	// supprimer aucune piste ni vider les playlists.
	if _, err := ScanDir(conn, musicDir, dataDir, false); err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	var nTracks, nPlaylists int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&nTracks)
	_ = conn.QueryRow(`SELECT COUNT(*) FROM playlists`).Scan(&nPlaylists)
	if nTracks != 1 || nPlaylists != 1 {
		t.Fatalf("purge indésirable : tracks=%d playlists=%d", nTracks, nPlaylists)
	}
}

// G1 : un sous-dossier illisible ne doit pas provoquer de purge
// (les erreurs de parcours remontent et désactivent la suppression).
func TestScanDoesNotWipeOnUnreadableSubdir(t *testing.T) {
	dataDir := t.TempDir()
	musicDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('A', 'a')`); err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (1, 'AL', 2020, 'Rock')`); err != nil {
		t.Fatalf("insert album: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO tracks (album_id, artist_id, title, file_path, file_size, file_mtime, format) VALUES (1, 1, 'T1', ?, 100, 100, 'flac')`, filepath.Join(musicDir, "a.flac")); err != nil {
		t.Fatalf("insert track: %v", err)
	}

	// Sous-dossier illisible (root uniquement — les tests ne tournent pas
	// en root dans la CI).
	secret := filepath.Join(musicDir, "secret")
	if err := os.MkdirAll(secret, 0o000); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o755) })

	if _, err := ScanDir(conn, musicDir, dataDir, false); err != nil {
		// Une erreur peut être retournée, mais aucune piste ne doit disparaître.
		t.Logf("ScanDir a retourné une erreur (attendu) : %v", err)
	}
	var nTracks int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&nTracks)
	if nTracks != 1 {
		t.Fatalf("purge indésirable malgré l'erreur de parcours : tracks=%d", nTracks)
	}
}

// G4 : les répertoires (même portant une extension audio) ne sont pas indexés.
func TestScanSkipsNonRegularEntries(t *testing.T) {
	dataDir := t.TempDir()
	musicDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	// Un répertoire nommé comme un fichier audio ne doit pas être traité
	// comme une piste.
	if err := os.MkdirAll(filepath.Join(musicDir, "fake.flac"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if _, err := ScanDir(conn, musicDir, dataDir, false); err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	var nTracks int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&nTracks)
	if nTracks != 0 {
		t.Fatalf("un répertoire a été indexé comme piste : tracks=%d", nTracks)
	}
}
