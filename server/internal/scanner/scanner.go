package scanner

import (
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var audioExts = map[string]bool{
	".flac": true, ".mp3": true, ".opus": true, ".ogg": true,
	".m4a": true, ".wav": true, ".aac": true, ".alac": true, ".dsf": true,
}

var httpClient = &http.Client{Timeout: 8 * time.Second}

type ffprobeOutput struct {
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

func ScanDir(conn *sql.DB, rootDir, dataDir string) (int, error) {
	coversDir := filepath.Join(dataDir, "covers")
	os.MkdirAll(coversDir, 0755)

	// Évite de réinterroger MusicBrainz plusieurs fois pour le même album pendant un scan
	triedOnline := map[string]bool{}
	count := 0

	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !audioExts[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}

		artistName, albumTitle, genre, trackTitle, trackNum, durationMs := probeFile(path, rootDir, d.Name())

		artistID, err := upsertArtist(conn, artistName)
		if err != nil {
			return err
		}

		albumKey := strings.ToLower(artistName + "|" + albumTitle)
		coverHash := ensureCover(path, coversDir, albumKey, artistName, albumTitle, triedOnline)

		albumID, err := upsertAlbum(conn, artistID, albumTitle, genre, coverHash)
		if err != nil {
			return err
		}

		_, err = conn.Exec(`
			INSERT INTO tracks (album_id, artist_id, title, track_num, duration_ms, file_path, file_size, file_mtime, format)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(file_path) DO UPDATE SET
				album_id=excluded.album_id,
				artist_id=excluded.artist_id,
				title=excluded.title,
				track_num=excluded.track_num,
				duration_ms=excluded.duration_ms,
				file_size=excluded.file_size,
				file_mtime=excluded.file_mtime
		`, albumID, artistID, trackTitle, trackNum, durationMs, path, info.Size(), info.ModTime().Unix(), strings.TrimPrefix(ext, "."))
		if err != nil {
			log.Printf("Erreur insertion %s: %v", path, err)
			return nil
		}
		count++
		return nil
	})
	return count, err
}

func probeFile(path, rootDir, fileName string) (artist, album, genre, title string, trackNum, durationMs int) {
	rel, _ := filepath.Rel(rootDir, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	artist = "Artiste inconnu"
	album = "Album inconnu"
	genre = "Inconnu"
	title = strings.TrimSuffix(fileName, filepath.Ext(fileName))

	if len(parts) >= 3 {
		artist = parts[len(parts)-3]
		album = parts[len(parts)-2]
	} else if len(parts) == 2 {
		folder := parts[0]
		if idx := strings.Index(folder, " - "); idx > 0 {
			artist = strings.TrimSpace(folder[:idx])
			album = strings.TrimSpace(folder[idx+3:])
		} else {
			album = folder
		}
	}

	out, err := exec.Command("ffprobe", "-v", "quiet", "-print_format", "json", "-show_format", path).Output()
	if err != nil {
		return
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return
	}

	if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil {
		durationMs = int(d * 1000)
	}

	tags := map[string]string{}
	for k, v := range parsed.Format.Tags {
		tags[strings.ToLower(k)] = strings.TrimSpace(v)
	}

	if v := firstNonEmpty(tags["album_artist"], tags["artist"]); v != "" {
		artist = v
	}
	if v := tags["album"]; v != "" {
		album = v
	}
	if v := tags["genre"]; v != "" {
		genre = v
	}
	if v := tags["title"]; v != "" {
		title = v
	}
	if v := tags["track"]; v != "" {
		if slash := strings.Index(v, "/"); slash > 0 {
			v = v[:slash]
		}
		if n, err := strconv.Atoi(v); err == nil {
			trackNum = n
		}
	}
	return
}

func ensureCover(trackPath, coversDir, key, artist, album string, triedOnline map[string]bool) string {
	sum := md5.Sum([]byte(key))
	hash := hex.EncodeToString(sum[:])
	dest := filepath.Join(coversDir, hash+".jpg")

	if _, err := os.Stat(dest); err == nil {
		return hash
	}

	// 1. Image locale dans le dossier
	dir := filepath.Dir(trackPath)
	candidates := []string{"cover.jpg", "cover.jpeg", "cover.png", "folder.jpg", "folder.png", "front.jpg", "front.png", "Cover.jpg", "Folder.jpg"}
	for _, name := range candidates {
		src := filepath.Join(dir, name)
		if _, err := os.Stat(src); err == nil {
			if err := exec.Command("ffmpeg", "-y", "-v", "quiet", "-i", src, "-vf", "scale=512:512:force_original_aspect_ratio=decrease", "-q:v", "4", dest).Run(); err == nil {
				return hash
			}
			if copyFile(src, dest) == nil {
				return hash
			}
		}
	}

	// 2. Pochette embarquée dans le fichier audio
	if err := exec.Command("ffmpeg", "-y", "-v", "quiet", "-i", trackPath, "-an", "-vcodec", "mjpeg", "-vf", "scale=512:512:force_original_aspect_ratio=decrease", "-frames:v", "1", dest).Run(); err == nil {
		if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
			return hash
		}
		os.Remove(dest)
	}

	// 3. Fallback en ligne : MusicBrainz + Cover Art Archive
	if !triedOnline[key] && artist != "Artiste inconnu" && album != "Album inconnu" {
		triedOnline[key] = true
		if downloadCoverArt(artist, album, dest) {
			return hash
		}
	}

	return ""
}

