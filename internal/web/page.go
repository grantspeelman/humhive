package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/grantspeelman/humhive/internal/storepage"
)

// pageTypes are the content types of the files in the store page's web
// build, by extension. The list is fixed rather than read from the system's
// MIME tables (as mime.TypeByExtension does), so the store answers the same
// everywhere; anything else is application/octet-stream, which nosniff
// keeps the browser from running.
var pageTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".json": "application/json",
	".wasm": "application/wasm",
	".png":  "image/png",
	".otf":  "font/otf",
	".ttf":  "font/ttf",
	".txt":  "text/plain; charset=utf-8",
}

// servePage serves the store page's web build, files, at the root: / is
// its index.html, and /<name> is the file called name. Everything gets
// Cache-Control: no-cache and an ETag of its content (worked out on its
// first request, then kept), so the browser checks for a new build on each
// load and gets 304 Not Modified when there's none: the build's file names
// don't change between versions. A name that isn't a file in the build is
// 404, as are the build's placeholder and / when the binary was built
// without the page (see internal/storepage). Only GET and HEAD are allowed;
// anything else is 405. Every answer forbids framing the page, so another
// site can't put it in a frame (clickjacking).
func servePage(files fs.FS) http.Handler {
	var etags sync.Map // file name → ETag
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "405 method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		// fs.ReadFile refuses names that aren't fs.ValidPath (like "a/../b"
		// or "dir/"), and directories.
		body, err := fs.ReadFile(files, name)
		if err != nil || name == storepage.Placeholder {
			msg := "404 page not found"
			if name == "index.html" {
				msg = "humhive: this build has no store page; build it with rake page:build, then rebuild humhive"
			}
			http.Error(w, msg, http.StatusNotFound)
			return
		}
		contentType, ok := pageTypes[path.Ext(name)]
		if !ok {
			contentType = "application/octet-stream"
		}
		etag, ok := etags.Load(name)
		if !ok {
			sum := sha256.Sum256(body)
			etag = `"` + hex.EncodeToString(sum[:16]) + `"`
			etags.Store(name, etag)
		}
		h.Set("Content-Type", contentType)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", noCache)
		h.Set("ETag", etag.(string))
		// Answers If-None-Match with 304, and HEAD and range requests.
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	})
}
