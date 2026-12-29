package server

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
)

// start runs a server and returns its address.
func start(t *testing.T, cfg Config, speed int) (*Server, string) {
	t.Helper()
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.tick /= time.Duration(speed)
	h := httptest.NewServer(s)
	t.Cleanup(func() { s.Close(); h.Close() })
	return s, strings.Replace(h.URL, "http", "ws", 1)
}

// player is a client without a screen.
type player struct {
	t      *testing.T
	name   string
	conn   *session.Conn
	events []session.Event
	id     int
	token  string
	room   *protocol.Room
}

func connect(t *testing.T, address, name, token string) *player {
	t.Helper()
	p := &player{t: t, name: name, conn: session.Dial(address, name, token)}
	t.Cleanup(p.conn.Close)
	w := p.wait(protocol.Welcome)
	p.id, p.token = w.ID, w.Token
	return p
}

// next returns the next reply, or nil after a while without one.
func (p *player) next(patience time.Duration) *protocol.Reply {
	for limit := time.Now().Add(patience); time.Now().Before(limit); time.Sleep(time.Millisecond) {
		p.events = append(p.events, p.conn.Take()...)
		for len(p.events) > 0 {
			e := p.events[0]
			p.events = p.events[1:]
			if e.Reply != nil {
				if e.Reply.Type == protocol.InRoom {
					p.room = e.Reply.Room
				}
				return e.Reply
			}
		}
		if p.conn.Err() != nil {
			return nil
		}
	}
	return nil
}

// wait skips replies until one of a type arrives.
func (p *player) wait(kind string) *protocol.Reply {
	p.t.Helper()
	for {
		r := p.next(5 * time.Second)
		if r == nil {
			p.t.Fatalf("%s: no %q: %v", p.name, kind, p.conn.Err())
		}
		if r.Type == kind {
			return r
		}
		if r.Type == protocol.Refused {
			p.t.Fatalf("%s: refused while waiting for %q: %s", p.name, kind, r.Error)
		}
	}
}

func (p *player) until(what string, ok func(*protocol.Room) bool) {
	p.t.Helper()
	for p.room == nil || !ok(p.room) {
		if r := p.next(5 * time.Second); r == nil {
			p.t.Fatalf("%s never saw: %s", p.name, what)
		}
	}
}

func (p *player) refused(q protocol.Request, why string) {
	p.t.Helper()
	p.conn.Send(q)
	for {
		r := p.next(5 * time.Second)
		if r == nil {
			p.t.Fatalf("%s: %+v was not refused", p.name, q)
		}
		if r.Type == protocol.Refused {
			if !strings.Contains(r.Error, why) {
				p.t.Fatalf("%s: refused with %q, want %q", p.name, r.Error, why)
			}
			return
		}
	}
}

func versus() *protocol.Settings {
	return &protocol.Settings{Mode: sim.Versus, Level: 1, Difficulty: 3, Cap: 30}
}

func TestStatus(t *testing.T) {
	_, address := start(t, Defaults(), 1)
	connect(t, address, "Ann", "")
	res, err := http.Get(strings.Replace(address, "ws", "http", 1) + "/status")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got Status
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got != (Status{Protocol: protocol.Version, Players: 1}) {
		t.Errorf("status %+v", got)
	}
}

