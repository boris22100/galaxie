package auth

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	galaxiedb "github.com/boris22100/galaxie/internal/db"
)

const (
	cookieName  = "galaxie_session"
	sessionTTL  = 30 * 24 * time.Hour
	renewWindow = 15 * 24 * time.Hour
	pbkdf2Iter  = 210000
	loginMaxReq = 10
	loginWindow = time.Minute
)

type ctxKey string

const userCtxKey ctxKey = "galaxie_user"

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type rateEntry struct {
	count int
	reset time.Time
}

type Service struct {
	DB          *sql.DB
	corsOrigins map[string]bool
	rateMu      sync.Mutex
	loginRates  map[string]*rateEntry
	// artworkKey : secret serveur persisté (table app_secrets) servant à
	// signer les URL de pochettes pour les clients externes (Android Auto)
	// qui téléchargent les images hors de la session de l'application.
	artworkKey []byte
}

const (
	// artworkTokenTTL : durée de validité d'un jeton de signature de
	// pochettes. Les clients le renouvellent avant expiration.
	artworkTokenTTL = 7 * 24 * time.Hour
	// fenêtre de grâce maximale acceptée au-delà de la durée de vie
	artworkTokenMaxTTL = 8 * 24 * time.Hour
	artworkSecretKey   = "artwork_signing_key"
)

func UserFromContext(ctx context.Context) *User {
	u, _ := ctx.Value(userCtxKey).(*User)
	return u
}

func NewService(db *sql.DB) *Service {
	raw := os.Getenv("GALAXIE_CORS_ORIGINS")
	if raw == "" {
		raw = "tauri://localhost,http://tauri.localhost,https://tauri.localhost,capacitor://localhost"
	}
	origins := map[string]bool{}
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins[o] = true
		}
	}
	s := &Service{
		DB:          db,
		corsOrigins: origins,
		loginRates:  map[string]*rateEntry{},
	}
	// Clé de signature des URL de pochettes : générée au premier démarrage
	// puis persistée en base (migration 4). En cas d'échec, les URL signées
	// ne seront simplement pas disponibles (les clients retombent sur les
	// URL de session).
	if key, err := galaxiedb.GetOrCreateSecret(db, artworkSecretKey); err == nil {
		if raw, err := hex.DecodeString(key); err == nil && len(raw) > 0 {
			s.artworkKey = raw
		}
	}
	// Purge des sessions expirées au démarrage (synchrone, requêtes rapides
	// et évite toute écriture concurrente pendant la fermeture) puis toutes
	// les 6h en arrière-plan.
	s.purgeExpiredSessions()
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			s.purgeExpiredSessions()
		}
	}()
	return s
}

