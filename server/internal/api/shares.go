package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type ShareDTO struct {
	Token     string `json:"token"`
	Kind      string `json:"kind"`
	TargetID  int64  `json:"target_id"`
	Title     string `json:"title"`
	ExpiresAt string `json:"expires_at,omitempty"`
	CreatedAt string `json:"created_at"`
}

type PublicTrackDTO struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	CoverHash  string `json:"cover_hash"`
	DurationMs int64  `json:"duration_ms"`
	Format     string `json:"format"`
}

func generateShareToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Server) resolveValidShare(token string) (kind string, targetID int64, userID int64, expiresAt sql.NullString, err error) {
	err = s.DB.QueryRow(
		`SELECT kind, target_id, user_id, expires_at FROM shares WHERE token = ?`,
		token,
	).Scan(&kind, &targetID, &userID, &expiresAt)
	if err != nil {
		return "", 0, 0, sql.NullString{}, err
	}
	if expiresAt.Valid && expiresAt.String != "" {
		if t, parseErr := time.Parse(time.RFC3339, expiresAt.String); parseErr == nil && time.Now().After(t) {
			_, _ = s.DB.Exec(`DELETE FROM shares WHERE token = ?`, token)
			return "", 0, 0, expiresAt, sql.ErrNoRows
		}
	}
	// G6 : un partage ne doit pas survivre à sa cible. Si la playlist a été
	// supprimée (ou réattribuée à un autre utilisateur), ou si l'album a
	// disparu, on supprime le partage au lieu d'afficher un contenu erroné.
	targetExists := false
	if kind == "playlist" {
		var owner int64
		if e := s.DB.QueryRow(`SELECT user_id FROM playlists WHERE id = ?`, targetID).Scan(&owner); e == nil {
			targetExists = owner == userID
		}
	} else if kind == "album" {
		var one int
		if e := s.DB.QueryRow(`SELECT 1 FROM albums WHERE id = ?`, targetID).Scan(&one); e == nil {
			targetExists = true
		}
	}
	if !targetExists {
		_, _ = s.DB.Exec(`DELETE FROM shares WHERE token = ?`, token)
		return "", 0, 0, expiresAt, sql.ErrNoRows
	}
	return kind, targetID, userID, expiresAt, nil
}

