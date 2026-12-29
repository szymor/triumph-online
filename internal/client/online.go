package client

import (
	"cmp"
	"errors"
	"fmt"
	"image/color"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/release"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
)

const (
	retryEvery = 2 * time.Second
	retryFor   = time.Minute // as long as the server keeps the seat
	roomsShown = 7
)

const onlineHelp = `Choose Online in the title menu. A server holds rooms for up to four players. Join a public room from the list, or a private one with its code. You can also open your own room and send its code to your friends.

The host chooses the mode, the level and the bots, and starts the game when everyone is ready. You can play the campaign together too, and its merits belong to the room.

T opens the chat in the lobby and in a room, and Enter does during a game. In Army vs Army, Tab switches between everyone and your own team. To hide what somebody writes, choose them in the room, or write /mute and their name. /unmute shows it again.

If your connection is bad, the game says so and catches up as soon as it can. If it breaks, a bot leads your troops while the game tries to reconnect for up to a minute.

You can change the server and your name in the options. Anyone can run a server.`

// online is what the client knows about its server.
type online struct {
	server  string // where the player comes back to
	conn    *session.Conn
	id      int
	token   string
	welcome bool // the server has answered
	rooms   []protocol.RoomInfo
	page    int // of the rooms
	room    *protocol.Room
	names   []string // of the players in the game
	game    *session.Remote
	back    bool      // the server has just taken the player back
	lost    time.Time // when the connection broke, or zero
	tried   time.Time
	newer   string // a version that is out, or ""
	notice  string // an error to show
	noticed time.Time
}

func (n *online) alive() bool { return n.lost.IsZero() }

func (n *online) tell(s string) { n.notice, n.noticed = s, time.Now() }

// prompt asks for a line of text.
type prompt struct {
	textBox
	title, hint string
	done        func(string)
	back        func()
}

func (p *prompt) update(g *Game) {
	p.textBox.update()
	switch {
	case escaped():
		g.sound.play("joint4")
		p.back()
	case entered():
		if s := strings.TrimSpace(p.text); s != "" {
			g.sound.play("menu")
			p.done(s)
		}
	}
}

func (g *Game) ask(title, hint, text string, most int, back func(), done func(string)) {
	g.prompt = prompt{textBox: textBox{text, most}, title: title, hint: hint, done: done, back: back}
	g.screen = prompted
}

func (g *Game) askName(then func()) { g.askNameOr(then, then) }

func (g *Game) askNameOr(back, then func()) {
	g.ask("YOUR NAME", "Other players see this name.", g.settings.Name, protocol.MaxName, back, func(s string) {
		if s = protocol.Clean(s, protocol.MaxName); s != "" {
			g.settings.Name = s
			g.store.save("settings", g.settings)
			then()
		}
	})
}

func (g *Game) askServer(then func()) {
	g.ask("SERVER", "For example: "+session.DefaultServer+" or 192.168.1.5:2099", g.settings.Server, 100, then,
		func(s string) {
			if _, err := session.Address(s); err != nil {
				g.prompt.hint = "This is not a server address."
				return
			}
			g.settings.Server, g.tested = s, ""
			g.store.save("settings", g.settings)
			then()
		})
}

// The connection test in the options.

func (g *Game) testServer() {
	g.stopTest()
	g.tested = "…"
	g.test = session.Dial(g.settings.Server, "", "")
}

func (g *Game) stopTest() {
	if g.test != nil {
		g.test.Close()
	}
	g.test, g.tested = nil, ""
}

func (g *Game) updateTest() {
	if g.test == nil {
		return
	}
	for _, e := range g.test.Take() {
		if e.Reply == nil || g.tested != "…" {
			continue
		}
		switch e.Reply.Type {
		case protocol.Welcome:
			g.tested = fmt.Sprintf("works, %d ms", g.test.Delay().Milliseconds())
		case protocol.Refused:
			g.tested = "wrong version"
		}
	}
	if g.tested == "…" && g.test.Err() != nil {
		g.tested = "no answer"
	}
	if g.tested != "…" {
		g.test.Close()
		g.test = nil
	}
}

// The connection.

