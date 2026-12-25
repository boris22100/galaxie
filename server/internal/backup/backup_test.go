package backup

import (
	"database/sql"
	"testing"
	"time"

	"github.com/boris22100/galaxie/internal/storage"
	_ "modernc.org/sqlite"
)

func TestKeysToDelete(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	objs := []storage.ObjectInfo{
		{Key: "backups/galaxie-backup-3.db", LastModified: base.Add(3 * time.Hour)},
		{Key: "backups/galaxie-backup-1.db", LastModified: base.Add(1 * time.Hour)},
		{Key: "backups/galaxie-backup-5.db", LastModified: base.Add(5 * time.Hour)},
		{Key: "backups/galaxie-backup-2.db", LastModified: base.Add(2 * time.Hour)},
		{Key: "backups/galaxie-backup-4.db", LastModified: base.Add(4 * time.Hour)},
		{Key: "backups/not-a-backup.txt", LastModified: base.Add(6 * time.Hour)},
	}

	got := keysToDelete(objs, 3)
	want := []string{
		"backups/galaxie-backup-2.db",
		"backups/galaxie-backup-1.db",
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d deletions, got %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected deletion %d = %s, got %s", i, want[i], got[i])
		}
	}

	// Rétention plus large que le nombre de sauvegardes → rien à supprimer.
	if got := keysToDelete(objs, 10); len(got) != 0 {
		t.Fatalf("expected no deletions with keep=10, got %v", got)
	}

	// keep < 1 → au moins 1 conservée (5 .db, 4 supprimées).
	if got := keysToDelete(objs, 0); len(got) != 4 {
		t.Fatalf("expected 4 deletions with keep=0 (min 1 kept), got %d", len(got))
	}
}

func TestRetentionFromEnv(t *testing.T) {
	t.Setenv("GALAXIE_BACKUP_RETENTION", "")
	if got := retentionFromEnv(); got != 7 {
		t.Fatalf("expected default 7, got %d", got)
	}
	t.Setenv("GALAXIE_BACKUP_RETENTION", "3")
	if got := retentionFromEnv(); got != 3 {
		t.Fatalf("expected 3, got %d", got)
	}
	t.Setenv("GALAXIE_BACKUP_RETENTION", "abc")
	if got := retentionFromEnv(); got != 7 {
		t.Fatalf("expected default on invalid, got %d", got)
	}
	t.Setenv("GALAXIE_BACKUP_RETENTION", "0")
	if got := retentionFromEnv(); got != 7 {
		t.Fatalf("expected default on zero, got %d", got)
	}
}

func TestRunOnceWithoutS3DoesNothing(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	// Sans S3 initialisé, runOnce doit simplement ne rien faire (le VACUUM
	// fonctionne, le PutObject échoue silencieusement en log — mais ici
	// StartS3Backups n'aurait même pas démarré la boucle).
	StartS3Backups(db) // ne doit pas paniquer ni lancer de goroutine active
}

func TestRunOnceVacuumProducesSnapshot(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t (v) VALUES ('hello')"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// VACUUM INTO direct (le cœur de runOnce) doit produire un snapshot lisible.
	tmp := t.TempDir() + "/snap.db"
	escaped := tmp
	if _, err := db.Exec("VACUUM INTO '" + escaped + "'"); err != nil {
		t.Fatalf("vacuum into: %v", err)
	}
	snap, err := sql.Open("sqlite", tmp)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer snap.Close()
	var v string
	if err := snap.QueryRow("SELECT v FROM t LIMIT 1").Scan(&v); err != nil || v != "hello" {
		t.Fatalf("expected snapshot readable with v=hello, got %q err=%v", v, err)
	}
}