func downloadCoverArt(artist, album, dest string) bool {
	q := url.QueryEscape(fmt.Sprintf(`artist:"%s" AND release:"%s"`, artist, album))
	req, err := http.NewRequest("GET", "https://musicbrainz.org/ws/2/release/?query="+q+"&fmt=json&limit=1", nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "Galaxie/0.3 (https://github.com/boris22100/galaxie)")

	resp, err := httpClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		return false
	}
	defer resp.Body.Close()

	var mb struct {
		Releases []struct {
			ID string `json:"id"`
		} `json:"releases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&mb); err != nil || len(mb.Releases) == 0 {
		return false
	}

	coverURL := fmt.Sprintf("https://coverartarchive.org/release/%s/front-500", mb.Releases[0].ID)
	imgResp, err := httpClient.Get(coverURL)
	if err != nil || imgResp.StatusCode != 200 {
		if imgResp != nil {
			imgResp.Body.Close()
		}
		return false
	}
	defer imgResp.Body.Close()

	out, err := os.Create(dest)
	if err != nil {
		return false
	}
	defer out.Close()
	n, err := io.Copy(out, imgResp.Body)
	if err != nil || n == 0 {
		os.Remove(dest)
		return false
	}
	return true
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func upsertArtist(conn *sql.DB, name string) (int64, error) {
	_, err := conn.Exec(`INSERT OR IGNORE INTO artists (name, sort_name) VALUES (?, ?)`, name, strings.ToLower(name))
	if err != nil {
		return 0, err
	}
	var id int64
	err = conn.QueryRow(`SELECT id FROM artists WHERE name = ?`, name).Scan(&id)
	return id, err
}

func upsertAlbum(conn *sql.DB, artistID int64, title, genre, coverHash string) (int64, error) {
	_, err := conn.Exec(`
		INSERT INTO albums (artist_id, title, genre, cover_hash) VALUES (?, ?, ?, ?)
		ON CONFLICT(artist_id, title) DO UPDATE SET
			genre = CASE WHEN excluded.genre != 'Inconnu' THEN excluded.genre ELSE albums.genre END,
			cover_hash = CASE WHEN excluded.cover_hash != '' THEN excluded.cover_hash ELSE albums.cover_hash END
	`, artistID, title, genre, coverHash)
	if err != nil {
		return 0, err
	}
	var id int64
	err = conn.QueryRow(`SELECT id FROM albums WHERE artist_id = ? AND title = ?`, artistID, title).Scan(&id)
	return id, err
}
