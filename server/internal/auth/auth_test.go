package auth

import (
	"net/http/httptest"
	"testing"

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
