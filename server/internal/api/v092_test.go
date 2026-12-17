package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/boris22100/galaxie/internal/db"
)

func TestPlaylistLifecycleAndCacheHelpers(t *testing.T) {
	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	// Migration v3 : FK playlists -> users.
	if _, err := conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	resArt, err := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Test Artist', 'Test Artist')`)
	if err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	artID, err := resArt.LastInsertId()
	if err != nil {
		t.Fatalf("artist lastInsertId: %v", err)
	}

	resAlb, err := conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Test Album', 2026, 'Ambient')`, artID)
	if err != nil {
		t.Fatalf("insert album: %v", err)
	}
	albID, err := resAlb.LastInsertId()
	if err != nil {
		t.Fatalf("album lastInsertId: %v", err)
	}

	resT1, err := conn.Exec(`INSERT INTO tracks (album_id, artist_id, title, track_num, duration_ms, file_path, format, file_size, file_mtime) VALUES (?, ?, 'Track 1', 1, 180000, '/music/t1.flac', 'flac', 1024, 1700000000)`, albID, artID)
	if err != nil {
		t.Fatalf("insert track 1: %v", err)
	}
	resT2, err := conn.Exec(`INSERT INTO tracks (album_id, artist_id, title, track_num, duration_ms, file_path, format, file_size, file_mtime) VALUES (?, ?, 'Track 2', 2, 200000, '/music/t2.flac', 'flac', 2048, 1700000001)`, albID, artID)
	if err != nil {
		t.Fatalf("insert track 2: %v", err)
	}
	t1, _ := resT1.LastInsertId()
	t2, _ := resT2.LastInsertId()

	srv := &Server{DB: conn, MusicDir: t.TempDir(), DataDir: dataDir}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	bodyCreate, _ := json.Marshal(map[string]string{"name": "Session Rance"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/playlists", bytes.NewReader(bodyCreate))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("create playlist failed: %d (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ID == 0 {
		t.Fatalf("expected non-zero playlist id")
	}

	for _, tid := range []int64{t1, t2} {
		b, _ := json.Marshal(map[string]int64{"track_id": tid})
		rAdd := httptest.NewRequest(http.MethodPost, "/api/v1/playlists/"+itoa64(created.ID)+"/tracks", bytes.NewReader(b))
		wAdd := httptest.NewRecorder()
		mux.ServeHTTP(wAdd, rAdd)
		if wAdd.Code != http.StatusOK {
			t.Fatalf("add track %d failed: %d (%s)", tid, wAdd.Code, wAdd.Body.String())
		}
	}

	bOrd, _ := json.Marshal(map[string][]int64{"track_ids": {t2, t1}})
	rOrd := httptest.NewRequest(http.MethodPut, "/api/v1/playlists/"+itoa64(created.ID)+"/reorder", bytes.NewReader(bOrd))
	wOrd := httptest.NewRecorder()
	mux.ServeHTTP(wOrd, rOrd)
	if wOrd.Code != http.StatusOK {
		t.Fatalf("reorder failed: %d (%s)", wOrd.Code, wOrd.Body.String())
	}

	rDup := httptest.NewRequest(http.MethodPost, "/api/v1/playlists/"+itoa64(created.ID)+"/duplicate", nil)
	wDup := httptest.NewRecorder()
	mux.ServeHTTP(wDup, rDup)
	if wDup.Code != http.StatusOK && wDup.Code != http.StatusCreated {
		t.Fatalf("duplicate failed: %d (%s)", wDup.Code, wDup.Body.String())
	}

	rDel := httptest.NewRequest(http.MethodDelete, "/api/v1/playlists/"+itoa64(created.ID), nil)
	wDel := httptest.NewRecorder()
	mux.ServeHTTP(wDel, rDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("delete failed: %d (%s)", wDel.Code, wDel.Body.String())
	}

	p := transcodeCachePath(dataDir, t1, "192k", 1700000000)
	if filepath.Dir(p) != transcodeCacheDir(dataDir) {
		t.Fatalf("unexpected cache dir: %s", p)
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte("ogg-data"), 0o644)
	past := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(p, past, past)
	touchCacheFile(p)
	info, err := os.Stat(p)
	if err != nil || time.Since(info.ModTime()) > 5*time.Second {
		t.Fatalf("touchCacheFile did not refresh modtime")
	}

	t.Setenv("GALAXIE_TRANSCODE_CACHE_MB", "128")
	if got := transcodeCacheMaxBytes(); got != 128*1024*1024 {
		t.Fatalf("expected 128MB, got %d", got)
	}
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