func (g *Game) online() {
	if g.settings.Name == "" {
		g.askNameOr(g.title, g.online)
		return
	}
	g.net = &online{conn: session.Dial(g.settings.Server, g.settings.Name, "")}
	g.chat = newChat()
	g.muted = map[int]bool{}
	g.screen = waited
}

func (g *Game) disconnect() {
	if g.net != nil {
		g.net.conn.Close()
		g.net = nil
	}
}

func (g *Game) send(q protocol.Request) { g.net.conn.Send(q) }

// updateOnline takes what the server has sent, whatever is on the screen.
func (g *Game) updateOnline() {
	n := g.net
	for _, e := range n.conn.Take() {
		if e.Frame != nil {
			if n.game == nil {
				continue // of a game that the player has left
			}
			if err := n.game.Receive(e.Frame); err != nil {
				n.conn.Close() // a new connection starts with a complete frame
				break
			}
			if g.game != session.Game(n.game) {
				g.enter(n.game)
			}
			continue
		}
		g.hear(e.Reply)
		if g.net != n || g.err != nil {
			return
		}
	}
	if err := n.conn.Err(); err != nil {
		g.reconnect(err)
		return
	}
	// The game goes on behind the menu and the options.
	if n.alive() && g.screen != playing && n.game != nil && g.game == session.Game(n.game) && g.screen != reported {
		g.step(sim.Input{})
	}
}

func (g *Game) reconnect(err error) {
	n := g.net
	now := time.Now()
	if n.lost.IsZero() {
		n.lost = now
	}
	if n.room == nil || now.Sub(n.lost) > retryFor {
		g.disconnect()
		g.trouble(err)
		return
	}
	if now.Sub(n.tried) > retryEvery {
		n.tried = now
		if s := n.conn.Server(); s != "" {
			n.server = s
		}
		n.conn = session.Dial(cmp.Or(n.server, g.settings.Server), g.settings.Name, n.token)
	}
}

// quiet reports whether the battle stands still because nothing arrives.
func (g *Game) quiet() bool {
	n := g.net
	return n != nil && n.game != nil && g.game == session.Game(n.game) && n.game.Quiet()
}

// trouble says why there is no connection.
func (g *Game) trouble(err error) {
	why := "The connection to the server was lost."
	if strings.HasPrefix(err.Error(), "no answer") {
		why = "The server does not answer. It may be down or full, or the address may be wrong."
	} else if errors.Is(err, errRefused) {
		why = strings.TrimPrefix(err.Error(), errRefused.Error()+": ")
	}
	g.sound.playMusic("ncar-mix", true)
	g.screen = waited
	g.prompt = prompt{title: "NO CONNECTION", hint: why + "\n\nServer: " + g.settings.Server}
}

var errRefused = errors.New("refused")

// hear deals with one reply of the server.
func (g *Game) hear(r *protocol.Reply) {
	n := g.net
	switch r.Type {
	case protocol.Welcome:
		if release.Newer(r.Release, r.Released) {
			n.newer = r.Release
		}
		same := r.Token == n.token // a server that was restarted begins again with the same IDs
		n.id, n.token, n.welcome, n.lost = r.ID, r.Token, true, time.Time{}
		if !same {
			missed := n.room != nil
			g.lobby()
			if missed {
				n.tell("The connection was lost, and your place is gone.")
			}
		} else {
			n.back = true
		}
	case protocol.Refused:
		if !n.welcome {
			g.disconnect()
			why := r.Error
			if release.Newer(r.Release, r.Released) {
				why += " " + howToUpdate(r.Release)
			}
			g.trouble(fmt.Errorf("%w: %s", errRefused, why))
			return
		}
		n.tell(r.Error)
		g.sound.play("joint4")
	case protocol.Rooms:
		n.rooms = r.Rooms
		if g.screen == lobbied && n.room == nil {
			g.lobbyMenu()
		}
	case protocol.InRoom:
		if r.Room == nil || !valid(r.Room) {
			return
		}
		first := n.room == nil
		n.room = r.Room
		switch {
		case first:
			g.enterRoom()
		case g.screen == roomed:
			g.roomMenu()
		}
		over := !n.room.Playing && n.game != nil && (n.back || !n.game.Ready())
		n.back = false
		if over {
			// The end of the game came while this player was away or still loading.
			n.tell("The game has ended without you.")
			n.game = nil
			g.enterRoom()
		}
	case protocol.Left:
		if n.room != nil {
			g.lobby()
		}
		if r.Error != "" {
			n.tell(r.Error)
		}
	case protocol.Started:
		if s := r.Start; s != nil && s.Settings.Valid() && s.Slot >= 0 && s.Slot < sim.MaxPlayers {
			g.join(s)
		}
	case protocol.Said:
		if c := r.Chat; c != nil && !g.muted[c.ID] {
			g.chat.add(chatLine{id: c.ID, slot: g.slotOf(c.ID), from: c.From, text: c.Text, team: c.Team})
			if g.screen != playing {
				g.sound.play("menu1")
			}
		}
	}
}

