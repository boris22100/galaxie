package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestAPIv072TracksGenresYearsM3U8AndAlbumEdit(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	// La migration v3 ajoute une FK playlists.user_id -> users : créer
	// l'utilisateur avant toute playlist.
	_, _ = conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`)

	res, _ := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('King Crimson', 'king crimson')`)
	arID, _ := res.LastInsertId()

	res, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Discipline', 0, 'Prog Rock;Art Rock')`, arID)
	alID, _ := res.LastInsertId()

	res, err = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format, sample_rate, bit_depth, replaygain_db, replaygain_album_db)
		VALUES (?, ?, 'Elephant Talk', 1, 1, 283000, '/music/King Crimson/Discipline/01 - Elephant Talk.flac', 1000, 1000, 'flac', 48000, 24, -6.25, -5.50)
	`, alID, arID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}
	trID, _ := res.LastInsertId()

	srv := &Server{DB: conn, MusicDir: "/music"}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Mise à jour album avec année
	updBody := bytes.NewBufferString(`{"title":"Discipline","genre":"Prog Rock;Art Rock","year":1981}`)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/v1/admin/albums/1", updBody))
	if rr.Code != 200 {
		t.Fatalf("PUT /admin/albums/1 status %d: %s", rr.Code, rr.Body.String())
	}

	// 2. Multi-genres & Années
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/genres/Art%20Rock/albums", nil))
	var genreAlbums []AlbumDTO
	_ = json.Unmarshal(rr.Body.Bytes(), &genreAlbums)
	if len(genreAlbums) != 1 || genreAlbums[0].Year != 1981 {
		t.Fatalf("attendu 1 album 1981 pour Art Rock, obtenu %+v", genreAlbums)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/years/1980s/albums", nil))
	var decAlbums []AlbumDTO
	_ = json.Unmarshal(rr.Body.Bytes(), &decAlbums)
	if len(decAlbums) != 1 || decAlbums[0].Title != "Discipline" {
		t.Fatalf("attendu Discipline pour 1980s, obtenu %+v", decAlbums)
	}

	// 3. Export M3U8
	plRes, _ := conn.Exec(`INSERT INTO playlists (user_id, name) VALUES (1, 'Prog Classics')`)
	plID, _ := plRes.LastInsertId()
	_, _ = conn.Exec(`INSERT INTO playlist_tracks (playlist_id, track_id, position) VALUES (?, ?, 1)`, plID, trID)

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/playlists/1/export", nil))
	if rr.Code != 200 {
		t.Fatalf("GET /export status %d", rr.Code)
	}
	m3u := rr.Body.String()
	if !strings.Contains(m3u, "#EXTM3U") || !strings.Contains(m3u, "King Crimson/Discipline/01 - Elephant Talk.flac") {
		t.Fatalf("contenu M3U8 inattendu:\n%s", m3u)
	}

	// 4. Import M3U8 (chemin Windows/NAS + fallback EXTINF)
	importPayload, _ := json.Marshal(map[string]string{
		"name":    "",
		"content": "#EXTM3U\n#PLAYLIST:Import Test\n#EXTINF:283,King Crimson - Elephant Talk\nD:\\Audio\\Autre\\introuvable.flac\n",
	})
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("POST", "/api/v1/playlists/import", bytes.NewReader(importPayload)))
	if rr.Code != 200 {
		t.Fatalf("POST /import status %d: %s", rr.Code, rr.Body.String())
	}
	var impResp struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Matched int    `json:"matched"`
		Total   int    `json:"total"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &impResp)
	if impResp.Name != "Import Test" || impResp.Matched != 1 || impResp.Total != 1 {
		t.Fatalf("réponse import inattendue: %+v", impResp)
	}
}

func TestAPIv073SmartPlaylistsAndStats(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	_, _ = conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`)
	res, _ := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Pearl Jam', 'pearl jam')`)
	arID, _ := res.LastInsertId()
	res, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Dark Matter', 2024, 'Rock')`, arID)
	alID, _ := res.LastInsertId()
	res, _ = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format, sample_rate, bit_depth)
		VALUES (?, ?, 'Scared of Fear', 1, 1, 265000, '/music/Pearl Jam/Dark Matter/01.flac', 1000, 1000, 'flac', 96000, 24)
	`, alID, arID)
	trID, _ := res.LastInsertId()
	_ = trID

	srv := &Server{DB: conn, MusicDir: "/music"}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Smart Playlists (hires + unplayed)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/smart-playlists/hires", nil))
	if rr.Code != 200 {
		t.Fatalf("GET /smart-playlists/hires status %d", rr.Code)
	}
	var sp struct {
		Tracks []TrackDTO `json:"tracks"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sp)
	if len(sp.Tracks) != 1 || sp.Tracks[0].Title != "Scared of Fear" {
		t.Fatalf("attendu 1 piste Hi-Res, obtenu %+v", sp.Tracks)
	}
}

