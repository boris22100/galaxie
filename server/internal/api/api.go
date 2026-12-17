package api

import (
	"bytes"
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/boris22100/galaxie/internal/auth"
	"github.com/boris22100/galaxie/internal/scanner"
	"github.com/boris22100/galaxie/internal/storage"
	"github.com/boris22100/galaxie/internal/version"
)

type Server struct {
	DB       *sql.DB
	MusicDir string
	DataDir  string
}

type AlbumDTO struct {
	ID              int64  `json:"id"`
	ArtistID        int64  `json:"artist_id"`
	Title           string `json:"title"`
	Artist          string `json:"artist"`
	Year            int    `json:"year,omitempty"`
	Genre           string `json:"genre"`
	CoverHash       string `json:"cover_hash"`
	ArtistImageHash string `json:"artist_image_hash,omitempty"`
}

type TrackDTO struct {
	ID                int64   `json:"id"`
	AlbumID           int64   `json:"album_id"`
	Title             string  `json:"title"`
	Artist            string  `json:"artist"`
	Album             string  `json:"album"`
	CoverHash         string  `json:"cover_hash"`
	TrackNum          int     `json:"track_num"`
	DiscNum           int     `json:"disc_num"`
	DurationMs        int     `json:"duration_ms"`
	Format            string  `json:"format"`
	SampleRate        int     `json:"sample_rate,omitempty"`
	BitDepth          int     `json:"bit_depth,omitempty"`
	ReplayGainDb      float64 `json:"replaygain_db,omitempty"`
	ReplayGainAlbumDb float64 `json:"replaygain_album_db,omitempty"`
	IsFavorite        bool    `json:"is_favorite"`
	PlayCount         int     `json:"play_count"`
}

func currentUserID(r *http.Request) int64 {
	if u := auth.UserFromContext(r.Context()); u != nil {
		return u.ID
	}
	return 1
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/globe", s.handleGlobe)
	mux.HandleFunc("GET /api/v1/covers/{hash}", s.handleCover)
	mux.HandleFunc("GET /api/v1/albums/{id}", s.handleAlbum)
	mux.HandleFunc("GET /api/v1/tracks", s.handleAllTracks)
	mux.HandleFunc("GET /api/v1/tracks/random", s.handleRandomTracks)
	mux.HandleFunc("GET /api/v1/artists", s.handleArtists)
	mux.HandleFunc("GET /api/v1/artists/{id}/albums", s.handleArtistAlbums)
	mux.HandleFunc("GET /api/v1/genres", s.handleGenres)
	mux.HandleFunc("GET /api/v1/genres/{name}/albums", s.handleGenreAlbums)
	mux.HandleFunc("GET /api/v1/years", s.handleYears)
	mux.HandleFunc("GET /api/v1/years/{year}/albums", s.handleYearAlbums)
	mux.HandleFunc("GET /api/v1/favorites", s.handleFavorites)
	mux.HandleFunc("POST /api/v1/tracks/{id}/favorite", s.handleToggleFavorite)
	mux.HandleFunc("GET /api/v1/recent", s.handleRecent)
	mux.HandleFunc("POST /api/v1/tracks/{id}/play", s.handleMarkPlayed)
	mux.HandleFunc("GET /api/v1/tracks/{id}/lyrics", s.handleLyrics)
	mux.HandleFunc("GET /api/v1/playlists", s.handlePlaylists)
	mux.HandleFunc("POST /api/v1/playlists", s.handleCreatePlaylist)
	mux.HandleFunc("GET /api/v1/playlists/{id}", s.handlePlaylistTracks)
	mux.HandleFunc("PUT /api/v1/playlists/{id}", s.handleRenamePlaylist)
	mux.HandleFunc("POST /api/v1/playlists/{id}/duplicate", s.handleDuplicatePlaylist)
	mux.HandleFunc("PUT /api/v1/playlists/{id}/reorder", s.handleReorderPlaylist)
	mux.HandleFunc("DELETE /api/v1/playlists/{id}", s.handleDeletePlaylist)
	mux.HandleFunc("POST /api/v1/playlists/{id}/tracks", s.handleAddPlaylistTrack)
	mux.HandleFunc("DELETE /api/v1/playlists/{id}/tracks/{trackId}", s.handleRemovePlaylistTrack)
	mux.HandleFunc("GET /api/v1/playlists/{id}/export", s.handleExportPlaylist)
	mux.HandleFunc("POST /api/v1/playlists/import", s.handleImportPlaylist)
	mux.HandleFunc("GET /api/v1/stats", s.handleStats)
	mux.HandleFunc("GET /api/v1/smart-playlists", s.handleSmartPlaylists)
	mux.HandleFunc("GET /api/v1/smart-playlists/{key}", s.handleSmartPlaylistTracks)
	mux.HandleFunc("GET /api/v1/scrobble/settings", s.handleGetScrobbleSettings)
	mux.HandleFunc("PUT /api/v1/scrobble/settings", s.handleSaveScrobbleSettings)
	mux.HandleFunc("GET /api/v1/search", s.handleSearch)
	mux.HandleFunc("GET /api/v1/stream/{id}", s.handleStream)
	mux.HandleFunc("POST /api/v1/admin/scan", s.handleScan)
	mux.HandleFunc("GET /api/v1/admin/scan/status", s.handleScanStatus)
	mux.HandleFunc("GET /api/v1/admin/scan/events", s.handleScanEvents)
	mux.HandleFunc("PUT /api/v1/admin/albums/{id}", s.handleUpdateAlbum)
	mux.HandleFunc("POST /api/v1/admin/albums/{id}/cover", s.handleUpdateAlbumCover)
	mux.HandleFunc("PUT /api/v1/admin/tracks/{id}", s.handleUpdateTrack)
	mux.HandleFunc("POST /api/v1/admin/cleanup-orphans", s.handleCleanupOrphans)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /api/v1/admin/backup", s.handleAdminBackup)
	mux.HandleFunc("POST /api/v1/admin/purge-cache", s.handleAdminPurgeCache)
	mux.HandleFunc("GET /api/v1/shares", s.handleListShares)
	mux.HandleFunc("POST /api/v1/shares", s.handleCreateShare)
	mux.HandleFunc("DELETE /api/v1/shares/{token}", s.handleDeleteShare)
	mux.HandleFunc("GET /share/player.js", s.handlePublicShareJS)
	mux.HandleFunc("GET /share/{token}", s.handlePublicSharePage)
	mux.HandleFunc("GET /api/v1/public/shares/{token}", s.handlePublicShareData)
	mux.HandleFunc("GET /api/v1/public/shares/{token}/stream/{trackId}", s.handlePublicShareStream)
	mux.HandleFunc("GET /api/v1/public/shares/{token}/cover/{hash}", s.handlePublicShareCover)
}