func (s *Server) loadSharedContent(kind string, targetID int64) (title string, subtitle string, coverHash string, tracks []PublicTrackDTO, err error) {
	tracks = []PublicTrackDTO{}
	switch kind {
	case "album":
		var artist string
		var year int
		if err = s.DB.QueryRow(`
			SELECT al.title, ar.name, al.year, COALESCE(al.cover_hash, '')
			FROM albums al JOIN artists ar ON ar.id = al.artist_id
			WHERE al.id = ?`, targetID).Scan(&title, &artist, &year, &coverHash); err != nil {
			return "", "", "", nil, err
		}
		if year > 0 {
			subtitle = fmt.Sprintf("%s · %d", artist, year)
		} else {
			subtitle = artist
		}
		rows, qerr := s.DB.Query(`
			SELECT t.id, t.title, ar.name, al.title, COALESCE(al.cover_hash, ''), t.duration_ms, t.format
			FROM tracks t
			JOIN albums al ON al.id = t.album_id
			JOIN artists ar ON ar.id = t.artist_id
			WHERE t.album_id = ?
			ORDER BY t.disc_num ASC, t.track_num ASC, t.id ASC`, targetID)
		if qerr != nil {
			return "", "", "", nil, qerr
		}
		defer rows.Close()
		for rows.Next() {
			var tr PublicTrackDTO
			if rows.Scan(&tr.ID, &tr.Title, &tr.Artist, &tr.Album, &tr.CoverHash, &tr.DurationMs, &tr.Format) == nil {
				tracks = append(tracks, tr)
			}
		}
		return title, subtitle, coverHash, tracks, nil

	case "playlist":
		if err = s.DB.QueryRow(`SELECT name FROM playlists WHERE id = ?`, targetID).Scan(&title); err != nil {
			return "", "", "", nil, err
		}
		subtitle = "Playlist partagée"
		rows, qerr := s.DB.Query(`
			SELECT t.id, t.title, ar.name, al.title, COALESCE(al.cover_hash, ''), t.duration_ms, t.format
			FROM playlist_tracks pt
			JOIN tracks t ON t.id = pt.track_id
			JOIN albums al ON al.id = t.album_id
			JOIN artists ar ON ar.id = t.artist_id
			WHERE pt.playlist_id = ?
			ORDER BY pt.position ASC, pt.track_id ASC`, targetID)
		if qerr != nil {
			return "", "", "", nil, qerr
		}
		defer rows.Close()
		for rows.Next() {
			var tr PublicTrackDTO
			if rows.Scan(&tr.ID, &tr.Title, &tr.Artist, &tr.Album, &tr.CoverHash, &tr.DurationMs, &tr.Format) == nil {
				if coverHash == "" && tr.CoverHash != "" {
					coverHash = tr.CoverHash
				}
				tracks = append(tracks, tr)
			}
		}
		return title, subtitle, coverHash, tracks, nil
	default:
		return "", "", "", nil, sql.ErrNoRows
	}
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	ctx := r.Context()
	rows, err := s.DB.QueryContext(ctx, `
		SELECT token, kind, target_id, COALESCE(expires_at, ''), created_at
		FROM shares
		WHERE user_id = ?
		ORDER BY created_at DESC`, uid)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	// G2 : lire toutes les lignes puis fermer le curseur AVANT les requêtes
	// secondaires de titres. Sinon, une dizaine d'appels simultanés gardent
	// une connexion ouverte chacun et épuisent le pool SQLite : le serveur
	// se fige jusqu'au redémarrage.
	res := []ShareDTO{}
	for rows.Next() {
		var sh ShareDTO
		if rows.Scan(&sh.Token, &sh.Kind, &sh.TargetID, &sh.ExpiresAt, &sh.CreatedAt) != nil {
			continue
		}
		if sh.ExpiresAt != "" {
			if t, perr := time.Parse(time.RFC3339, sh.ExpiresAt); perr == nil && time.Now().After(t) {
				continue
			}
		}
		res = append(res, sh)
	}
	rows.Close()

	for i := range res {
		sh := &res[i]
		if sh.Kind == "album" {
			_ = s.DB.QueryRowContext(ctx, `SELECT title FROM albums WHERE id = ?`, sh.TargetID).Scan(&sh.Title)
		} else if sh.Kind == "playlist" {
			_ = s.DB.QueryRowContext(ctx, `SELECT name FROM playlists WHERE id = ?`, sh.TargetID).Scan(&sh.Title)
		}
		if sh.Title == "" {
			sh.Title = fmt.Sprintf("%s #%d", sh.Kind, sh.TargetID)
		}
	}
	writeJSON(w, res)
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var req struct {
		Kind           string `json:"kind"`
		TargetID       int64  `json:"target_id"`
		ExpiresInHours int    `json:"expires_in_hours"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", 400)
		return
	}
	if (req.Kind != "album" && req.Kind != "playlist") || req.TargetID <= 0 {
		http.Error(w, "invalid share target", 400)
		return
	}
	if req.Kind == "playlist" {
		var owner int64
		if err := s.DB.QueryRow(`SELECT user_id FROM playlists WHERE id = ?`, req.TargetID).Scan(&owner); err != nil || owner != uid {
			http.Error(w, "playlist not found", 404)
			return
		}
	} else {
		var exists int
		if err := s.DB.QueryRow(`SELECT 1 FROM albums WHERE id = ?`, req.TargetID).Scan(&exists); err != nil {
			http.Error(w, "album not found", 404)
			return
		}
	}

	token, err := generateShareToken()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	now := time.Now().UTC()
	var expVal any = nil
	expStr := ""
	if req.ExpiresInHours > 0 {
		expStr = now.Add(time.Duration(req.ExpiresInHours) * time.Hour).Format(time.RFC3339)
		expVal = expStr
	}

	if _, err := s.DB.Exec(
		`INSERT INTO shares(token, user_id, kind, target_id, expires_at, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		token, uid, req.Kind, req.TargetID, expVal, now.Format(time.RFC3339),
	); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	writeJSON(w, map[string]any{
		"token":      token,
		"url":        "/share/" + token,
		"expires_at": expStr,
	})
}

func (s *Server) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	token := r.PathValue("token")
	if _, err := s.DB.Exec(`DELETE FROM shares WHERE token = ? AND user_id = ?`, token, uid); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"deleted": true})
}