// join loads the level of a game that has begun, and tells the server when that is done.
func (g *Game) join(s *protocol.Start) {
	n := g.net
	if err := g.loadMission(s.Settings.Level); err != nil {
		g.fail(err)
		return
	}
	n.names, g.reading, g.shopping = s.Names, false, false
	if s.Settings.Mode == sim.Campaign {
		var err error
		if g.orders, err = g.briefing(s.Settings.Level); err != nil {
			g.fail(err)
			return
		}
	}
	n.game = session.NewRemote(g.assets, g.rules, g.level, s.Slot, n.conn.SendInputs)
	g.send(protocol.Request{Type: protocol.Loaded})
	g.prompt = prompt{title: "GET READY", hint: "Waiting for the other players…"}
	g.screen = waited
}

// debrief shows the results of an online game.
func (g *Game) debrief() {
	g.reading = false
	g.net.game = nil
	g.screen = reported
	g.sound.playMusic("thewait-3", true)
	g.menu = menu{top: reportMenu, left: pageLeft, width: mainWidth, items: []item{{label: "Back to the room", act: g.enterRoom},
		{label: "Leave the room", act: g.leaveRoom}}}
}

func (g *Game) leaveRoom() {
	g.send(protocol.Request{Type: protocol.Leave})
	g.lobby()
}

// The lobby.

func (g *Game) lobby() {
	n := g.net
	n.room, n.game = nil, nil
	n.lost = time.Time{}
	g.chat, g.reading, g.shopping = newChat(), false, false
	g.screen = lobbied
	g.menu = menu{}
	g.sound.playMusic("ncar-mix", true)
	g.lobbyMenu()
}

func (g *Game) lobbyMenu() {
	n := g.net
	create := func(private bool) func() {
		return func() {
			g.sound.play("joint3")
			g.send(protocol.Request{Type: protocol.Create, Private: private})
		}
	}
	items := []item{
		{label: "Open a public room", act: create(false)},
		{label: "Open a private room", act: create(true)},
		{label: "Join with a code", act: func() {
			back := func() {
				if g.net == nil {
					g.title()
				} else if g.net.room == nil {
					g.lobby()
				} else {
					g.enterRoom()
				}
			}
			g.ask("ROOM CODE", "The code is on the screen of the players in the room.", "", protocol.CodeLength, back,
				func(s string) {
					back()
					if g.net != nil && g.net.room == nil {
						g.send(protocol.Request{Type: protocol.Join, Code: s})
					}
				})
		}},
	}
	pages := max(1, (len(n.rooms)+roomsShown-1)/roomsShown)
	n.page = min(n.page, pages-1)
	for _, r := range n.rooms[n.page*roomsShown : min(len(n.rooms), (n.page+1)*roomsShown)] {
		state := fmt.Sprintf("%d of %d", r.Players, sim.MaxPlayers)
		if r.Playing {
			state = "playing"
		}
		items = append(items, item{label: fmt.Sprintf("%s: %s", r.Host, modeNames[r.Settings.Mode]),
			value: func() string { return state + ", " + g.levelName(r.Settings.Level) },
			act:   func() { g.send(protocol.Request{Type: protocol.Join, Code: r.Code}) }})
	}
	if pages > 1 {
		items = append(items, item{label: "More rooms", value: func() string { return fmt.Sprintf("%d of %d", n.page+1, pages) },
			change: func(by int) {
				n.page = (n.page + by + pages) % pages
				g.lobbyMenu()
			}})
	}
	items = append(items, item{label: "Back", act: func() { g.back() }})
	g.back = func() {
		g.sound.play("joint4")
		g.disconnect()
		g.title()
	}
	g.setItems(items)
}

