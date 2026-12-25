package scanner

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/boris22100/galaxie/internal/storage"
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
	"sync"
	"time"

	"github.com/boris22100/galaxie/internal/version"
)

// IsAudioExt indique si une extension de fichier (avec point, insensible à
// la casse) est un format audio reconnu par le scanner.
func IsAudioExt(ext string) bool {
	return audioExts[strings.ToLower(ext)]
}

var audioExts = map[string]bool{
	".flac": true, ".mp3": true, ".opus": true, ".ogg": true,
	".m4a": true, ".wav": true, ".aac": true, ".alac": true,
	".dsf": true, ".wma": true, ".ape": true, ".aiff": true,
}

var httpClient = &http.Client{Timeout: 8 * time.Second}

type Status struct {
	Running   bool   `json:"running"`
	Mode      string `json:"mode"`
	Scanned   int    `json:"scanned"`
	Skipped   int    `json:"skipped"`
	Indexed   int    `json:"indexed"`
	Removed   int    `json:"removed"`
	LastRun   string `json:"last_run"`
	LastError string `json:"last_error,omitempty"`
}

var (
	statusMu sync.RWMutex
	current  Status
)

func GetStatus() Status {
	statusMu.RLock()
	defer statusMu.RUnlock()
	return current
}

type ffprobeStream struct {
	CodecType     string `json:"codec_type"`
	SampleRate    string `json:"sample_rate"`
	BitsPerSample int    `json:"bits_per_sample"`
	BitsPerRaw    string `json:"bits_per_raw_sample"`
	SampleFmt     string `json:"sample_fmt"`
}

type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
	Format  struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

type fileMeta struct {
	size  int64
	mtime int64
}

