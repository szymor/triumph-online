package client

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/release"
	"github.com/szymor/triumph-online/internal/server"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

// together runs some clients until something is true. They play at the normal speed, because the server sends away clients
// that send too much.
func together(t *testing.T, what string, ok func() bool, games ...*Game) {
	t.Helper()
	for limit := time.Now().Add(20 * time.Second); !ok(); time.Sleep(time.Second / sim.TicksPerSecond) {
		for _, g := range games {
			g.updateTest()
			if g.net != nil {
				g.updateOnline()
			}
			if g.screen == playing && g.net.alive() {
				g.step(sim.Input{Buttons: sim.Shoot | sim.Right})
			}
			if g.err != nil {
				t.Fatal(g.err)
			}
		}
		if time.Now().After(limit) {
			for i, g := range games {
				t.Logf("client %d: screen %d, %+v", i, g.screen, g.net)
			}
			t.Fatalf("never happened: %s", what)
		}
	}
}

func TestOnline(t *testing.T) {
	s, err := server.New(server.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s)
	defer h.Close()
	defer s.Close()
	client := func(name string) *Game {
		g := newTestGame(t, storage.Memory{})
		g.settings.Muted, g.settings.Name = true, name
		g.settings.Server = strings.Replace(h.URL, "http", "ws", 1)
		g.applySettings()
		g.options(g.title)
		g.choose(t, "Test the connection")
		together(t, "an answer to the test", func() bool { return strings.HasPrefix(g.tested, "works") }, g)
		g.title()
		g.choose(t, "Online")
		together(t, "the lobby", func() bool { return g.screen == lobbied }, g)
		return g
	}
	ann, bob := client("Ann"), client("Bob")
	both := []*Game{ann, bob}
	ann.choose(t, "Open a public room")
	together(t, "a room in the list", func() bool { return ann.screen == roomed && len(bob.net.rooms) == 1 }, both...)
	bob.choose(t, "Ann: Extermination")
	together(t, "Bob in the room", func() bool { return bob.screen == roomed && len(ann.net.room.Seats) == 2 }, both...)

	set := func(label, want string) {
		t.Helper()
		value := func() string {
			for _, i := range ann.menu.items {
				if i.label == label {
					return i.value()
				}
			}
			return ""
		}
		for range 10 {
			before := value()
			if before == want {
				return
			}
			for _, i := range ann.menu.items {
				if i.label == label {
					i.change(1)
				}
			}
			together(t, label, func() bool { return value() != before }, both...)
		}
		t.Fatalf("%s never became %s", label, want)
	}
	set("Mode", "Campaign")
	set("Mission", "2: Desert Rocks")
	set("Mode", "Army vs Army")
	set("Bob", "not ready, Red")
	for _, i := range bob.menu.items {
		if i.label == "Mode" && i.change != nil {
			t.Error("Bob may change the settings")
		}
		if i.label == "Ready" {
			i.change(1)
		}
	}
	together(t, "Bob is ready", func() bool { return ann.net.room.Seats[1].Ready }, both...)

	// Chat, and muting.
	bob.say("hi")
	together(t, "a message", func() bool { return len(ann.chat.lines) > 0 && ann.chat.lines[len(ann.chat.lines)-1].text == "hi" }, both...)
	ann.say("/mute bob")
	bob.say("hello?")
	together(t, "Bob's own message", func() bool { return bob.chat.lines[len(bob.chat.lines)-1].text == "hello?" }, both...)
	together(t, "a moment", func() bool { return ann.net.conn.Delay() > 0 }, both...)
	if l := bob.chat.lines[len(bob.chat.lines)-1]; l.slot != 1 || bob.colourOf(1) == bob.colourOf(0) {
		t.Errorf("Bob's message has the colour of player %d", l.slot)
	}
	if n := len(ann.heard()); n >= len(ann.chat.lines) {
		t.Errorf("all %d messages are shown, also the ones of a muted player", n)
	}
	for _, l := range ann.chat.lines {
		if l.text == "hello?" {
			t.Error("a muted player was heard")
		}
	}

	ann.choose(t, "Start")
	seconds := func(g *Game, n int) bool { return g.screen == playing && g.game.Frame().Tick > n*sim.TicksPerSecond }
	together(t, "a game", func() bool { return seconds(ann, 2) && seconds(bob, 2) }, both...)
	if ann.game.Slot() != 0 || bob.game.Slot() != 1 || len(bob.net.names) != 2 {
		t.Errorf("slots %d and %d, names %v", ann.game.Slot(), bob.game.Slot(), bob.net.names)
	}

	// While nothing arrives, the player gets to know it.
	if bob.quiet() {
		t.Error("a good connection looks bad")
	}
	for range 2 * sim.TicksPerSecond {
		bob.game.Step(sim.Input{})
	}
	if !bob.quiet() {
		t.Error("nobody has told Bob about the silence")
	}
	together(t, "Bob hears the server", func() bool { return !bob.quiet() }, both...)

	// The menu does not stop the game, and a broken connection comes back.
	ann.pause()
	bob.net.tried = time.Now() // so that he stays away long enough to be seen offline
	bob.net.conn.Close()
	old := bob.net.game
	together(t, "Bob is offline", func() bool { return !bob.net.alive() && ann.net.room.Seats[1].Offline }, both...)
	together(t, "Bob is back", func() bool { return bob.net.game != old && bob.screen == playing && bob.net.alive() }, both...)
	now := bob.game.Frame().Tick / sim.TicksPerSecond
	together(t, "more of the game", func() bool { return seconds(bob, now+2) && ann.game.Frame().Tick > 0 }, both...)
	if ann.screen != paused {
		t.Errorf("Ann's menu has closed: screen %d", ann.screen)
	}

	ann.choose(t, "Leave the game")
	together(t, "Bob is the host", func() bool { return ann.screen == lobbied && bob.net.room.Seats[1].Host }, both...)
	bob.leaveRoom()
	together(t, "no rooms", func() bool { return bob.screen == lobbied && len(ann.net.rooms) == 0 }, both...)

	// A server that goes away does not take the client with it.
	s.Close()
	together(t, "no connection", func() bool { return ann.net == nil && ann.screen == waited }, ann)
}

