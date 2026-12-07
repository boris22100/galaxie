package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTranscodeCachePathAndPruneLRU(t *testing.T) {
	dir := t.TempDir()
	cdir := transcodeCacheDir(dir)
	if err := os.MkdirAll(cdir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	p1 := transcodeCachePath(dir, 1, "192k", 1000)
	p2 := transcodeCachePath(dir, 2, "192k", 2000)
	p3 := transcodeCachePath(dir, 3, "256k", 3000)

	data := make([]byte, 1024)
	for i, p := range []string{p1, p2, p3} {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		ts := time.Now().Add(time.Duration(i-5) * time.Minute)
		_ = os.Chtimes(p, ts, ts)
	}

	// Limite à 2048 octets : p1 (le plus ancien) doit être purgé, p2 et p3 conservés
	pruneTranscodeCache(dir, 2048)

	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("attendu p1 purgé par LRU, mais existe toujours: %s", filepath.Base(p1))
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("attendu p2 conservé: %v", err)
	}
	if _, err := os.Stat(p3); err != nil {
		t.Fatalf("attendu p3 conservé: %v", err)
	}
}
