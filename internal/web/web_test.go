package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func get(t *testing.T, path string, headers ...string) (*http.Response, string) {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, r)
	body, err := io.ReadAll(w.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	return w.Result(), string(body)
}

func TestFiles(t *testing.T) {
	for name, f := range offered {
		if !Built() && strings.HasPrefix(f.path, "game/") || name == "/" {
			continue
		}
		a, body := get(t, name)
		if a.StatusCode != 200 || a.Header.Get("Content-Type") != f.kind || body == "" {
			t.Errorf("%s: %s, %v", name, a.Status, a.Header)
		}
		// A browser that already has the file gets no second copy.
		if a, body = get(t, name, "If-None-Match", a.Header.Get("ETag"), "Accept-Encoding", "gzip"); f.path != game &&
			(a.StatusCode != 304 || body != "") {
			t.Errorf("%s again: %s", name, a.Status)
		}
	}
	if a, _ := get(t, "/game/README.md"); a.StatusCode != 404 {
		t.Errorf("a file that is not offered: %s", a.Status)
	}
}

func TestPage(t *testing.T) {
	a, body := get(t, "/")
	if Built() != (a.StatusCode == 200) || Built() != strings.Contains(body, "start.js") || !strings.Contains(body, "Triumph Online") {
		t.Errorf("built: %v, but %s: %.100s", Built(), a.Status, body)
	}
}

func TestGame(t *testing.T) {
	if !Built() {
		t.Skip("run scripts/web.sh first")
	}
	a, packed := get(t, "/triumph.wasm", "Accept-Encoding", "gzip, deflate")
	b, plain := get(t, "/triumph.wasm")
	if a.Header.Get("Content-Encoding") != "gzip" || b.Header.Get("Content-Encoding") != "" || !strings.HasPrefix(plain, "\x00asm") {
		t.Errorf("%v\n%v", a.Header, b.Header)
	}
	for _, h := range []http.Header{a.Header, b.Header} {
		if h.Get("Triumph-Size") != strconv.Itoa(len(plain)) {
			t.Errorf("%s bytes announced, %d sent", h.Get("Triumph-Size"), len(plain))
		}
	}
	if len(packed) > len(plain)/2 {
		t.Errorf("%d of %d bytes", len(packed), len(plain))
	}
	if a, _ = get(t, "/triumph.wasm", "Accept-Encoding", "gzip", "If-None-Match", a.Header.Get("ETag")); a.StatusCode != 304 {
		t.Errorf("again: %s", a.Status)
	}
}
