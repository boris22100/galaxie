package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/boris22100/galaxie/internal/api"
	"github.com/boris22100/galaxie/internal/auth"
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

func main() {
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

	var handler http.Handler = authSvc.Middleware(mux)
	if os.Getenv("GALAXIE_AUTH_DISABLED") == "1" {
		log.Printf("ATTENTION : Authentification désactivée (GALAXIE_AUTH_DISABLED=1)")
		handler = mux
	}

	log.Printf("Galaxie écoute sur :%s (musique: %s)", port, musicDir)
	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Fatal(httpSrv.ListenAndServe())
}
