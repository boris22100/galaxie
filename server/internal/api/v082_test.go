package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestPublicShareLifecycle(t *testing.T) {
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	// Migration v3 : FK shares/playlists -> users.
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if _, err := database.Exec(`INSERT INTO artists(id, name, sort_name) VALUES(1, 'Nine Inch Nails', 'nine inch nails')`); err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO albums(id, artist_id, title, year, genre) VALUES(1, 1, 'The Fragile', 1999, 'Industrial')`); err != nil {
		t.Fatalf("insert album: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO tracks(id, album_id, artist_id, title, file_path, file_size, file_mtime, format, duration_ms) VALUES(1, 1, 1, 'Somewhat Damaged', '/tmp/fake.flac', 1024, 1700000000, 'flac', 271000)`); err != nil {
		t.Fatalf("insert track: %v", err)
	}

	srv := &Server{DB: database, DataDir: t.TempDir()}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	body := bytes.NewBufferString(`{"kind":"album","target_id":1,"expires_in_hours":24}`)
	req := httptest.NewRequest("POST", "/api/v1/shares", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("create share status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Token == "" {
		t.Fatalf("invalid token response: %s", rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest("GET", "/api/v1/public/shares/"+created.Token, nil))
	if rec2.Code != 200 {
		t.Fatalf("public share data status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, httptest.NewRequest("DELETE", "/api/v1/shares/"+created.Token, nil))
	if rec3.Code != 200 {
		t.Fatalf("delete share status=%d", rec3.Code)
	}

	rec4 := httptest.NewRecorder()
	mux.ServeHTTP(rec4, httptest.NewRequest("GET", "/api/v1/public/shares/"+created.Token, nil))
	if rec4.Code != 404 {
		t.Fatalf("expected 404 after revoke, got %d", rec4.Code)
	}
}
