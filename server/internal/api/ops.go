package api

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/boris22100/galaxie/internal/storage"
	"github.com/boris22100/galaxie/internal/version"
)

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.PingContext(r.Context()); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"status":"error","db":"unreachable"}`))
		return
	}
	writeJSON(w, map[string]any{
		"status":  "ok",
		"version": version.Version,
		"db":      "ok",
	})
}

func (s *Server) handleAdminBackup(w http.ResponseWriter, r *http.Request) {
	tmpFile, err := os.CreateTemp("", "galaxie-backup-*.db")
	if err != nil {
		http.Error(w, "cannot create temp backup", http.StatusInternalServerError)
		return
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	// VACUUM INTO produit un snapshot SQLite cohérent à chaud (compatible WAL)
	escaped := strings.ReplaceAll(tmpPath, "'", "''")
	if _, err := s.DB.ExecContext(r.Context(), fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		http.Error(w, "backup failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("galaxie-backup-%s.db", time.Now().UTC().Format("20060102-150405"))

	// Si S3 est actif : copie de secours du même snapshot vers le bucket
	// (best effort — un échec n'empêche pas le téléchargement local).
	if storage.IsS3Enabled() {
		upCtx, upCancel := context.WithTimeout(r.Context(), 5*time.Minute)
		key := storage.BackupPrefix() + filename
		if err := storage.PutObject(upCtx, key, tmpPath); err != nil {
			log.Printf("⚠️ Backup : copie S3 de %s échouée : %v", key, err)
		} else {
			log.Printf("☁️ Backup : copie S3 envoyée (%s)", key)
		}
		upCancel()
	}

	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, tmpPath)
}

func (s *Server) handleAdminPurgeCache(w http.ResponseWriter, r *http.Request) {
	var removedFiles int
	var freedBytes int64

	for _, sub := range []string{"cache", "transcode"} {
		dir := filepath.Join(s.DataDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if info, err := e.Info(); err == nil && !info.IsDir() {
				freedBytes += info.Size()
			}
			if err := os.RemoveAll(p); err == nil {
				removedFiles++
			}
		}
	}

	_, _ = s.DB.ExecContext(r.Context(), "PRAGMA wal_checkpoint(TRUNCATE)")

	writeJSON(w, map[string]any{
		"status":        "ok",
		"removed_items": removedFiles,
		"freed_bytes":   freedBytes,
	})
}
