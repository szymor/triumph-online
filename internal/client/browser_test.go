package client

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/szymor/triumph-online/internal/server"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
	"github.com/szymor/triumph-online/internal/web"
)

// chromium is a real browser. The tests steer it with the Chrome DevTools Protocol.
type chromium struct {
	t    *testing.T
	conn *websocket.Conn
	last int
}

// tab is one page. Commands go to its session.
type tab struct {
	*chromium
	target, session string
}

// newChromium starts a browser, or skips the test. With TRIUMPH_BROWSER=1, there has to be one.
func newChromium(t *testing.T) *chromium {
	t.Helper()
	lack := func(why string) {
		if os.Getenv("TRIUMPH_BROWSER") != "" {
			t.Fatal(why)
		}
		t.Skip(why)
	}
	if !web.Built() {
		lack("run scripts/web.sh first")
	}
	path := ""
	for _, name := range []string{"chromium", "google-chrome", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			path = p
			break
		}
	}
	if path == "" {
		lack("there is no Chromium")
	}
	// A page of this computer has rights that a page of a server without encryption does not have. The other name
	// makes the browser treat it like the latter.
	home := t.TempDir()
	c := exec.Command(path, "--headless=new", "--remote-debugging-port=0", "--user-data-dir="+home, "--no-first-run",
		"--no-sandbox", "--mute-audio", "--window-size=960,640", "--host-resolver-rules=MAP game.test 127.0.0.1",
		"--use-angle=swiftshader", "--enable-unsafe-swiftshader", "--disable-dev-shm-usage", "about:blank")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	b := &chromium{t: t}
	t.Cleanup(func() {
		if b.conn != nil {
			b.last++
			_ = b.conn.Write(context.Background(), websocket.MessageText, fmt.Appendf(nil, `{"id": %d, "method": "Browser.close"}`, b.last))
		}
		done := make(chan struct{})
		go func() { _ = c.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = c.Process.Kill()
			<-done
		}
		if b.conn != nil {
			b.conn.CloseNow()
		}
		// Its other processes may still write for a moment.
		for range 20 {
			if os.RemoveAll(home) == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	for limit := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		data, _ := os.ReadFile(filepath.Join(home, "DevToolsActivePort"))
		if port, where, ok := strings.Cut(strings.TrimSpace(string(data)), "\n"); ok {
			conn, _, err := websocket.Dial(context.Background(), "ws://127.0.0.1:"+port+where, nil)
			if err != nil {
				t.Fatal(err)
			}
			conn.SetReadLimit(-1)
			b.conn = conn
			return b
		}
		if time.Now().After(limit) {
			t.Fatal("the browser does not start")
		}
	}
}

// call runs one command and returns its result. Events are not needed.
func (b *chromium) call(session, method string, params, result any) {
	b.t.Helper()
	b.last++
	command := map[string]any{"id": b.last, "method": method, "params": params}
	if session != "" {
		command["sessionId"] = session
	}
	data, err := json.Marshal(command)
	if err != nil {
		b.t.Fatal(err)
	}
	ctx, done := context.WithTimeout(context.Background(), 30*time.Second)
	defer done()
	if err := b.conn.Write(ctx, websocket.MessageText, data); err != nil {
		b.t.Fatalf("%s: %v", method, err)
	}
	for {
		_, data, err := b.conn.Read(ctx)
		if err != nil {
			b.t.Fatalf("%s: %v", method, err)
		}
		var answer struct {
			ID     int
			Result json.RawMessage
			Error  *struct{ Message string }
		}
		if err := json.Unmarshal(data, &answer); err != nil {
			b.t.Fatal(err)
		}
		if answer.ID != b.last {
			continue
		}
		if answer.Error != nil {
			b.t.Fatalf("%s: %s", method, answer.Error.Message)
		}
		if result != nil {
			if err := json.Unmarshal(answer.Result, result); err != nil {
				b.t.Fatal(err)
			}
		}
		return
	}
}

// open opens a page. The script runs before those of the page.
func (b *chromium) open(url, script string) *tab {
	b.t.Helper()
	p := &tab{chromium: b}
	var made struct{ TargetID, SessionID string }
	b.call("", "Target.createTarget", map[string]any{"url": "about:blank"}, &made)
	p.target = made.TargetID
	b.call("", "Target.attachToTarget", map[string]any{"targetId": p.target, "flatten": true}, &made)
	p.session = made.SessionID
	p.call(p.session, "Page.enable", nil, nil)
	if script != "" {
		p.call(p.session, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script}, nil)
	}
	p.call(p.session, "Page.navigate", map[string]any{"url": url}, nil)
	return p
}

// eval returns the value of an expression as text.
func (p *tab) eval(expression string) string {
	p.t.Helper()
	var r struct {
		Result           struct{ Value any }
		ExceptionDetails *struct {
			Exception struct{ Description string }
		}
	}
	p.call(p.session, "Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true,
		"awaitPromise": true, "userGesture": true}, &r)
	if r.ExceptionDetails != nil {
		p.t.Fatalf("%s: %s", expression, r.ExceptionDetails.Exception.Description)
	}
	return fmt.Sprint(r.Result.Value)
}

