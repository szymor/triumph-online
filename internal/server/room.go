package server

import (
	"cmp"
	"crypto/rand"
	"fmt"
	mathrand "math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/sim"
)

type room struct {
	code     string
	private  bool
	settings protocol.Settings
	campaign campaign.State
	seats    []*seat
	host     *seat
	game     *game // nil between games
}

// seat is a place in a room. It outlives a lost connection.
type seat struct {
	room   *room
	id     int // 0 for a bot
	name   string
	token  string
	team   int
	ready  bool
	client *client   // nil while a bot plays
	lost   time.Time // when the client went away
	slot   int       // in the game
}

// Codes leave out letters and digits that look alike.
const codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func (s *Server) newCode() string {
	for {
		b := make([]byte, protocol.CodeLength)
		_, _ = rand.Read(b) // never fails
		for i := range b {
			b[i] = codeLetters[int(b[i])%len(codeLetters)]
		}
		if s.rooms[string(b)] == nil {
			return string(b)
		}
	}
}

func sortRooms(rooms []protocol.RoomInfo) {
	slices.SortFunc(rooms, func(a, b protocol.RoomInfo) int {
		if a.Playing != b.Playing {
			if a.Playing {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.Code, b.Code)
	})
}

func (r *room) info() protocol.RoomInfo {
	return protocol.RoomInfo{Code: r.code, Host: r.host.name, Settings: r.settings, Players: len(r.seats),
		Playing: r.game != nil}
}

func (r *room) state() protocol.Reply {
	v := &protocol.Room{Code: r.code, Private: r.private, Playing: r.game != nil, Settings: r.settings}
	if r.settings.Mode == sim.Campaign {
		v.Merits, v.Failed, v.Supplies = r.campaign.Merits, r.campaign.Failed, r.campaign.Supplies
	}
	for _, t := range r.seats {
		v.Seats = append(v.Seats, protocol.Seat{ID: t.id, Name: t.name, Team: t.team, Host: t == r.host, Ready: t.ready,
			Offline: t.id != 0 && t.client == nil})
	}
	return protocol.Reply{Type: protocol.InRoom, Room: v}
}

// tell sends a message to everyone in a room.
func (r *room) tell(m protocol.Reply) {
	for _, t := range r.seats {
		if t.client != nil {
			t.client.reply(m)
		}
	}
}

func (r *room) announce(text string) {
	r.tell(protocol.Reply{Type: protocol.Said, Chat: &protocol.Chat{Text: text}})
}

// update tells everyone about changes in a room.
func (s *Server) update(r *room) {
	r.tell(r.state())
	s.changed = true
}

// request does what a client asks for, or returns why not.
func (s *Server) request(c *client, q *protocol.Request) string {
	switch q.Type {
	case protocol.Ping:
		c.reply(protocol.Reply{Type: protocol.Pong})
		return ""
	case protocol.Say:
		return s.say(c, q)
	case protocol.Create, protocol.Join:
		if c.seat != nil {
			return "Leave this room first."
		}
		if q.Type == protocol.Create {
			return s.create(c, q)
		}
		return s.join(c, q.Code)
	}

	if c.seat == nil {
		return "" // the room has just closed
	}
	t := c.seat
	r := t.room
	switch q.Type {
	case protocol.Leave:
		s.leave(t)
		c.reply(protocol.Reply{Type: protocol.Left})
		c.reply(s.list())
		return ""
	case protocol.Loaded:
		if r.game != nil {
			r.game.loaded(t.slot, c)
		}
		return ""
	}
	if r.game != nil {
		return "Wait for the end of the game."
	}
	if q.Type == protocol.SetReady {
		t.ready = q.Ready
		s.update(r)
		return ""
	}

	target := t
	if q.Type == protocol.SetTeam || q.Type == protocol.Kick {
		if q.Seat < 0 || q.Seat >= len(r.seats) {
			return "" // somebody has just left
		}
		target = r.seats[q.Seat]
	}
	if q.Type == protocol.SetTeam && target == t {
		return s.setTeam(t, q.Team)
	}
	if t != r.host {
		return "Only the host can do that."
	}
	switch q.Type {
	case protocol.Change:
		return s.change(r, q.Settings)
	case protocol.SetTeam:
		if target.id != 0 {
			return "Players choose their own team."
		}
		return s.setTeam(target, q.Team)
	case protocol.AddBot:
		if len(r.seats) >= sim.MaxPlayers {
			return "The room is full."
		}
		r.add(&seat{name: "Bot", ready: true})
		s.update(r)
	case protocol.Kick:
		if target == t {
			return ""
		}
		kicked := target.client
		s.leave(target)
		if kicked != nil {
			kicked.reply(protocol.Reply{Type: protocol.Left, Error: "The host has removed you from the room."})
			kicked.reply(s.list())
		}
	case protocol.Buy:
		return s.buy(r, q)
	case protocol.Begin:
		return s.begin(r)
	default:
		return "This server does not know that request."
	}
	return ""
}

func (s *Server) setTeam(t *seat, team int) string {
	if team < 0 || team >= sim.MaxPlayers {
		return "There is no such team."
	}
	t.team = team
	if t.id != 0 {
		t.ready = false
	}
	s.update(t.room)
	return ""
}

func (s *Server) change(r *room, v *protocol.Settings) string {
	if v == nil || !v.Valid() {
		return "These settings do not work."
	}
	if *v == r.settings {
		return ""
	}
	r.settings = *v
	r.restart()
	r.unready()
	s.update(r)
	return ""
}

// buy spends the merits of a campaign on supplies.
func (s *Server) buy(r *room, q *protocol.Request) string {
	if r.settings.Mode != sim.Campaign || q.Supply < 0 || q.Supply >= len(r.campaign.Supplies) {
		return "This is not for sale."
	}
	if !r.campaign.Buy(sim.Supply(q.Supply), q.Back) {
		return "That is not possible." // the client knows what is, so this is only a late click
	}
	s.update(r)
	return ""
}

// restart begins a new campaign at the chosen level.
func (r *room) restart() {
	r.campaign = campaign.New(r.settings.Difficulty, r.settings.Cap)
	r.campaign.Mission = r.settings.Level
}

func (r *room) unready() {
	for _, t := range r.seats {
		t.ready = t.id == 0
	}
}

// add gives a seat a team that has nobody yet, and a name that is not taken.
func (r *room) add(t *seat) {
	var members [sim.MaxPlayers]int
	names := map[string]bool{}
	for _, other := range r.seats {
		members[other.team]++
		names[other.name] = true
	}
	t.team = slices.Index(members[:], slices.Min(members[:]))
	for base, n := t.name, 2; names[t.name] || t.id == 0 && t.name == "Bot"; n++ {
		if t.id == 0 {
			t.name = fmt.Sprintf("Bot %d", n-1)
		} else {
			t.name = fmt.Sprintf("%s (%d)", base, n)
		}
	}
	t.room = r
	r.seats = append(r.seats, t)
}

func (s *Server) sit(c *client, r *room) {
	t := &seat{id: c.id, name: c.name, token: c.token, client: c}
	r.add(t)
	c.seat = t
	s.seats[c.token] = t
}

func (s *Server) create(c *client, q *protocol.Request) string {
	if len(s.rooms) >= s.cfg.Rooms {
		return "The server is full. Try again later."
	}
	v := protocol.Settings{Mode: sim.Extermination, Level: 1, Difficulty: 3, Cap: campaign.DefaultCap}
	if q.Settings != nil && q.Settings.Valid() {
		v = *q.Settings
	}
	r := &room{code: s.newCode(), private: q.Private, settings: v}
	r.restart()
	s.rooms[r.code] = r
	s.sit(c, r)
	r.host = c.seat
	s.update(r)
	return ""
}

func (s *Server) join(c *client, code string) string {
	r := s.rooms[strings.ToUpper(strings.TrimSpace(code))]
	switch {
	case r == nil:
		return "There is no room with this code."
	case r.game != nil:
		return "This game has already started."
	case len(r.seats) >= sim.MaxPlayers:
		return "The room is full."
	}
	s.sit(c, r)
	r.announce(c.seat.name + " has joined.")
	s.update(r)
	return ""
}

// lose is called when a client's connection is lost. The seat waits for some time.
func (s *Server) lose(t *seat) {
	t.client, t.lost, t.ready = nil, time.Now(), false
	r := t.room
	if r.game != nil {
		r.game.detach(t.slot)
	}
	if t == r.host {
		r.newHost()
	}
	r.announce(t.name + " has lost the connection.")
	s.update(r)
}

// back gives a player the old seat again.
func (s *Server) back(c *client, t *seat) {
	t.client, c.seat = c, t
	r := t.room
	if r.host.client == nil {
		r.newHost()
	}
	r.announce(t.name + " is back.")
	s.update(r)
	if r.game != nil {
		r.game.attach(t.slot, c)
		c.reply(r.game.start(t.slot, true))
	}
}

// newHost chooses a host among the people who are connected, if there are any.
func (r *room) newHost() {
	for _, t := range r.seats {
		if t.client != nil {
			r.host = t
			return
		}
	}
}

// leave removes a player from a room for good. During a game, a bot goes on in their place.
func (s *Server) leave(t *seat) {
	r := t.room
	if t.client != nil {
		t.client.seat = nil
	}
	delete(s.seats, t.token)
	name, person := t.name, t.id != 0
	if r.game != nil {
		r.game.detach(t.slot)
		t.id, t.client, t.ready = 0, nil, true
		t.name = "Bot"
	} else {
		r.seats = slices.DeleteFunc(r.seats, func(other *seat) bool { return other == t })
	}
	if !slices.ContainsFunc(r.seats, func(t *seat) bool { return t.id != 0 }) {
		s.closeRoom(r)
		return
	}
	if t == r.host {
		r.host = r.seats[slices.IndexFunc(r.seats, func(t *seat) bool { return t.id != 0 })]
		r.newHost()
	}
	if person {
		r.announce(name + " has left.")
	}
	s.update(r)
}

func (s *Server) closeRoom(r *room) {
	if r.game != nil {
		r.game.end()
	}
	for _, t := range r.seats {
		if r.game != nil {
			r.game.detach(t.slot)
		}
		delete(s.seats, t.token)
		if t.client != nil {
			t.client.seat = nil
		}
	}
	delete(s.rooms, r.code)
	s.changed = true
}

func (s *Server) begin(r *room) string {
	teams := map[int]bool{}
	for _, t := range r.seats {
		if !t.ready && t != r.host {
			return t.name + " is not ready."
		}
		teams[t.team] = true
	}
	if r.settings.Mode == sim.Versus && len(teams) < 2 {
		return "Somebody has to be in another team."
	}
	c := sim.Config{Mode: r.settings.Mode, Players: len(r.seats), Difficulty: r.settings.Difficulty, Cap: r.settings.Cap,
		Seed: mathrand.Uint64()}
	if c.Mode == sim.Campaign {
		r.campaign.Retry()
		c.Supplies = r.campaign.Supplies
	}
	names := make([]string, len(r.seats))
	for i, t := range r.seats {
		t.slot, names[i] = i, t.name
		if c.Mode == sim.Versus {
			c.Teams[i] = t.team
		}
	}
	g := newGame(sim.New(s.rules, s.levels[r.settings.Level], c), r.settings, names, s.tick)
	r.game = g
	s.update(r)
	for i, t := range r.seats {
		if t.client != nil {
			g.attach(i, t.client)
			t.client.reply(g.start(i, false))
		}
	}
	go g.run(s.cfg.Loading, func(crashed bool) { s.finished(r, g, crashed) })
	return ""
}

// finished takes a room back to where the players choose the next game.
func (s *Server) finished(r *room, g *game, crashed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.game != g || s.rooms[r.code] != r {
		return // the room was closed
	}
	r.game = nil
	// Bots stay if the host has put them there. Those that stand in for players who have left do not.
	r.seats = slices.DeleteFunc(r.seats, func(t *seat) bool { return t.id == 0 && t.name == "Bot" })
	r.unready()
	switch {
	case crashed:
		r.announce("The game had to stop because of a mistake in the server. Sorry!")
	case r.settings.Mode == sim.Campaign:
		r.debrief(&g.frame)
	}
	s.update(r)
}

// debrief moves a campaign on after a mission.
func (r *room) debrief(f *sim.Frame) {
	c := &r.campaign
	n := c.Mission
	if f.Phase == sim.Won {
		c.Win(f.Score, f.Teams[0].Reserves)
		if c.Finished() {
			r.announce(fmt.Sprintf("You have won the campaign with %d merits!", c.Merits))
			r.settings.Level = 1
			r.restart()
			return
		}
		r.settings.Level = c.Mission
		r.announce(fmt.Sprintf("Mission %d is won. You have %d merits.", n, c.Merits))
		return
	}
	c.Lose(f.Teams[0].Reserves)
	if c.CanRetry() {
		r.announce(fmt.Sprintf("Mission %d is lost. Another try costs %d of your %d merits.", n, campaign.RetryCost, c.Merits))
		return
	}
	r.announce(fmt.Sprintf("Mission %d is lost, and there are not enough merits for another try.", n))
	r.settings.Level = 1
	r.restart()
}

func (s *Server) say(c *client, q *protocol.Request) string {
	text := protocol.Clean(q.Text, protocol.MaxChat)
	if text == "" {
		return ""
	}
	if !c.chats.take(time.Now()) {
		return "You are writing too fast."
	}
	m := protocol.Reply{Type: protocol.Said, Chat: &protocol.Chat{ID: c.id, From: c.name, Text: text}}
	if c.seat == nil {
		for other := range s.clients {
			if other.seat == nil {
				other.reply(m)
			}
		}
		return ""
	}
	r := c.seat.room
	m.Chat.From = c.seat.name
	m.Chat.Team = q.Private && r.settings.Mode == sim.Versus
	for _, t := range r.seats {
		if t.client != nil && (!m.Chat.Team || t.team == c.seat.team) {
			t.client.reply(m)
		}
	}
	return ""
}
