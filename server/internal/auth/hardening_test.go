package auth

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

// G5 : l'initialisation admin doit être atomique — un seul appel concurrent
// réussit, un seul admin est créé.
func TestSetupAtomicConcurrent(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	svc := NewService(conn)
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)

	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := bytes.NewBufferString(`{"username":"admin","password":"motdepasse123"}`)
			req := httptest.NewRequest("POST", "/api/v1/auth/setup", body)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			codes[i] = rec.Code
		}(i)
	}
	wg.Wait()

	success := 0
	for _, c := range codes {
		if c == http.StatusOK {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("attendu exactement 1 setup réussi, obtenu %d (codes=%v)", success, codes)
	}
	var nUsers int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&nUsers)
	if nUsers != 1 {
		t.Fatalf("attendu 1 utilisateur, obtenu %d", nUsers)
	}
}

// G5 : si GALAXIE_SETUP_SECRET est défini, l'en-tête X-Setup-Secret est requis.
func TestSetupSecretRequired(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	t.Setenv("GALAXIE_SETUP_SECRET", "s3cret-d-amorcage")
	svc := NewService(conn)
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)

	doPost := func(secret string) int {
		body := bytes.NewBufferString(`{"username":"admin","password":"motdepasse123"}`)
		req := httptest.NewRequest("POST", "/api/v1/auth/setup", body)
		if secret != "" {
			req.Header.Set("X-Setup-Secret", secret)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if c := doPost(""); c != http.StatusForbidden {
		t.Fatalf("sans secret: attendu 403, obtenu %d", c)
	}
	if c := doPost("mauvais-secret"); c != http.StatusForbidden {
		t.Fatalf("mauvais secret: attendu 403, obtenu %d", c)
	}
	if c := doPost("s3cret-d-amorcage"); c != http.StatusOK {
		t.Fatalf("bon secret: attendu 200, obtenu %d", c)
	}
}

// G8 : sans GALAXIE_TRUST_PROXY=1, un X-Forwarded-For forgé ne contourne pas
// la limite ; et avec un proxy de confiance, la limite s'applique aussi par
// nom d'utilisateur (changer d'IP ne sert à rien).
func TestAllowLoginRateLimitByIPAndUsername(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	svc := NewService(conn)

	// 1) XFF forgé, TRUST_PROXY non activé : la limite doit bloquer.
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113."+string(rune('1'+i)))
		if !svc.allowLogin(req, "user1") {
			t.Fatalf("bloqué trop tôt (tentative %d) sans proxy", i+1)
		}
	}
	req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	if svc.allowLogin(req, "user1") {
		t.Fatal("XFF forgé a contourné la limite sans TRUST_PROXY")
	}

	// 2) Proxy de confiance : la limite par nom d'utilisateur tient même
	// en changeant d'IP à chaque tentative.
	t.Setenv("GALAXIE_TRUST_PROXY", "1")
	t.Setenv("GALAXIE_TRUSTED_PROXIES", "10.0.0.0/8")
	svc2 := NewService(conn)
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		req.RemoteAddr = "10.0.0.5:1234"
		req.Header.Set("X-Forwarded-For", "198.51.100."+string(rune('1'+i)))
		if !svc2.allowLogin(req, "victim") {
			t.Fatalf("bloqué trop tôt via proxy (tentative %d)", i+1)
		}
	}
	req2 := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	req2.RemoteAddr = "10.0.0.5:1234"
	req2.Header.Set("X-Forwarded-For", "198.51.100.250")
	if svc2.allowLogin(req2, "victim") {
		t.Fatal("rotation d'IP derrière un proxy de confiance a contourné la limite par utilisateur")
	}
}
