// Serving of the embedded web build from an fs.FS (the React app embedded
// by internal/web through go:embed).
//
// Files under /assets/ carry a content hash and are served with
// `Cache-Control: public, max-age=31536000, immutable`; missing /assets/*
// paths return 404 (never index.html). `index.html` is served with
// `Cache-Control: no-store` and a Content-Security-Policy that adds the
// SHA-256 hash of each inline <script> block.
package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"

	webembed "github.com/promovaweb/termfy-starter-kit-go/internal/web"
)

// ImmutableCacheControl is the Cache-Control header for hashed /assets/* files.
const ImmutableCacheControl = "public, max-age=31536000, immutable"

// EmbeddedFile is one preloaded file from the web fs.FS.
type EmbeddedFile struct {
	Path        string
	ContentType string
	Raw         []byte
	Gzip        []byte
	ETag        string
}

// EmbeddedWeb holds the preloaded web assets and computed index CSP.
type EmbeddedWeb struct {
	Files    map[string]*EmbeddedFile
	Index    *EmbeddedFile
	IndexCSP string
}

var mimeTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".webp":        "image/webp",
	".gif":         "image/gif",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".txt":         "text/plain; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".wasm":        "application/wasm",
}

// ContentTypeOf returns the Content-Type header for a file path.
func ContentTypeOf(p string) string {
	ext := strings.ToLower(path.Ext(p))
	if ct, ok := mimeTypes[ext]; ok {
		return ct
	}
	return "application/octet-stream"
}

var inlineScriptRe = regexp.MustCompile(`(?is)<script(\s[^>]*)?>(.*?)</script>`)
var srcAttrRe = regexp.MustCompile(`(?i)\ssrc\s*=`)

// CSPWithInlineScripts computes the page CSP by adding 'sha256-...' hashes
// for every inline <script> block in htmlDoc.
func CSPWithInlineScripts(htmlDoc string) string {
	matches := inlineScriptRe.FindAllStringSubmatch(htmlDoc, -1)
	var hashes []string
	for _, m := range matches {
		if srcAttrRe.MatchString(m[1]) {
			continue
		}
		sum := sha256.Sum256([]byte(m[2]))
		hashes = append(hashes, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	if len(hashes) == 0 {
		return CSP
	}
	return strings.Replace(CSP, "script-src 'self'", "script-src 'self' "+strings.Join(hashes, " "), 1)
}

func gzipBytes(raw []byte) []byte {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write(raw)
	_ = gw.Close()
	return buf.Bytes()
}

var (
	defaultWebOnce sync.Once
	defaultWeb     *EmbeddedWeb
	defaultWebErr  error
)

// defaultEmbeddedWeb loads the React build embedded by internal/web once
// and shares it between handlers. The files are read-only after loading.
func defaultEmbeddedWeb() (*EmbeddedWeb, error) {
	defaultWebOnce.Do(func() {
		defaultWeb, defaultWebErr = NewEmbeddedWeb(webembed.FS())
	})
	return defaultWeb, defaultWebErr
}

// NewEmbeddedWeb loads all files from fsys into an EmbeddedWeb. Returns nil
// when fsys is nil or does not contain index.html.
func NewEmbeddedWeb(fsys fs.FS) (*EmbeddedWeb, error) {
	if fsys == nil {
		return nil, nil
	}
	files := map[string]*EmbeddedFile{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		gz := gzipBytes(raw)
		sum := sha256.Sum256(gz)
		etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:])[:22] + `"`
		key := "/" + strings.TrimPrefix(path.Clean(p), "/")
		files[key] = &EmbeddedFile{
			Path:        key,
			ContentType: ContentTypeOf(key),
			Raw:         raw,
			Gzip:        gz,
			ETag:        etag,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	idx := files["/index.html"]
	if idx == nil {
		return nil, nil
	}
	return &EmbeddedWeb{
		Files:    files,
		Index:    idx,
		IndexCSP: CSPWithInlineScripts(string(idx.Raw)),
	}, nil
}

func serveFile(w http.ResponseWriter, r *http.Request, f *EmbeddedFile, extra map[string]string) {
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("ETag", f.ETag)
	w.Header().Set("Vary", "Accept-Encoding")
	for k, v := range extra {
		w.Header().Set(k, v)
	}
	ApplySecurityHeaders(w.Header())
	if r.Header.Get("If-None-Match") == f.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := f.Raw
	if strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") {
		body = f.Gzip
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// ServeAsset answers a GET or HEAD request for an embedded file other than
// client routes. Missing /assets/* return 404; non-asset paths return false
// so the caller can fall back to ServeIndex.
func (web *EmbeddedWeb) ServeAsset(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := r.URL.Path
	if p == "/index.html" {
		web.ServeIndex(w, r)
		return true
	}
	if f, ok := web.Files[p]; ok {
		cc := "no-cache"
		if strings.HasPrefix(p, "/assets/") {
			cc = ImmutableCacheControl
		}
		serveFile(w, r, f, map[string]string{"Cache-Control": cc})
		return true
	}
	if strings.HasPrefix(p, "/assets/") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		ApplySecurityHeaders(w.Header())
		w.WriteHeader(http.StatusNotFound)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte("Not found"))
		}
		return true
	}
	return false
}

// ServeIndex answers index.html with Cache-Control: no-store and the computed CSP.
func (web *EmbeddedWeb) ServeIndex(w http.ResponseWriter, r *http.Request) {
	serveFile(w, r, web.Index, map[string]string{
		"Cache-Control":           "no-store",
		"Content-Security-Policy": web.IndexCSP,
	})
}