func TestRooms(t *testing.T) {
	t.Parallel()
	_, address := start(t, Defaults(), 1)
	ann, bob, cat := connect(t, address, "Ann", ""), connect(t, address, "Bob", ""), connect(t, address, "Bob", "")

	ann.conn.Send(protocol.Request{Type: protocol.Create, Private: true, Settings: versus()})
	ann.wait(protocol.InRoom)
	code := ann.room.Code
	cat.conn.Send(protocol.Request{Type: protocol.Create})
	cat.wait(protocol.InRoom)
	for r := bob.wait(protocol.Rooms); len(r.Rooms) != 1; r = bob.wait(protocol.Rooms) {
	}
	cat.conn.Send(protocol.Request{Type: protocol.Leave})
	cat.wait(protocol.Left)

	bob.refused(protocol.Request{Type: protocol.Join, Code: "XXXXX"}, "no room")
	bob.conn.Send(protocol.Request{Type: protocol.Join, Code: " " + strings.ToLower(code)})
	bob.wait(protocol.InRoom)
	cat.conn.Send(protocol.Request{Type: protocol.Join, Code: code})
	three := func(r *protocol.Room) bool { return len(r.Seats) == 3 }
	for _, p := range []*player{ann, bob, cat} {
		p.until("three players", three)
	}
	if s := ann.room.Seats; s[1].Name == s[2].Name || s[0].Team == s[1].Team || s[1].Team == s[2].Team || !s[0].Host {
		t.Errorf("seats %+v", s)
	}

	bob.refused(protocol.Request{Type: protocol.Begin}, "Only the host")
	bob.refused(protocol.Request{Type: protocol.Change, Settings: versus()}, "Only the host")
	bob.refused(protocol.Request{Type: protocol.Kick, Seat: 0}, "Only the host")
	bob.refused(protocol.Request{Type: protocol.SetTeam, Seat: 0, Team: 2}, "Only the host")
	ann.refused(protocol.Request{Type: protocol.SetTeam, Seat: 1, Team: 2}, "their own team")
	ann.refused(protocol.Request{Type: protocol.Begin}, "not ready")
	bad := *versus()
	bad.Level = 7
	ann.refused(protocol.Request{Type: protocol.Change, Settings: &bad}, "do not work")

	ann.conn.Send(protocol.Request{Type: protocol.AddBot})
	ann.until("a bot", func(r *protocol.Room) bool { return len(r.Seats) == 4 && r.Seats[3].Name == "Bot 1" })
	ann.refused(protocol.Request{Type: protocol.AddBot}, "full")
	connect(t, address, "Dan", "").refused(protocol.Request{Type: protocol.Join, Code: code}, "full")
	ann.conn.Send(protocol.Request{Type: protocol.Kick, Seat: 2})
	if r := cat.wait(protocol.Left); r.Error == "" {
		t.Error("no reason given")
	}
	ann.until("one less", three)
	ann.conn.Send(protocol.Request{Type: protocol.Kick, Seat: 2})
	ann.until("no bot", func(r *protocol.Room) bool { return len(r.Seats) == 2 })

	// Everybody in one team has nobody to fight.
	bob.conn.Send(protocol.Request{Type: protocol.SetTeam, Seat: 1, Team: ann.room.Seats[0].Team})
	bob.conn.Send(protocol.Request{Type: protocol.SetReady, Ready: true})
	ann.until("Bob is ready", func(r *protocol.Room) bool { return r.Seats[1].Ready })
	ann.refused(protocol.Request{Type: protocol.Begin}, "another team")

	// The room goes on without its host.
	ann.conn.Send(protocol.Request{Type: protocol.Leave})
	bob.until("Bob is the host", func(r *protocol.Room) bool { return len(r.Seats) == 1 && r.Seats[0].Host })
}

func TestChat(t *testing.T) {
	t.Parallel()
	_, address := start(t, Defaults(), 1)
	ann, bob, cat := connect(t, address, "Ann", ""), connect(t, address, "Bob", ""), connect(t, address, "Cat", "")
	ann.conn.Send(protocol.Request{Type: protocol.Say, Text: " hello\nthere\x07 "})
	for _, p := range []*player{ann, bob, cat} {
		if c := p.wait(protocol.Said).Chat; c.Text != "hello there" || c.From != "Ann" || c.ID != ann.id {
			t.Errorf("%s got %+v", p.name, c)
		}
	}
	ann.conn.Send(protocol.Request{Type: protocol.Create, Settings: versus()})
	ann.wait(protocol.InRoom)
	for _, p := range []*player{bob, cat} {
		p.conn.Send(protocol.Request{Type: protocol.Join, Code: ann.room.Code})
		p.wait(protocol.InRoom)
	}
	bob.conn.Send(protocol.Request{Type: protocol.SetTeam, Seat: 1, Team: 0})
	ann.until("Bob's team", func(r *protocol.Room) bool { return len(r.Seats) == 3 && r.Seats[1].Team == 0 })
	bob.conn.Send(protocol.Request{Type: protocol.Say, Text: "secret", Private: true})
	bob.conn.Send(protocol.Request{Type: protocol.Say, Text: "public"})
	hear := func(p *player) string {
		for {
			if c := p.wait(protocol.Said).Chat; c.ID != 0 {
				return c.Text
			}
		}
	}
	if s := hear(ann); s != "secret" {
		t.Errorf("Ann heard %q", s)
	}
	if s := hear(cat); s != "public" {
		t.Errorf("Cat heard %q", s)
	}
	for range 10 {
		cat.conn.Send(protocol.Request{Type: protocol.Say, Text: "spam"})
	}
	cat.refused(protocol.Request{Type: protocol.Say, Text: "spam"}, "too fast")
}