const trackSelectForUser = `
	SELECT t.id, t.album_id, t.title, ar.name, al.title, al.cover_hash, t.track_num, t.disc_num, t.duration_ms, t.format,
	       t.sample_rate, t.bit_depth, t.replaygain_db, t.replaygain_album_db,
	       CASE WHEN uf.track_id IS NOT NULL THEN 1 ELSE 0 END AS is_fav,
	       COALESCE(up.play_count, 0) AS plays
	FROM tracks t
	JOIN albums al ON al.id = t.album_id
	JOIN artists ar ON ar.id = t.artist_id
	LEFT JOIN user_favorites uf ON uf.track_id = t.id AND uf.user_id = ?
	LEFT JOIN user_plays up ON up.track_id = t.id AND up.user_id = ?
`

func (s *Server) handleGlobe(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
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

func isValidCoverHash(hash string) bool {
	if len(hash) < 8 || len(hash) > 80 {
		return false
	}
	for _, c := range hash {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func (s *Server) handleCover(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if !isValidCoverHash(hash) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(s.DataDir, "covers", hash+".jpg"))
}

func (s *Server) handleAlbum(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var al AlbumDTO
	err = s.DB.QueryRow(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id WHERE al.id = ?
	`, id).Scan(&al.ID, &al.ArtistID, &al.Title, &al.Artist, &al.Year, &al.Genre, &al.CoverHash, &al.ArtistImageHash)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := s.DB.Query(trackSelectForUser+` WHERE t.album_id = ? ORDER BY t.disc_num, t.track_num, t.id`, uid, uid, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, map[string]any{"album": al, "tracks": scanTracks(rows)})
}

func (s *Server) handleAllTracks(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	rows, err := s.DB.Query(trackSelectForUser+` ORDER BY ar.sort_name, al.title, t.disc_num, t.track_num`, uid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleRandomTracks(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	rows, err := s.DB.Query(trackSelectForUser+` ORDER BY RANDOM() LIMIT 50`, uid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleArtists(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT ar.id, ar.name, ar.image_hash, COUNT(DISTINCT al.id) as album_count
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
		var name, imgHash string
		var cnt int
		if rows.Scan(&id, &name, &imgHash, &cnt) == nil {
			res = append(res, map[string]any{"id": id, "name": name, "image_hash": imgHash, "album_count": cnt})
		}
	}
	writeJSON(w, res)
}

func (s *Server) handleArtistAlbums(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	rows, err := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		WHERE al.artist_id = ? ORDER BY CASE WHEN al.year > 0 THEN 0 ELSE 1 END, al.year DESC, al.title
	`, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanAlbums(rows))
}

func splitGenres(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == '/' || r == ',' || r == '|'
	})
	seen := map[string]bool{}
	out := []string{}
	for _, p := range parts {
		g := strings.TrimSpace(p)
		if g == "" {
			continue
		}
		k := strings.ToLower(g)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, g)
	}
	return out
}

func (s *Server) handleGenres(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`SELECT genre FROM albums WHERE genre != ''`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	type gStat struct {
		name  string
		count int
	}
	byKey := map[string]*gStat{}
	for rows.Next() {
		var raw string
		if rows.Scan(&raw) != nil {
			continue
		}
		for _, g := range splitGenres(raw) {
			k := strings.ToLower(g)
			if st, ok := byKey[k]; ok {
				st.count++
			} else {
				byKey[k] = &gStat{name: g, count: 1}
			}
		}
	}

	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	res := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		st := byKey[k]
		res = append(res, map[string]any{"name": st.name, "album_count": st.count})
	}
	writeJSON(w, res)
}

func (s *Server) handleGenreAlbums(w http.ResponseWriter, r *http.Request) {
	target := strings.ToLower(strings.TrimSpace(r.PathValue("name")))
	rows, err := s.DB.Query(`
		SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		ORDER BY CASE WHEN al.year > 0 THEN 0 ELSE 1 END, al.year DESC, al.title
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	all := scanAlbums(rows)
	filtered := []AlbumDTO{}
	for _, al := range all {
		for _, g := range splitGenres(al.Genre) {
			if strings.ToLower(g) == target {
				filtered = append(filtered, al)
				break
			}
		}
	}
	writeJSON(w, filtered)
}

func (s *Server) handleYears(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`
		SELECT year, COUNT(*) as cnt FROM albums
		WHERE year > 0 GROUP BY year ORDER BY year DESC
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	years := []map[string]any{}
	decadeCounts := map[int]int{}
	for rows.Next() {
		var y, cnt int
		if rows.Scan(&y, &cnt) == nil {
			years = append(years, map[string]any{"year": y, "album_count": cnt})
			decadeCounts[(y/10)*10] += cnt
		}
	}

	decKeys := make([]int, 0, len(decadeCounts))
	for d := range decadeCounts {
		decKeys = append(decKeys, d)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(decKeys)))

	decades := make([]map[string]any, 0, len(decKeys))
	for _, d := range decKeys {
		decades = append(decades, map[string]any{"decade": fmt.Sprintf("%ds", d), "album_count": decadeCounts[d]})
	}
	writeJSON(w, map[string]any{"years": years, "decades": decades})
}

func (s *Server) handleYearAlbums(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.PathValue("year"))
	var rows *sql.Rows
	var err error
	if strings.HasSuffix(raw, "s") {
		base, pErr := strconv.Atoi(strings.TrimSuffix(raw, "s"))
		if pErr != nil || base < 1900 {
			http.Error(w, "invalid decade", 400)
			return
		}
		rows, err = s.DB.Query(`
			SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
			FROM albums al JOIN artists ar ON ar.id = al.artist_id
			WHERE al.year >= ? AND al.year <= ?
			ORDER BY al.year DESC, al.title
		`, base, base+9)
	} else {
		y, pErr := strconv.Atoi(raw)
		if pErr != nil || y < 1900 {
			http.Error(w, "invalid year", 400)
			return
		}
		rows, err = s.DB.Query(`
			SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
			FROM albums al JOIN artists ar ON ar.id = al.artist_id
			WHERE al.year = ?
			ORDER BY al.title
		`, y)
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanAlbums(rows))
}

