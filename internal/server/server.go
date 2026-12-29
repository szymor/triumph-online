// Package server hosts online games.
package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/szymor/triumph-online/assets"
	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/release"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/web"
)

// Config limits what a server accepts.
type Config struct {
	Clients    int // connections at one time
	PerAddress int // connections from one address
	Rooms      int
	Messages   int           // per second from one connection. Playing takes 25
	TrustProxy bool          // take addresses from X-Forwarded-For. Only behind a proxy that sets it
	Silence    time.Duration // without any message, a connection is given up
	Idle       time.Duration // without doing anything, a player is sent away
	Grace      time.Duration // for a lost player to come back
	Loading    time.Duration // the longest wait for players at the start of a game
}

func Defaults() Config {
	return Config{Clients: 200, PerAddress: 8, Rooms: 50, Messages: 60, Silence: 20 * time.Second, Idle: 20 * time.Minute,
		Grace: time.Minute, Loading: 10 * time.Second}
}

// Server holds the lobby and all rooms. The mutex guards everything except for running games, which
// have their own. A game never waits for the server's mutex while it holds its own.
type Server struct {
	cfg    Config
	rules  *sim.Rules
	levels map[int]*level.Level
	mux    *http.ServeMux
	tick   time.Duration // tests make it shorter
	stop   chan struct{}
	once   sync.Once

	mu        sync.Mutex
	clients   map[*client]bool
	addresses map[string]int
	count     int // of connections, including those that have not said hello
	rooms     map[string]*room
	seats     map[string]*seat // of people, by token
	lastID    int
	changed   bool // the list of rooms
}

// Status is what a server reports about itself.
type Status struct {
	Version  string `json:"version"`
	Protocol int    `json:"protocol"`
	Players  int    `json:"players"`
	Rooms    int    `json:"rooms"`
}

func New(cfg Config) (*Server, error) {
	a, err := level.LoadAssets(assets.FS)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, rules: sim.NewRules(a), levels: map[int]*level.Level{}, mux: http.NewServeMux(),
		tick: time.Second / sim.TicksPerSecond,
		stop: make(chan struct{}), clients: map[*client]bool{}, addresses: map[string]int{}, rooms: map[string]*room{},
		seats: map[string]*seat{}}
	for n := 1; n <= campaign.Missions; n++ {
		if s.levels[n], err = a.LoadNumber(assets.FS, n); err != nil {
			return nil, err
		}
	}
	s.mux.HandleFunc("GET /status", s.status)
	s.mux.HandleFunc("GET "+protocol.Path, s.connect)
	s.mux.Handle("GET /", web.Handler())
	go s.sweep()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Close ends all games and connections.
func (s *Server) Close() {
	s.once.Do(func() { close(s.stop) })
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		c.cancel()
	}
	for _, r := range s.rooms {
		s.closeRoom(r)
	}
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	v := Status{Version: release.Version, Protocol: protocol.Version, Players: len(s.clients), Rooms: len(s.rooms)}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	// An error here means the client has gone away.
	_ = json.NewEncoder(w).Encode(v)
}

// address returns where a request comes from. IPv6 users own a whole /64 network.
func (s *Server) address(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.cfg.TrustProxy {
		all := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := strings.TrimSpace(all[len(all)-1]); last != "" {
			host = last
		}
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return host
}

// admit counts a connection, or refuses it.
func (s *Server) admit(address string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count >= s.cfg.Clients || s.addresses[address] >= s.cfg.PerAddress {
		return false
	}
	s.count++
	s.addresses[address]++
	return true
}

func (s *Server) dismiss(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count--
	if s.addresses[address]--; s.addresses[address] == 0 {
		delete(s.addresses, address)
	}
}

const (
	queueLength  = 64 // of messages to one client
	writeTimeout = 10 * time.Second
)

type message struct {
	kind websocket.MessageType
	data []byte
}

// client is a connection that has said hello.
type client struct {
	id     int
	name   string
	token  string
	seat   *seat // nil in the lobby
	out    chan message
	cancel context.CancelFunc
	active time.Time // when the player last did something
	chats  bucket
}

// send never waits. A client that does not read its messages is dropped.
func (c *client) send(kind websocket.MessageType, data []byte) {
	select {
	case c.out <- message{kind, data}:
	default:
		c.cancel()
	}
}

func (c *client) reply(r protocol.Reply) {
	data, err := json.Marshal(r)
	if err != nil {
		panic(err) // all fields can be written
	}
	c.send(websocket.MessageText, data)
}

func (c *client) refuse(why string) { c.reply(protocol.Reply{Type: protocol.Refused, Error: why}) }

// bucket limits how often something may happen.
type bucket struct {
	left, most, rate float64 // rate is per second
	last             time.Time
}

func (b *bucket) take(now time.Time) bool {
	b.left = min(b.most, b.left+b.rate*now.Sub(b.last).Seconds())
	b.last = now
	if b.left < 1 {
		return false
	}
	b.left--
	return true
}

func newBucket(most, rate float64) bucket {
	return bucket{left: most, most: most, rate: rate, last: time.Now()}
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	address := s.address(r)
	if !s.admit(address) {
		http.Error(w, "too many connections", http.StatusServiceUnavailable)
		return
	}
	defer s.dismiss(address)
	// Pages of any origin may connect: there are no cookies or other rights that a page could abuse.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(protocol.MaxRequest)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := &client{out: make(chan message, queueLength), cancel: cancel, active: time.Now(), chats: newBucket(5, 0.7)}
	written := make(chan struct{})
	go func() {
		defer close(written)
		c.write(ctx, conn)
	}()
	// What was said last, such as why the client has to go, still gets out.
	defer func() {
		close(c.out)
		<-written
		if ctx.Err() == nil {
			_ = conn.Close(websocket.StatusNormalClosure, "")
		}
	}()
	defer s.gone(c)

	requests := newBucket(float64(3*s.cfg.Messages), float64(s.cfg.Messages))
	for {
		reading, done := context.WithTimeout(ctx, s.cfg.Silence)
		kind, data, err := conn.Read(reading)
		done()
		if err != nil || !requests.take(time.Now()) || !s.handle(c, kind, data) {
			return
		}
	}
}

func (c *client) write(ctx context.Context, conn *websocket.Conn) {
	for m := range c.out {
		if ctx.Err() != nil {
			break
		}
		timeout, done := context.WithTimeout(ctx, writeTimeout)
		err := conn.Write(timeout, m.kind, m.data)
		done()
		if err != nil {
			break
		}
	}
	c.cancel()
	for range c.out { // until it is closed
	}
}

// handle deals with one message. It reports whether the connection may stay.
func (s *Server) handle(c *client, kind websocket.MessageType, data []byte) (ok bool) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("request failed: %v\n%s", p, debug.Stack())
			ok = false
		}
	}()
	if kind == websocket.MessageBinary {
		return s.input(c, data)
	}
	var q protocol.Request
	if err := json.Unmarshal(data, &q); err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.id == 0 {
		return q.Type == protocol.Hello && s.hello(c, &q)
	}
	if q.Type != protocol.Ping {
		c.active = time.Now()
	}
	if why := s.request(c, &q); why != "" {
		c.refuse(why)
	}
	return true
}

