package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestAPIv071TracksMultiGenresAndYears(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	res, _ := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Limp Bizkit', 'limp bizkit')`)
	arID, _ := res.LastInsertId()

	res, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Test Album', 1999, 'Nu Metal;Rap Metal')`, arID)
	alID, _ := res.LastInsertId()

	_, err = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format, sample_rate, bit_depth, replaygain_db, replaygain_album_db)
		VALUES (?, ?, 'Track 1', 1, 2, 210000, '/music/test.flac', 1000, 1000, 'flac', 48000, 24, -6.25, -5.50)
	`, alID, arID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}

	srv := &Server{DB: conn}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Track DTO + ReplayGain track/album
	rows, err := conn.Query(trackSelectForUser+` WHERE t.album_id = ?`, 1, 1, alID)
	if err != nil {
		t.Fatalf("query trackSelectForUser: %v", err)
	}
	tracks := scanTracks(rows)
	rows.Close()
	if len(tracks) != 1 || tracks[0].DiscNum != 2 || tracks[0].ReplayGainDb != -6.25 || tracks[0].ReplayGainAlbumDb != -5.50 {
		t.Fatalf("pistes inattendues: %+v", tracks)
	}

	// 2. Multi-genres (/api/v1/genres & /api/v1/genres/Rap%20Metal/albums)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/genres", nil))
	if rr.Code != 200 {
		t.Fatalf("GET /genres status %d", rr.Code)
	}
	var genres []map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &genres)
	if len(genres) != 2 {
		t.Fatalf("attendu 2 genres éclatés, obtenu %d: %v", len(genres), genres)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/genres/Rap%20Metal/albums", nil))
	var genreAlbums []AlbumDTO
	_ = json.Unmarshal(rr.Body.Bytes(), &genreAlbums)
	if len(genreAlbums) != 1 || genreAlbums[0].Year != 1999 {
		t.Fatalf("attendu 1 album 1999 pour Rap Metal, obtenu %+v", genreAlbums)
	}

	// 3. Années & Décennies (/api/v1/years & /api/v1/years/1990s/albums)
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/years/1990s/albums", nil))
	var decAlbums []AlbumDTO
	_ = json.Unmarshal(rr.Body.Bytes(), &decAlbums)
	if len(decAlbums) != 1 || decAlbums[0].Title != "Test Album" {
		t.Fatalf("attendu 1 album pour 1990s, obtenu %+v", decAlbums)
	}

	// 4. Recherche (/api/v1/search) — vérifie la cohérence des colonnes AlbumDTO + TrackDTO
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/search?q=Test", nil))
	if rr.Code != 200 {
		t.Fatalf("GET /search status %d", rr.Code)
	}
}