func TestLimits(t *testing.T) {
	cfg := Defaults()
	cfg.PerAddress, cfg.Rooms, cfg.Silence = 3, 1, 700*time.Millisecond
	s, address := start(t, cfg, 1)

	gone := func(what string, c *session.Conn) {
		t.Helper()
		for limit := time.Now().Add(5 * time.Second); c.Err() == nil; time.Sleep(time.Millisecond) {
			if time.Now().After(limit) {
				t.Fatalf("%s: still connected", what)
			}
		}
	}
	a := connect(t, address, "a", "")
	a.conn.SendInputs([]byte{1, 255, 255})
	gone("a broken input", a.conn)
	b := connect(t, address, "b", "")
	b.conn.Send(protocol.Request{Type: protocol.Say, Text: strings.Repeat("x", protocol.MaxRequest)})
	gone("a huge message", b.conn)
	c := connect(t, address, "c", "")
	for range 2000 {
		c.conn.Send(protocol.Request{Type: protocol.Ping})
	}
	gone("a flood", c.conn)
	d := connect(t, address, "d", "")
	gone("silence", d.conn)

	e, f := connect(t, address, "e", ""), connect(t, address, "f", "")
	e.conn.Send(protocol.Request{Type: protocol.Create})
	e.wait(protocol.InRoom)
	f.refused(protocol.Request{Type: protocol.Create}, "full")
	connect(t, address, "g", "")
	gone("a fourth player", session.Dial(address, "h", ""))

	// All of them fall silent. Nothing may be left of them, except for the seat that waits.
	time.Sleep(time.Second)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count != 0 || len(s.clients) != 0 || len(s.addresses) != 0 {
		t.Errorf("%d connections, %d clients, addresses %v", s.count, len(s.clients), s.addresses)
	}
}

func TestOldVersion(t *testing.T) {
	s := &Server{}
	c := &client{out: make(chan message, 1)}
	if s.hello(c, &protocol.Request{Version: 1}) || !strings.Contains(string((<-c.out).data), "newer version") {
		t.Error("an old client may stay")
	}
}

// TestAbandonedRoom checks that lost players get their seat back only for a while.
func TestAbandonedRoom(t *testing.T) {
	t.Parallel()
	cfg := Defaults()
	cfg.Grace = 1500 * time.Millisecond
	s, address := start(t, cfg, 1)
	ann, bob := connect(t, address, "Ann", ""), connect(t, address, "Bob", "")
	ann.conn.Send(protocol.Request{Type: protocol.Create})
	ann.wait(protocol.InRoom)
	bob.conn.Send(protocol.Request{Type: protocol.Join, Code: ann.room.Code})
	bob.wait(protocol.InRoom)
	ann.conn.Close()
	bob.until("Bob is the host", func(r *protocol.Room) bool { return r.Seats[0].Offline && r.Seats[1].Host })
	again := connect(t, address, "Ann", ann.token)
	if again.id != ann.id {
		t.Errorf("Ann is now %d instead of %d", again.id, ann.id)
	}
	bob.until("Ann is back", func(r *protocol.Room) bool { return !r.Seats[0].Offline && r.Seats[1].Host })
	again.conn.Close()
	bob.until("Ann is gone", func(r *protocol.Room) bool { return len(r.Seats) == 1 })
	if late := connect(t, address, "Ann", ann.token); late.id == ann.id {
		t.Error("Ann came back too late, but has the old seat")
	}
	bob.conn.Close()
	time.Sleep(3 * time.Second)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rooms) != 0 || len(s.seats) != 0 {
		t.Errorf("%d rooms and %d seats are left", len(s.rooms), len(s.seats))
	}
}

