package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/boris22100/galaxie/internal/api"
	"github.com/boris22100/galaxie/internal/auth"
	"github.com/boris22100/galaxie/internal/backup"
	"github.com/boris22100/galaxie/internal/db"
	"github.com/boris22100/galaxie/internal/scanner"
	"github.com/boris22100/galaxie/internal/storage"
	"github.com/boris22100/galaxie/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Recommandation 4 : refus au démarrage des secrets et mots de passe
// d'exemple laissés par une copie de .env ou docker-compose.
var exampleSecretValues = map[string]bool{
	"changeme": true, "change-me": true, "change_me": true,
	"secret": true, "password": true, "example": true,
	"minioadmin": true, "votre-secret": true, "your-secret": true,
}

func checkEnvSecrets() {
	for _, kv := range os.Environ() {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			continue
		}
		name, val := parts[0], strings.TrimSpace(parts[1])
		if val == "" || !strings.HasPrefix(name, "GALAXIE_") {
			continue
		}
		upper := strings.ToUpper(name)
		if !strings.Contains(upper, "SECRET") && !strings.Contains(upper, "PASSWORD") &&
			!strings.Contains(upper, "TOKEN") && !strings.Contains(upper, "KEY") {
			continue
		}
		if exampleSecretValues[strings.ToLower(val)] {
			log.Fatalf("Refus de démarrer : %s utilise une valeur d'exemple (%q). Définissez un vrai secret.", name, val)
		}
	}
}

// limitBody applique un plafond global sur les corps de requête (G9 /
// recommandation 5) : 1 Mo par défaut, davantage pour l'import M3U et
// l'upload de pochette.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			var max int64 = 1 << 20 // 1 Mo
			p := r.URL.Path
			switch {
			case strings.HasSuffix(p, "/import"):
				max = 4 << 20 // import M3U : jusqu'à 20000 entrées
			case strings.Contains(p, "/cover"):
				max = 20 << 20 // upload de pochette
			case strings.HasSuffix(p, "/admin/upload"):
				max = 512<<20 + 1<<20 // upload bibliothèque : 512 Mo + overhead multipart
			}
			r.Body = http.MaxBytesReader(w, r.Body, max)
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	checkEnvSecrets()
	port := envOr("GALAXIE_PORT", "8010")
	dataDir := envOr("GALAXIE_DATA_DIR", "./data")
	musicDir := envOr("GALAXIE_MUSIC_DIR", "./music")
	scanIntervalStr := envOr("GALAXIE_SCAN_INTERVAL", "1h")

	os.MkdirAll(dataDir, 0755)
	os.MkdirAll(musicDir, 0755)

	if err := storage.InitFromEnv(); err != nil {
		log.Fatalf("Erreur S3: %v", err)
	}

	conn, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("Erreur SQLite: %v", err)
	}
	defer conn.Close()

	// Sauvegarde automatique SQLite → S3 (uniquement si S3 est actif).
	backup.StartS3Backups(conn)

	go func() {
		if n, err := scanner.ScanDir(conn, musicDir, dataDir, false); err == nil {
			log.Printf("Scan initial terminé : %d pistes indexées", n)
		}
		if !storage.IsS3Enabled() && os.Getenv("GALAXIE_WATCH") != "0" {
			go scanner.StartWatcher(conn, musicDir, dataDir)
		}
		if scanIntervalStr != "0" && scanIntervalStr != "off" {
			if d, err := time.ParseDuration(scanIntervalStr); err == nil && d > 0 {
				log.Printf("Scan incrémental planifié toutes les %s", d)
				ticker := time.NewTicker(d)
				defer ticker.Stop()
				for range ticker.C {
					if n, err := scanner.ScanDir(conn, musicDir, dataDir, false); err == nil && n > 0 {
						log.Printf("Scan planifié terminé : %d pistes mises à jour", n)
					}
				}
			}
		}
	}()

	mux := http.NewServeMux()
	authSvc := auth.NewService(conn)
	authSvc.RegisterRoutes(mux)

	srv := &api.Server{DB: conn, MusicDir: musicDir, DataDir: dataDir}
	srv.RegisterRoutes(mux)

	distFS, err := fs.Sub(web.DistFS, "dist")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(distFS)))
	}

	var handler http.Handler = limitBody(authSvc.Middleware(mux))
	if os.Getenv("GALAXIE_AUTH_DISABLED") == "1" {
		log.Printf("ATTENTION : Authentification désactivée (GALAXIE_AUTH_DISABLED=1)")
		handler = limitBody(mux)
	}

	log.Printf("Galaxie écoute sur :%s (musique: %s)", port, musicDir)
	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// 5 min pour laisser passer un gros upload (512 Mo max, plafonné par
		// MaxBytesReader) sur une lien lent ; les en-têtes restent plafonnés
		// à 10 s (ReadHeaderTimeout) contre le slowloris.
		ReadTimeout: 5 * time.Minute,
		IdleTimeout: 120 * time.Second,
	}
	log.Fatal(httpSrv.ListenAndServe())
}
