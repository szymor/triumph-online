package session

import (
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
)

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"example.org": "wss://example.org/play", "example.org:2099": "ws://example.org:2099/play",
		"ws://example.org": "ws://example.org:2099/play", "localhost": "ws://localhost:2099/play", "10.0.0.1": "ws://10.0.0.1:2099/play",
		"pc.local":    "ws://pc.local:2099/play",
		DefaultServer: "ws://" + DefaultServer + "/play", " 10.0.0.1:80 ": "ws://10.0.0.1:80/play",
		"wss://example.org/": "wss://example.org/play", "[::1]": "ws://[::1]:2099/play",
		"": "", "http://example.org": "", "ws://": "", "a b": "", "me:secret@example.org": "",
	} {
		got, err := Address(in)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("Address(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

func TestServerOfPage(t *testing.T) {
	for page, want := range map[string]string{
		"http://example.org:2099/": "example.org:2099", "http://example.org:2099": "example.org:2099",
		"http://example.org/": "example.org:80", "https://example.org/": "example.org",
		"https://example.org/war/index.html": "example.org/war", "https://example.org:8443/": "wss://example.org:8443",
		"https://10.0.0.1/": "wss://10.0.0.1", "http://localhost:2099/?a#b": "localhost:2099",
		"file:///home/me/index.html": DefaultServer, "": DefaultServer,
	} {
		if got := OfPage(page); got != want {
			t.Errorf("OfPage(%q) = %q, want %q", page, got, want)
		}
		if _, err := Address(OfPage(page)); err != nil {
			t.Errorf("OfPage(%q) is no address: %v", page, err)
		}
	}
}

var skirmish = sim.Config{Mode: sim.Extermination, Players: 2, Difficulty: 1, Cap: 50, Seed: 3}

// TestRemoteIsSmooth plays over a simulated network with 150 ms of delay. The player's own commander
// has to answer at once and must not jump, and the others have to move evenly.
func TestRemoteIsSmooth(t *testing.T) {
	overNetwork(t, skirmish, func(*sim.Frame) (sim.Input, bool) { return sim.Input{}, false })
}

// TestRemoteDrivesSmoothly is the same in a tank.
func TestRemoteDrivesSmoothly(t *testing.T) {
	driven := 0
	overNetwork(t, skirmish, func(f *sim.Frame) (sim.Input, bool) {
		p, me := &f.Players[0], f.Body(0)
		switch {
		case me == nil || p.Ride != 0:
			if p.Ride != 0 {
				driven++
			}
			return sim.Input{}, false
		case p.Reach != 0:
			return sim.Input{Buttons: sim.Command}, true
		}
		var in sim.Input
		for i := range f.Sprites {
			if s := &f.Sprites[i]; s.Kind == sim.Tank {
				if s.X > me.X+3 {
					in.Buttons |= sim.Right
				} else if s.X < me.X-3 {
					in.Buttons |= sim.Left
				}
				if s.Y > me.Y+3 {
					in.Buttons |= sim.Down
				} else if s.Y < me.Y-3 {
					in.Buttons |= sim.Up
				}
				break
			}
		}
		return in, in.Buttons != 0
	})
	if t.Logf("%d ticks in a tank", driven); driven < 5*sim.TicksPerSecond {
		t.Error("hardly drove")
	}
}

// TestSuitSticks wears armour, which has to be where the commander is on the screen, and look the same way.
func TestSuitSticks(t *testing.T) {
	cfg := skirmish
	cfg.Mode, cfg.Supplies = sim.Campaign, sim.Supplies{sim.StartingSuit: 1}
	worn, moved, turned := 0, 0, map[*level.Image]bool{}
	overNetwork(t, cfg, func(f *sim.Frame) (sim.Input, bool) {
		c, suit := f.Find(f.Players[0].Commander), f.Find(f.Players[0].Suit)
		if c == nil || suit == nil {
			return sim.Input{}, false
		}
		worn++
		turned[suit.Image] = true
		if c.X != c.PrevX || c.Y != c.PrevY {
			moved++
		}
		if suit.X != c.X || suit.Y != c.Y || suit.PrevX != c.PrevX || suit.PrevY != c.PrevY {
			t.Fatalf("the suit is at (%.1f, %.1f) and its commander at (%.1f, %.1f)", suit.X, suit.Y, c.X, c.Y)
		}
		return sim.Input{}, false
	})
	t.Logf("%d ticks in the suit, %d of them moving, %d pictures", worn, moved, len(turned))
	if moved < 2*sim.TicksPerSecond || len(turned) < 8 {
		t.Error("hardly tried")
	}
}

// overNetwork plays at random, unless the pilot has a better idea.
func overNetwork(t *testing.T, cfg sim.Config, pilot func(f *sim.Frame) (sim.Input, bool)) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	l, err := a.Load(assets.FS, "levels/1-desert-canyon.json")
	if err != nil {
		t.Fatal(err)
	}
	rules := sim.NewRules(a)
	w := sim.New(rules, l, cfg)
	bot := sim.NewBot(w, 1)
	r := rand.New(rand.NewPCG(1, 1))

	type packet struct {
		data []byte
		due  int
	}
	var up, down []packet
	push := func(q *[]packet, data []byte, now int) {
		due := now + 3 + r.IntN(2) // ticks: 60 to 80 ms
		if n := len(*q); n > 0 {
			due = max(due, (*q)[n-1].due)
		}
		*q = append(*q, packet{data, due})
	}
	pop := func(q *[]packet, now int) []byte {
		if len(*q) == 0 || (*q)[0].due > now {
			return nil
		}
		data := (*q)[0].data
		*q = (*q)[1:]
		return data
	}
	now := 0
	g := NewRemote(a, rules, l, 0, func(b []byte) { push(&up, b, now) })
	var e protocol.Encoder
	var waiting []sim.Input
	var last sim.Input
	used := uint32(0)

	var worst, sum float64
	steps, wrongImages, frames, jumps := 0, 0, 0, 0
	in := sim.Input{}
	for now = range 60 * sim.TicksPerSecond {
		for b := pop(&up, now); b != nil; b = pop(&up, now) {
			v, err := protocol.DecodeInputs(b)
			if err != nil {
				t.Fatal(err)
			}
			waiting = append(waiting, v.List...)
		}
		if len(waiting) > 0 {
			last, waiting = waiting[0], waiting[1:]
			used++
		}
		w.Step([]sim.Input{last, bot.Play()})
		if now%2 == 0 {
			u := protocol.Update{Own: w.Own(0), Ack: used}
			w.Frame(&u.Frame)
			push(&down, e.Encode(&u), now)
		}
		for b := pop(&down, now); b != nil; b = pop(&down, now) {
			before := g.off
			if err := g.Receive(b); err != nil {
				t.Fatal(err)
			}
			if g.alive {
				d := math.Hypot(g.off.x-before.x, g.off.y-before.y)
				worst, sum, frames = max(worst, d), sum+d, frames+1
			}
		}
		if !g.Ready() {
			continue
		}
		if r.IntN(25) == 0 {
			in = sim.Input{Buttons: sim.Buttons(r.IntN(32)), Aim: uint8(r.IntN(33))}
		}
		now := in
		if better, ok := pilot(g.Frame()); ok {
			now = better
		} else if g.Frame().Players[0].Ride != 0 {
			now.Buttons &^= sim.Command
		}
		g.Step(now)
		f := g.Frame()
		for i := range f.Sprites {
			s := &f.Sprites[i]
			if s.Kind != sim.Troop && s.Kind != sim.Commander {
				continue
			}
			steps++
			if math.Hypot(s.X-s.PrevX, s.Y-s.PrevY) > 9 {
				jumps++
			}
		}
		if own := f.Body(0); own != nil && g.alive && own.Image == nil {
			wrongImages++
		}
	}
	t.Logf("corrections: %.2f pixels on average, %.1f at most; %d jumps in %d steps; buffer %.1f ticks", sum/float64(frames),
		worst, jumps, steps, g.buffer)
	if frames < 100 || sum/float64(frames) > 1 {
		t.Errorf("the prediction is wrong by %.2f pixels in %d frames", sum/float64(frames), frames)
	}
	if jumps*500 > steps {
		t.Errorf("%d jumps in %d steps", jumps, steps)
	}
	if wrongImages > 0 {
		t.Errorf("%d frames without a picture of the commander", wrongImages)
	}
}

// TestSilentServer notices a connection that is dead although nobody has closed it.
func TestSilentServer(t *testing.T) {
	t.Parallel()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		time.Sleep(3 * silence)
	}))
	defer h.Close()
	c := Dial(strings.Replace(h.URL, "http", "ws", 1), "Ann", "")
	defer c.Close()
	began := time.Now()
	for c.Err() == nil && time.Since(began) < 2*silence {
		time.Sleep(10 * time.Millisecond)
	}
	if took := time.Since(began); c.Err() == nil || took < silence-time.Second || took > silence+time.Second {
		t.Errorf("noticed after %v: %v", took, c.Err())
	}
}