// slow forwards connections and delays everything in both directions.
func slow(t *testing.T, address string, delay time.Duration) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	type piece struct {
		data []byte
		due  time.Time
	}
	pipe := func(from, to net.Conn) {
		pieces := make(chan piece, 10000)
		go func() {
			defer to.Close()
			for p := range pieces {
				time.Sleep(time.Until(p.due))
				if _, err := to.Write(p.data); err != nil {
					break
				}
			}
			for range pieces {
			}
		}()
		defer close(pieces)
		for {
			b := make([]byte, 4096)
			n, err := from.Read(b)
			if n > 0 {
				// Some pieces take longer, as on a real network.
				jitter := time.Duration(rand.Int64N(int64(delay)/5 + 1))
				pieces <- piece{b[:n], time.Now().Add(delay + jitter)}
			}
			if err != nil {
				if err != io.EOF {
					from.Close()
				}
				return
			}
		}
	}
	go func() {
		for {
			a, err := ln.Accept()
			if err != nil {
				return
			}
			b, err := net.Dial("tcp", strings.TrimPrefix(address, "ws://"))
			if err != nil {
				a.Close()
				return
			}
			go pipe(a, b)
			go pipe(b, a)
		}
	}()
	return "ws://" + ln.Addr().String()
}

// pilot steers a commander with nothing but the frames: it walks to the nearest enemy and shoots.
type pilot struct {
	x, y  float64
	stuck int
}

func (p *pilot) input(g *session.Remote, tick int) sim.Input {
	f := g.Frame()
	me := f.Find(f.Players[g.Slot()].Commander)
	if me == nil {
		return sim.Input{}
	}
	best, dx, dy := math.Inf(1), 0.0, 0.0
	for i := range f.Sprites {
		s := &f.Sprites[i]
		enemy := false
		switch s.Kind {
		case sim.Krate, sim.Advanced, sim.Egg:
			enemy = true
		case sim.Troop, sim.Commander:
			enemy = f.Mode == sim.Versus && s.Team != me.Team
		}
		if d := math.Hypot(s.X-me.X, s.Y-me.Y); enemy && d < best {
			best, dx, dy = d, s.X-me.X, s.Y-me.Y
		}
	}
	if math.IsInf(best, 1) {
		return sim.Input{}
	}
	in := sim.Input{Aim: uint8(int(math.Round(math.Atan2(-dy, dx)*16/math.Pi))&31) + 1}
	if tick%4 != 0 {
		in.Buttons |= sim.Shoot
	}
	if math.Hypot(me.X-p.x, me.Y-p.y) < 0.5 {
		p.stuck++
	} else {
		p.stuck = max(0, p.stuck-2)
	}
	p.x, p.y = me.X, me.Y
	if best > 90 || p.stuck > 20 {
		way := [...]float64{dx, dy}
		if p.stuck > 20 { // go around whatever is there
			way = [...]float64{-dy, dx}
			if p.stuck > 60 {
				p.stuck = 0
			}
		}
		if way[0] > 20 {
			in.Buttons |= sim.Right
		} else if way[0] < -20 {
			in.Buttons |= sim.Left
		}
		if way[1] > 20 {
			in.Buttons |= sim.Down
		} else if way[1] < -20 {
			in.Buttons |= sim.Up
		}
	}
	return in
}