func (p *tab) wait(what, expression string) {
	p.t.Helper()
	for limit := time.Now().Add(time.Minute); p.eval(expression) != "true"; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(limit) {
			p.t.Fatalf("never happened: %s. The page says: %s", what, p.eval("document.body.innerText"))
		}
	}
}

func (p *tab) key(kind, code, key string, number int) {
	p.t.Helper()
	params := map[string]any{"type": kind, "code": code, "key": key, "windowsVirtualKeyCode": number}
	if kind == "keyDown" && len(key) == 1 {
		params["text"] = key
	}
	p.call(p.session, "Input.dispatchKeyEvent", params, nil)
}

var keyNumbers = map[string]int{"Enter": 13, "Escape": 27, "ArrowUp": 38, "ArrowDown": 40, "F5": 116, "F11": 122}

// tap presses and releases a key as fast as possible, and then lets the game see it.
func (p *tab) tap(keys ...string) {
	p.t.Helper()
	for _, k := range keys {
		p.key("keyDown", k, k, keyNumbers[k])
		p.key("keyUp", k, k, keyNumbers[k])
		p.eval("new Promise(r => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(() => r(true), 40))))")
	}
}

func (p *tab) letter(kind string, c rune) {
	p.t.Helper()
	s := string(c)
	p.key(kind, "Key"+strings.ToUpper(s), s, int(strings.ToUpper(s)[0]))
}

func (p *tab) write(text string) {
	p.t.Helper()
	for _, c := range text {
		p.letter("keyDown", c)
		p.letter("keyUp", c)
	}
}

