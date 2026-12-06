package api

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/boris22100/galaxie/internal/scanner"
)

type Server struct {
	DB       *sql.DB
	MusicDir string
	DataDir  string
}

type AlbumDTO struct {
	ID        int64  `json:"id"`
	ArtistID  int64  `json:"artist_id"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Genre     string `json:"genre"`
	CoverHash string `json:"cover_hash"`
}

type TrackDTO struct {
	ID         int64  `json:"id"`
	AlbumID    int64  `json:"album_id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	CoverHash  string `json:"cover_hash"`
	TrackNum   int    `json:"track_num"`
	DurationMs int    `json:"duration_ms"`
	Format     string `json:"format"`
	IsFavorite bool   `json:"is_favorite"`
	PlayCount  int    `json:"play_count"`
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/globe", s.handleGlobe)
	mux.HandleFunc("GET /api/v1/covers/{hash}", s.handleCover)
	mux.HandleFunc("GET /api/v1/albums/{id}", s.handleAlbum)
	mux.HandleFunc("GET /api/v1/tracks", s.handleAllTracks)
	mux.HandleFunc("GET /api/v1/artists", s.handleArtists)
	mux.HandleFunc("GET /api/v1/artists/{id}/albums", s.handleArtistAlbums)
	mux.HandleFunc("GET /api/v1/genres", s.handleGenres)
	mux.HandleFunc("GET /api/v1/genres/{name}/albums", s.handleGenreAlbums)
	mux.HandleFunc("GET /api/v1/favorites", s.handleFavorites)
	mux.HandleFunc("POST /api/v1/tracks/{id}/favorite", s.handleToggleFavorite)
	mux.HandleFunc("GET /api/v1/recent", s.handleRecent)
	mux.HandleFunc("POST /api/v1/tracks/{id}/play", s.handleMarkPlayed)
	mux.HandleFunc("GET /api/v1/playlists", s.handlePlaylists)
	mux.HandleFunc("POST /api/v1/playlists", s.handleCreatePlaylist)
	mux.HandleFunc("GET /api/v1/playlists/{id}", s.handlePlaylistTracks)
	mux.HandleFunc("POST /api/v1/playlists/{id}/tracks", s.handleAddPlaylistTrack)
	mux.HandleFunc("GET /api/v1/stats", s.handleStats)
	mux.HandleFunc("GET /api/v1/search", s.handleSearch)
	mux.HandleFunc("GET /api/v1/stream/{id}", s.handleStream)
	mux.HandleFunc("POST /api/v1/admin/scan", s.handleScan)
	mux.HandleFunc("GET /api/v1/admin/scan/status", s.handleScanStatus)
}

func (s *Server) handleGlobe(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.genre, al.cover_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		ORDER BY al.id DESC
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanAlbums(rows))
}

func (s *Server) handleCover(w http.ResponseWriter, r *http.Request) {
	hash := filepath.Base(r.PathValue("hash"))
	if hash == "" || strings.Contains(hash, "..") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(s.DataDir, "covers", hash+".jpg"))
}

func (s *Server) handleAlbum(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var al AlbumDTO
	err = s.DB.QueryRow(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.genre, al.cover_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id WHERE al.id = ?
	`, id).Scan(&al.ID, &al.ArtistID, &al.Title, &al.Artist, &al.Genre, &al.CoverHash)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := s.DB.Query(trackSelect+` WHERE t.album_id = ? ORDER BY t.disc_num, t.track_num, t.id`, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, map[string]any{"album": al, "tracks": scanTracks(rows)})
}

func (s *Server) handleAllTracks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(trackSelect + ` ORDER BY ar.sort_name, al.title, t.track_num LIMIT 1000`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleArtists(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT ar.id, ar.name, COUNT(DISTINCT al.id) as album_count
		FROM artists ar LEFT JOIN albums al ON al.artist_id = ar.id
		GROUP BY ar.id ORDER BY ar.sort_name
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	res := []map[string]any{}
	for rows.Next() {
		var id int64
		var name string
		var cnt int
		if rows.Scan(&id, &name, &cnt) == nil {
			res = append(res, map[string]any{"id": id, "name": name, "album_count": cnt})
		}
	}
	writeJSON(w, res)
}

func (s *Server) handleArtistAlbums(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	rows, err := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.genre, al.cover_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		WHERE al.artist_id = ? ORDER BY al.title
	`, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanAlbums(rows))
}