func (s *Server) handlePublicShareData(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	kind, targetID, _, exp, err := s.resolveValidShare(token)
	if err != nil {
		http.Error(w, "share not found or expired", 404)
		return
	}
	title, subtitle, coverHash, tracks, err := s.loadSharedContent(kind, targetID)
	if err != nil {
		http.Error(w, "content not found", 404)
		return
	}
	writeJSON(w, map[string]any{
		"token":      token,
		"kind":       kind,
		"title":      title,
		"subtitle":   subtitle,
		"cover_hash": coverHash,
		"expires_at": exp.String,
		"tracks":     tracks,
	})
}

func (s *Server) handlePublicShareStream(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	trackID, _ := strconv.ParseInt(r.PathValue("trackId"), 10, 64)
	kind, targetID, _, _, err := s.resolveValidShare(token)
	if err != nil || trackID <= 0 {
		http.NotFound(w, r)
		return
	}

	var filePath string
	if kind == "album" {
		err = s.DB.QueryRow(`SELECT file_path FROM tracks WHERE id = ? AND album_id = ?`, trackID, targetID).Scan(&filePath)
	} else {
		err = s.DB.QueryRow(`
			SELECT t.file_path
			FROM playlist_tracks pt JOIN tracks t ON t.id = pt.track_id
			WHERE pt.playlist_id = ? AND t.id = ?`, targetID, trackID).Scan(&filePath)
	}
	if err != nil || filePath == "" {
		http.NotFound(w, r)
		return
	}
	// G4 : même via un partage public, ne jamais servir un fichier dont le
	// chemin réel sort de la bibliothèque (symlink vers /data/galaxie.db…).
	if !s.safeFilePath(filePath) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func (s *Server) handlePublicShareCover(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	hash := filepath.Base(r.PathValue("hash"))
	if _, _, _, _, err := s.resolveValidShare(token); err != nil {
		http.NotFound(w, r)
		return
	}
	if !isValidCoverHash(hash) {
		http.NotFound(w, r)
		return
	}
	coverPath := filepath.Join(s.DataDir, "covers", hash+".jpg")
	if _, err := os.Stat(coverPath); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, coverPath)
}

