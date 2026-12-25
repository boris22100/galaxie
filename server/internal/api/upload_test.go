package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newUploadRequest(t *testing.T, pathField, filename string, content []byte) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if pathField != "" {
		if err := mw.WriteField("path", pathField); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("POST", "/api/v1/admin/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	s := &Server{MusicDir: t.TempDir()}
	s.handleAdminUpload(rec, req)
	return rec, s.MusicDir
}

func TestUploadLocal(t *testing.T) {
	content := []byte("ID3 fake mp3 content")
	rec, musicDir := newUploadRequest(t, "Artiste/Album/", "01 - Titre.mp3", content)
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Path   string `json:"path"`
		Bytes  int64  `json:"bytes"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	if resp.Path != "Artiste/Album/01 - Titre.mp3" || resp.Bytes != int64(len(content)) || resp.Status != "ok" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	data, err := os.ReadFile(filepath.Join(musicDir, "Artiste", "Album", "01 - Titre.mp3"))
	if err != nil {
		t.Fatalf("file not written: %v", err)
	}
	if !bytes.Equal(data, content) {
		t.Fatalf("content mismatch")
	}
}

func TestUploadTraversalNeutralized(t *testing.T) {
	rec, musicDir := newUploadRequest(t, "../../../etc/", "evil.mp3", []byte("x"))
	if rec.Code != 200 {
		t.Fatalf("expected 200 (traversée neutralisée), got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if strings.HasPrefix(resp.Path, "..") || strings.HasPrefix(resp.Path, "/") {
		t.Fatalf("path escaped library: %q", resp.Path)
	}
	// Le fichier doit atterrir sous MusicDir, jamais au-dessus.
	if _, err := os.Stat(filepath.Join(musicDir, "etc", "evil.mp3")); err != nil {
		t.Fatalf("expected file under MusicDir/etc: %v", err)
	}
	if _, err := os.Stat(filepath.Join(os.TempDir(), "etc", "evil.mp3")); err == nil {
		t.Fatalf("file written outside library!")
	}
}

func TestUploadRejectsNonAudio(t *testing.T) {
	rec, _ := newUploadRequest(t, "", "malware.exe", []byte("MZ"))
	if rec.Code != 400 {
		t.Fatalf("expected 400 for non-audio extension, got %d", rec.Code)
	}
}

func TestUploadRejectsMissingFile(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("path", "a/b.mp3")
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/admin/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s := &Server{MusicDir: t.TempDir()}
	s.handleAdminUpload(rec, req)
	if rec.Code != 400 {
		t.Fatalf("expected 400 when file field missing, got %d", rec.Code)
	}
}

func TestUploadRejectsEmptyFile(t *testing.T) {
	rec, _ := newUploadRequest(t, "", "empty.flac", []byte{})
	if rec.Code != 400 {
		t.Fatalf("expected 400 for empty file, got %d", rec.Code)
	}
}

func TestSanitizeLibraryRelPath(t *testing.T) {
	cases := map[string]string{
		"Artist/Album/song.flac": "Artist/Album/song.flac",
		"a\\b\\c.flac":           "a/b/c.flac",
		"../../etc/passwd.flac":  "etc/passwd.flac",
		"/abs/path.flac":         "abs/path.flac",
		"a/./b.flac":             "a/b.flac",
	}
	for in, want := range cases {
		got, err := sanitizeLibraryRelPath(in)
		if err != nil {
			t.Fatalf("%q: unexpected error %v", in, err)
		}
		if got != want {
			t.Fatalf("%q: expected %q, got %q", in, want, got)
		}
	}
	for _, bad := range []string{"", "   ", "."} {
		if _, err := sanitizeLibraryRelPath(bad); err == nil {
			t.Fatalf("%q: expected error", bad)
		}
	}
}