func (s *Server) handleGenres(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT genre, COUNT(*) as cnt FROM albums
		WHERE genre != '' GROUP BY genre ORDER BY genre
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	res := []map[string]any{}
	for rows.Next() {
		var name string
		var cnt int
		if rows.Scan(&name, &cnt) == nil {
			res = append(res, map[string]any{"name": name, "album_count": cnt})
		}
	}
	writeJSON(w, res)
}

func (s *Server) handleGenreAlbums(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	rows, err := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.genre, al.cover_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		WHERE al.genre = ? ORDER BY al.title
	`, name)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanAlbums(rows))
}

func (s *Server) handleFavorites(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(trackSelect + ` WHERE t.is_favorite = 1 ORDER BY t.title`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleToggleFavorite(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_, err := s.DB.Exec(`UPDATE tracks SET is_favorite = CASE WHEN is_favorite = 1 THEN 0 ELSE 1 END WHERE id = ?`, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var fav int
	s.DB.QueryRow(`SELECT is_favorite FROM tracks WHERE id = ?`, id).Scan(&fav)
	writeJSON(w, map[string]any{"id": id, "is_favorite": fav == 1})
}

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(trackSelect + ` WHERE t.last_played_at IS NOT NULL ORDER BY t.last_played_at DESC LIMIT 100`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleMarkPlayed(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	s.DB.Exec(`UPDATE tracks SET play_count = play_count + 1, last_played_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handlePlaylists(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT p.id, p.name, COUNT(pt.track_id)
		FROM playlists p LEFT JOIN playlist_tracks pt ON pt.playlist_id = p.id
		GROUP BY p.id ORDER BY p.name
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	res := []map[string]any{}
	for rows.Next() {
		var id int64
		var name string
		var cnt int
		if rows.Scan(&id, &name, &cnt) == nil {
			res = append(res, map[string]any{"id": id, "name": name, "track_count": cnt})
		}
	}
	writeJSON(w, res)
}

func (s *Server) handleCreatePlaylist(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string `json:"name"` }
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		http.Error(w, "invalid name", 400)
		return
	}
	res, err := s.DB.Exec(`INSERT INTO playlists (name) VALUES (?)`, strings.TrimSpace(body.Name))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, map[string]any{"id": id, "name": strings.TrimSpace(body.Name)})
}

func (s *Server) handlePlaylistTracks(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var name string
	if err := s.DB.QueryRow(`SELECT name FROM playlists WHERE id = ?`, id).Scan(&name); err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := s.DB.Query(trackSelect+` JOIN playlist_tracks pt ON pt.track_id = t.id WHERE pt.playlist_id = ? ORDER BY pt.position, t.id`, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, map[string]any{"id": id, "name": name, "tracks": scanTracks(rows)})
}