// match plays one game with four people and returns what they saw at the end.
func match(t *testing.T, address string, v protocol.Settings, speed int, reconnect bool) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		t.Fatal(err)
	}
	rules := sim.NewRules(a)
	maps := map[int]string{1: "levels/1-desert-canyon.json"}
	var players []*player
	for i := range 4 {
		p := connect(t, address, fmt.Sprintf("P%d", i), "")
		players = append(players, p)
		if i == 0 {
			p.conn.Send(protocol.Request{Type: protocol.Create, Private: true, Settings: &v})
		} else {
			p.conn.Send(protocol.Request{Type: protocol.Join, Code: players[0].room.Code})
			p.conn.Send(protocol.Request{Type: protocol.SetReady, Ready: true})
		}
		p.wait(protocol.InRoom)
	}
	players[0].until("everyone is ready", func(r *protocol.Room) bool {
		return len(r.Seats) == 4 && r.Seats[1].Ready && r.Seats[2].Ready && r.Seats[3].Ready
	})
	players[0].conn.Send(protocol.Request{Type: protocol.Begin})

	games := make([]*session.Remote, 4)
	pilots := make([]pilot, 4)
	finals := make([]*sim.Frame, 4)
	left, returned := false, false
	tick := time.NewTicker(time.Second / sim.TicksPerSecond / time.Duration(speed))
	defer tick.Stop()
	limit := time.Now().Add(16 * time.Minute / time.Duration(speed))
	for n := 0; ; n++ {
		<-tick.C
		done := true
		for i, p := range players {
			for _, e := range p.conn.Take() {
				switch {
				case e.Frame != nil && games[i] != nil:
					if err := games[i].Receive(e.Frame); err != nil {
						t.Fatal(err)
					}
				case e.Reply == nil:
				case e.Reply.Type == protocol.Started:
					s := e.Reply.Start
					l, err := a.Load(assets.FS, maps[s.Settings.Level])
					if err != nil {
						t.Fatal(err)
					}
					if s.Running {
						returned = true
					}
					games[i] = session.NewRemote(a, rules, l, s.Slot, p.conn.SendInputs)
					p.conn.Send(protocol.Request{Type: protocol.Loaded})
				case e.Reply.Type == protocol.Refused:
					t.Fatalf("%s: %s", p.name, e.Reply.Error)
				case e.Reply.Type == protocol.InRoom:
					p.room = e.Reply.Room
				}
			}
			if err := p.conn.Err(); err != nil {
				t.Fatalf("%s: %v", p.name, err)
			}
			g := games[i]
			if finals[i] != nil {
				continue
			}
			done = false
			if g == nil || !g.Ready() {
				continue
			}
			g.Step(pilots[i].input(g, n))
			if g.Frame().Over {
				finals[i] = g.Frame()
			}
		}
		if reconnect && !left && games[2] != nil && games[2].Ready() && games[2].Frame().Tick > 20*sim.TicksPerSecond {
			left = true
			players[2].conn.Close()
			games[2] = nil
			old := players[2]
			players[2] = &player{t: t, name: old.name, conn: session.Dial(address, old.name, old.token)}
			t.Cleanup(players[2].conn.Close)
		}
		if done {
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("the game never ended: tick %d", games[0].Frame().Tick)
		}
	}
	if reconnect && !returned {
		t.Error("nobody came back")
	}
	for i, f := range finals {
		if f.Phase != finals[0].Phase || f.Winner != finals[0].Winner || f.Score != finals[0].Score {
			t.Errorf("player %d saw %v, %d, %+v and player 0 %v, %d, %+v", i, f.Phase, f.Winner, f.Score,
				finals[0].Phase, finals[0].Winner, finals[0].Score)
		}
	}
	players[0].until("the room again", func(r *protocol.Room) bool { return !r.Playing })
	t.Logf("%v after %d seconds of game time: phase %d, winner %d, wave %d, %+v", v.Mode, finals[0].Tick/50,
		finals[0].Phase, finals[0].Winner, finals[0].Wave, finals[0].Score)
}

// TestMatches lets four people finish a game in each mode, over a slow network, while one of them
// loses the connection and comes back. The time runs faster than usual, and so does the network.
func TestMatches(t *testing.T) {
	t.Parallel()
	const speed = 12
	cfg := Defaults()
	cfg.PerAddress, cfg.Messages = 40, 60*speed
	_, address := start(t, cfg, speed)
	address = slow(t, address, 75*time.Millisecond/speed) // each way
	for _, mode := range []sim.Mode{sim.Campaign, sim.Extermination, sim.Survival, sim.Versus} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			t.Parallel()
			match(t, address, protocol.Settings{Mode: mode, Level: 1, Difficulty: 2, Cap: 30}, speed, true)
		})
	}
}

// TestCrashStaysInItsRoom breaks one game on purpose. The other one has to go on.
func TestCrashStaysInItsRoom(t *testing.T) {
	s, address := start(t, Defaults(), 1)
	var players []*player
	for _, name := range []string{"Ann", "Bob"} {
		p := connect(t, address, name, "")
		p.conn.Send(protocol.Request{Type: protocol.Create})
		p.wait(protocol.InRoom)
		p.conn.Send(protocol.Request{Type: protocol.Begin})
		p.wait(protocol.Started)
		p.conn.Send(protocol.Request{Type: protocol.Loaded})
		players = append(players, p)
	}
	ann, bob := players[0], players[1]
	s.mu.Lock()
	broken, whole := s.rooms[ann.room.Code].game, s.rooms[bob.room.Code].game
	s.mu.Unlock()
	broken.mu.Lock()
	broken.world = nil
	broken.mu.Unlock()
	if c := ann.wait(protocol.Said).Chat; !strings.Contains(c.Text, "mistake in the server") {
		t.Errorf("Ann was told %q", c.Text)
	}
	ann.until("the room again", func(r *protocol.Room) bool { return !r.Playing })
	tick := func() int {
		whole.mu.Lock()
		defer whole.mu.Unlock()
		return whole.world.Tick()
	}
	before := tick()
	time.Sleep(300 * time.Millisecond)
	if after := tick(); after < before+5 {
		t.Errorf("Bob's game went from tick %d to %d", before, after)
	}
	ann.conn.Send(protocol.Request{Type: protocol.Begin})
	ann.wait(protocol.Started)
}