func ScanDir(conn *sql.DB, rootDir, dataDir string, forceFull bool) (int, error) {
	statusMu.Lock()
	if current.Running {
		statusMu.Unlock()
		return 0, fmt.Errorf("scan déjà en cours")
	}
	mode := "incremental"
	if forceFull {
		mode = "full"
	}
	current = Status{Running: true, Mode: mode}
	statusMu.Unlock()

	defer func() {
		statusMu.Lock()
		current.Running = false
		current.LastRun = time.Now().Format(time.RFC3339)
		statusMu.Unlock()
	}()

	coversDir := filepath.Join(dataDir, "covers")
	os.MkdirAll(coversDir, 0755)

	existing := map[string]fileMeta{}
	rows, err := conn.Query(`SELECT file_path, file_size, file_mtime FROM tracks`)
	if err == nil {
		for rows.Next() {
			var p string
			var sz, mt int64
			if rows.Scan(&p, &sz, &mt) == nil {
				existing[p] = fileMeta{size: sz, mtime: mt}
			}
		}
		rows.Close()
	}

	seen := map[string]bool{}
	triedAlbums := map[string]bool{}
	triedArtists := map[string]bool{}
	indexed := 0

	processEntry := func(path, probeTarget, fileName, ext string, size, mtime int64) error {
		seen[path] = true
		statusMu.Lock()
		current.Scanned++
		statusMu.Unlock()

		if !forceFull {
			if prev, ok := existing[path]; ok && prev.size == size && prev.mtime == mtime {
				statusMu.Lock()
				current.Skipped++
				statusMu.Unlock()
				return nil
			}
		}

		artistName, albumTitle, genre, trackTitle, trackNum, discNum, albumYear, durationMs, sampleRate, bitDepth, replaygainDb, replaygainAlbumDb := probeFile(probeTarget, rootDir, fileName)

		artistImg := ensureArtistImage(artistName, coversDir, triedArtists)
		artistID, err := upsertArtist(conn, artistName, artistImg)
		if err != nil {
			return err
		}

		var albumID int64
		var isCustom int
		_ = conn.QueryRow(`
			SELECT al.id, al.is_custom FROM tracks t
			JOIN albums al ON al.id = t.album_id
			WHERE t.file_path = ?
		`, path).Scan(&albumID, &isCustom)

		if isCustom != 1 || albumID == 0 {
			albumKey := normalizeMetaKey(artistName) + "|" + normalizeMetaKey(albumTitle)
			coverHash := ensureCover(probeTarget, coversDir, albumKey, artistName, albumTitle, triedAlbums)
			albumID, err = upsertAlbum(conn, artistID, albumTitle, genre, coverHash)
			if err != nil {
				return err
			}
		}

		if albumYear > 0 {
			_, _ = conn.Exec(`UPDATE albums SET year = ? WHERE id = ? AND (year = 0 OR year IS NULL OR is_custom = 0)`, albumYear, albumID)
		}
		_, err = conn.Exec(`
			INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format, sample_rate, bit_depth, replaygain_db, replaygain_album_db)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(file_path) DO UPDATE SET
					album_id=excluded.album_id,
					artist_id=excluded.artist_id,
					title=excluded.title,
					track_num=excluded.track_num,
					disc_num=excluded.disc_num,
					duration_ms=excluded.duration_ms,
					file_size=excluded.file_size,
					file_mtime=excluded.file_mtime,
					sample_rate=excluded.sample_rate,
					bit_depth=excluded.bit_depth,
					replaygain_db=excluded.replaygain_db,
					replaygain_album_db=excluded.replaygain_album_db`,
			albumID, artistID, trackTitle, trackNum, discNum, durationMs, path, size, mtime, strings.TrimPrefix(ext, "."), sampleRate, bitDepth, replaygainDb, replaygainAlbumDb)
		if err == nil {
			indexed++
			statusMu.Lock()
			current.Indexed++
			statusMu.Unlock()
		}
		return nil
	}

	var walkErrs []error
	if storage.IsS3Enabled() {
		objs, err := storage.ListObjects(context.Background())
		if err != nil {
			// G1 : un échec du listage S3 ne doit JAMAIS déclencher la purge
			// (seen resterait vide et toutes les pistes seraient supprimées).
			walkErrs = append(walkErrs, fmt.Errorf("listage S3: %w", err))
			log.Printf("Scan : listage S3 en échec, purge de pistes désactivée pour ce scan : %v", err)
			objs = nil
		} else {
			for _, obj := range objs {
				name := filepath.Base(obj.Key)
				ext := strings.ToLower(filepath.Ext(name))
				if !audioExts[ext] {
					continue
				}
				path := storage.PathForKey(obj.Key)
				probeTarget := path
				if !forceFull {
					if prev, ok := existing[path]; ok && prev.size == obj.Size && prev.mtime == obj.LastModified.Unix() {
						_ = processEntry(path, probeTarget, name, ext, obj.Size, obj.LastModified.Unix())
						continue
					}
				}
				if presigned, err := storage.PresignGet(context.Background(), obj.Key, storage.PresignScanExpiry()); err == nil {
					probeTarget = presigned
				}
				_ = processEntry(path, probeTarget, name, ext, obj.Size, obj.LastModified.Unix())
			}
		}
	} else {
		walkErr := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				// G1 : on ne traverse plus l'erreur en silence — on la collecte, on
				// continue le parcours, mais toute erreur interdira la purge.
				walkErrs = append(walkErrs, fmt.Errorf("parcours %s: %w", path, err))
				return nil
			}
			if d.IsDir() {
				return nil
			}
			// G4 : uniquement des fichiers réguliers — les liens symboliques sont
			// exclus pour ne jamais indexer (puis servir) un fichier hors bibliothèque.
			if !d.Type().IsRegular() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if !audioExts[ext] {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				walkErrs = append(walkErrs, fmt.Errorf("stat %s: %w", path, err))
				return nil
			}
			return processEntry(path, path, d.Name(), ext, info.Size(), info.ModTime().Unix())
		})
		if walkErr != nil {
			walkErrs = append(walkErrs, walkErr)
		}
	}

	var walkErr error
	// G1 : purge de pistes supprimées — uniquement si le parcours est complet
	// (aucune erreur), et plafonnée pour éviter une perte massive.
	removed := 0
	if len(walkErrs) > 0 {
		walkErr = errors.Join(walkErrs...)
		log.Printf("Scan : purge de pistes ignorée (erreur de parcours : %v)", walkErr)
	} else if len(existing) > 0 && len(seen) == 0 {
		// G1 : bibliothèque vide ou non montée alors que la base contient des
		// pistes — très probablement un volume non monté : on ne supprime rien.
		log.Printf("Scan : purge ignorée, aucune piste vue alors que la base en contient %d (volume non monté ?)", len(existing))
	} else {
		// G1 : plafond — au-delà de la moitié de la bibliothèque, une suppression
		// en un seul scan est considérée comme suspecte et refusée.
		maxRemovals := len(existing) / 2
		if maxRemovals < 1 {
			maxRemovals = 1
		}
		for oldPath := range existing {
			if seen[oldPath] {
				continue
			}
			if removed >= maxRemovals {
				log.Printf("Scan : plafond de suppression atteint (%d/%d pistes), le reste sera supprimé au scan suivant", maxRemovals, len(existing))
				break
			}
			if _, err := conn.Exec(`DELETE FROM tracks WHERE file_path = ?`, oldPath); err == nil {
				removed++
			}
		}
	}
	deduplicateLibrary(conn)
	conn.Exec(`DELETE FROM albums WHERE id NOT IN (SELECT DISTINCT album_id FROM tracks)`)
	// G12 : conserver les artistes encore référencés directement par des pistes
	// (ex. artiste modifié manuellement sur une piste) pour éviter leur
	// suppression en cascade au scan suivant.
	conn.Exec(`DELETE FROM artists WHERE id NOT IN (SELECT DISTINCT artist_id FROM albums) AND id NOT IN (SELECT DISTINCT artist_id FROM tracks)`)
	if removed > 0 {
		statusMu.Lock()
		current.Removed = removed
		statusMu.Unlock()
	}

	if walkErr != nil {
		statusMu.Lock()
		current.LastError = walkErr.Error()
		statusMu.Unlock()
	}
	return indexed, walkErr
}