func (s *Server) handleFavorites(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	rows, err := s.DB.Query(trackSelectForUser+` WHERE uf.track_id IS NOT NULL ORDER BY uf.created_at DESC`, uid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleToggleFavorite(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	tid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var exists int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM user_favorites WHERE user_id = ? AND track_id = ?`, uid, tid).Scan(&exists)
	if exists > 0 {
		_, _ = s.DB.Exec(`DELETE FROM user_favorites WHERE user_id = ? AND track_id = ?`, uid, tid)
		writeJSON(w, map[string]any{"id": tid, "is_favorite": false})
		return
	}
	_, _ = s.DB.Exec(`INSERT OR IGNORE INTO user_favorites (user_id, track_id) VALUES (?, ?)`, uid, tid)
	writeJSON(w, map[string]any{"id": tid, "is_favorite": true})
}

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	rows, err := s.DB.Query(trackSelectForUser+` WHERE up.last_played_at IS NOT NULL ORDER BY up.last_played_at DESC LIMIT 100`, uid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, scanTracks(rows))
}

func (s *Server) handleMarkPlayed(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	tid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_, _ = s.DB.Exec(`
		INSERT INTO user_plays (user_id, track_id, play_count, last_played_at)
		VALUES (?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id, track_id) DO UPDATE SET
			play_count = play_count + 1,
			last_played_at = CURRENT_TIMESTAMP
	`, uid, tid)
	go s.scrobbleTrack(uid, tid)
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handlePlaylists(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	rows, err := s.DB.Query(`
		SELECT p.id, p.name, COUNT(pt.track_id)
		FROM playlists p LEFT JOIN playlist_tracks pt ON pt.playlist_id = p.id
		WHERE p.user_id = ?
		GROUP BY p.id ORDER BY p.name
	`, uid)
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
	uid := currentUserID(r)
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		http.Error(w, "invalid name", 400)
		return
	}
	res, err := s.DB.Exec(`INSERT INTO playlists (user_id, name) VALUES (?, ?)`, uid, strings.TrimSpace(body.Name))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, map[string]any{"id": id, "name": strings.TrimSpace(body.Name)})
}

func (s *Server) handlePlaylistTracks(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var name string
	if err := s.DB.QueryRow(`SELECT name FROM playlists WHERE id = ? AND user_id = ?`, pid, uid).Scan(&name); err != nil {
		http.NotFound(w, r)
		return
	}
	rows, err := s.DB.Query(trackSelectForUser+` JOIN playlist_tracks pt ON pt.track_id = t.id WHERE pt.playlist_id = ? ORDER BY pt.position, t.id`, uid, uid, pid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, map[string]any{"id": pid, "name": name, "tracks": scanTracks(rows)})
}

func (s *Server) handleDeletePlaylist(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_, err := s.DB.Exec(`DELETE FROM playlists WHERE id = ? AND user_id = ?`, pid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handleAddPlaylistTrack(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var owner int64
	if err := s.DB.QueryRow(`SELECT user_id FROM playlists WHERE id = ?`, pid).Scan(&owner); err != nil || owner != uid {
		http.Error(w, "forbidden", 403)
		return
	}
	var body struct {
		TrackID int64 `json:"track_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO playlist_tracks (playlist_id, track_id, position) VALUES (?, ?, COALESCE((SELECT MAX(position) + 1 FROM playlist_tracks WHERE playlist_id = ?), 1))`, pid, body.TrackID, pid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handleRemovePlaylistTrack(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	tid, _ := strconv.ParseInt(r.PathValue("trackId"), 10, 64)
	var owner int64
	if err := s.DB.QueryRow(`SELECT user_id FROM playlists WHERE id = ?`, pid).Scan(&owner); err != nil || owner != uid {
		http.Error(w, "forbidden", 403)
		return
	}
	_, err := s.DB.Exec(`DELETE FROM playlist_tracks WHERE playlist_id = ? AND track_id = ?`, pid, tid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var tracks, albums, artists, genres, plays, hires int
	var listeningMs int64
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&tracks)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM albums`).Scan(&albums)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&artists)
	_ = s.DB.QueryRow(`SELECT COUNT(DISTINCT genre) FROM albums WHERE genre != ''`).Scan(&genres)
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(play_count), 0) FROM user_plays WHERE user_id = ?`, uid).Scan(&plays)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM tracks WHERE bit_depth >= 24 OR sample_rate > 48000`).Scan(&hires)
	_ = s.DB.QueryRow(`
		SELECT COALESCE(SUM(up.play_count * t.duration_ms), 0)
		FROM user_plays up JOIN tracks t ON t.id = up.track_id
		WHERE up.user_id = ?
	`, uid).Scan(&listeningMs)

	formats := []map[string]any{}
	if fRows, err := s.DB.Query(`SELECT LOWER(format), COUNT(*) FROM tracks GROUP BY LOWER(format) ORDER BY COUNT(*) DESC LIMIT 8`); err == nil {
		defer fRows.Close()
		for fRows.Next() {
			var f string
			var cnt int
			if fRows.Scan(&f, &cnt) == nil {
				formats = append(formats, map[string]any{"format": strings.ToUpper(f), "count": cnt})
			}
		}
	}

	topArtists := []map[string]any{}
	if arRows, err := s.DB.Query(`
		SELECT ar.id, ar.name, SUM(up.play_count) AS plays
		FROM user_plays up
		JOIN tracks t ON t.id = up.track_id
		JOIN artists ar ON ar.id = t.artist_id
		WHERE up.user_id = ?
		GROUP BY ar.id
		ORDER BY plays DESC, ar.name
		LIMIT 5
	`, uid); err == nil {
		defer arRows.Close()
		for arRows.Next() {
			var id int64
			var name string
			var cnt int
			if arRows.Scan(&id, &name, &cnt) == nil {
				topArtists = append(topArtists, map[string]any{"id": id, "name": name, "plays": cnt})
			}
		}
	}

	topAlbums := []map[string]any{}
	if alRows, err := s.DB.Query(`
		SELECT al.id, al.title, ar.name, SUM(up.play_count) AS plays
		FROM user_plays up
		JOIN tracks t ON t.id = up.track_id
		JOIN albums al ON al.id = t.album_id
		JOIN artists ar ON ar.id = al.artist_id
		WHERE up.user_id = ?
		GROUP BY al.id
		ORDER BY plays DESC, al.title
		LIMIT 5
	`, uid); err == nil {
		defer alRows.Close()
		for alRows.Next() {
			var id int64
			var title, artist string
			var cnt int
			if alRows.Scan(&id, &title, &artist, &cnt) == nil {
				topAlbums = append(topAlbums, map[string]any{"id": id, "title": title, "artist": artist, "plays": cnt})
			}
		}
	}

	writeJSON(w, map[string]any{
		"tracks":       tracks,
		"albums":       albums,
		"artists":      artists,
		"genres":       genres,
		"total_plays":  plays,
		"hires_tracks": hires,
		"listening_ms": listeningMs,
		"formats":      formats,
		"top_artists":  topArtists,
		"top_albums":   topAlbums,
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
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
		SELECT al.id, al.artist_id, al.title, ar.name, al.year, al.genre, al.cover_hash, ar.image_hash
		FROM albums al JOIN artists ar ON ar.id = al.artist_id
		WHERE al.title LIKE ? OR ar.name LIKE ? LIMIT 12
	`, like, like)
	albums := []AlbumDTO{}
	if alRows != nil {
		defer alRows.Close()
		albums = scanAlbums(alRows)
	}

	trRows, _ := s.DB.Query(trackSelectForUser+` WHERE t.title LIKE ? OR ar.name LIKE ? OR al.title LIKE ? LIMIT 30`, uid, uid, like, like, like)
	tracks := []TrackDTO{}
	if trRows != nil {
		defer trRows.Close()
		tracks = scanTracks(trRows)
	}

	writeJSON(w, map[string]any{"artists": artists, "albums": albums, "tracks": tracks})
}

var needsTranscode = map[string]bool{
	"dsf": true, "wma": true, "ape": true, "aiff": true,
}

