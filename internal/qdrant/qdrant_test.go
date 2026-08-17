package qdrant

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(srv.URL)
}

func TestCreateCollection(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any

	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":true,"status":"ok","time":0.0}`))
	})

	if err := c.CreateCollection("docs", 384, DistanceCosine); err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %s, want PUT", gotMethod)
	}
	if gotPath != "/collections/docs" {
		t.Errorf("path = %s, want /collections/docs", gotPath)
	}
	vectors, ok := gotBody["vectors"].(map[string]any)
	if !ok {
		t.Fatalf("vectors = %v", gotBody["vectors"])
	}
	if vectors["size"].(float64) != 384 {
		t.Errorf("size = %v, want 384", vectors["size"])
	}
	if vectors["distance"] != "Cosine" {
		t.Errorf("distance = %v, want Cosine", vectors["distance"])
	}
}

func TestSearch(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":[{"id":7,"score":0.92,"payload":{"path":"a.go"}}],"status":"ok","time":0.0}`))
	})

	points, err := c.Search("docs", []float32{0.1, 0.2}, 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(points) != 1 {
		t.Fatalf("len = %d, want 1", len(points))
	}
	if points[0].ID != 7 || points[0].Score != 0.92 {
		t.Errorf("point = %+v", points[0])
	}
	if points[0].Payload["path"] != "a.go" {
		t.Errorf("payload = %v", points[0].Payload)
	}
}

func TestCount(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"count":42},"status":"ok","time":0.0}`))
	})
	n, err := c.Count("docs")
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != 42 {
		t.Errorf("count = %d, want 42", n)
	}
}

func TestListCollections(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"collections":[{"name":"a"},{"name":"b"}]},"status":"ok","time":0.0}`))
	})
	names, err := c.ListCollections()
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	if len(names) != 2 || names[0] != "a" || names[1] != "b" {
		t.Errorf("names = %v", names)
	}
}

func TestCollectionExists(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"result":{"status":"green"},"status":"ok","time":0.0}`))
		})
		ok, err := c.CollectionExists("docs")
		if err != nil || !ok {
			t.Errorf("ok=%v err=%v, want true, nil", ok, err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status":{"error":"Not found: Collection ` + "`docs`" + ` doesn't exist!"},"time":0.0}`))
		})
		ok, err := c.CollectionExists("docs")
		if err != nil || ok {
			t.Errorf("ok=%v err=%v, want false, nil", ok, err)
		}
	})
}

// A Qdrant error carried inside a 200 response must surface, not be
// mistaken for success.
func TestErrorSurfaces(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":{"error":"bad dimension"},"time":0.0}`))
	})
	if err := c.CreateCollection("docs", 0, DistanceCosine); err == nil {
		t.Fatal("expected an error for a status.error response")
	}
}
