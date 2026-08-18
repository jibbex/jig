package service

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jibbex/jig/internal/config/xdgpath"
)

func TestEmbedStateRoundTrip(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "run"))
	xdgpath.Reset()

	want := &embedState{PID: 1234, Port: 8080, Model: "m.gguf", StartedAt: "2026-08-17T00:00:00Z"}
	if err := writeEmbedState(want); err != nil {
		t.Fatalf("writeEmbedState: %v", err)
	}
	got, err := readEmbedState()
	if err != nil {
		t.Fatalf("readEmbedState: %v", err)
	}
	if got.PID != want.PID || got.Port != want.Port || got.Model != want.Model {
		t.Errorf("got = %+v, want %+v", got, want)
	}
}

func TestEmbedStatusNotRunning(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "run"))
	xdgpath.Reset()

	st, err := EmbedStatus()
	if err != nil {
		t.Fatalf("EmbedStatus: %v", err)
	}
	if st.Running {
		t.Errorf("expected not running, got %+v", st)
	}
}

func TestEmbedServerArgs(t *testing.T) {
	args := embedServerArgs("/m.gguf", 9999, 32)
	joined := strings.Join(args, " ")
	for _, want := range []string{"-m /m.gguf", "--embedding", "--port 9999", "-ngl 32", "-c 512", "--pooling mean", "-b 512", "-ub 512"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %v", want, args)
		}
	}
}

func TestEmbedHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	port, err := strconv.Atoi(srv.URL[strings.LastIndex(srv.URL, ":")+1:])
	if err != nil {
		t.Fatal(err)
	}
	if !embedHealthy(port) {
		t.Error("expected healthy")
	}
}