// safeFilePath vérifie que path, une fois ses liens symboliques résolus,
// reste sous la racine de la bibliothèque musicale. Protège contre un
// symlink dans la bibliothèque qui ferait servir n'importe quel fichier
// lisible du disque (G4). Renvoie true si aucun contrôle n'est applicable
// (bibliothèque locale non configurée, stockage S3).
func (s *Server) safeFilePath(path string) bool {
	if s.MusicDir == "" || storage.IsS3Path(path) {
		return true
	}
	root, err := filepath.EvalSymlinks(s.MusicDir)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

var safeOutboundDialer = &net.Dialer{Timeout: 10 * time.Second}

// isPublicIP rejette les adresses internes : loopback, privées, link-local,
// multicast, unspecified et CGNAT (100.64.0.0/10).
func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip.To4() != nil {
		cgnat := net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}
		if cgnat.Contains(ip) {
			return false
		}
	}
	return true
}

// safeDialContext résout l'hôte et refuse d'établir une connexion vers une
// adresse interne (anti-SSRF, G3).
func safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ia := range ips {
		if isPublicIP(ia.IP) {
			return safeOutboundDialer.DialContext(ctx, network, net.JoinHostPort(ia.IP.String(), port))
		}
	}
	return nil, errors.New("galaxie: destination interne refusée")
}

// safeOutboundClient renvoie un client HTTP durci pour les requêtes
// sortantes pilotées par l'utilisateur (scrobbling) : pas de redirection,
// résolution filtrée contre les réseaux internes.
func safeOutboundClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:           safeDialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: timeout,
			DisableKeepAlives:     true,
			MaxIdleConns:          2,
			IdleConnTimeout:       15 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// outboundClientFactory est injectable pour les tests (le client durci
// refuse par design les destinations internes comme 127.0.0.1).
var outboundClientFactory = safeOutboundClient

// --- G10 : plafonnement des transcodages ffmpeg ---

var (
	transcodeSemsOnce  sync.Once
	globalTranscodeSem chan struct{}
	transcodeUserSems  map[int64]chan struct{}
	transcodeUserMu    sync.Mutex
)

// maxM3UEntries plafonne le nombre d'entrées traitées lors d'un import M3U (G9).
const maxM3UEntries = 20000

func transcodeLimit() int {
	if v := os.Getenv("GALAXIE_MAX_TRANSCODES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			if n > 8 {
				return 8
			}
			return n
		}
	}
	return 4
}

func getTranscodeSems() (chan struct{}, map[int64]chan struct{}) {
	transcodeSemsOnce.Do(func() {
		globalTranscodeSem = make(chan struct{}, transcodeLimit())
		transcodeUserSems = make(map[int64]chan struct{})
	})
	return globalTranscodeSem, transcodeUserSems
}

// acquireTranscodeSlot réserve une place ffmpeg : sémaphore global
// (GALAXIE_MAX_TRANSCODES, défaut 4, borné [1..8]) et plafond de 2 par
// utilisateur. Renvoie false si aucun slot n'est libéré en 30 s.
func acquireTranscodeSlot(uid int64) (release func(), ok bool) {
	gsem, usems := getTranscodeSems()
	transcodeUserMu.Lock()
	usem, exists := usems[uid]
	if !exists {
		usem = make(chan struct{}, 2)
		usems[uid] = usem
	}
	transcodeUserMu.Unlock()

	select {
	case gsem <- struct{}{}:
	case <-time.After(30 * time.Second):
		return nil, false
	}
	select {
	case usem <- struct{}{}:
	case <-time.After(30 * time.Second):
		<-gsem
		return nil, false
	}
	return func() { <-usem; <-gsem }, true
}

var (
	inflightMu sync.Mutex
	inflight   = map[string]chan struct{}{}
)

// beginTranscodeFlight mutualise les transcodages identiques (même fichier,
// même bitrate, mise en cache complète) : un seul ffmpeg à la fois, les
// requêtes concurrentes attendent puis servent le cache.
func beginTranscodeFlight(key string) (wait chan struct{}, done func()) {
	inflightMu.Lock()
	defer inflightMu.Unlock()
	if ch, ok := inflight[key]; ok {
		return ch, nil
	}
	ch := make(chan struct{})
	inflight[key] = ch
	return nil, func() {
		inflightMu.Lock()
		delete(inflight, key)
		close(ch)
		inflightMu.Unlock()
	}
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var filePath, format string
	if err := s.DB.QueryRow(`SELECT file_path, format FROM tracks WHERE id = ?`, id).Scan(&filePath, &format); err != nil {
		http.NotFound(w, r)
		return
	}
	// G4 : refuser tout fichier dont le chemin réel sort de la bibliothèque.
	if !s.safeFilePath(filePath) {
		http.NotFound(w, r)
		return
	}

	reqFormat := strings.ToLower(r.URL.Query().Get("format"))
	if reqFormat != "" && reqFormat != "opus" {
		reqFormat = ""
	}
	allowedBitrates := map[string]string{
		"96": "96k", "96k": "96k", "128": "128k", "128k": "128k",
		"192": "192k", "192k": "192k", "256": "256k", "256k": "256k", "320": "320k", "320k": "320k",
	}
	bitrate, ok := allowedBitrates[strings.ToLower(r.URL.Query().Get("bitrate"))]
	if !ok {
		bitrate = "192k"
	}

	if reqFormat == "" && !needsTranscode[strings.ToLower(format)] {
		if storage.IsS3Path(filePath) {
			key := storage.KeyFromPath(filePath)
			obj, info, err := storage.OpenObject(r.Context(), key)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer obj.Close()
			http.ServeContent(w, r, filepath.Base(key), info.LastModified, obj)
			return
		}
		http.ServeFile(w, r, filePath)
		return
	}

	startSec := 0.0
	if startRaw := r.URL.Query().Get("start"); startRaw != "" {
		if sec, err := strconv.ParseFloat(startRaw, 64); err == nil && sec > 0 {
			startSec = sec
		}
	}

	var cachePath string
	maxCacheBytes := transcodeCacheMaxBytes()
	if maxCacheBytes > 0 && s.DataDir != "" {
		if info, err := os.Stat(filePath); err == nil {
			cachePath = transcodeCachePath(s.DataDir, id, bitrate, info.ModTime().Unix())
			if _, err := os.Stat(cachePath); err == nil {
				touchCacheFile(cachePath)
				if startSec == 0 {
					w.Header().Set("Content-Type", "audio/ogg")
					w.Header().Set("X-Galaxie-Cache", "HIT")
					http.ServeFile(w, r, cachePath)
					return
				}
				// Seek rapide sans ré-encodage depuis le fichier déjà en cache
				release, ok := acquireTranscodeSlot(currentUserID(r))
				if !ok {
					http.Error(w, "trop de transcodages simultanés, réessayez plus tard", http.StatusServiceUnavailable)
					return
				}
				args := []string{"-v", "quiet", "-ss", fmt.Sprintf("%.2f", startSec), "-i", cachePath, "-c", "copy", "-f", "ogg", "pipe:1"}
				cmd := exec.CommandContext(r.Context(), "ffmpeg", args...)
				stdout, err := cmd.StdoutPipe()
				if err == nil && cmd.Start() == nil {
					w.Header().Set("Content-Type", "audio/ogg")
					w.Header().Set("Cache-Control", "no-store")
					w.Header().Set("X-Galaxie-Cache", "HIT-SEEK")
					_, _ = io.Copy(w, stdout)
					_ = cmd.Wait()
					release()
					return
				}
				release()
			}
		}
	}

	// G10 : mutualisation des transcodages complets identiques — un seul
	// ffmpeg par (piste, bitrate) tant que le cache n'est pas rempli.
	if startSec == 0 && cachePath != "" {
		if wait, done := beginTranscodeFlight(cachePath); wait != nil {
			select {
			case <-wait:
			case <-time.After(30 * time.Second):
			case <-r.Context().Done():
				return
			}
			if _, err := os.Stat(cachePath); err == nil {
				touchCacheFile(cachePath)
				w.Header().Set("Content-Type", "audio/ogg")
				w.Header().Set("X-Galaxie-Cache", "HIT")
				http.ServeFile(w, r, cachePath)
				return
			}
		} else {
			defer done()
		}
	}

	// G10 : sémaphores global + par utilisateur autour de ffmpeg.
	releaseSlot, ok := acquireTranscodeSlot(currentUserID(r))
	if !ok {
		http.Error(w, "trop de transcodages simultanés, réessayez plus tard", http.StatusServiceUnavailable)
		return
	}
	defer releaseSlot()

	args := []string{"-v", "quiet"}
	if startSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", startSec))
	}
	ffmpegInput := filePath
	if storage.IsS3Path(filePath) {
		presigned, err := storage.PresignGet(r.Context(), storage.KeyFromPath(filePath), 15*time.Minute)
		if err != nil {
			http.Error(w, "S3 presign error", http.StatusBadGateway)
			return
		}
		ffmpegInput = presigned
	}
	args = append(args, "-i", ffmpegInput, "-vn", "-c:a", "libopus", "-b:a", bitrate, "-f", "ogg", "pipe:1")
	cmd := exec.CommandContext(r.Context(), "ffmpeg", args...)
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
	w.Header().Set("X-Galaxie-Cache", "MISS")

	var tmpFile *os.File
	var tmpPath string
	if startSec == 0 && cachePath != "" {
		if os.MkdirAll(transcodeCacheDir(s.DataDir), 0o755) == nil {
			if f, err := os.CreateTemp(transcodeCacheDir(s.DataDir), "tc-*.tmp"); err == nil {
				tmpFile = f
				tmpPath = f.Name()
			}
		}
	}

	var dst io.Writer = w
	if tmpFile != nil {
		dst = io.MultiWriter(w, tmpFile)
	}
	_, copyErr := io.Copy(dst, stdout)
	waitErr := cmd.Wait()

	if tmpFile != nil {
		_ = tmpFile.Close()
		if copyErr == nil && waitErr == nil && r.Context().Err() == nil {
			if os.Rename(tmpPath, cachePath) == nil {
				go pruneTranscodeCache(s.DataDir, maxCacheBytes)
			} else {
				_ = os.Remove(tmpPath)
			}
		} else {
			_ = os.Remove(tmpPath)
		}
	}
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