func (s *Service) purgeExpiredSessions() {
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE expires_at < ?`, now)
	_, _ = s.DB.Exec(`DELETE FROM shares WHERE expires_at IS NOT NULL AND expires_at != '' AND expires_at < ?`, now)
	s.purgeExpiredRates()
}

func (s *Service) purgeExpiredRates() {
	now := time.Now()
	s.rateMu.Lock()
	for ip, e := range s.loginRates {
		if now.After(e.reset) {
			delete(s.loginRates, ip)
		}
	}
	s.rateMu.Unlock()
}

var (
	trustedProxyOnce sync.Once
	trustedProxies   []*net.IPNet
)

func parseTrustedProxies() []*net.IPNet {
	trustedProxyOnce.Do(func() {
		raw := os.Getenv("GALAXIE_TRUSTED_PROXIES")
		for _, cidr := range strings.Split(raw, ",") {
			cidr = strings.TrimSpace(cidr)
			if cidr == "" {
				continue
			}
			if _, ipnet, err := net.ParseCIDR(cidr); err == nil {
				trustedProxies = append(trustedProxies, ipnet)
			}
		}
	})
	return trustedProxies
}

func isTrustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, n := range parseTrustedProxies() {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP détermine l'adresse réelle du client (G8). Sans
// GALAXIE_TRUST_PROXY=1, seule RemoteAddr compte : un client ne peut pas
// forger X-Forwarded-For pour contourner la limite. Avec, on ne remonte
// X-Forwarded-For de droite à gauche que tant que l'adresse est un proxy de
// confiance (GALAXIE_TRUSTED_PROXIES, CIDR), et on garde la première
// adresse non fiable en partant de la droite.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if os.Getenv("GALAXIE_TRUST_PROXY") != "1" {
		return host
	}
	if !isTrustedProxy(net.ParseIP(host)) {
		return host
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			cand := net.ParseIP(strings.TrimSpace(parts[i]))
			if cand == nil {
				break
			}
			if isTrustedProxy(cand) {
				continue
			}
			return cand.String()
		}
	}
	return host
}

// allowLogin applique la limite de connexion par IP ET par nom d'utilisateur
// (G8), sur 1 minute glissante.
func (s *Service) allowLogin(r *http.Request, username string) bool {
	ip := clientIP(r)
	now := time.Now()
	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	if len(s.loginRates) > 1000 {
		for k, v := range s.loginRates {
			if now.After(v.reset) {
				delete(s.loginRates, k)
			}
		}
	}

	keys := []string{"ip:" + ip}
	if username != "" {
		keys = append(keys, "user:"+strings.ToLower(username))
	}
	for _, k := range keys {
		if e, ok := s.loginRates[k]; ok && !now.After(e.reset) && e.count >= loginMaxReq {
			return false
		}
	}
	for _, k := range keys {
		if e, ok := s.loginRates[k]; ok && !now.After(e.reset) {
			e.count++
		} else {
			s.loginRates[k] = &rateEntry{count: 1, reset: now.Add(loginWindow)}
		}
	}
	return true
}

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iter, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iter, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 10000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, iter, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isMediaRoute(path string) bool {
	return strings.HasPrefix(path, "/api/v1/stream/") || strings.HasPrefix(path, "/api/v1/covers/")
}

func extractToken(r *http.Request) string {
	tok, _ := extractTokenSource(r)
	return tok
}

// extractTokenSource renvoie le token et sa source : "bearer", "query" ou
// "cookie". Nécessaire pour appliquer le contrôle d'Origin uniquement aux
// requêtes authentifiées par cookie (recommandation 3).
func extractTokenSource(r *http.Request) (token, source string) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		if tok := strings.TrimSpace(strings.TrimPrefix(h, "Bearer ")); tok != "" {
			return tok, "bearer"
		}
	}
	// Query token autorisé uniquement pour les flux médias (<audio> / <img> cross-origin)
	if isMediaRoute(r.URL.Path) {
		if tok := strings.TrimSpace(r.URL.Query().Get("token")); tok != "" {
			return tok, "query"
		}
	}
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		return c.Value, "cookie"
	}
	return "", ""
}

func (s *Service) userCount() int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n
}

func (s *Service) createSession(userID int64, userAgent ...string) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := hex.EncodeToString(raw)
	expires := time.Now().UTC().Add(sessionTTL)
	ua := ""
	if len(userAgent) > 0 {
		ua = userAgent[0]
	}
	_, err := s.DB.Exec(
		`INSERT INTO sessions (token_hash, user_id, expires_at, user_agent, last_seen_at) VALUES (?, ?, ?, ?, ?)`,
		hashToken(token), userID, expires.Format(time.RFC3339), ua, time.Now().UTC().Format(time.RFC3339),
	)
	return token, expires, err
}

func (s *Service) validateRequest(r *http.Request) (*User, bool) {
	token := extractToken(r)
	if token == "" {
		return nil, false
	}
	tokHash := hashToken(token)
	var u User
	var expStr string
	err := s.DB.QueryRow(`
		SELECT u.id, u.username, u.role, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, tokHash).Scan(&u.ID, &u.Username, &u.Role, &expStr)
	if err != nil {
		return nil, false
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	now := time.Now().UTC()
	if err != nil || now.After(exp) {
		_, _ = s.DB.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokHash)
		return nil, false
	}
	// Renouvellement glissant si la session expire dans moins de 15 jours
	_, _ = s.DB.Exec(`UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, now.Format(time.RFC3339), tokHash)
	if exp.Sub(now) < renewWindow {
		newExp := now.Add(sessionTTL).Format(time.RFC3339)
		_, _ = s.DB.Exec(`UPDATE sessions SET expires_at = ? WHERE token_hash = ?`, newExp, tokHash)
	}
	return &u, true
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   isHTTPS,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/status", s.handleStatus)
	mux.HandleFunc("GET /api/v1/auth/artwork-token", s.handleArtworkToken)
	mux.HandleFunc("POST /api/v1/auth/setup", s.handleSetup)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/sessions", s.handleListSessions)
	mux.HandleFunc("DELETE /api/v1/auth/sessions/{hash}", s.handleRevokeSession)
	mux.HandleFunc("DELETE /api/v1/auth/sessions", s.handleRevokeOtherSessions)
	mux.HandleFunc("GET /api/v1/auth/users", s.handleListUsers)
	mux.HandleFunc("POST /api/v1/auth/users", s.handleCreateUser)
	mux.HandleFunc("DELETE /api/v1/auth/users/{id}", s.handleDeleteUser)
}

// artworkHMAC calcule la signature d'expiration e (unix seconds) : le jeton
// ne donne accès qu'aux pochettes, jamais au compte.
func (s *Service) artworkHMAC(expiryUnix int64) []byte {
	mac := hmac.New(sha256.New, s.artworkKey)
	fmt.Fprintf(mac, "artwork|%d", expiryUnix)
	return mac.Sum(nil)
}

// handleArtworkToken retourne un couple (e, k) à intégrer dans les URL de
// pochettes : /api/v1/covers/{hash}?e=<e>&k=<k>. Route authentifiée (le
// middleware ne la contourne pas) — le jeton retourné est dérivé du secret
// serveur et ne vaut que pour les pochettes, avec expiration.
func (s *Service) handleArtworkToken(w http.ResponseWriter, r *http.Request) {
	if len(s.artworkKey) == 0 {
		http.Error(w, "artwork signing unavailable", http.StatusServiceUnavailable)
		return
	}
	e := time.Now().Add(artworkTokenTTL).Unix()
	writeAuthJSON(w, http.StatusOK, map[string]any{
		"e": e,
		"k": hex.EncodeToString(s.artworkHMAC(e)),
	})
}

// validateArtworkQuery autorise le passage du middleware pour une URL de
// pochette signée valide : e non expiré, non futur excessif, et signature
// k correcte (comparaison constant-time).
func (s *Service) validateArtworkQuery(p string, r *http.Request) bool {
	if len(s.artworkKey) == 0 || !strings.HasPrefix(p, "/api/v1/covers/") {
		return false
	}
	q := r.URL.Query()
	e, err := strconv.ParseInt(q.Get("e"), 10, 64)
	if err != nil || e <= 0 {
		return false
	}
	now := time.Now().Unix()
	if now > e || e > now+int64(artworkTokenMaxTTL/time.Second) {
		return false
	}
	k, err := hex.DecodeString(q.Get("k"))
	if err != nil || len(k) == 0 {
		return false
	}
	return hmac.Equal(k, s.artworkHMAC(e))
}

func writeAuthJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// En-têtes de sécurité
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")

		// CORS strict par liste blanche
		if origin := r.Header.Get("Origin"); origin != "" && s.corsOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(p, "/api/v1/public/") || p == "/api/v1/auth/status" || p == "/api/v1/auth/setup" || p == "/api/v1/auth/login" || p == "/api/v1/auth/logout" {
			next.ServeHTTP(w, r)
			return
		}

		// Pochettes signées : les clients externes (Android Auto) chargent
		// les images avec leur propre client HTTP, sans session. Une URL
		// signée valide (?e=&k=) passe sans session — le jeton ne vaut que
		// pour les pochettes et expire.
		if s.validateArtworkQuery(p, r) {
			next.ServeHTTP(w, r)
			return
		}

		user, ok := s.validateRequest(r)
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "unauthorized"})
			return
		}

		// Recommandation 3 : SameSite=Lax ne protège pas des sous-domaines
		// voisins. Toute mutation authentifiée par cookie doit présenter une
		// Origin de confiance (liste blanche CORS ou même origine) ou un
		// contexte same-site (Sec-Fetch-Site). Les clients Bearer (Tauri)
		// ne sont pas concernés.
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if _, src := extractTokenSource(r); src == "cookie" && !s.trustedMutationRequest(r) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "origin non autorisée"})
				return
			}
		}

		if (strings.HasPrefix(p, "/api/v1/admin/") || strings.HasPrefix(p, "/api/v1/auth/users")) && user.Role != "admin" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "forbidden"})
			return
		}

		ctx := context.WithValue(r.Context(), userCtxKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// trustedMutationRequest valide l'Origin d'une mutation authentifiée par
// cookie : liste blanche CORS, même origine que la requête, ou à défaut un
// contexte navigateur same-site/none (requêtes sans Origin).
func (s *Service) trustedMutationRequest(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "same-site", "none":
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	if s.corsOrigins[origin] {
		return true
	}
	if u, err := url.Parse(origin); err == nil {
		return u.Host == r.Host
	}
	return false
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) {
	setupReq := s.userCount() == 0
	user, ok := s.validateRequest(r)
	writeJSON(w, map[string]any{
		"setup_required": setupReq,
		"authenticated":  ok,
		"user":           user,
	})
}

func (s *Service) handleSetup(w http.ResponseWriter, r *http.Request) {
	// G5 : secret d'amorçage optionnel. Si GALAXIE_SETUP_SECRET est défini,
	// la création du premier admin l'exige (comparaison constant-time).
	if secret := os.Getenv("GALAXIE_SETUP_SECRET"); secret != "" {
		provided := r.Header.Get("X-Setup-Secret")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
			http.Error(w, "secret d'amorçage requis", http.StatusForbidden)
			return
		}
	}
	if s.userCount() > 0 {
		http.Error(w, "already configured", http.StatusForbidden)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	username := strings.TrimSpace(body.Username)
	if len(username) < 2 || len(body.Password) < 8 {
		http.Error(w, "identifiant (min 2) et mot de passe (min 8 caractères) requis", http.StatusBadRequest)
		return
	}
	hash, err := HashPassword(body.Password)
	if err != nil {
		http.Error(w, "hash error", http.StatusInternalServerError)
		return
	}
	// G5 : insertion atomique conditionnée à l'absence totale d'utilisateurs.
	// Un appel concurrent ne peut pas créer un second admin : soit RowsAffected
	// vaut 1 (premier arrivé), soit 0 (refusé).
	res, err := s.DB.Exec(`
		INSERT INTO users (username, password_hash, role)
		SELECT ?, ?, 'admin' WHERE NOT EXISTS (SELECT 1 FROM users)
	`, username, hash)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		http.Error(w, "already configured", http.StatusForbidden)
		return
	}
	uid, _ := res.LastInsertId()
	token, exp, err := s.createSession(uid)
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}
	setSessionCookie(w, r, token, exp)
	writeJSON(w, map[string]any{
		"user":       User{ID: uid, Username: username, Role: "admin"},
		"token":      token,
		"expires_at": exp.Format(time.RFC3339),
	})
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	// G8 : le comptage se fait après décodage du body, pour clé aussi sur
	// le nom d'utilisateur tenté (pas seulement l'IP).
	if !s.allowLogin(r, strings.TrimSpace(body.Username)) {
		http.Error(w, "trop de tentatives, réessaie dans une minute", http.StatusTooManyRequests)
		return
	}
	var u User
	var hash string
	err := s.DB.QueryRow(`SELECT id, username, role, password_hash FROM users WHERE username = ?`,
		strings.TrimSpace(body.Username)).Scan(&u.ID, &u.Username, &u.Role, &hash)
	if err != nil || !VerifyPassword(body.Password, hash) {
		http.Error(w, "identifiants invalides", http.StatusUnauthorized)
		return
	}
	token, exp, err := s.createSession(u.ID)
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}
	setSessionCookie(w, r, token, exp)
	writeJSON(w, map[string]any{
		"user":       u,
		"token":      token,
		"expires_at": exp.Format(time.RFC3339),
	})
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if token := extractToken(r); token != "" {
		_, _ = s.DB.Exec(`DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	}
	clearSessionCookie(w, r)
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Service) handleListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(`SELECT id, username, role FROM users ORDER BY id`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		var u User
		if rows.Scan(&u.ID, &u.Username, &u.Role) == nil {
			users = append(users, u)
		}
	}
	writeJSON(w, users)
}

