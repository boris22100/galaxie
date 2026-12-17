package db

import (
	"testing"
)

// Vérifie que le DELETE d'un utilisateur ne réattribue pas son id
// (AUTOINCREMENT, G6/G7) et que les données liées sont supprimées en cascade.
func TestNoIDReuseAfterDeleteUser(t *testing.T) {
	conn, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	res, err := conn.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('alice', 'hash', 'admin')`)
	if err != nil {
		t.Fatalf("insert alice: %v", err)
	}
	id1, _ := res.LastInsertId()

	// Données liées à alice
	if _, err := conn.Exec(`INSERT INTO playlists (user_id, name) VALUES (?, 'Mix')`, id1); err != nil {
		t.Fatalf("insert playlist: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO shares (token, user_id, kind, target_id, created_at) VALUES ('tok', ?, 'playlist', 1, '2026-01-01T00:00:00Z')`, id1); err != nil {
		t.Fatalf("insert share: %v", err)
	}

	if _, err := conn.Exec(`DELETE FROM users WHERE id = ?`, id1); err != nil {
		t.Fatalf("delete alice: %v", err)
	}

	// La playlist et le partage doivent avoir été supprimés en cascade.
	var nPlaylists, nShares int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM playlists`).Scan(&nPlaylists)
	_ = conn.QueryRow(`SELECT COUNT(*) FROM shares`).Scan(&nShares)
	if nPlaylists != 0 || nShares != 0 {
		t.Fatalf("cascade non appliquée : playlists=%d shares=%d", nPlaylists, nShares)
	}

	// Un nouvel utilisateur ne doit PAS réutiliser l'id supprimé.
	res2, err := conn.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('bob', 'hash', 'user')`)
	if err != nil {
		t.Fatalf("insert bob: %v", err)
	}
	id2, _ := res2.LastInsertId()
	if id2 <= id1 {
		t.Fatalf("id réutilisé après suppression : ancien=%d nouveau=%d", id1, id2)
	}
}