func (s *Server) handleScanEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	lastPayload := ""
	sendStatus := func() bool {
		b, err := json.Marshal(scanner.GetStatus())
		if err != nil {
			return false
		}
		payload := string(b)
		if payload != lastPayload {
			lastPayload = payload
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		}
		return true
	}

	sendStatus()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			sendStatus()
		}
	}
}

func scanAlbums(rows *sql.Rows) []AlbumDTO {
	res := []AlbumDTO{}
	for rows.Next() {
		var a AlbumDTO
		if rows.Scan(&a.ID, &a.ArtistID, &a.Title, &a.Artist, &a.Year, &a.Genre, &a.CoverHash, &a.ArtistImageHash) == nil {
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
		if err := rows.Scan(&t.ID, &t.AlbumID, &t.Title, &t.Artist, &t.Album, &t.CoverHash, &t.TrackNum, &t.DiscNum, &t.DurationMs, &t.Format, &t.SampleRate, &t.BitDepth, &t.ReplayGainDb, &t.ReplayGainAlbumDb, &fav, &t.PlayCount); err == nil {
			t.IsFavorite = fav == 1
			res = append(res, t)
		} else {
			fmt.Fprintf(os.Stderr, "scanTracks error: %v\n", err)
		}
	}
	return res
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleLyrics(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var filePath, title, artist, album string
	var durationMs int
	err = s.DB.QueryRow(`
SELECT t.file_path, t.title, ar.name, al.title, t.duration_ms
FROM tracks t
JOIN albums al ON al.id = t.album_id
JOIN artists ar ON ar.id = t.artist_id
WHERE t.id = ?
`, id).Scan(&filePath, &title, &artist, &album, &durationMs)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// G4 : refuser les pistes dont le chemin réel sort de la bibliothèque.
	if !s.safeFilePath(filePath) {
		http.NotFound(w, r)
		return
	}

	// 1. Fichier .lrc local à côté de la piste
	lrcPath := strings.TrimSuffix(filePath, filepath.Ext(filePath)) + ".lrc"
	if s.safeFilePath(lrcPath) {
		if data, err := os.ReadFile(lrcPath); err == nil && len(data) > 0 {
			writeJSON(w, map[string]any{"synced": true, "lyrics": string(data), "source": "local"})
			return
		}
	}

	// 2. Fallback en ligne : LRCLIB.net (API ouverte sans clé),
	// désactivable via GALAXIE_ONLINE_METADATA=0.
	if !scanner.OnlineMetadataEnabled() {
		writeJSON(w, map[string]any{"synced": false, "lyrics": "", "source": "none"})
		return
	}
	params := url.Values{}
	params.Set("artist_name", artist)
	params.Set("track_name", title)
	if album != "" && album != "Album inconnu" {
		params.Set("album_name", album)
	}
	if durationMs > 0 {
		params.Set("duration", strconv.Itoa(durationMs/1000))
	}

	client := &http.Client{Timeout: 6 * time.Second}
	req, _ := http.NewRequestWithContext(r.Context(), "GET", "https://lrclib.net/api/get?"+params.Encode(), nil)
	req.Header.Set("User-Agent", version.UserAgent())
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		writeJSON(w, map[string]any{"synced": false, "lyrics": "", "source": "none"})
		return
	}
	defer resp.Body.Close()

	var lrcResp struct {
		SyncedLyrics string `json:"syncedLyrics"`
		PlainLyrics  string `json:"plainLyrics"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&lrcResp); err != nil {
		writeJSON(w, map[string]any{"synced": false, "lyrics": "", "source": "none"})
		return
	}
	if strings.TrimSpace(lrcResp.SyncedLyrics) != "" {
		writeJSON(w, map[string]any{"synced": true, "lyrics": lrcResp.SyncedLyrics, "source": "lrclib"})
		return
	}
	if strings.TrimSpace(lrcResp.PlainLyrics) != "" {
		writeJSON(w, map[string]any{"synced": false, "lyrics": lrcResp.PlainLyrics, "source": "lrclib"})
		return
	}
	writeJSON(w, map[string]any{"synced": false, "lyrics": "", "source": fmt.Sprintf("none")})
}

func (s *Server) handleUpdateAlbum(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var body struct {
		Title string `json:"title"`
		Genre string `json:"genre"`
		Year  *int   `json:"year"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	title := strings.TrimSpace(body.Title)
	genre := strings.TrimSpace(body.Genre)
	if title == "" {
		http.Error(w, "titre requis", 400)
		return
	}
	if genre == "" {
		genre = "Inconnu"
	}
	if body.Year != nil && *body.Year >= 0 && *body.Year <= 2100 {
		if _, err := s.DB.Exec(`UPDATE albums SET title = ?, genre = ?, year = ?, is_custom = 1 WHERE id = ?`, title, genre, *body.Year, id); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]any{"status": "ok", "id": id, "title": title, "genre": genre, "year": *body.Year})
		return
	}
	if _, err := s.DB.Exec(`UPDATE albums SET title = ?, genre = ?, is_custom = 1 WHERE id = ?`, title, genre, id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "id": id, "title": title, "genre": genre})
}