func (s *Server) handlePublicSharePage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if _, _, _, _, err := s.resolveValidShare(token); err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<!doctype html><html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Lien expiré — Galaxie</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b222a;color:#e6f4f1;font-family:system-ui,sans-serif;text-align:center;padding:24px}.card{background:#12303b;border:1px solid rgba(45,212,191,.25);border-radius:16px;padding:28px;max-width:420px}</style></head><body><div class="card"><h2>🪐 Lien introuvable ou expiré</h2><p>Ce partage Galaxie n'est plus disponible.</p></div></body></html>`))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="fr">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Galaxie — Partage</title>
  <style>
    :root { --bg:#0b222a; --card:#12303b; --accent:#2dd4bf; --text:#e6f4f1; --muted:#93b7be; --border:rgba(45,212,191,.22); }
    * { box-sizing:border-box; }
    body { margin:0; min-height:100vh; background:var(--bg); color:var(--text); font-family:system-ui,-apple-system,sans-serif; padding:20px; display:flex; justify-content:center; }
    .wrap { width:min(680px,100%); display:flex; flex-direction:column; gap:16px; }
    .hero { display:flex; gap:16px; align-items:center; background:var(--card); border:1px solid var(--border); border-radius:18px; padding:16px; }
    .hero img { width:92px; height:92px; border-radius:12px; object-fit:cover; background:#091a20; flex-shrink:0; }
    .hero h1 { margin:0 0 4px; font-size:1.15rem; }
    .sub { color:var(--muted); font-size:.88rem; }
    .player { background:var(--card); border:1px solid var(--border); border-radius:18px; padding:14px 16px; display:flex; flex-direction:column; gap:10px; }
    .now { font-weight:600; font-size:.95rem; }
    audio { width:100%; }
    .tracks { display:flex; flex-direction:column; gap:8px; }
    .row { display:flex; align-items:center; justify-content:space-between; gap:12px; background:var(--card); border:1px solid var(--border); border-radius:12px; padding:10px 14px; cursor:pointer; text-align:left; color:var(--text); }
    .row:hover, .row.active { border-color:var(--accent); }
    .row-title { font-weight:600; font-size:.92rem; }
    .row-sub { color:var(--muted); font-size:.78rem; }
  </style>
</head>
<body>
  <main class="wrap">
    <header class="hero">
      <img id="sh-cover" alt="Pochette" hidden />
      <div>
        <div class="sub">🪐 PARTAGE GALAXIE</div>
        <h1 id="sh-title">Chargement...</h1>
        <div id="sh-sub" class="sub"></div>
      </div>
    </header>
    <section class="player">
      <div id="sh-now" class="now">Sélectionne un titre</div>
      <audio id="sh-audio" controls preload="metadata"></audio>
    </section>
    <section id="sh-tracks" class="tracks"></section>
  </main>
  <script src="/share/player.js" defer></script>
</body>
</html>`))
}

func (s *Server) handlePublicShareJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(`(() => {
  const token = location.pathname.split('/').filter(Boolean).pop();
  const audio = document.getElementById('sh-audio');
  const titleEl = document.getElementById('sh-title');
  const subEl = document.getElementById('sh-sub');
  const coverEl = document.getElementById('sh-cover');
  const nowEl = document.getElementById('sh-now');
  const listEl = document.getElementById('sh-tracks');
  let tracks = [];
  let idx = -1;

  const fmt = (ms) => {
    const s = Math.max(0, Math.floor((ms || 0) / 1000));
    return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0');
  };

  const playAt = (i) => {
    if (i < 0 || i >= tracks.length) return;
    idx = i;
    const t = tracks[i];
    nowEl.textContent = t.title + ' — ' + t.artist;
    audio.src = '/api/v1/public/shares/' + encodeURIComponent(token) + '/stream/' + t.id;
    audio.play().catch(() => {});
    listEl.querySelectorAll('.row').forEach((el, j) => el.classList.toggle('active', j === i));
  };

  audio.addEventListener('ended', () => {
    if (idx + 1 < tracks.length) playAt(idx + 1);
  });

  fetch('/api/v1/public/shares/' + encodeURIComponent(token))
    .then(r => { if (!r.ok) throw new Error('404'); return r.json(); })
    .then(data => {
      document.title = data.title + ' — Galaxie';
      titleEl.textContent = data.title;
      subEl.textContent = (data.subtitle || '') + ' · ' + (data.tracks || []).length + ' titre(s)';
      if (data.cover_hash) {
        coverEl.src = '/api/v1/public/shares/' + encodeURIComponent(token) + '/cover/' + encodeURIComponent(data.cover_hash);
        coverEl.hidden = false;
      }
      tracks = data.tracks || [];
      tracks.forEach((t, i) => {
        const btn = document.createElement('button');
        btn.className = 'row';
        btn.type = 'button';
        const left = document.createElement('div');
        const rt = document.createElement('div');
        rt.className = 'row-title';
        rt.textContent = (i + 1) + '. ' + t.title;
        const rs = document.createElement('div');
        rs.className = 'row-sub';
        rs.textContent = t.artist + ' · ' + (t.format || '').toUpperCase();
        left.append(rt, rs);
        const dur = document.createElement('div');
        dur.className = 'row-sub';
        dur.textContent = fmt(t.duration_ms);
        btn.append(left, dur);
        btn.addEventListener('click', () => playAt(i));
        listEl.appendChild(btn);
      });
    })
    .catch(() => {
      titleEl.textContent = 'Lien expiré ou introuvable';
    });
})();`))
}