func TestBrokenServerAnswers(t *testing.T) {
	g := newTestGame(t, storage.Memory{})
	g.settings.Muted = true
	g.applySettings()
	g.net = &online{conn: session.Dial("127.0.0.1:1", "x", ""), welcome: true}
	for _, r := range []protocol.Reply{
		{Type: "news"}, {Type: protocol.InRoom}, {Type: protocol.InRoom, Room: &protocol.Room{}}, {Type: protocol.Started},
		{Type: protocol.Started, Start: &protocol.Start{Slot: 9}}, {Type: protocol.Said}, {Type: protocol.Rooms},
		{Type: protocol.Left},
		{Type: protocol.Rooms, Rooms: []protocol.RoomInfo{{Settings: protocol.Settings{Level: 77, Mode: 9}}}},
	} {
		g.hear(&r)
	}
	for _, i := range g.menu.items {
		if i.value != nil {
			i.value()
		}
	}
	// Only a newer version is worth a notice.
	version, date := release.Version, release.Date
	release.Version, release.Date = "684605f", 1000
	defer func() { release.Version, release.Date = version, date }()
	for out, date := range map[string]int64{"684605f": 1000, "0fbd7db": 999, "buy it!": 2000, "4bcd272": 1001} {
		want := ""
		if out == "4bcd272" {
			want = out
		}
		g.net.newer = ""
		if g.hear(&protocol.Reply{Type: protocol.Welcome, ID: 1, Release: out, Released: date}); g.net.newer != want {
			t.Errorf("a server with version %q: %q is out", out, g.net.newer)
		}
	}
	room := protocol.Room{Settings: protocol.Settings{Level: 99, Difficulty: 40}, Seats: []protocol.Seat{{ID: 3, Team: 12}}}
	g.hear(&protocol.Reply{Type: protocol.InRoom, Room: &room})
	if g.net.room != nil {
		t.Error("accepted a room with impossible settings")
	}

	// A server that was restarted does not know the room any more, even if it gives out the same ID again.
	g.net.id, g.net.token, g.net.room, g.screen = 1, "old", &protocol.Room{}, playing
	g.hear(&protocol.Reply{Type: protocol.Welcome, ID: 1, Token: "new"})
	if g.net.room != nil || g.screen != lobbied || g.net.notice == "" {
		t.Errorf("still waits for a game that is gone: screen %d, %q", g.screen, g.net.notice)
	}
	g.disconnect()
}