func (s *Server) handleUpdateAlbumCover(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	coversDir := filepath.Join(s.DataDir, "covers")
	os.MkdirAll(coversDir, 0755)

	tmpFile, err := os.CreateTemp(coversDir, "upload-*")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			tmpFile.Close()
			http.Error(w, "fichier trop volumineux (max 10 Mo)", 400)
			return
		}
		file, _, err := r.FormFile("cover")
		if err != nil {
			tmpFile.Close()
			http.Error(w, "champ 'cover' manquant", 400)
			return
		}
		defer file.Close()
		_, err = io.Copy(tmpFile, io.LimitReader(file, 10<<20))
		tmpFile.Close()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	} else {
		var body struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !isSafePublicURL(body.URL) {
			tmpFile.Close()
			http.Error(w, "URL invalide", 400)
			return
		}
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Get(body.URL)
		if err != nil || resp.StatusCode != 200 {
			tmpFile.Close()
			if resp != nil {
				resp.Body.Close()
			}
			http.Error(w, "impossible de télécharger l'image", 400)
			return
		}
		defer resp.Body.Close()
		_, err = io.Copy(tmpFile, io.LimitReader(resp.Body, 10<<20))
		tmpFile.Close()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}

	// Nouveau hash unique pour invalider le cache navigateur/SW
	sum := md5.Sum([]byte(fmt.Sprintf("custom|%d|%d", id, time.Now().UnixNano())))
	hash := "cu_" + hex.EncodeToString(sum[:])
	dest := filepath.Join(coversDir, hash+".jpg")

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "ffmpeg", "-y", "-v", "quiet", "-i", tmpPath, "-vf", "scale=512:512:force_original_aspect_ratio=decrease", "-q:v", "4", dest).Run(); err != nil {
		http.Error(w, "format d'image non supporté", 400)
		return
	}

	if _, err := s.DB.Exec(`UPDATE albums SET cover_hash = ? WHERE id = ?`, hash, id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "cover_hash": hash})
}

func isSafePublicURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return false
	}
	ips, err := net.LookupIP(u.Hostname())
	if err != nil || len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return false
		}
	}
	return true
}

// pathSuffixKeys décompose "a/b/c.flac" en ["a/b/c.flac", "b/c.flac", "c.flac"].
func pathSuffixKeys(p string) []string {
	parts := strings.Split(p, "/")
	keys := make([]string, 0, len(parts))
	for i := range parts {
		keys = append(keys, strings.Join(parts[i:], "/"))
	}
	return keys
}

func normalizeM3UKey(s string) string {
	r := strings.NewReplacer(
		"’", "'", "‘", "'", "ʼ", "'", "´", "'", "`", "'",
		"“", `"`, "”", `"`, "–", "-", "—", "-", "\\", "/",
	)
	return strings.Join(strings.Fields(strings.ToLower(r.Replace(strings.TrimSpace(s)))), " ")
}

func sanitizeM3UFilename(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == ' ' {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "playlist"
	}
	return out
}

