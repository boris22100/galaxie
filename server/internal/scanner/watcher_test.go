package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestIsIgnoredDir(t *testing.T) {
	for _, d := range []string{".git", ".cache", "@eaDir", "#recycle"} {
		if !isIgnoredDir(d) {
			t.Fatalf("expected %q to be ignored", d)
		}
	}
	for _, d := range []string{"Artist", "01 - Album", "FLAC"} {
		if isIgnoredDir(d) {
			t.Fatalf("expected %q not to be ignored", d)
		}
	}
}

func TestAddWatchRecursiveSkipsIgnoredDirs(t *testing.T) {
	root := t.TempDir()
	validSub := filepath.Join(root, "Artist", "Album")
	ignoredSub := filepath.Join(root, "@eaDir", "thumb")
	hiddenSub := filepath.Join(root, ".hidden")

	for _, dir := range []string{validSub, ignoredSub, hiddenSub} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatalf("NewWatcher: %v", err)
	}
	defer w.Close()

	count := addWatchRecursive(w, root)
	// root + Artist + Album = 3 dossiers surveillés (@eaDir et .hidden exclus)
	if count != 3 {
		t.Fatalf("expected 3 watched directories, got %d", count)
	}
}

func TestStartWatcherContextStopsCleanly(t *testing.T) {
	root := t.TempDir()
	dataDir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		StartWatcherContext(ctx, nil, root, dataDir)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("StartWatcherContext did not stop after context cancellation")
	}
}
