package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestCatalogBrowseAndStats(t *testing.T) {
	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	resArt, err := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Pearl Jam', 'Pearl Jam')`)
	if err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	artID, _ := resArt.LastInsertId()

	resAlb, err := conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Dark Matter', 2024, 'Rock; Grunge')`, artID)
	if err != nil {
		t.Fatalf("insert album: %v", err)
	}
	albID, _ := resAlb.LastInsertId()

	_, err = conn.Exec(`INSERT INTO tracks (album_id, artist_id, title, track_num, duration_ms, file_path, format, file_size, file_mtime) VALUES (?, ?, 'Wreckage', 1, 300000, '/music/wreckage.flac', 'flac', 8192, 1700000000)`, albID, artID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}

	srv := &Server{DB: conn, MusicDir: t.TempDir(), DataDir: dataDir}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	endpoints := []string{
		"/api/v1/globe",
		"/api/v1/albums/" + itoa64(albID),
		"/api/v1/artists",
		"/api/v1/artists/" + itoa64(artID) + "/albums",
		"/api/v1/genres",
		"/api/v1/genres/Rock/albums",
		"/api/v1/years",
		"/api/v1/years/2024/albums",
		"/api/v1/tracks",
		"/api/v1/tracks/random",
		"/api/v1/stats",
	}

	for _, ep := range endpoints {
		t.Run(ep, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, ep, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status=%d body=%s", ep, rec.Code, rec.Body.String())
			}
			var payload any
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("GET %s invalid JSON: %v", ep, err)
			}
		})
	}
}
