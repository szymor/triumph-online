// Package web hands out the browser version of the game. It is part of the server, so that the two always fit together.
package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/release"
)

// The page itself, and the game from scripts/web.sh. Without the game, the page says so.
//
//go:embed page game
var files embed.FS

const game = "game/triumph.wasm.gz"

// file is something that the page needs.
type file struct {
	kind string
	from fs.FS
	path string
}

var offered = map[string]file{
	"/":               {"text/html; charset=utf-8", files, "page/index.html"},
	"/style.css":      {"text/css; charset=utf-8", files, "page/style.css"},
	"/start.js":       {"text/javascript; charset=utf-8", files, "page/start.js"},
	"/timer.js":       {"text/javascript; charset=utf-8", files, "page/timer.js"},
	"/wasm_exec.js":   {"text/javascript; charset=utf-8", files, "game/wasm_exec.js"},
	"/triumph.wasm":   {"application/wasm", files, game},
	"/licences.txt":   {"text/plain; charset=utf-8", files, "game/licences.txt"},
	"/logo.png":       {"image/png", assets.FS, "ui/logo.png"},
	"/background.png": {"image/png", assets.FS, "ui/background.png"},
}

// Built reports whether this program contains the browser version.
func Built() bool {
	_, err := fs.Stat(files, game)
	return err == nil
}

// answer is a file that is ready to be sent.
type answer struct {
	kind string
	data []byte
	tag  string
	size int // unpacked, if it is packed
}

var answers = sync.OnceValue(func() map[string]answer {
	all := map[string]answer{}
	for name, f := range offered {
		data, err := fs.ReadFile(f.from, f.path)
		if err != nil {
			continue // not built
		}
		a := answer{kind: f.kind, data: data}
		if strings.HasSuffix(f.path, ".gz") {
			if a.size, err = unpack(io.Discard, data); err != nil {
				log.Printf("%s is damaged: %v", f.path, err)
				continue
			}
		}
		sum := sha256.Sum256(data)
		a.tag = `"` + hex.EncodeToString(sum[:8]) + `"`
		all[name] = a
	}
	return all
})

func unpack(w io.Writer, data []byte) (int, error) {
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(w, z)
	return int(n), err
}

// Handler answers requests for the page and its files.
func Handler() http.Handler {
	answers() // now and not when the first player comes
	return http.HandlerFunc(serve)
}

func serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" && !Built() {
		http.Error(w, "This server was built without the browser version of Triumph Online.\n"+
			"Get the game at https://"+release.Page, http.StatusNotFound)
		return
	}
	a, ok := answers()[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.kind)
	h.Set("X-Content-Type-Options", "nosniff")
	// Browsers keep the files, but ask each time whether they are still the same, so that nobody gets an old game
	// after an update of the server.
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", a.tag)
	if a.size > 0 {
		h.Set("Vary", "Accept-Encoding")
		// The page shows its progress with this, because a browser does not tell how much of a packed file has arrived.
		h.Set("Triumph-Size", strconv.Itoa(a.size))
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("ETag", "W/"+a.tag)
			if r.Method != http.MethodHead {
				_, _ = unpack(w, a.data) // an error means that the browser has gone away
			}
			return
		}
		h.Set("Content-Encoding", "gzip")
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(a.data))
}