func (s *Server) handleExportPlaylist(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var name string
	if err := s.DB.QueryRow(`SELECT name FROM playlists WHERE id = ? AND user_id = ?`, pid, uid).Scan(&name); err != nil {
		http.NotFound(w, r)
		return
	}

	rows, err := s.DB.Query(`
		SELECT t.title, ar.name, t.duration_ms, t.file_path
		FROM playlist_tracks pt
		JOIN tracks t ON t.id = pt.track_id
		JOIN artists ar ON ar.id = t.artist_id
		WHERE pt.playlist_id = ?
		ORDER BY pt.position, t.id
	`, pid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")
	sb.WriteString("#PLAYLIST:" + strings.ReplaceAll(name, "\n", " ") + "\n")
	for rows.Next() {
		var title, artist, filePath string
		var durationMs int
		if rows.Scan(&title, &artist, &durationMs, &filePath) != nil {
			continue
		}
		sec := -1
		if durationMs > 0 {
			sec = durationMs / 1000
		}
		rel := filePath
		if s.MusicDir != "" {
			if rPath, err := filepath.Rel(s.MusicDir, filePath); err == nil && !strings.HasPrefix(rPath, "..") {
				rel = filepath.ToSlash(rPath)
			}
		} else {
			rel = filepath.ToSlash(filePath)
		}
		sb.WriteString(fmt.Sprintf("#EXTINF:%d,%s - %s\n%s\n", sec, artist, title, rel))
	}

	w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.m3u8"`, sanitizeM3UFilename(name)))
	_, _ = w.Write([]byte(sb.String()))
}

func (s *Server) handleImportPlaylist(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var body struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	content := strings.TrimPrefix(strings.ReplaceAll(body.Content, "\r\n", "\n"), "\ufeff")
	if strings.TrimSpace(content) == "" {
		http.Error(w, "fichier m3u8 vide", 400)
		return
	}

	rows, err := s.DB.Query(`
		SELECT t.id, t.file_path, t.title, ar.name
		FROM tracks t
		JOIN artists ar ON ar.id = t.artist_id
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	byRel := map[string]int64{}
	bySuffix := map[string]int64{} // index de suffixes par segments (G9, anti-quadratique)
	byBase := map[string]int64{}
	byMeta := map[string]int64{}
	for rows.Next() {
		var id int64
		var fp, title, artist string
		if rows.Scan(&id, &fp, &title, &artist) != nil {
			continue
		}
		normFull := strings.ToLower(filepath.ToSlash(fp))
		rel := normFull
		if s.MusicDir != "" {
			if rPath, err := filepath.Rel(s.MusicDir, fp); err == nil && !strings.HasPrefix(rPath, "..") {
				rel = strings.ToLower(filepath.ToSlash(rPath))
			}
		}
		base := strings.ToLower(filepath.Base(strings.ReplaceAll(fp, "\\", "/")))
		for _, seg := range pathSuffixKeys(rel) {
			if _, exists := bySuffix[seg]; !exists {
				bySuffix[seg] = id
			}
		}
		byRel[rel] = id
		byRel[normFull] = id
		if _, exists := byBase[base]; !exists {
			byBase[base] = id
		}
		byMeta[normalizeM3UKey(artist)+"|"+normalizeM3UKey(title)] = id
	}
	rows.Close()

	plName := strings.TrimSpace(body.Name)
	var matchedIDs []int64
	seenID := map[int64]bool{}
	var unmatched []string
	totalEntries := 0
	pendingArtist := ""
	pendingTitle := ""

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#PLAYLIST:") {
			if plName == "" {
				plName = strings.TrimSpace(strings.TrimPrefix(line, "#PLAYLIST:"))
			}
			continue
		}
		if strings.HasPrefix(line, "#EXTINF:") {
			if comma := strings.Index(line, ","); comma >= 0 {
				meta := strings.TrimSpace(line[comma+1:])
				if dash := strings.Index(meta, " - "); dash > 0 {
					pendingArtist = strings.TrimSpace(meta[:dash])
					pendingTitle = strings.TrimSpace(meta[dash+3:])
				} else {
					pendingArtist = ""
					pendingTitle = meta
				}
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}

		totalEntries++
		// G9 : plafond d'entrées pour un import M3U.
		if totalEntries > maxM3UEntries {
			http.Error(w, "playlist m3u trop grande (20000 entrées max)", http.StatusRequestEntityTooLarge)
			return
		}
		cleanPath := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(line, "\\", "/"), "./"))
		var foundID int64

		if id, ok := byRel[cleanPath]; ok {
			foundID = id
		}
		if foundID == 0 {
			for _, suffix := range pathSuffixKeys(cleanPath) {
				if id, ok := bySuffix[suffix]; ok {
					foundID = id
					break
				}
			}
		}
		if foundID == 0 {
			base := filepath.Base(cleanPath)
			if id, ok := byBase[base]; ok {
				foundID = id
			}
		}
		if foundID == 0 && pendingArtist != "" && pendingTitle != "" {
			if id, ok := byMeta[normalizeM3UKey(pendingArtist)+"|"+normalizeM3UKey(pendingTitle)]; ok {
				foundID = id
			}
		}

		pendingArtist = ""
		pendingTitle = ""

		if foundID > 0 {
			if !seenID[foundID] {
				seenID[foundID] = true
				matchedIDs = append(matchedIDs, foundID)
			}
		} else if len(unmatched) < 20 {
			unmatched = append(unmatched, line)
		}
	}

	if plName == "" {
		plName = "Playlist importée"
	}

	res, err := s.DB.Exec(`INSERT INTO playlists (user_id, name) VALUES (?, ?)`, uid, plName)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pid, _ := res.LastInsertId()
	for pos, tid := range matchedIDs {
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO playlist_tracks (playlist_id, track_id, position) VALUES (?, ?, ?)`, pid, tid, pos+1)
	}

	writeJSON(w, map[string]any{
		"id":        pid,
		"name":      plName,
		"matched":   len(matchedIDs),
		"total":     totalEntries,
		"unmatched": unmatched,
	})
}

func (s *Server) handleSmartPlaylists(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var hiresCnt, recentCnt, unplayedCnt, topCnt int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM tracks WHERE bit_depth >= 24 OR sample_rate > 48000`).Scan(&hiresCnt)
	_ = s.DB.QueryRow(`
		SELECT COUNT(*) FROM tracks t
		JOIN albums al ON al.id = t.album_id
		WHERE al.created_at >= datetime('now', '-30 days')
	`).Scan(&recentCnt)
	_ = s.DB.QueryRow(`
		SELECT COUNT(*) FROM tracks t
		LEFT JOIN user_plays up ON up.track_id = t.id AND up.user_id = ?
		WHERE COALESCE(up.play_count, 0) = 0
	`, uid).Scan(&unplayedCnt)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM user_plays WHERE user_id = ? AND play_count > 0`, uid).Scan(&topCnt)
	if topCnt > 50 {
		topCnt = 50
	}

	writeJSON(w, []map[string]any{
		{"key": "hires", "name": "Hi-Res Audio (24-bit / >48 kHz)", "description": "Pistes haute résolution de ta bibliothèque", "track_count": hiresCnt},
		{"key": "recent-added", "name": "Ajoutés récemment (30 jours)", "description": "Nouveaux albums indexés ce mois-ci", "track_count": recentCnt},
		{"key": "unplayed", "name": "Jamais écoutés", "description": "Titres encore non découverts", "track_count": unplayedCnt},
		{"key": "top-played", "name": "Top 50 les plus écoutés", "description": "Tes morceaux favoris en rotation", "track_count": topCnt},
	})
}