// setItems replaces the lines of a menu and keeps the chosen one, as others may change it at any time.
func (g *Game) setItems(items []item) {
	chosen := 0
	if g.menu.chosen < len(g.menu.items) {
		chosen = g.menu.chosen
		for i := range items {
			if items[i].label == g.menu.items[chosen].label {
				chosen = i
				break
			}
		}
	}
	g.menu.items, g.menu.top, g.menu.left, g.menu.width, g.menu.dense = items, pageTop, pageLeft, mainWidth, true
	g.menu.tall, g.menu.apart = 0, 0
	g.menu.chosen = min(chosen, len(items)-1)
}

func (g *Game) levelName(number int) string {
	if g.levelNames[number] == "" {
		if l, err := g.assets.LoadNumber(assets.FS, number); err == nil {
			g.levelNames[number] = l.Name
		}
	}
	return g.levelNames[number]
}

// updateRooms runs the lobby and the rooms: their menu and the chat.
func (g *Game) updateRooms() {
	switch {
	case g.reading:
		g.reading = !anyKey()
	case g.chat.open:
		g.say(g.chat.update())
	case inpututil.IsKeyJustPressed(ebiten.KeyT):
		g.chat.open = true
	case escaped():
		g.back()
	default:
		g.menu.update()
	}
}

// say sends a chat message, or shows it if nobody else is there.
func (g *Game) say(s string) {
	command, name, _ := strings.Cut(s, " ")
	switch {
	case s == "":
	case g.net == nil:
		g.chat.add(chatLine{from: "You", text: s})
	case command == "/mute" || command == "/unmute":
		for _, l := range g.chat.lines {
			if l.id != 0 && l.id != g.net.id && strings.EqualFold(l.from, name) {
				g.mute(l.id, l.from, command == "/mute")
				return
			}
		}
		if g.net.room != nil {
			for _, t := range g.net.room.Seats {
				if t.ID != 0 && t.ID != g.net.id && strings.EqualFold(t.Name, name) {
					g.mute(t.ID, t.Name, command == "/mute")
					return
				}
			}
		}
		if command == "/unmute" && len(g.muted) > 0 {
			g.muted = map[int]bool{}
			g.chat.add(chatLine{text: "Nobody is muted any more."})
			return
		}
		g.chat.add(chatLine{text: "There is nobody called " + name + "."})
	default:
		g.send(protocol.Request{Type: protocol.Say, Text: s, Private: g.chat.team && g.teamChat()})
	}
}

func (g *Game) mute(id int, name string, on bool) {
	if on {
		g.muted[id] = true
		g.chat.add(chatLine{text: name + " is muted."})
	} else {
		delete(g.muted, id)
		g.chat.add(chatLine{text: name + " is not muted any more."})
	}
}

// colours tell the players of an online game apart. In Army vs Army, everyone has the colour of the team instead.
var colours = [sim.MaxPlayers]color.RGBA{{130, 205, 255, 255}, {255, 175, 70, 255}, {255, 145, 205, 255}, {170, 240, 110, 255}}

// slotOf returns the place of a player in the room, which is also the place in its games, or -1.
func (g *Game) slotOf(id int) int {
	if g.net.room == nil || id == 0 {
		return -1
	}
	return slices.IndexFunc(g.net.room.Seats, func(t protocol.Seat) bool { return t.ID == id })
}

func (g *Game) colourOf(slot int) color.RGBA {
	if g.net == nil || slot < 0 || slot >= len(colours) {
		return yellow
	}
	if !g.teamChat() {
		return colours[slot]
	}
	if seats := g.net.room.Seats; slot < len(seats) && seats[slot].Team >= 0 && seats[slot].Team < len(teams) {
		return teams[seats[slot].Team].colour
	}
	return yellow
}

// teamChat reports whether there are teams to write to.
func (g *Game) teamChat() bool {
	return g.net != nil && g.net.room != nil && g.net.room.Settings.Mode == sim.Versus
}

