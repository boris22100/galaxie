package storage

import "testing"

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