func (s *Server) handleSmartPlaylistTracks(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	key := r.PathValue("key")
	var query string
	var title string

	switch key {
	case "hires":
		title = "Hi-Res Audio (24-bit / >48 kHz)"
		query = trackSelectForUser + ` WHERE t.bit_depth >= 24 OR t.sample_rate > 48000 ORDER BY t.sample_rate DESC, t.bit_depth DESC, ar.sort_name, al.title, t.disc_num, t.track_num LIMIT 200`
	case "recent-added":
		title = "Ajoutés récemment (30 jours)"
		query = trackSelectForUser + ` WHERE al.created_at >= datetime('now', '-30 days') ORDER BY al.created_at DESC, t.disc_num, t.track_num LIMIT 200`
	case "unplayed":
		title = "Jamais écoutés"
		query = trackSelectForUser + ` WHERE COALESCE(up.play_count, 0) = 0 ORDER BY RANDOM() LIMIT 100`
	case "top-played":
		title = "Top 50 les plus écoutés"
		query = trackSelectForUser + ` WHERE COALESCE(up.play_count, 0) > 0 ORDER BY up.play_count DESC, up.last_played_at DESC LIMIT 50`
	default:
		http.NotFound(w, r)
		return
	}

	rows, err := s.DB.Query(query, uid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	writeJSON(w, map[string]any{"key": key, "name": title, "tracks": scanTracks(rows)})
}

func (s *Server) handleGetScrobbleSettings(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	provider := "listenbrainz"
	endpoint := "https://api.listenbrainz.org"
	var token string
	var enabled int
	_ = s.DB.QueryRow(`SELECT provider, endpoint, token, enabled FROM user_scrobble_settings WHERE user_id = ?`, uid).
		Scan(&provider, &endpoint, &token, &enabled)
	writeJSON(w, map[string]any{
		"provider":  provider,
		"endpoint":  endpoint,
		"has_token": strings.TrimSpace(token) != "",
		"enabled":   enabled == 1,
	})
}

func (s *Server) handleSaveScrobbleSettings(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var body struct {
		Provider string `json:"provider"`
		Endpoint string `json:"endpoint"`
		Token    string `json:"token"`
		Enabled  bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	provider := strings.ToLower(strings.TrimSpace(body.Provider))
	if provider != "maloja" {
		provider = "listenbrainz"
	}
	endpoint := strings.TrimRight(strings.TrimSpace(body.Endpoint), "/")
	if endpoint == "" {
		endpoint = "https://api.listenbrainz.org"
	}
	// G3 : une URL de scrobbling personnalisée doit être en https, sinon le
	// serveur pourrait être utilisé comme sonde vers le réseau interne.
	if !strings.HasPrefix(endpoint, "https://") {
		http.Error(w, "endpoint scrobbling : https obligatoire", 400)
		return
	}
	token := strings.TrimSpace(body.Token)
	if token == "" {
		_ = s.DB.QueryRow(`SELECT token FROM user_scrobble_settings WHERE user_id = ?`, uid).Scan(&token)
	}
	en := 0
	if body.Enabled {
		en = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO user_scrobble_settings (user_id, provider, endpoint, token, enabled)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			provider = excluded.provider,
			endpoint = excluded.endpoint,
			token = excluded.token,
			enabled = excluded.enabled
	`, uid, provider, endpoint, token, en)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{
		"status":    "ok",
		"provider":  provider,
		"endpoint":  endpoint,
		"has_token": token != "",
		"enabled":   en == 1,
	})
}

func (s *Server) scrobbleTrack(uid, tid int64) {
	var provider, endpoint, token string
	var enabled int
	if err := s.DB.QueryRow(`SELECT provider, endpoint, token, enabled FROM user_scrobble_settings WHERE user_id = ?`, uid).
		Scan(&provider, &endpoint, &token, &enabled); err != nil || enabled != 1 || strings.TrimSpace(token) == "" {
		return
	}
	var title, artist, album string
	var durationMs int
	if err := s.DB.QueryRow(`
		SELECT t.title, ar.name, al.title, t.duration_ms
		FROM tracks t
		JOIN albums al ON al.id = t.album_id
		JOIN artists ar ON ar.id = t.artist_id
		WHERE t.id = ?
	`, tid).Scan(&title, &artist, &album, &durationMs); err != nil {
		return
	}

	base := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if base == "" {
		base = "https://api.listenbrainz.org"
	}
	// G3 : jamais de scrobbling vers autre chose que du https.
	if !strings.HasPrefix(base, "https://") {
		return
	}
	targetURL := base + "/1/submit-listens"
	if provider == "maloja" && !strings.Contains(base, "/apis/listenbrainz") {
		targetURL = base + "/apis/listenbrainz/1/submit-listens"
	}

	payload := map[string]any{
		"listen_type": "single",
		"payload": []map[string]any{
			{
				"listened_at": time.Now().Unix(),
				"track_metadata": map[string]any{
					"artist_name":  artist,
					"track_name":   title,
					"release_name": album,
					"additional_info": map[string]any{
						"media_player": "Galaxie",
						"duration_ms":  durationMs,
					},
				},
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}

	req, err := http.NewRequest("POST", targetURL, bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Token "+strings.TrimSpace(token))
	req.Header.Set("User-Agent", version.UserAgent())

	client := outboundClientFactory(6 * time.Second)
	resp, err := client.Do(req)
	if err == nil && resp != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}
}

func (s *Server) handleRenamePlaylist(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		http.Error(w, "nom requis", 400)
		return
	}
	res, err := s.DB.Exec(`UPDATE playlists SET name = ? WHERE id = ? AND user_id = ?`, strings.TrimSpace(body.Name), pid, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "id": pid, "name": strings.TrimSpace(body.Name)})
}

func (s *Server) handleDuplicatePlaylist(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var origName string
	if err := s.DB.QueryRow(`SELECT name FROM playlists WHERE id = ? AND user_id = ?`, pid, uid).Scan(&origName); err != nil {
		http.NotFound(w, r)
		return
	}
	newName := origName + " (copie)"
	res, err := s.DB.Exec(`INSERT INTO playlists (user_id, name) VALUES (?, ?)`, uid, newName)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	newID, _ := res.LastInsertId()
	_, _ = s.DB.Exec(`
		INSERT INTO playlist_tracks (playlist_id, track_id, position)
		SELECT ?, track_id, position FROM playlist_tracks WHERE playlist_id = ?
	`, newID, pid)
	writeJSON(w, map[string]any{"status": "ok", "id": newID, "name": newName})
}

func (s *Server) handleReorderPlaylist(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	pid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var owner int64
	if err := s.DB.QueryRow(`SELECT user_id FROM playlists WHERE id = ?`, pid).Scan(&owner); err != nil || owner != uid {
		http.Error(w, "forbidden", 403)
		return
	}
	var body struct {
		TrackIDs []int64 `json:"track_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer tx.Rollback()
	for idx, tid := range body.TrackIDs {
		_, _ = tx.Exec(`UPDATE playlist_tracks SET position = ? WHERE playlist_id = ? AND track_id = ?`, idx+1, pid, tid)
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Server) handleUpdateTrack(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var body struct {
		Title  string `json:"title"`
		Artist string `json:"artist"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	title := strings.TrimSpace(body.Title)
	artist := strings.TrimSpace(body.Artist)
	if title == "" {
		http.Error(w, "titre requis", 400)
		return
	}

	var curArtistID int64
	if err := s.DB.QueryRow(`SELECT artist_id FROM tracks WHERE id = ?`, id).Scan(&curArtistID); err != nil {
		http.NotFound(w, r)
		return
	}

	artistID := curArtistID
	resolvedArtist := ""
	if artist != "" {
		sortName := strings.ToLower(artist)
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO artists (name, sort_name) VALUES (?, ?)`, artist, sortName)
		if err := s.DB.QueryRow(`SELECT id, name FROM artists WHERE name = ? OR LOWER(name) = LOWER(?) LIMIT 1`, artist, artist).
			Scan(&artistID, &resolvedArtist); err != nil {
			artistID = curArtistID
		}
	}
	if resolvedArtist == "" {
		_ = s.DB.QueryRow(`SELECT name FROM artists WHERE id = ?`, artistID).Scan(&resolvedArtist)
	}

	if _, err := s.DB.Exec(`UPDATE tracks SET title = ?, artist_id = ? WHERE id = ?`, title, artistID, id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok", "id": id, "title": title, "artist": resolvedArtist})
}

func (s *Server) handleCleanupOrphans(w http.ResponseWriter, r *http.Request) {
	resAlbums, err := s.DB.Exec(`DELETE FROM albums WHERE id NOT IN (SELECT DISTINCT album_id FROM tracks)`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	removedAlbums, _ := resAlbums.RowsAffected()

	resArtists, err := s.DB.Exec(`
		DELETE FROM artists
		WHERE id NOT IN (SELECT DISTINCT artist_id FROM tracks)
		  AND id NOT IN (SELECT DISTINCT artist_id FROM albums)
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	removedArtists, _ := resArtists.RowsAffected()

	writeJSON(w, map[string]any{
		"status":          "ok",
		"removed_albums":  removedAlbums,
		"removed_artists": removedArtists,
	})
}