func (s *Service) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	username := strings.TrimSpace(body.Username)
	if len(username) < 2 || len(body.Password) < 8 {
		http.Error(w, "identifiant (min 2) et mot de passe (min 8) requis", 400)
		return
	}
	role := "user"
	if body.Role == "admin" {
		role = "admin"
	}
	hash, err := HashPassword(body.Password)
	if err != nil {
		http.Error(w, "hash error", 500)
		return
	}
	res, err := s.DB.Exec(`INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?)`, username, hash, role)
	if err != nil {
		http.Error(w, "utilisateur déjà existant", 400)
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, User{ID: id, Username: username, Role: role})
}

func (s *Service) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	cur := UserFromContext(r.Context())
	if cur != nil && cur.ID == id {
		http.Error(w, "impossible de supprimer son propre compte", 400)
		return
	}
	_, err := s.DB.Exec(`DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) handleListSessions(w http.ResponseWriter, r *http.Request) {
	u := UserFromContext(r.Context())
	if u == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	curHash := hashToken(extractToken(r))
	rows, err := s.DB.Query(`
		SELECT token_hash, created_at, expires_at, COALESCE(user_agent, ''), COALESCE(last_seen_at, '')
		FROM sessions
		WHERE user_id = ?
		ORDER BY created_at DESC
	`, u.ID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	res := []map[string]any{}
	for rows.Next() {
		var h, createdAt, expiresAt, ua, lastSeen string
		if rows.Scan(&h, &createdAt, &expiresAt, &ua, &lastSeen) == nil {
			res = append(res, map[string]any{
				"id":         h,
				"created_at": createdAt,
				"expires_at": expiresAt, "user_agent": ua, "last_seen_at": lastSeen,
				"current": h == curHash,
			})
		}
	}
	writeJSON(w, res)
}

func (s *Service) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	u := UserFromContext(r.Context())
	if u == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	h := r.PathValue("hash")
	if _, err := s.DB.Exec(`DELETE FROM sessions WHERE token_hash = ? AND user_id = ?`, h, u.ID); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]any{"status": "ok"})
}

func (s *Service) handleRevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	u, ok := s.validateRequest(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	curHash := hashToken(extractToken(r))
	if curHash != "" {
		_, _ = s.DB.Exec(`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, u.ID, curHash)
	} else {
		_, _ = s.DB.Exec(`DELETE FROM sessions WHERE user_id = ?`, u.ID)
	}
	writeJSON(w, map[string]any{"status": "ok"})
}