func TestIdlePlayersAreSentAway(t *testing.T) {
	t.Parallel()
	s, address := start(t, Defaults(), 1)
	ann, bob := connect(t, address, "Ann", ""), connect(t, address, "Bob", "")
	ann.conn.Send(protocol.Request{Type: protocol.Create})
	ann.wait(protocol.InRoom)
	s.tidy(time.Now().Add(s.cfg.Idle + time.Second))
	if r := ann.wait(protocol.Left); !strings.Contains(r.Error, "too long") {
		t.Errorf("Ann was told %q", r.Error)
	}
	for bob.next(5*time.Second) != nil {
	}
	if bob.conn.Err() == nil {
		t.Error("Bob is still connected")
	}
}

// TestSupplies lets a host spend the merits of a campaign.
func TestSupplies(t *testing.T) {
	t.Parallel()
	s, address := start(t, Defaults(), 1)
	ann, bob := connect(t, address, "Ann", ""), connect(t, address, "Bob", "")
	ann.conn.Send(protocol.Request{Type: protocol.Create, Settings: &protocol.Settings{Mode: sim.Campaign, Level: 2, Difficulty: 1, Cap: 50}})
	ann.wait(protocol.InRoom)
	bob.conn.Send(protocol.Request{Type: protocol.Join, Code: ann.room.Code})
	bob.wait(protocol.InRoom)
	buy := func(k sim.Supply, back bool) protocol.Request {
		return protocol.Request{Type: protocol.Buy, Supply: int(k), Back: back}
	}
	ann.refused(buy(sim.ExtraSquad, false), "not possible") // there are no merits yet
	s.mu.Lock()
	r := s.rooms[ann.room.Code]
	r.campaign.Merits = 200
	s.mu.Unlock()

	bob.refused(buy(sim.ExtraSquad, false), "Only the host")
	ann.refused(protocol.Request{Type: protocol.Buy, Supply: -1}, "not for sale")
	ann.refused(protocol.Request{Type: protocol.Buy, Supply: 100}, "not for sale")
	ann.conn.Send(buy(sim.ReserveSquad, false))
	ann.conn.Send(buy(sim.StartingSuit, false))
	ann.conn.Send(buy(sim.ExtraTank, false))
	ann.conn.Send(buy(sim.ExtraTank, true))
	want := sim.Supplies{sim.ReserveSquad: 1, sim.StartingSuit: 1}
	for _, p := range []*player{ann, bob} {
		p.until("the tank going back", func(r *protocol.Room) bool { return r.Supplies == want && r.Merits == 110 })
	}

	bob.conn.Send(protocol.Request{Type: protocol.SetReady, Ready: true})
	ann.until("Bob is ready", func(r *protocol.Room) bool { return r.Seats[1].Ready })
	ann.conn.Send(protocol.Request{Type: protocol.Begin})
	ann.wait(protocol.Started)
	s.mu.Lock()
	var f sim.Frame
	r.game.mu.Lock()
	r.game.world.Frame(&f)
	r.game.mu.Unlock()
	s.mu.Unlock()
	if f.Teams[0].Reserves != 1 || f.Players[0].Suit == 0 || f.Players[1].Suit == 0 {
		t.Errorf("%d squads, suits %d and %d", f.Teams[0].Reserves, f.Players[0].Suit, f.Players[1].Suit)
	}
	ann.refused(buy(sim.GrenadePack, false), "Wait for the end")

	// The squad goes on to the next mission, but the suits do not.
	s.mu.Lock()
	f.Phase, f.Score = sim.Won, sim.Score{Kills: 10}
	r.debrief(&f)
	v := r.state().Room
	r.campaign.Failed = true
	left := r.campaign.Buy(sim.ExtraSquad, false) // the next try is paid first
	s.mu.Unlock()
	if v.Supplies != (sim.Supplies{sim.ReserveSquad: 1}) || v.Merits != 150 || !left {
		t.Errorf("after the mission: %+v, bought %v", v, left)
	}
}
