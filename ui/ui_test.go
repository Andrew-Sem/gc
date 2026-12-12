package ui

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStatic(t *testing.T) {
	h := Static()

	t.Run("serves uncompressed with caching headers by default", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, HTMXPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want empty", got)
		}
		if got := rec.Header().Get("ETag"); got == "" {
			t.Fatal("missing ETag")
		}
		if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "max-age=") {
			t.Fatalf("Cache-Control = %q, want max-age", got)
		}
		if got := rec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
			t.Fatalf("Vary = %q, want Accept-Encoding", got)
		}
		if !strings.Contains(rec.Body.String(), HTMXVersion) {
			t.Fatal("body missing htmx version")
		}
	})

	t.Run("serves gzip when accepted", func(t *testing.T) {
		raw := httptest.NewRecorder()
		h.ServeHTTP(raw, httptest.NewRequest(http.MethodGet, StylesPath, nil))

		req := httptest.NewRequest(http.MethodGet, StylesPath, nil)
		req.Header.Set("Accept-Encoding", "br, gzip;q=0.8")
		gz := httptest.NewRecorder()
		h.ServeHTTP(gz, req)
		if gz.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", gz.Code)
		}
		if got := gz.Header().Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
		}
		if gz.Body.Len() >= raw.Body.Len() {
			t.Fatalf("gzipped len %d not smaller than raw %d", gz.Body.Len(), raw.Body.Len())
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		decoded, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(decoded, raw.Body.Bytes()) {
			t.Fatal("gunzipped body differs from raw body")
		}
	})

	t.Run("answers 304 on matching ETag", func(t *testing.T) {
		first := httptest.NewRecorder()
		h.ServeHTTP(first, httptest.NewRequest(http.MethodGet, ScriptPath, nil))
		etag := first.Header().Get("ETag")

		req := httptest.NewRequest(http.MethodGet, ScriptPath, nil)
		req.Header.Set("If-None-Match", "W/"+etag)
		second := httptest.NewRecorder()
		h.ServeHTTP(second, req)
		if second.Code != http.StatusNotModified {
			t.Fatalf("status = %d, want 304", second.Code)
		}
		if second.Body.Len() != 0 {
			t.Fatalf("body len = %d, want 0", second.Body.Len())
		}
	})

	t.Run("marks hashed ui-sdk chunks immutable", func(t *testing.T) {
		assets := loadStaticAssets()
		var chunkPath string
		for name := range assets {
			if strings.HasPrefix(name, "static/ui-sdk/web/chunks/") {
				chunkPath = "/" + name
				break
			}
		}
		if chunkPath == "" {
			t.Fatal("no ui-sdk chunk found")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, chunkPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
			t.Fatalf("Cache-Control = %q, want immutable", got)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD body len = %d, want 0", rec.Body.Len())
		}
	})

	t.Run("respects q=0 for gzip and 404s missing paths", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, StylesPath, nil)
		req.Header.Set("Accept-Encoding", "gzip;q=0")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want empty", got)
		}

		missing := httptest.NewRecorder()
		h.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/static/missing.js", nil))
		if missing.Code != http.StatusNotFound {
			t.Fatalf("missing status = %d, want 404", missing.Code)
		}
	})
}
