// Package qdrant is a minimal HTTP client for the Qdrant REST API.
// It covers only what jig needs — collections, points, and search —
// speaking JSON over net/http so jig stays free of an SDK dependency.
package qdrant

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Distance metrics Qdrant understands for a single unnamed vector.
const (
	DistanceCosine = "Cosine"
	DistanceEuclid = "Euclid"
	DistanceDot    = "Dot"
)

// Client is a Qdrant REST client.
type Client struct {
	baseURL string
	hc      *http.Client
}

// New returns a client for the given base URL (e.g. http://localhost:6333).
func New(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		hc:      &http.Client{Timeout: 10 * time.Second},
	}
}

// Point is a single vector with payload metadata. Payload carries the
// provenance an agent needs to trace a retrieved chunk to its source.
type Point struct {
	ID      uint64         `json:"id"`
	Vector  []float32      `json:"vector"`
	Payload map[string]any `json:"payload,omitempty"`
}

// ScoredPoint is one search hit.
type ScoredPoint struct {
	ID      uint64         `json:"id"`
	Score   float32        `json:"score"`
	Payload map[string]any `json:"payload,omitempty"`
}

// Error is a Qdrant API error. It carries the HTTP status so callers
// can distinguish "collection not found" from other failures.
type Error struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func (e *Error) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf("qdrant: HTTP %d: %s", e.Code, e.Msg)
	}
	return fmt.Sprintf("qdrant: HTTP %d", e.Code)
}

// response is the envelope Qdrant wraps every reply in. Status is
// polymorphic — the string "ok" on success, {"error": ...} on failure —
// so it is kept as raw JSON and interpreted by statusError.
type response struct {
	Result json.RawMessage `json:"result"`
	Status json.RawMessage `json:"status"`
}

// statusError extracts the error message from a Qdrant status field,
// returning "" when the status is the success marker "ok".
func statusError(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == `"ok"` {
		return ""
	}
	var st struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return ""
	}
	return st.Error
}

// CreateCollection creates a collection with a single unnamed vector
// of the given dimension and distance metric.
func (c *Client) CreateCollection(name string, dim uint64, distance string) error {
	body := map[string]any{
		"vectors": map[string]any{
			"size":     dim,
			"distance": distance,
		},
	}
	return c.do(http.MethodPut, "/collections/"+name, body, nil)
}

// DeleteCollection removes a collection if it exists.
func (c *Client) DeleteCollection(name string) error {
	return c.do(http.MethodDelete, "/collections/"+name, nil, nil)
}

// CollectionExists reports whether a collection exists, treating a
// 404 as "not found" rather than an error.
func (c *Client) CollectionExists(name string) (bool, error) {
	if err := c.do(http.MethodGet, "/collections/"+name, nil, nil); err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// ListCollections returns the names of every collection.
func (c *Client) ListCollections() ([]string, error) {
	var env struct {
		Collections []struct {
			Name string `json:"name"`
		} `json:"collections"`
	}
	if err := c.do(http.MethodGet, "/collections", nil, &env); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(env.Collections))
	for _, col := range env.Collections {
		names = append(names, col.Name)
	}
	return names, nil
}

// Upsert inserts or replaces points.
func (c *Client) Upsert(collection string, points []Point) error {
	body := map[string]any{"points": points}
	return c.do(http.MethodPut, "/collections/"+collection+"/points?wait=true", body, nil)
}

// Search returns the top-k nearest points to vector, with payloads.
func (c *Client) Search(collection string, vector []float32, limit int) ([]ScoredPoint, error) {
	body := map[string]any{
		"vector":       vector,
		"limit":        limit,
		"with_payload": true,
	}
	var points []ScoredPoint
	if err := c.do(http.MethodPost, "/collections/"+collection+"/points/search", body, &points); err != nil {
		return nil, err
	}
	return points, nil
}

// Count returns the number of points in a collection.
func (c *Client) Count(collection string) (uint64, error) {
	body := map[string]any{"exact": true}
	var env struct {
		Count uint64 `json:"count"`
	}
	if err := c.do(http.MethodPost, "/collections/"+collection+"/points/count", body, &env); err != nil {
		return 0, err
	}
	return env.Count, nil
}

// DeletePoints removes points by ID.
func (c *Client) DeletePoints(collection string, ids []uint64) error {
	body := map[string]any{"points": ids}
	return c.do(http.MethodPost, "/collections/"+collection+"/points/delete?wait=true", body, nil)
}

// do issues a request and decodes the standard Qdrant envelope. A
// Qdrant error inside a 200 response and a plain HTTP error are both
// surfaced as *Error rather than silently treated as success.
func (c *Client) do(method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		rdr = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, c.baseURL+path, rdr)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	var env response
	if err := json.Unmarshal(data, &env); err != nil {
		// A non-JSON body is only meaningful when it is an HTTP error.
		if resp.StatusCode >= 400 {
			return &Error{Code: resp.StatusCode, Msg: strings.TrimSpace(string(data))}
		}
		return fmt.Errorf("decode response: %w", err)
	}
	if msg := statusError(env.Status); msg != "" {
		return &Error{Code: resp.StatusCode, Msg: msg}
	}
	if resp.StatusCode >= 400 {
		return &Error{Code: resp.StatusCode, Msg: strings.TrimSpace(string(data))}
	}
	if out != nil && len(env.Result) > 0 && string(env.Result) != "null" {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("decode result: %w", err)
		}
	}
	return nil
}

func isNotFound(err error) bool {
	var qe *Error
	return errors.As(err, &qe) && qe.Code == http.StatusNotFound
}