func parseDiscNumber(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 1
	}
	if slash := strings.Index(raw, "/"); slash > 0 {
		raw = raw[:slash]
	}
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 {
		return n
	}
	return 1
}

func parseYear(raw string) int {
	raw = strings.TrimSpace(raw)
	if len(raw) < 4 {
		return 0
	}
	for i := 0; i <= len(raw)-4; i++ {
		chunk := raw[i : i+4]
		if chunk[0] >= '1' && chunk[0] <= '2' &&
			chunk[1] >= '0' && chunk[1] <= '9' &&
			chunk[2] >= '0' && chunk[2] <= '9' &&
			chunk[3] >= '0' && chunk[3] <= '9' {
			if y, err := strconv.Atoi(chunk); err == nil && y >= 1900 && y <= 2100 {
				return y
			}
		}
	}
	return 0
}

func parseGainValue(raw string, isR128 bool) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if isR128 {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			return v / 256.0, true
		}
		return 0, false
	}
	cleaned := strings.TrimSpace(strings.TrimSuffix(strings.ToLower(raw), "db"))
	if v, err := strconv.ParseFloat(strings.TrimSpace(cleaned), 64); err == nil {
		return v, true
	}
	return 0, false
}

func parseReplayGainPair(tags map[string]string) (trackGain, albumGain float64) {
	if v, ok := parseGainValue(tags["replaygain_track_gain"], false); ok {
		trackGain = v
	} else if v, ok := parseGainValue(tags["r128_track_gain"], true); ok {
		trackGain = v
	}
	if v, ok := parseGainValue(tags["replaygain_album_gain"], false); ok {
		albumGain = v
	} else if v, ok := parseGainValue(tags["r128_album_gain"], true); ok {
		albumGain = v
	}
	return trackGain, albumGain
}