func TestChoices(t *testing.T) {
	for in, want := range map[string]string{
		"example.org":      "wss://example.org/play ws://example.org:2099/play",
		"example.org/war":  "wss://example.org/war/play ws://example.org:2099/war/play",
		"example.org:2099": "ws://example.org:2099/play", "wss://example.org": "wss://example.org/play",
		"ws://example.org": "ws://example.org:2099/play", "10.0.0.1": "ws://10.0.0.1:2099/play", "a b": "",
	} {
		got, _ := choices(in)
		if s := strings.Join(got, " "); s != want {
			t.Errorf("choices(%q) = %q, want %q", in, s, want)
		}
		for _, where := range got {
			// Coming back leads to exactly the same place.
			if again, err := choices(strings.TrimSuffix(where, protocol.Path)); err != nil || len(again) != 1 || again[0] != where {
				t.Errorf("back to %q: %q, %v", where, again, err)
			}
		}
	}
}

func TestSecondPlace(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ws, err := websocket.Accept(w, r, nil); err == nil {
			ws.CloseNow()
		}
	}))
	defer h.Close()
	open := strings.Replace(h.URL, "http", "ws", 1)
	// Nothing listens at the first place, or something without encryption.
	for _, first := range []string{"wss://127.0.0.1:1", strings.Replace(open, "ws", "wss", 1)} {
		ws, where, err := connect(t.Context(), []string{first, open})
		if err != nil || where != open {
			t.Fatalf("connected to %q: %v", where, err)
		}
		ws.CloseNow()
	}
	if _, _, err := connect(t.Context(), []string{"ws://127.0.0.1:1", "ws://127.0.0.1:1"}); err == nil {
		t.Error("connected to nothing")
	}
}