func (s *Server) handleAddPlaylistTrack(w http.ResponseWriter, r *http.Request) {
	pid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var body struct{ TrackID int64 `json:"track_id"` }
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO playlist_tracks (playlist_id, track_id) VALUES (?, ?)`, pid, body.TrackID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	var tracks, albums, artists, genres, plays int
	s.DB.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&tracks)
	s.DB.QueryRow(`SELECT COUNT(*) FROM albums`).Scan(&albums)
	s.DB.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&artists)
	s.DB.QueryRow(`SELECT COUNT(DISTINCT genre) FROM albums WHERE genre != ''`).Scan(&genres)
	s.DB.QueryRow(`SELECT COALESCE(SUM(play_count), 0) FROM tracks`).Scan(&plays)
	writeJSON(w, map[string]any{
		"tracks": tracks, "albums": albums, "artists": artists, "genres": genres, "total_plays": plays,
	})
}

var needsTranscode = map[string]bool{
	"dsf": true, "wma": true, "ape": true, "aiff": true,
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var filePath, format string
	if err := s.DB.QueryRow(`SELECT file_path, format FROM tracks WHERE id = ?`, id).Scan(&filePath, &format); err != nil {
		http.NotFound(w, r)
		return
	}

	reqFormat := strings.ToLower(r.URL.Query().Get("format"))
	bitrate := r.URL.Query().Get("bitrate")
	if bitrate == "" {
		bitrate = "192k"
	} else if !strings.HasSuffix(bitrate, "k") {
		bitrate += "k"
	}

	// Direct Play (HTTP Range) si format natif navigateur et aucune demande de transcodage
	if reqFormat == "" && !needsTranscode[strings.ToLower(format)] {
		http.ServeFile(w, r, filePath)
		return
	}

	// Transcodage FFmpeg à la volée vers Opus (Ogg)
	cmd := exec.CommandContext(r.Context(), "ffmpeg",
		"-v", "quiet",
		"-i", filePath,
		"-vn",
		"-c:a", "libopus",
		"-b:a", bitrate,
		"-f", "ogg",
		"pipe:1",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := cmd.Start(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	w.Header().Set("Content-Type", "audio/ogg")
	w.Header().Set("Cache-Control", "no-store")
	io.Copy(w, stdout)
	cmd.Wait()
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	forceFull := r.URL.Query().Get("full") == "1"
	if scanner.GetStatus().Running {
		writeJSON(w, scanner.GetStatus())
		return
	}
	go scanner.ScanDir(s.DB, s.MusicDir, s.DataDir, forceFull)
	writeJSON(w, map[string]any{"status": "started", "full": forceFull})
}

func (s *Server) handleScanStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, scanner.GetStatus())
}

const trackSelect = `
	SELECT t.id, t.album_id, t.title, ar.name, al.title, al.cover_hash, t.track_num, t.duration_ms, t.format, t.is_favorite, t.play_count
	FROM tracks t
	JOIN albums al ON al.id = t.album_id
	JOIN artists ar ON ar.id = t.artist_id
`

func scanAlbums(rows *sql.Rows) []AlbumDTO {
	res := []AlbumDTO{}
	for rows.Next() {
		var a AlbumDTO
		if rows.Scan(&a.ID, &a.ArtistID, &a.Title, &a.Artist, &a.Genre, &a.CoverHash) == nil {
			res = append(res, a)
		}
	}
	return res
}

func scanTracks(rows *sql.Rows) []TrackDTO {
	res := []TrackDTO{}
	for rows.Next() {
		var t TrackDTO
		var fav int
		if rows.Scan(&t.ID, &t.AlbumID, &t.Title, &t.Artist, &t.Album, &t.CoverHash, &t.TrackNum, &t.DurationMs, &t.Format, &fav, &t.PlayCount) == nil {
			t.IsFavorite = fav == 1
			res = append(res, t)
		}
	}
	return res
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, map[string]any{"artists": []any{}, "albums": []AlbumDTO{}, "tracks": []TrackDTO{}})
		return
	}
	like := "%" + q + "%"

	arRows, _ := s.DB.Query(`SELECT id, name FROM artists WHERE name LIKE ? ORDER BY sort_name LIMIT 10`, like)
	artists := []map[string]any{}
	if arRows != nil {
		defer arRows.Close()
		for arRows.Next() {
			var id int64
			var name string
			if arRows.Scan(&id, &name) == nil {
				artists = append(artists, map[string]any{"id": id, "name": name})
			}
		}
	}

	alRows, _ := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.genre, al.cover_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		WHERE al.title LIKE ? OR ar.name LIKE ? LIMIT 12
	`, like, like)
	albums := []AlbumDTO{}
	if alRows != nil {
		defer alRows.Close()
		albums = scanAlbums(alRows)
	}

	trRows, _ := s.DB.Query(trackSelect+` WHERE t.title LIKE ? OR ar.name LIKE ? OR al.title LIKE ? LIMIT 30`, like, like, like)
	tracks := []TrackDTO{}
	if trRows != nil {
		defer trRows.Close()
		tracks = scanTracks(trRows)
	}

	writeJSON(w, map[string]any{"artists": artists, "albums": albums, "tracks": tracks})
}