func probeFile(path, rootDir, fileName string) (artist, album, genre, title string, trackNum, discNum, year, durationMs int, sampleRate, bitDepth int, replaygainDb, replaygainAlbumDb float64) {
	rel, _ := filepath.Rel(rootDir, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	artist = "Artiste inconnu"
	album = "Album inconnu"
	genre = "Inconnu"
	discNum = 1
	title = strings.TrimSuffix(fileName, filepath.Ext(fileName))

	if len(parts) >= 2 {
		parent := parts[len(parts)-2]
		if idx := strings.Index(parent, " - "); idx > 0 {
			artist = strings.TrimSpace(parent[:idx])
			album = strings.TrimSpace(parent[idx+3:])
		} else if len(parts) >= 3 {
			artist = parts[len(parts)-3]
			album = parent
		} else {
			album = parent
		}
	}

	out, err := exec.Command("ffprobe", "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", path).Output()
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
	sampleRate, bitDepth = parseAudioStreams(parsed.Streams)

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
	discNum = parseDiscNumber(firstNonEmpty(tags["disc"], tags["discnumber"], tags["tpos"]))
	year = parseYear(firstNonEmpty(tags["date"], tags["year"], tags["originalyear"], tags["tdrc"], tags["tyer"]))
	replaygainDb, replaygainAlbumDb = parseReplayGainPair(tags)
	return
}

// OnlineMetadataEnabled indique si le serveur est autorisé à contacter des
// services tiers (Deezer, MusicBrainz, Cover Art Archive, LRCLIB) pour
// récupérer pochettes, portraits et paroles manquants. Désactivable avec
// GALAXIE_ONLINE_METADATA=0 (documenté dans SECURITY.md).
func OnlineMetadataEnabled() bool {
	return os.Getenv("GALAXIE_ONLINE_METADATA") != "0"
}

func ensureArtistImage(artist, coversDir string, tried map[string]bool) string {
	if artist == "" || artist == "Artiste inconnu" {
		return ""
	}
	key := strings.ToLower(artist)
	sum := md5.Sum([]byte("artist|" + key))
	hash := "ar_" + hex.EncodeToString(sum[:])
	dest := filepath.Join(coversDir, hash+".jpg")

	if _, err := os.Stat(dest); err == nil {
		return hash
	}
	if tried[key] {
		return ""
	}
	tried[key] = true
	if !OnlineMetadataEnabled() {
		return ""
	}

	// API publique Deezer (portraits d'artistes sans clé)
	resp, err := httpClient.Get("https://api.deezer.com/search/artist?q=" + url.QueryEscape(artist) + "&limit=1")
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		return ""
	}
	defer resp.Body.Close()

	var dz struct {
		Data []struct {
			PictureBig    string `json:"picture_big"`
			PictureMedium string `json:"picture_medium"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dz); err != nil || len(dz.Data) == 0 {
		return ""
	}
	imgURL := firstNonEmpty(dz.Data[0].PictureBig, dz.Data[0].PictureMedium)
	if imgURL == "" || !downloadImage(imgURL, dest) {
		return ""
	}
	return hash
}

func ensureCover(trackPath, coversDir, key, artist, album string, triedOnline map[string]bool) string {
	sum := md5.Sum([]byte(key))
	hash := hex.EncodeToString(sum[:])
	dest := filepath.Join(coversDir, hash+".jpg")

	if _, err := os.Stat(dest); err == nil {
		return hash
	}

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

	if err := exec.Command("ffmpeg", "-y", "-v", "quiet", "-i", trackPath, "-an", "-vcodec", "mjpeg", "-vf", "scale=512:512:force_original_aspect_ratio=decrease", "-frames:v", "1", dest).Run(); err == nil {
		if st, err := os.Stat(dest); err == nil && st.Size() > 0 {
			return hash
		}
		os.Remove(dest)
	}

	if !triedOnline[key] && artist != "Artiste inconnu" && album != "Album inconnu" && OnlineMetadataEnabled() {
		triedOnline[key] = true
		if downloadDeezerAlbumCover(artist, album, dest) || downloadCoverArt(artist, album, dest) {
			return hash
		}
	}

	return ""
}

func downloadDeezerAlbumCover(artist, album, dest string) bool {
	q := url.QueryEscape(artist + " " + album)
	resp, err := httpClient.Get("https://api.deezer.com/search/album?q=" + q + "&limit=1")
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		return false
	}
	defer resp.Body.Close()

	var dz struct {
		Data []struct {
			CoverBig    string `json:"cover_big"`
			CoverMedium string `json:"cover_medium"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dz); err != nil || len(dz.Data) == 0 {
		return false
	}
	imgURL := firstNonEmpty(dz.Data[0].CoverBig, dz.Data[0].CoverMedium)
	return imgURL != "" && downloadImage(imgURL, dest)
}

func downloadCoverArt(artist, album, dest string) bool {
	q := url.QueryEscape(fmt.Sprintf(`artist:"%s" AND release:"%s"`, artist, album))
	req, err := http.NewRequest("GET", "https://musicbrainz.org/ws/2/release/?query="+q+"&fmt=json&limit=1", nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", version.UserAgent())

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
	return downloadImage(fmt.Sprintf("https://coverartarchive.org/release/%s/front-500", mb.Releases[0].ID), dest)
}

func downloadImage(imgURL, dest string) bool {
	resp, err := httpClient.Get(imgURL)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		return false
	}
	defer resp.Body.Close()

	out, err := os.Create(dest)
	if err != nil {
		return false
	}
	defer out.Close()
	n, err := io.Copy(out, resp.Body)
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

var metaKeyReplacer = strings.NewReplacer(
	"’", "'",
	"‘", "'",
	"ʼ", "'",
	"´", "'",
	"`", "'",
	"“", `"`,
	"”", `"`,
	"«", `"`,
	"»", `"`,
	"–", "-",
	"—", "-",
	"−", "-",
)

func normalizeMetaKey(s string) string {
	s = metaKeyReplacer.Replace(strings.TrimSpace(s))
	s = strings.ToLower(s)
	return strings.Join(strings.Fields(s), " ")
}

func upsertArtist(conn *sql.DB, name, imageHash string) (int64, error) {
	norm := normalizeMetaKey(name)
	rows, err := conn.Query(`SELECT id, name FROM artists ORDER BY id ASC`)
	if err == nil {
		var matchedID int64
		for rows.Next() {
			var id int64
			var existingName string
			if rows.Scan(&id, &existingName) == nil && normalizeMetaKey(existingName) == norm {
				matchedID = id
				break
			}
		}
		rows.Close()
		if matchedID > 0 {
			if imageHash != "" {
				_, _ = conn.Exec(`UPDATE artists SET image_hash = ? WHERE id = ? AND image_hash = ''`, imageHash, matchedID)
			}
			return matchedID, nil
		}
	}

	_, err = conn.Exec(`
		INSERT INTO artists (name, sort_name, image_hash) VALUES (?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			image_hash = CASE WHEN excluded.image_hash != '' THEN excluded.image_hash ELSE artists.image_hash END
	`, name, norm, imageHash)
	if err != nil {
		return 0, err
	}
	var id int64
	err = conn.QueryRow(`SELECT id FROM artists WHERE name = ?`, name).Scan(&id)
	return id, err
}

func upsertAlbum(conn *sql.DB, artistID int64, title, genre, coverHash string) (int64, error) {
	norm := normalizeMetaKey(title)
	rows, err := conn.Query(`SELECT id, title FROM albums WHERE artist_id = ? ORDER BY id ASC`, artistID)
	if err == nil {
		var matchedID int64
		for rows.Next() {
			var id int64
			var existingTitle string
			if rows.Scan(&id, &existingTitle) == nil && normalizeMetaKey(existingTitle) == norm {
				matchedID = id
				break
			}
		}
		rows.Close()
		if matchedID > 0 {
			if genre != "" && genre != "Inconnu" {
				_, _ = conn.Exec(`UPDATE albums SET genre = ? WHERE id = ? AND (genre = '' OR genre = 'Inconnu')`, genre, matchedID)
			}
			if coverHash != "" {
				_, _ = conn.Exec(`UPDATE albums SET cover_hash = ? WHERE id = ? AND cover_hash = ''`, coverHash, matchedID)
			}
			return matchedID, nil
		}
	}

	_, err = conn.Exec(`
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

func deduplicateLibrary(conn *sql.DB) {
	// 1. Fusion des artistes doublons (casse / apostrophes)
	aRows, err := conn.Query(`SELECT id, name, image_hash FROM artists ORDER BY id ASC`)
	if err == nil {
		type artistRec struct {
			id   int64
			name string
			img  string
		}
		var all []artistRec
		for aRows.Next() {
			var r artistRec
			if aRows.Scan(&r.id, &r.name, &r.img) == nil {
				all = append(all, r)
			}
		}
		aRows.Close()

		byKey := map[string]artistRec{}
		for _, a := range all {
			k := normalizeMetaKey(a.name)
			keep, exists := byKey[k]
			if !exists {
				byKey[k] = a
				continue
			}
			_, _ = conn.Exec(`UPDATE tracks SET artist_id = ? WHERE artist_id = ?`, keep.id, a.id)
			_, _ = conn.Exec(`UPDATE OR IGNORE albums SET artist_id = ? WHERE artist_id = ?`, keep.id, a.id)
			if keep.img == "" && a.img != "" {
				_, _ = conn.Exec(`UPDATE artists SET image_hash = ? WHERE id = ?`, a.img, keep.id)
				keep.img = a.img
				byKey[k] = keep
			}
			_, _ = conn.Exec(`DELETE FROM artists WHERE id = ?`, a.id)
		}
	}

	// 2. Fusion des albums doublons d'un même artiste (ex: L’École... vs L'école...)
	alRows, err := conn.Query(`SELECT id, artist_id, title, genre, cover_hash FROM albums ORDER BY id ASC`)
	if err == nil {
		type albumRec struct {
			id       int64
			artistID int64
			title    string
			genre    string
			cover    string
		}
		var all []albumRec
		for alRows.Next() {
			var r albumRec
			if alRows.Scan(&r.id, &r.artistID, &r.title, &r.genre, &r.cover) == nil {
				all = append(all, r)
			}
		}
		alRows.Close()

		type albKey struct {
			artistID int64
			norm     string
		}
		byKey := map[albKey]albumRec{}
		for _, al := range all {
			k := albKey{artistID: al.artistID, norm: normalizeMetaKey(al.title)}
			keep, exists := byKey[k]
			if !exists {
				byKey[k] = al
				continue
			}
			_, _ = conn.Exec(`UPDATE tracks SET album_id = ? WHERE album_id = ?`, keep.id, al.id)
			if keep.cover == "" && al.cover != "" {
				_, _ = conn.Exec(`UPDATE albums SET cover_hash = ? WHERE id = ?`, al.cover, keep.id)
				keep.cover = al.cover
			}
			if (keep.genre == "" || keep.genre == "Inconnu") && al.genre != "" && al.genre != "Inconnu" {
				_, _ = conn.Exec(`UPDATE albums SET genre = ? WHERE id = ?`, al.genre, keep.id)
				keep.genre = al.genre
			}
			byKey[k] = keep
			_, _ = conn.Exec(`DELETE FROM albums WHERE id = ?`, al.id)
		}
	}
}

func parseAudioStreams(streams []ffprobeStream) (sampleRate, bitDepth int) {
	for _, st := range streams {
		if st.CodecType != "audio" {
			continue
		}
		if sr, err := strconv.Atoi(strings.TrimSpace(st.SampleRate)); err == nil && sr > 0 {
			sampleRate = sr
		}
		if st.BitsPerSample > 0 {
			bitDepth = st.BitsPerSample
		} else if bpr, err := strconv.Atoi(strings.TrimSpace(st.BitsPerRaw)); err == nil && bpr > 0 {
			bitDepth = bpr
		} else {
			switch strings.ToLower(strings.TrimSpace(st.SampleFmt)) {
			case "s16", "s16p", "u16", "u16p":
				bitDepth = 16
			case "s24", "s24p", "u24", "u24p", "s32", "s32p", "flt", "fltp":
				bitDepth = 24
			}
		}
		break
	}
	return sampleRate, bitDepth
}
