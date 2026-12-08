package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestOpsEndpoints(t *testing.T) {
	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	srv := &Server{DB: conn, MusicDir: t.TempDir(), DataDir: dataDir}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	t.Run("healthz", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if body["status"] != "ok" || body["db"] != "ok" {
			t.Fatalf("unexpected healthz payload: %+v", body)
		}
	})

	t.Run("admin backup", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/backup", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
		}
		if !bytes.HasPrefix(rec.Body.Bytes(), []byte("SQLite format 3\x00")) {
			t.Fatalf("backup payload is not a valid SQLite database header")
		}
	})

	t.Run("admin purge-cache", func(t *testing.T) {
		cacheDir := filepath.Join(dataDir, "cache")
		tcDir := filepath.Join(dataDir, "transcode")
		_ = os.MkdirAll(cacheDir, 0o755)
		_ = os.MkdirAll(tcDir, 0o755)
		_ = os.WriteFile(filepath.Join(cacheDir, "tmp1.bin"), []byte("123456"), 0o644)
		_ = os.WriteFile(filepath.Join(tcDir, "tmp2.ogg"), []byte("abcdef"), 0o644)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/purge-cache", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var res struct {
			Status       string `json:"status"`
			RemovedItems int    `json:"removed_items"`
			FreedBytes   int64  `json:"freed_bytes"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if res.Status != "ok" || res.RemovedItems < 2 || res.FreedBytes < 12 {
			t.Fatalf("unexpected purge result: %+v", res)
		}
	})
}