func (g *Game) drawLobby(dst *ebiten.Image) {
	g.frame(dst, strings.ToUpper(g.settings.Server), "ONLINE", orbit)
	g.drawMenu(dst, &g.menu)
	if len(g.net.rooms) == 0 {
		pen(dst, "There are no public rooms yet.", g.text.body, pageLeft+18, float64(g.menu.bottom()+16), text.AlignStart, grey)
	}
	g.drawChatBox(dst, pageTop, pageBottom-pageTop)
	g.drawFoot(dst, "Up, Down: choose     Enter: go     T: chat     Esc: back")
}

func (g *Game) drawFoot(dst *ebiten.Image, keys string) {
	if n := g.net; n.notice != "" && time.Since(n.noticed) < 6*time.Second {
		pen(dst, fit(n.notice, g.text.body, mainWidth), g.text.body, pageLeft, pageBottom-26, text.AlignStart, yellow)
	} else if n.newer != "" {
		pen(dst, howToUpdate(n.newer), g.text.body, pageLeft, pageBottom-26, text.AlignStart, yellow)
	}
	if g.chat.open {
		keys = "Enter: send     Esc: cancel"
	}
	g.foot(dst, keys)
	g.drawTrouble(dst)
}

// drawTrouble says that the connection is bad or broken.
func (g *Game) drawTrouble(dst *ebiten.Image) {
	if g.net == nil {
		return
	}
	if g.net.alive() {
		if g.quiet() {
			vector.FillRect(dst, 0, 330, ScreenWidth, 60, shade, false)
			write(dst, "Bad connection. Waiting for the server…", g.text.normal, ScreenWidth/2, 350, text.AlignCenter, yellow)
		}
		return
	}
	vector.FillRect(dst, 0, 330, ScreenWidth, 90, shade, false)
	left := max(0, retryFor-time.Since(g.net.lost)).Seconds()
	write(dst, fmt.Sprintf("Connection lost. Trying again for %.0f seconds…", math.Ceil(left)), g.text.menu, ScreenWidth/2, 355,
		text.AlignCenter, yellow)
}

// drawWait shows the prompt's title and hint, which are what the game waits for or what went wrong.
func (g *Game) drawWait(dst *ebiten.Image) {
	title, hint := g.prompt.title, g.prompt.hint
	if g.net != nil && !g.net.welcome {
		title, hint = "ONLINE", "Connecting to "+g.settings.Server+"…"
	}
	g.frame(dst, "TRIUMPH ONLINE", title, orbit)
	g.paragraph(dst, hint, g.text.normal, pageLeft, pageTop+10, 900)
	g.foot(dst, "Esc: back to the title")
	g.drawTrouble(dst)
}

func (g *Game) drawPrompt(dst *ebiten.Image) {
	const y, height = pageTop + 20, 60
	g.frame(dst, "TRIUMPH ONLINE", g.prompt.title, orbit)
	g.ramp(dst, pageLeft, y, pageWidth, height, faded(friend, 0.38))
	vector.FillRect(dst, pageLeft, y, 4, height, yellow, false)
	pen(dst, tail(g.prompt.text+blink(), g.text.menu, pageWidth-40), g.text.menu, pageLeft+20, y+11, text.AlignStart, white)
	pen(dst, g.prompt.hint, g.text.body, pageLeft+20, y+height+16, text.AlignStart, grey)
	g.foot(dst, "Enter: done     Esc: back")
}

// A room.

func (g *Game) enterRoom() {
	if g.net == nil || g.net.room == nil {
		return // the server has closed it
	}
	g.screen = roomed
	g.menu = menu{}
	g.sound.playMusic("thewait-3", true)
	g.roomMenu()
	if g.isHost() {
		g.menu.chosen = 0
	} else {
		for i, it := range g.menu.items {
			if it.label == "Ready" {
				g.menu.chosen = i
			}
		}
	}
}

// seat returns the player's own place in the room.
func (g *Game) seat() (int, protocol.Seat) {
	for i, t := range g.net.room.Seats {
		if t.ID == g.net.id {
			return i, t
		}
	}
	return 0, protocol.Seat{}
}

func (g *Game) isHost() bool {
	_, t := g.seat()
	return t.Host
}

