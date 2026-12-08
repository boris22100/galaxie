package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestIsValidCoverHashAndCoverHandler(t *testing.T) {
	valid := []string{
		"a1b2c3d4e5f60718",
		"cu_0123456789abcdef0123456789abcdef",
		"abcDEF_123-456",
	}
	for _, h := range valid {
		if !isValidCoverHash(h) {
			t.Fatalf("expected valid cover hash: %q", h)
		}
	}

	invalid := []string{
		"",
		"short",
		"../etc/passwd",
		"abc..def123",
		"abc/def12345",
		`abc\def12345`,
		"hash.jpg",
	}
	for _, h := range invalid {
		if isValidCoverHash(h) {
			t.Fatalf("expected invalid cover hash: %q", h)
		}
	}

	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	srv := &Server{DB: conn, MusicDir: t.TempDir(), DataDir: dataDir}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/covers/invalid.jpg", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for invalid cover hash, got %d", rec.Code)
	}
}