func (s *Server) input(c *client, data []byte) bool {
	v, err := protocol.DecodeInputs(data)
	if err != nil {
		return false
	}
	s.mu.Lock()
	var g *game
	slot := 0
	if c.seat != nil {
		g, slot = c.seat.room.game, c.seat.slot
	}
	for _, in := range v.List {
		if in.Buttons != 0 {
			c.active = time.Now()
		}
	}
	s.mu.Unlock()
	if g != nil {
		g.input(slot, c, v)
	}
	return true
}

func (s *Server) hello(c *client, q *protocol.Request) bool {
	if q.Version != protocol.Version {
		why := "This server is older than your game."
		if q.Version < protocol.Version {
			why = "This server needs a newer version of the game."
		}
		c.reply(protocol.Reply{Type: protocol.Refused, Error: why, Release: release.Version, Released: release.Date})
		return false
	}
	c.name = protocol.Clean(q.Name, protocol.MaxName)
	if c.name == "" {
		c.name = "Commander"
	}
	old := s.seats[q.Token]
	if old != nil {
		c.id, c.token, c.name = old.id, q.Token, old.name
		if old.client != nil { // the connection is dead, but nobody has noticed yet
			old.client.seat = nil
			old.client.cancel()
		}
	} else {
		s.lastID++
		c.id, c.token = s.lastID, rand.Text()
	}
	s.clients[c] = true
	c.reply(protocol.Reply{Type: protocol.Welcome, ID: c.id, Token: c.token, Release: release.Version, Released: release.Date})
	if old != nil {
		s.back(c, old)
	} else {
		c.reply(s.list())
	}
	return true
}

// gone is called once for every connection that has ended.
func (s *Server) gone(c *client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, c)
	if c.seat != nil {
		s.lose(c.seat)
	}
}

func (s *Server) list() protocol.Reply {
	r := protocol.Reply{Type: protocol.Rooms}
	for _, room := range s.rooms {
		if !room.private {
			r.Rooms = append(r.Rooms, room.info())
		}
	}
	sortRooms(r.Rooms)
	return r
}

// sweep does what depends on time.
func (s *Server) sweep() {
	for tick := time.NewTicker(time.Second); ; {
		select {
		case <-s.stop:
			tick.Stop()
			return
		case <-tick.C:
			s.tidy(time.Now())
		}
	}
}

func (s *Server) tidy(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		if now.Sub(c.active) > s.cfg.Idle {
			if c.seat == nil {
				c.cancel()
				continue
			}
			s.leave(c.seat)
			c.reply(protocol.Reply{Type: protocol.Left, Error: "You were away for too long."})
			c.active = now
		}
	}
	for _, r := range s.rooms {
		for _, seat := range r.seats {
			if seat.id != 0 && seat.client == nil && now.Sub(seat.lost) > s.cfg.Grace {
				s.leave(seat)
				break // the seats have changed. The others have to wait for the next time
			}
		}
	}
	if s.changed {
		s.changed = false
		list := s.list()
		for c := range s.clients {
			if c.seat == nil {
				c.reply(list)
			}
		}
	}
}
