package auth

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/boris22100/galaxie/internal/db"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("Sup3rS3cret!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword("Sup3rS3cret!", hash) {
		t.Fatal("VerifyPassword returned false for valid password")
	}
	if VerifyPassword("WrongPassword", hash) {
		t.Fatal("VerifyPassword returned true for invalid password")
	}
}

func TestSessionAndBearerToken(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer conn.Close()

	svc := NewService(conn)
	hash, _ := HashPassword("password123")
	res, err := conn.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('boris', ?, 'admin')`, hash)
	if err != nil {
		t.Fatalf("insert user failed: %v", err)
	}
	uid, _ := res.LastInsertId()

	token, _, err := svc.createSession(uid)
	if err != nil || len(token) < 32 {
		t.Fatalf("createSession failed: %v", err)
	}

	// Test Authorization: Bearer
	reqBearer := httptest.NewRequest("GET", "/api/v1/globe", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+token)
	u, ok := svc.validateRequest(reqBearer)
	if !ok || u.Username != "boris" {
		t.Fatalf("Bearer token validation failed")
	}

	// Test ?token= (pour stream/covers)
	reqQuery := httptest.NewRequest("GET", "/api/v1/stream/1?token="+token, nil)
	u2, ok2 := svc.validateRequest(reqQuery)
	if !ok2 || u2.Username != "boris" {
		t.Fatalf("Query token validation failed")
	}
}

func TestArtworkTokenFlow(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer conn.Close()

	svc := NewService(conn)
	hash, _ := HashPassword("password123")
	res, err := conn.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('boris', ?, 'admin')`, hash)
	if err != nil {
		t.Fatalf("insert user failed: %v", err)
	}
	uid, _ := res.LastInsertId()
	token, _, err := svc.createSession(uid)
	if err != nil {
		t.Fatalf("createSession failed: %v", err)
	}
	if len(svc.artworkKey) == 0 {
		t.Fatal("artworkKey should be loaded after NewService")
	}

	// 1. Endpoint authentifié → renvoie (e, k).
	req := httptest.NewRequest("GET", "/api/v1/auth/artwork-token", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	svc.handleArtworkToken(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var tok struct {
		E int64  `json:"e"`
		K string `json:"k"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tok); err != nil || tok.E == 0 || tok.K == "" {
		t.Fatalf("bad artwork token response: %v %s", err, rec.Body.String())
	}

	signed := fmt.Sprintf("/api/v1/covers/abc123.jpg?e=%d&k=%s", tok.E, tok.K)

	// 2. URL signée valide → passe le middleware sans session.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("COVER"))
	})
	handler := svc.Middleware(inner)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest("GET", signed, nil))
	if rec2.Code != 200 || rec2.Body.String() != "COVER" {
		t.Fatalf("signed cover URL should pass middleware, got %d", rec2.Code)
	}

	// 3. Signature invalide → 401.
	badURL := fmt.Sprintf("/api/v1/covers/abc123.jpg?e=%d&k=%s", tok.E, "deadbeef")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, httptest.NewRequest("GET", badURL, nil))
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature should be 401, got %d", rec3.Code)
	}

	// 4. Jeton expiré → 401.
	expired := fmt.Sprintf("/api/v1/covers/abc123.jpg?e=%d&k=%s", time.Now().Add(-time.Hour).Unix(), tok.K)
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, httptest.NewRequest("GET", expired, nil))
	if rec4.Code != http.StatusUnauthorized {
		t.Fatalf("expired token should be 401, got %d", rec4.Code)
	}

	// 5. Jeton valide sur une route non-pochette → 401 (contourne rien).
	other := fmt.Sprintf("/api/v1/globe?e=%d&k=%s", tok.E, tok.K)
	rec5 := httptest.NewRecorder()
	handler.ServeHTTP(rec5, httptest.NewRequest("GET", other, nil))
	if rec5.Code != http.StatusUnauthorized {
		t.Fatalf("signed token must not bypass non-cover routes, got %d", rec5.Code)
	}

	// 6. E trop loin dans le futur (replay long terme) → 401.
	farFuture := fmt.Sprintf("/api/v1/covers/abc123.jpg?e=%d&k=%s",
		time.Now().Add(90*24*time.Hour).Unix(),
		hex.EncodeToString(svc.artworkHMAC(time.Now().Add(90*24*time.Hour).Unix())))
	rec6 := httptest.NewRecorder()
	handler.ServeHTTP(rec6, httptest.NewRequest("GET", farFuture, nil))
	if rec6.Code != http.StatusUnauthorized {
		t.Fatalf("far-future expiry should be 401, got %d", rec6.Code)
	}
}

func TestArtworkTokenStableAcrossRestarts(t *testing.T) {
	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	svc1 := NewService(conn)
	key1 := svc1.artworkKey
	conn.Close()

	conn2, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open (2) failed: %v", err)
	}
	defer conn2.Close()
	svc2 := NewService(conn2)
	if !bytes.Equal(key1, svc2.artworkKey) {
		t.Fatal("artwork key must be stable across restarts (persisted secret)")
	}
}