func (g *Game) roomMenu() {
	r := g.net.room
	if g.shopping = g.shopping && r.Settings.Mode == sim.Campaign && !r.Playing; g.shopping {
		g.shopMenu()
		return
	}
	host := g.isHost()
	own, me := g.seat()
	v := r.Settings
	set := func(change func(*protocol.Settings, int)) func(int) {
		if !host {
			return nil
		}
		return func(by int) {
			next := g.net.room.Settings
			change(&next, by)
			g.sound.play("menu")
			g.send(protocol.Request{Type: protocol.Change, Settings: &next})
		}
	}
	around := func(v, by, n int) int { return (v + by + n) % n }
	level := "Level"
	if v.Mode == sim.Campaign {
		level = "Mission"
	}
	items := []item{
		{label: "Mode", value: func() string { return modeNames[v.Mode] }, change: set(func(s *protocol.Settings, by int) {
			s.Mode = sim.Mode(around(int(s.Mode), by, len(modeNames)))
			if s.Mode == sim.Versus && sim.Bases(s.Level) == 0 {
				s.Level = 1
			}
		})},
		{label: level, value: func() string {
			if v.Mode == sim.Campaign {
				return fmt.Sprintf("%d: %s", v.Level, g.levelName(v.Level))
			}
			return g.levelName(v.Level)
		}, change: set(func(s *protocol.Settings, by int) {
			sk := skirmish{Mode: s.Mode, Level: s.Level}
			sk.nextLevel(by)
			s.Level = sk.Level
		})},
		{label: "Difficulty", value: func() string { return difficultyNames[v.Difficulty-1] },
			change: set(func(s *protocol.Settings, by int) {
				s.Difficulty = clamp(s.Difficulty+by, campaign.MinDifficulty, campaign.MaxDifficulty)
			})},
		{label: "Army size", value: func() string { return fmt.Sprint(v.Cap) }, change: set(func(s *protocol.Settings, by int) {
			s.Cap = clamp(s.Cap+5*by, campaign.MinCap, campaign.MaxCap)
		})},
	}
	for i, t := range r.Seats {
		it := item{label: t.Name, value: func() string {
			var parts []string
			switch {
			case t.Offline:
				parts = append(parts, "offline")
			case t.Host:
				parts = append(parts, "host")
			case t.ID != 0 && t.Ready:
				parts = append(parts, "ready")
			case t.ID != 0:
				parts = append(parts, "not ready")
			}
			if g.muted[t.ID] {
				parts = append(parts, "muted")
			}
			if v.Mode == sim.Versus {
				parts = append(parts, teams[t.Team].name)
			}
			return strings.Join(parts, ", ")
		}}
		if v.Mode == sim.Versus && (i == own || host && t.ID == 0) {
			it.change = func(by int) {
				g.sound.play("menu")
				g.send(protocol.Request{Type: protocol.SetTeam, Seat: i, Team: around(t.Team, by, sim.MaxPlayers)})
			}
		}
		if i != own && (host || t.ID != 0) {
			it.act = func() { g.playerMenu(t) }
		}
		items = append(items, it)
	}
	if host && len(r.Seats) < sim.MaxPlayers {
		items = append(items, item{label: "Add a bot", act: func() {
			g.sound.play("menu")
			g.send(protocol.Request{Type: protocol.AddBot})
		}})
	}
	if v.Mode == sim.Campaign {
		items = append(items, item{label: "Briefing", act: g.showBriefing})
		if s := g.roomCampaign(); s.CanShop() {
			items = append(items, item{label: "Supplies", value: func() string { return bought(r.Supplies) }, act: func() {
				g.shopping, g.menu = true, menu{}
				g.turned = turnHalf * sim.TicksPerSecond // there is no briefing to leave
				g.roomMenu()
			}})
		}
	}
	if host {
		label := "Start"
		if r.Failed {
			label = fmt.Sprintf("Try again for %d merits", campaign.RetryCost)
		}
		items = append(items, item{label: label, act: func() {
			g.sound.play("joint3")
			g.send(protocol.Request{Type: protocol.Begin})
		}})
	} else {
		items = append(items, item{label: "Ready", value: func() string { return onOff(me.Ready) }, change: func(int) {
			g.sound.play("menu")
			_, now := g.seat()
			g.send(protocol.Request{Type: protocol.SetReady, Ready: !now.Ready})
		}})
	}
	items = append(items, item{label: "Leave", act: func() { g.back() }})
	g.back = func() {
		g.sound.play("joint4")
		g.leaveRoom()
	}
	g.setItems(items)
}