func newBrowserServer(t *testing.T, change func(http.Handler) http.Handler) (page string, own string) {
	t.Helper()
	s, err := server.New(server.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(change(s))
	t.Cleanup(func() {
		s.Close()
		h.CloseClientConnections()
		h.Close()
	})
	return strings.Replace(h.URL, "127.0.0.1", "game.test", 1), strings.Replace(h.URL, "http", "ws", 1)
}

const running = "document.getElementById('cover')?.hidden === true" // also before there is a page

// TestBrowserPlaysWithDesktop opens the page of a server in a real browser and plays there with somebody who has the
// desktop version.
func TestBrowserPlaysWithDesktop(t *testing.T) {
	b := newChromium(t)
	page, address := newBrowserServer(t, func(h http.Handler) http.Handler { return h })
	began := time.Now()
	p := b.open(page, `window.sent = 0;
		const send = WebSocket.prototype.send;
		WebSocket.prototype.send = function(m) { if (typeof m !== 'string') window.sent++; return send.call(this, m); };`)
	p.wait("the game", running)
	t.Logf("the game was ready after %.1f s", time.Since(began).Seconds())
	if p.eval("isSecureContext") != "false" {
		t.Error("this test would not notice what a page without encryption lacks")
	}
	if p.eval("document.activeElement.tagName") != "CANVAS" {
		t.Error("the game does not get the keys")
	}

	p.wait("the sounds", fmt.Sprintf("triumph.unpacked === %d", len(soundNames())))

	ann := newTestGame(t, storage.Memory{})
	ann.settings.Muted, ann.settings.Name, ann.settings.Server = true, "Ann", address
	ann.settings.Difficulty = 1
	ann.applySettings()
	ann.title()
	ann.choose(t, "Online")
	together(t, "the lobby", func() bool { return ann.screen == lobbied }, ann)
	ann.choose(t, "Open a public room")
	together(t, "a room", func() bool { return ann.screen == roomed }, ann)

	// The page chooses its own server without being told.
	p.tap("Enter")                           // any key
	p.tap("ArrowDown", "ArrowDown", "Enter") // Online
	p.write("webby")
	p.tap("Enter")
	together(t, "the browser in the lobby", func() bool { return p.eval("sent === 0 && !triumph.busy") == "true" }, ann)
	shortcut := func() string {
		return p.eval(`(() => { const e = new KeyboardEvent('keydown', {key: 'F5', code: 'F5', bubbles: true, cancelable: true});
			return document.querySelector('canvas').dispatchEvent(e) })()`)
	}
	leaving := func() string { return p.eval("dispatchEvent(new Event('beforeunload', {cancelable: true}))") }
	if shortcut() != "true" || leaving() != "true" {
		t.Error("the page cannot be reloaded from the menu")
	}
	// The room is in the list once the answer of the server is there.
	seats := func() int { return len(ann.net.room.Seats) }
	next := time.Now().Add(time.Second)
	together(t, "the browser in the room", func() bool {
		if seats() < 2 && time.Now().After(next) {
			p.tap("ArrowUp", "ArrowUp", "Enter") // the last line is Back, and the one before it is Ann's room
			next = time.Now().Add(3 * time.Second)
		}
		return seats() == 2
	}, ann)
	if name := ann.net.room.Seats[1].Name; name != "webby" {
		t.Errorf("the browser's player is called %q", name)
	}
	together(t, "the room on the page", func() bool { return p.eval("triumph.busy") == "true" }, ann)
	if shortcut() != "false" || leaving() != "false" {
		t.Error("the page can be left without a question")
	}
	p.tap("Enter") // Ready is already chosen
	together(t, "the browser is ready", func() bool { return ann.net.room.Seats[1].Ready }, ann)

	ann.choose(t, "Start")
	together(t, "a game", func() bool { return ann.screen == playing && ann.game.Frame().Tick > sim.TicksPerSecond }, ann)
	place := func() (x float64, ok bool) {
		f := ann.game.Frame()
		for _, s := range f.Sprites {
			if s.ID == f.Players[1].Commander && s.ID != 0 {
				return s.X, true
			}
		}
		return 0, false
	}
	// walk holds a key and reports whether the commander moves for the others.
	walk := func(key rune, longest time.Duration) bool {
		var from float64
		known, moved := false, false
		p.letter("keyDown", key)
		limit := time.Now().Add(longest)
		together(t, "a walk", func() bool {
			if x, ok := place(); !ok {
				known = false // dead for now
			} else if !known {
				from, known = x, true
			} else {
				moved = math.Abs(x-from) > 25
			}
			return moved || time.Now().After(limit)
		}, ann)
		p.letter("keyUp", key)
		return moved
	}
	if !walk('d', 15*time.Second) {
		t.Error("the commander does not follow the keys of the browser")
	}

	// Full screen, and Esc out of it, of which the page hears nothing.
	p.tap("F11")
	p.wait("full screen", "document.fullscreenElement !== null")
	if !walk('a', 15*time.Second) {
		t.Error("the commander does not move in full screen")
	}
	p.eval("document.exitFullscreen().then(() => true)")
	p.wait("the end of full screen", "document.fullscreenElement === null")
	together(t, "a moment", func() func() bool {
		until := time.Now().Add(500 * time.Millisecond)
		return func() bool { return time.Now().After(until) }
	}(), ann)
	if walk('d', 3*time.Second) {
		t.Error("the menu does not open after full screen")
	}
	p.tap("Escape")
	if !walk('d', 15*time.Second) {
		t.Error("the game does not go on after the menu")
	}

	// Another tab in front of it. The game has to go on, or the server would give the player up.
	other := b.open("about:blank", "")
	b.call("", "Target.activateTarget", map[string]any{"targetId": other.target}, nil)
	if p.eval("document.hidden") != "true" {
		t.Fatal("the page is not hidden")
	}
	var before, after int
	fmt.Sscan(p.eval("sent"), &before)
	hidden := time.Now()
	together(t, "some seconds behind another tab", func() bool { return time.Since(hidden) > 6*time.Second }, ann)
	fmt.Sscan(p.eval("sent"), &after)
	rate := float64(after-before) / time.Since(hidden).Seconds()
	t.Logf("%.0f messages per second while hidden", rate)
	if rate < 15 {
		t.Errorf("only %.1f messages per second from a hidden page", rate)
	}
	b.call("", "Target.activateTarget", map[string]any{"targetId": p.target}, nil)
	p.wait("the page in front", "!document.hidden")
	// To the right, because the left edge of the level may be too near.
	if !walk('d', 15*time.Second) {
		t.Error("the game does not go on after the other tab")
	}
	if ann.net.room.Seats[1].Offline {
		t.Error("the server has lost the browser")
	}
	if s := p.eval(running); s != "true" {
		t.Errorf("the page says: %s", p.eval("document.body.innerText"))
	}
}

// TestBrowserTroubles checks that the page says what is wrong.
func TestBrowserTroubles(t *testing.T) {
	b := newChromium(t)
	game := func(f http.HandlerFunc) func(http.Handler) http.Handler {
		return func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/triumph.wasm" && f != nil {
					f(w, r)
				} else {
					h.ServeHTTP(w, r)
				}
			})
		}
	}
	for _, c := range []struct {
		name, want, script string
		game               http.HandlerFunc
	}{
		{"broken connection", "The download was interrupted", "", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Triumph-Size", "1000000")
			_, _ = w.Write([]byte("\x00asm\x01\x00\x00\x00"))
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}},
		{"error of the server", "The server could not send the game", "", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "full", http.StatusServiceUnavailable)
		}},
		{"damaged file", "The game could not start", "", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("this is no program"))
		}},
		{"no graphics", "The game cannot run here", "HTMLCanvasElement.prototype.getContext = () => null", nil},
		{"crash", "The game has stopped", "AudioContext.prototype.createScriptProcessor = () => { throw new Error('broken') }", nil},
	} {
		page, _ := newBrowserServer(t, game(c.game))
		p := b.open(page, c.script)
		p.wait(c.name, "document.getElementById('trouble')?.hidden === false")
		if got := p.eval("document.getElementById('what').innerText"); got != c.want {
			t.Errorf("%s: the page says %q, want %q", c.name, got, c.want)
		}
		if p.eval("document.activeElement.id") != "again" || p.eval("triumph.busy") != "false" {
			t.Errorf("%s: the way on is not ready", c.name)
		}
		b.call("", "Target.closeTarget", map[string]any{"targetId": p.target}, nil)
	}
}