func TestAPIv074PlaylistOpsTrackEditAndOrphanCleanup(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	_, _ = conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`)
	res, _ := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Old Artist', 'old artist')`)
	ar1, _ := res.LastInsertId()
	res, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Album 1', 2000, 'Rock')`, ar1)
	al1, _ := res.LastInsertId()
	res, _ = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format)
		VALUES (?, ?, 'Old Title', 1, 1, 180000, '/music/t1.flac', 500, 500, 'flac')
	`, al1, ar1)
	tr1, _ := res.LastInsertId()

	// Créer un album et un artiste orphelins
	res, _ = conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Orphan Artist', 'orphan artist')`)
	arOrphan, _ := res.LastInsertId()
	_, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Orphan Album', 1995, 'Pop')`, arOrphan)

	srv := &Server{DB: conn, MusicDir: "/music"}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// 1. Édition de piste + changement d'artiste
	updTr := bytes.NewBufferString(`{"title":"New Title","artist":"New Artist"}`)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/v1/admin/tracks/1", updTr))
	if rr.Code != 200 {
		t.Fatalf("PUT /admin/tracks/1 status %d: %s", rr.Code, rr.Body.String())
	}

	// 2. Nettoyage orphelins
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("POST", "/api/v1/admin/cleanup-orphans", nil))
	if rr.Code != 200 {
		t.Fatalf("POST /cleanup-orphans status %d", rr.Code)
	}
	var cleanResp struct {
		RemovedAlbums  int64 `json:"removed_albums"`
		RemovedArtists int64 `json:"removed_artists"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &cleanResp)
	if cleanResp.RemovedAlbums != 1 || cleanResp.RemovedArtists != 1 {
		t.Fatalf("attendu 1 album et 1 artiste orphelin supprimés, obtenu %+v", cleanResp)
	}

	// 3. Playlist : création, renommage, duplication
	plRes, _ := conn.Exec(`INSERT INTO playlists (user_id, name) VALUES (1, 'Mix A')`)
	plID, _ := plRes.LastInsertId()
	_, _ = conn.Exec(`INSERT INTO playlist_tracks (playlist_id, track_id, position) VALUES (?, ?, 1)`, plID, tr1)

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/v1/playlists/1", bytes.NewBufferString(`{"name":"Mix A Renamed"}`)))
	if rr.Code != 200 {
		t.Fatalf("PUT /playlists/1 status %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("POST", "/api/v1/playlists/1/duplicate", nil))
	if rr.Code != 200 {
		t.Fatalf("POST /playlists/1/duplicate status %d", rr.Code)
	}
}

func TestAPIv163CoversOnGenresYearsPlaylists(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	_, _ = conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`)

	res, _ := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Talk Talk', 'talk talk')`)
	arID, _ := res.LastInsertId()
	res, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre, cover_hash) VALUES (?, 'Spirit of Eden', 1988, 'Post-Rock', 'coverHASH123')`, arID)
	alID, _ := res.LastInsertId()
	res, err = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format)
		VALUES (?, ?, 'I Believe in You', 1, 1, 368000, '/music/Talk Talk/x.flac', 1000, 1000, 'flac')
	`, alID, arID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}
	trID, _ := res.LastInsertId()

	plRes, _ := conn.Exec(`INSERT INTO playlists (user_id, name) VALUES (1, 'Calm')`)
	plID, _ := plRes.LastInsertId()
	_, _ = conn.Exec(`INSERT INTO playlist_tracks (playlist_id, track_id, position) VALUES (?, ?, 1)`, plID, trID)

	srv := &Server{DB: conn, MusicDir: "/music"}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	// Genres : cover_hash du premier album du genre
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/genres", nil))
	var genres []map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &genres)
	if len(genres) != 1 || genres[0]["cover_hash"] != "coverHASH123" {
		t.Fatalf("genres attendus avec cover_hash, obtenu %+v", genres)
	}

	// Années : cover_hash d'une album de l'année
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/years", nil))
	var yearsResp struct {
		Years []map[string]any `json:"years"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &yearsResp)
	if len(yearsResp.Years) != 1 || yearsResp.Years[0]["cover_hash"] != "coverHASH123" {
		t.Fatalf("années attendues avec cover_hash, obtenu %+v", yearsResp)
	}

	// Playlists : cover_hash du premier morceau
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/playlists", nil))
	var playlists []map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &playlists)
	if len(playlists) != 1 || playlists[0]["cover_hash"] != "coverHASH123" {
		t.Fatalf("playlists attendues avec cover_hash, obtenu %+v", playlists)
	}
}

func TestAPIv164SingleTrack(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	_, _ = conn.Exec(`INSERT INTO users (id, username, password_hash, role) VALUES (1, 'boris', 'hash', 'admin')`)
	res, _ := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('King Crimson', 'king crimson')`)
	arID, _ := res.LastInsertId()
	res, _ = conn.Exec(`INSERT INTO albums (artist_id, title, year, genre) VALUES (?, 'Discipline', 1981, 'Prog Rock')`, arID)
	alID, _ := res.LastInsertId()
	res, err = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format, sample_rate, bit_depth)
		VALUES (?, ?, 'Elephant Talk', 1, 1, 283000, '/x.flac', 1000, 1000, 'flac', 96000, 24)
	`, alID, arID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}
	trID, _ := res.LastInsertId()

	srv := &Server{DB: conn, MusicDir: "/music"}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/tracks/1", nil))
	if rr.Code != 200 {
		t.Fatalf("GET /tracks/1 status %d: %s", rr.Code, rr.Body.String())
	}
	var tr struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		AlbumID  int64  `json:"album_id"`
		BitDepth int    `json:"bit_depth"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &tr)
	if tr.ID != trID || tr.Title != "Elephant Talk" || tr.AlbumID != alID || tr.BitDepth != 24 {
		t.Fatalf("piste inattendue: %+v", tr)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/tracks/999", nil))
	if rr.Code != 404 {
		t.Fatalf("GET /tracks/999 attendu 404, obtenu %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/tracks/abc", nil))
	if rr.Code != 400 {
		t.Fatalf("GET /tracks/abc attendu 400, obtenu %d", rr.Code)
	}
}
