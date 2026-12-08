package scanner

import (
	"context"
	"database/sql"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

var watchedExts = map[string]bool{
	".flac": true, ".mp3": true, ".m4a": true, ".aac": true,
	".ogg": true, ".opus": true, ".wav": true, ".alac": true,
	".aiff": true, ".aif": true, ".wma": true, ".wv": true,
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true,
	".lrc": true, ".txt": true,
}

func isIgnoredDir(name string) bool {
	if name == "" || name == "." {
		return false
	}
	return strings.HasPrefix(name, ".") || name == "@eaDir" || name == "#recycle"
}

func addWatchRecursive(w *fsnotify.Watcher, root string) int {
	count := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if path != root && isIgnoredDir(d.Name()) {
			return filepath.SkipDir
		}
		if err := w.Add(path); err == nil {
			count++
		}
		return nil
	})
	return count
}

// StartWatcher surveille rootDir via fsnotify et déclenche un ScanDir incrémental
// avec un debounce de 4 secondes après chaque rafale d'événements.
func StartWatcher(conn *sql.DB, rootDir, dataDir string) {
	StartWatcherContext(context.Background(), conn, rootDir, dataDir)
}

func StartWatcherContext(ctx context.Context, conn *sql.DB, rootDir, dataDir string) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("⚠️ Watch folder désactivé (fsnotify init): %v", err)
		return
	}
	defer watcher.Close()

	watched := addWatchRecursive(watcher, rootDir)
	log.Printf("👁️ Watch folder actif sur %s (%d dossier(s) surveillé(s))", rootDir, watched)

	const debounceDelay = 4 * time.Second
	var timer *time.Timer
	triggerCh := make(chan struct{}, 1)

	scheduleScan := func() {
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(debounceDelay, func() {
			select {
			case triggerCh <- struct{}{}:
			default:
			}
		})
	}

	go func() {
		for range triggerCh {
			if n, err := ScanDir(conn, rootDir, dataDir, false); err == nil {
				if n > 0 {
					log.Printf("👁️ Watch folder : %d piste(s) indexée(s)/mise(s) à jour", n)
				}
			} else {
				log.Printf("⚠️ Watch folder scan erreur : %v", err)
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-watcher.Events:
			if !ok {
				return
			}
			// Nouveau dossier créé : l'ajouter récursivement au watcher
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					if !isIgnoredDir(filepath.Base(ev.Name)) {
						added := addWatchRecursive(watcher, ev.Name)
						if added > 0 {
							scheduleScan()
						}
					}
					continue
				}
			}
			// Filtrer sur les événements significatifs (création, écriture, suppression, renommage)
			if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			ext := strings.ToLower(filepath.Ext(ev.Name))
			if watchedExts[ext] || ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
				scheduleScan()
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Printf("⚠️ Watch folder erreur fsnotify : %v", err)
		}
	}
}
