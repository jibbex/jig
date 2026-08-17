package model

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadURL(t *testing.T) {
	e := Entry{Publisher: "meta-llama", Repo: "Llama-3.2-1B-Instruct", File: "f.gguf", Source: "huggingface"}
	url, err := downloadURL(e)
	if err != nil {
		t.Fatalf("downloadURL: %v", err)
	}
	want := "https://huggingface.co/meta-llama/Llama-3.2-1B-Instruct/resolve/main/f.gguf"
	if url != want {
		t.Errorf("url = %q, want %q", url, want)
	}
}

func TestDownloadURLMirror(t *testing.T) {
	t.Setenv("HF_ENDPOINT", "https://hf-mirror.com")
	e := Entry{Publisher: "p", Repo: "r", File: "f.gguf", Source: "huggingface"}
	url, err := downloadURL(e)
	if err != nil {
		t.Fatalf("downloadURL: %v", err)
	}
	if want := "https://hf-mirror.com/p/r/resolve/main/f.gguf"; url != want {
		t.Errorf("url = %q, want %q", url, want)
	}
}

func TestDownloadURLUnsupportedSource(t *testing.T) {
	if _, err := downloadURL(Entry{Source: "s3"}); err == nil {
		t.Error("unsupported source should error")
	}
}

func TestDownload(t *testing.T) {
	content := []byte("model bytes for download test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "m.gguf")
	if err := download(srv.URL, dst, nil); err != nil {
		t.Fatalf("download: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("downloaded = %q, want %q", got, content)
	}
}

func TestDownloadHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	if err := download(srv.URL, filepath.Join(t.TempDir(), "m.gguf"), nil); err == nil {
		t.Fatal("expected error for HTTP 404")
	}
}

func TestPull(t *testing.T) {
	content := []byte("model bytes for pull test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
	}))
	defer srv.Close()
	t.Setenv("HF_ENDPOINT", srv.URL)

	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	xdgpathReset()

	entry := Entry{
		Name:      "pulled",
		Publisher: "pub",
		Repo:      "repo",
		File:      "m.gguf",
		Role:      RoleLLM,
		Source:    "huggingface",
	}

	meta, err := Pull(entry, nil)
	if err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if meta.SHA256 == "" {
		t.Error("meta has empty sha256")
	}

	if _, err := os.Stat(entry.ResolvePath()); err != nil {
		t.Errorf("model not installed: %v", err)
	}

	// The temporary download file must be cleaned up.
	if _, err := os.Stat(entry.ResolvePath() + ".download"); !os.IsNotExist(err) {
		t.Error("temporary download file not removed")
	}

	ok, _, err := Verify(entry)
	if err != nil || !ok {
		t.Errorf("Verify after Pull = %v, %v", ok, err)
	}
}

// A download whose bytes do not match the registry's declared sha256
// must be rejected, never installed.
func TestPullRejectsHashMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("wrong bytes"))
	}))
	defer srv.Close()
	t.Setenv("HF_ENDPOINT", srv.URL)

	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	xdgpathReset()

	entry := Entry{
		Name: "pulled", Publisher: "pub", Repo: "repo", File: "m.gguf",
		Role: RoleLLM, Source: "huggingface",
		SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}

	if _, err := Pull(entry, nil); err == nil {
		t.Fatal("expected hash mismatch error")
	}
	if _, err := os.Stat(entry.ResolvePath()); !os.IsNotExist(err) {
		t.Error("mismatched model must not be installed")
	}
}
