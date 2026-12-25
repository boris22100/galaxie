package storage

import (
	"context"
	"testing"
	"time"
)

func TestS3PathHelpers(t *testing.T) {
	defaultS3 = &S3Backend{bucket: "music-bucket"}
	defer func() { defaultS3 = nil }()

	p := PathForKey("Artist/Album/01.flac")
	if p != "s3://music-bucket/Artist/Album/01.flac" {
		t.Fatalf("unexpected PathForKey: %q", p)
	}
	if !IsS3Path(p) {
		t.Fatalf("expected IsS3Path(%q) = true", p)
	}
	if IsS3Path("/music/Artist/01.flac") {
		t.Fatalf("expected IsS3Path(local) = false")
	}
	if got := KeyFromPath(p); got != "Artist/Album/01.flac" {
		t.Fatalf("unexpected KeyFromPath: %q", got)
	}
}

func TestInitFromEnvDisabledAndIncomplete(t *testing.T) {
	defaultS3 = nil
	t.Setenv("GALAXIE_STORAGE", "")
	if err := InitFromEnv(); err != nil {
		t.Fatalf("expected nil error when disabled, got %v", err)
	}
	if IsS3Enabled() {
		t.Fatalf("expected IsS3Enabled() = false")
	}

	t.Setenv("GALAXIE_STORAGE", "s3")
	t.Setenv("GALAXIE_S3_ENDPOINT", "")
	t.Setenv("GALAXIE_S3_BUCKET", "")
	if err := InitFromEnv(); err == nil {
		t.Fatalf("expected error for incomplete S3 config")
	}
}

func TestPresignExpiryFromEnv(t *testing.T) {
	// Absente → défaut
	t.Setenv("GALAXIE_S3_PRESIGN_TEST", "")
	if got := presignExpiryFromEnv("GALAXIE_S3_PRESIGN_TEST", 10*time.Minute); got != 10*time.Minute {
		t.Fatalf("expected default 10m, got %s", got)
	}
	// Valeur valide
	t.Setenv("GALAXIE_S3_PRESIGN_TEST", "45m")
	if got := presignExpiryFromEnv("GALAXIE_S3_PRESIGN_TEST", 10*time.Minute); got != 45*time.Minute {
		t.Fatalf("expected 45m, got %s", got)
	}
	// Valeur invalide → défaut
	t.Setenv("GALAXIE_S3_PRESIGN_TEST", "banane")
	if got := presignExpiryFromEnv("GALAXIE_S3_PRESIGN_TEST", 10*time.Minute); got != 10*time.Minute {
		t.Fatalf("expected default on invalid, got %s", got)
	}
	// Trop grande → plafonnée à 7 jours
	t.Setenv("GALAXIE_S3_PRESIGN_TEST", "1000h")
	if got := presignExpiryFromEnv("GALAXIE_S3_PRESIGN_TEST", 10*time.Minute); got != 7*24*time.Hour {
		t.Fatalf("expected cap 7d, got %s", got)
	}
}

func TestPresignAccessorsDefaults(t *testing.T) {
	defaultS3 = nil
	if got := PresignScanExpiry(); got != 10*time.Minute {
		t.Fatalf("expected 10m, got %s", got)
	}
	if got := PresignTranscodeExpiry(); got != 15*time.Minute {
		t.Fatalf("expected 15m, got %s", got)
	}
	defaultS3 = &S3Backend{
		presignScanExpiry:      3 * time.Minute,
		presignTranscodeExpiry: 42 * time.Minute,
	}
	defer func() { defaultS3 = nil }()
	if got := PresignScanExpiry(); got != 3*time.Minute {
		t.Fatalf("expected 3m, got %s", got)
	}
	if got := PresignTranscodeExpiry(); got != 42*time.Minute {
		t.Fatalf("expected 42m, got %s", got)
	}
}

func TestBackupPrefix(t *testing.T) {
	defaultS3 = nil
	if got := BackupPrefix(); got != "backups/" {
		t.Fatalf("expected backups/ without S3, got %q", got)
	}
	defaultS3 = &S3Backend{prefix: "galaxie"}
	defer func() { defaultS3 = nil }()
	if got := BackupPrefix(); got != "galaxie/backups/" {
		t.Fatalf("expected galaxie/backups/, got %q", got)
	}
	defaultS3 = &S3Backend{prefix: "galaxie/"}
	if got := BackupPrefix(); got != "galaxie/backups/" {
		t.Fatalf("expected galaxie/backups/, got %q", got)
	}
}

func TestRequiresS3HelpersInitialized(t *testing.T) {
	defaultS3 = nil
	if err := PutObject(context.Background(), "k", "/tmp/x"); err == nil {
		t.Fatalf("expected error from PutObject without S3")
	}
	if err := RemoveObject(context.Background(), "k"); err == nil {
		t.Fatalf("expected error from RemoveObject without S3")
	}
	if _, err := ListPrefix(context.Background(), "backups/"); err == nil {
		t.Fatalf("expected error from ListPrefix without S3")
	}
}