// playerMenu is what can be done about another player. It is left for the room by any change there.
func (g *Game) playerMenu(t protocol.Seat) {
	back := func() {
		g.menu = menu{}
		g.roomMenu()
	}
	var items []item
	if t.ID != 0 {
		label := "Mute"
		if g.muted[t.ID] {
			label = "Unmute"
		}
		items = append(items, item{label: label + " " + t.Name, act: func() {
			g.mute(t.ID, t.Name, !g.muted[t.ID])
			back()
		}})
	}
	if g.isHost() {
		items = append(items, item{label: "Remove " + t.Name, act: func() {
			for i, now := range g.net.room.Seats {
				if now.ID == t.ID && now.Name == t.Name {
					g.send(protocol.Request{Type: protocol.Kick, Seat: i})
				}
			}
			back()
		}})
	}
	items = append(items, item{label: "Back", act: back})
	g.back = back
	g.menu = menu{top: pageTop, left: pageLeft, width: mainWidth, dense: true, items: items}
}

func (g *Game) showBriefing() {
	orders, err := g.briefing(g.net.room.Settings.Level)
	if err != nil {
		g.fail(err)
		return
	}
	g.prompt = prompt{title: "MISSION BRIEFING", hint: orders}
	g.reading = true
}

var gaps = regexp.MustCompile(`\n\s*\n`)

func (g *Game) drawRoom(dst *ebiten.Image) {
	r := g.net.room
	if g.reading {
		g.frame(dst, "MISSION BRIEFING", strings.ToUpper(g.levelName(r.Settings.Level)), orbit)
		orders := sentences(strings.TrimSpace(goal.ReplaceAllString(g.prompt.hint, "")))
		orders = gaps.ReplaceAllString(orders, "\n\n")
		g.paragraph(dst, orders, g.text.body, pageLeft, pageTop, briefingWidth)
		y := g.drawPreview(dst, r.Settings.Level, mapLeft, pageTop+5, mapWidth)
		pen(dst, "OBJECTIVES", g.text.body, mapLeft, y, text.AlignStart, orbit.label)
		y += 28
		for _, s := range goals(g.prompt.hint) {
			y = g.paragraph(dst, sentences(s), g.text.body, mapLeft, y, mapWidth) + 4
		}
		g.foot(dst, "Press any key to go back")
		return
	}
	if g.shopping {
		g.drawSupplies(dst)
		return
	}
	label := "ONLINE"
	if r.Playing {
		label = "THE GAME GOES ON"
	}
	g.frame(dst, label, "ROOM "+r.Code, orbit)
	g.drawMenu(dst, &g.menu)

	const small = 240
	bottom := g.drawPreview(dst, r.Settings.Level, sideLeft, pageTop+5, small)
	x, width := float64(sideLeft+small+24), float64(sideWidth-small-24)
	pen(dst, g.levelName(r.Settings.Level), g.text.normal, x, pageTop, text.AlignStart, orbit.label)
	about := modeGoals[r.Settings.Mode]
	if r.Settings.Mode == sim.Campaign {
		about = fmt.Sprintf("Mission %d of %d. The campaign goes on from here, and merits belong to the room.",
			r.Settings.Level, campaign.Missions)
	}
	y := g.paragraph(dst, about, g.text.small, x, pageTop+34, width)
	if r.Settings.Mode == sim.Campaign {
		pen(dst, fmt.Sprintf("Merits: %d", r.Merits), g.text.normal, x, y+8, text.AlignStart, yellow)
	}
	g.drawChatBox(dst, bottom+4, pageBottom-bottom-4)
	g.drawFoot(dst, "Left, Right: change     Enter: choose     T: chat     Esc: leave")
}

// valid reports whether a room can be shown.
func valid(r *protocol.Room) bool {
	for _, t := range r.Seats {
		if t.Team < 0 || t.Team >= len(teams) {
			return false
		}
	}
	return len(r.Seats) > 0 && r.Settings.Valid()
}
