package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/boris22100/galaxie/internal/api"
	"github.com/boris22100/galaxie/internal/db"
	"github.com/boris22100/galaxie/internal/scanner"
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

	os.MkdirAll(dataDir, 0755)
	os.MkdirAll(musicDir, 0755)

	conn, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("Erreur SQLite: %v", err)
	}
	defer conn.Close()

	go func() {
		if n, err := scanner.ScanDir(conn, musicDir, dataDir, false); err == nil {
			log.Printf("Scan initial terminé : %d pistes indexées", n)
		}
	}()

	mux := http.NewServeMux()
	srv := &api.Server{DB: conn, MusicDir: musicDir, DataDir: dataDir}
	srv.RegisterRoutes(mux)

	distFS, err := fs.Sub(web.DistFS, "dist")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(distFS)))
	}

	log.Printf("Galaxie écoute sur :%s (musique: %s)", port, musicDir)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
