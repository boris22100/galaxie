package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestSearchFavoritesRecentAndSmartPlaylists(t *testing.T) {
	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	// Migration v3 : FK user_favorites/user_plays -> users.
	if _, err := conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	resArt, err := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Zach Bryan', 'Zach Bryan')`)
	if err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	artID, _ := resArt.LastInsertId()

	resAlb, err := conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'American Heartbreak', 2022, 'Country')`, artID)
	if err != nil {
		t.Fatalf("insert album: %v", err)
	}
	albID, _ := resAlb.LastInsertId()

	resT1, err := conn.Exec(`INSERT INTO tracks (album_id, artist_id, title, track_num, duration_ms, file_path, format, file_size, file_mtime) VALUES (?, ?, 'Something in the Orange', 1, 228000, '/music/orange.flac', 'flac', 4096, 1700000000)`, albID, artID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}
	tid, _ := resT1.LastInsertId()

	srv := &Server{DB: conn, MusicDir: t.TempDir(), DataDir: dataDir}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	t.Run("search", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=Orange", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("search status=%d body=%s", rec.Code, rec.Body.String())
		}
		var res struct {
			Tracks []TrackDTO `json:"tracks"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("invalid search json: %v", err)
		}
		if len(res.Tracks) != 1 || res.Tracks[0].ID != tid {
			t.Fatalf("expected track %d in search results, got %+v", tid, res.Tracks)
		}
	})

	t.Run("favorites toggle and list", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tracks/"+itoa64(tid)+"/favorite", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("toggle favorite status=%d", rec.Code)
		}

		reqList := httptest.NewRequest(http.MethodGet, "/api/v1/favorites", nil)
		recList := httptest.NewRecorder()
		mux.ServeHTTP(recList, reqList)
		if recList.Code != http.StatusOK {
			t.Fatalf("favorites list status=%d", recList.Code)
		}
		var favs []TrackDTO
		if err := json.Unmarshal(recList.Body.Bytes(), &favs); err != nil {
			t.Fatalf("invalid favorites json: %v", err)
		}
		if len(favs) != 1 || favs[0].ID != tid {
			t.Fatalf("expected track %d in favorites, got %+v", tid, favs)
		}
	})

	t.Run("mark played and recent", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/tracks/"+itoa64(tid)+"/play", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
			t.Fatalf("mark played status=%d", rec.Code)
		}

		reqRec := httptest.NewRequest(http.MethodGet, "/api/v1/recent", nil)
		recRec := httptest.NewRecorder()
		mux.ServeHTTP(recRec, reqRec)
		if recRec.Code != http.StatusOK {
			t.Fatalf("recent status=%d", recRec.Code)
		}
		var recent []TrackDTO
		if err := json.Unmarshal(recRec.Body.Bytes(), &recent); err != nil {
			t.Fatalf("invalid recent json: %v", err)
		}
		if len(recent) != 1 || recent[0].ID != tid {
			t.Fatalf("expected track %d in recent, got %+v", tid, recent)
		}
	})

	t.Run("smart playlists", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/smart-playlists", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("smart-playlists status=%d", rec.Code)
		}
		var list []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("invalid smart-playlists json: %v", err)
		}
		if len(list) == 0 {
			t.Fatalf("expected non-empty smart playlists list")
		}
	})
}
