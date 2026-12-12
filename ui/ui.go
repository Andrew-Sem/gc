package ui

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

//go:embed static
var static embed.FS

const (
	HTMXVersion = "2.0.11"
	HTMXPath    = "/static/htmx.min.js"
	HTMXConfig  = `{"responseHandling":[` +
		`{"code":"204","swap":false},` +
		`{"code":"[23]..","swap":true},` +
		`{"code":"422","swap":true},` +
		`{"code":"502","swap":true,"error":true},` +
		`{"code":"[45]..","swap":false,"error":true}]}`

	StylesPath  = "/static/app.css"
	ScriptPath  = "/static/app.js"
	FaviconPath = "/static/favicon.svg"

	UISDKVersion = "0.1.0-beta.23"
	UISDKPath    = "/static/ui-sdk/web.js"
)

type staticAsset struct {
	raw          []byte
	contentType  string
	etag         string
	cacheControl string
	compressible bool

	gzOnce sync.Once
	gz     []byte
}

func (a *staticAsset) gzipped() []byte {
	a.gzOnce.Do(func() {
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		if _, err := w.Write(a.raw); err == nil && w.Close() == nil && buf.Len() < len(a.raw) {
			a.gz = buf.Bytes()
		}
	})
	return a.gz
}

var (
	staticAssetsOnce sync.Once
	staticAssets     map[string]*staticAsset
)

func loadStaticAssets() map[string]*staticAsset {
	staticAssetsOnce.Do(func() {
		assets := map[string]*staticAsset{}
		_ = fs.WalkDir(static, "static", func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			raw, err := static.ReadFile(name)
			if err != nil {
				return nil
			}
			ext := path.Ext(name)
			contentType := mime.TypeByExtension(ext)
			if contentType == "" {
				contentType = http.DetectContentType(raw)
			}
			sum := sha256.Sum256(raw)
			cacheControl := "public, max-age=300, stale-while-revalidate=86400"
			if strings.HasPrefix(name, "static/ui-sdk/web/chunks/") {
				cacheControl = "public, max-age=31536000, immutable"
			}
			compressible := false
			switch ext {
			case ".css", ".js", ".svg", ".json", ".txt", ".html":
				compressible = true
			}
			assets[name] = &staticAsset{
				raw:          raw,
				contentType:  contentType,
				etag:         fmt.Sprintf(`"%x"`, sum[:8]),
				cacheControl: cacheControl,
				compressible: compressible,
			}
			return nil
		})
		staticAssets = assets
	})
	return staticAssets
}

func Static() http.Handler {
	assets := loadStaticAssets()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		asset, ok := assets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", asset.etag)
		w.Header().Set("Cache-Control", asset.cacheControl)
		if asset.compressible {
			w.Header().Add("Vary", "Accept-Encoding")
		}
		if etagMatches(r.Header.Get("If-None-Match"), asset.etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", asset.contentType)
		body := asset.raw
		if asset.compressible && acceptsGzip(r.Header.Get("Accept-Encoding")) {
			if gz := asset.gzipped(); gz != nil {
				w.Header().Set("Content-Encoding", "gzip")
				body = gz
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
	})
}

func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	for part := range strings.SplitSeq(header, ",") {
		tag := strings.TrimSpace(part)
		if tag == "*" || tag == etag || strings.TrimPrefix(tag, "W/") == etag {
			return true
		}
	}
	return false
}

func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		name, params, hasParams := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if !hasParams {
			return true
		}
		qZero := false
		for param := range strings.SplitSeq(params, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
				if err == nil && q == 0 {
					qZero = true
				}
			}
		}
		if !qZero {
			return true
		}
	}
	return false
}
