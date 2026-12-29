package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/szymor/triumph-online/internal/protocol"
)

const (
	DefaultServer = "vps-c44a76f3.vps.ovh.net:2099" // not encrypted yet
	defaultPort   = "2099"

	dialTimeout  = 10 * time.Second
	pingInterval = time.Second
	silence      = 5 * time.Second // without an answer, the connection is dead, and a new one works sooner
)

// Address turns what a player has typed into the URL of a server. The port and the scheme may be left out:
// a name on the internet stands for an encrypted server, and anything else for one without encryption, such
// as a friend's computer.
func Address(s string) (string, error) {
	s = strings.TrimSpace(s)
	guess := !strings.Contains(s, "://")
	if guess {
		s = "ws://" + s
	}
	u, err := url.Parse(s)
	if err == nil && guess && u.Port() == "" && public(u.Hostname()) {
		u.Scheme = "wss"
	}
	if err != nil || u.Hostname() == "" || u.Scheme != "ws" && u.Scheme != "wss" || u.User != nil || u.RawQuery != "" {
		return "", errors.New("this is not a server address")
	}
	if u.Port() == "" && u.Scheme == "ws" {
		u.Host += ":" + defaultPort
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + protocol.Path
	return u.String(), nil
}

// OfPage returns the server that a page with the game came from, as short as Address allows.
func OfPage(page string) string {
	u, err := url.Parse(page)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return DefaultServer
	}
	path := strings.TrimSuffix(u.Path[:strings.LastIndex(u.Path, "/")+1], "/")
	full := "wss://" + u.Host + path
	if u.Scheme == "http" {
		if u.Port() == "" {
			u.Host += ":80"
		}
		full = "ws://" + u.Host + path
	}
	want, _ := Address(full)
	if got, _ := Address(u.Host + path); got == want {
		return u.Host + path
	}
	return full
}

// public reports whether this is a name on the internet.
func public(host string) bool {
	return strings.Contains(host, ".") && net.ParseIP(host) == nil && !strings.HasSuffix(host, ".local") &&
		!strings.HasSuffix(host, ".lan")
}

// Event is something that a server has sent: a reply, or a packed frame.
type Event struct {
	Reply *protocol.Reply
	Frame []byte
}

// Conn is a connection to a server. The game asks it for news once per tick, so nothing ever waits.
type Conn struct {
	cancel context.CancelFunc
	wake   chan struct{}

	mu     sync.Mutex
	events []Event
	out    []outgoing
	err    error
	pinged time.Time // when the ping was sent that has no answer yet
	delay  time.Duration
}

type outgoing struct {
	kind websocket.MessageType
	data []byte
}

// Dial begins to connect and says hello. Problems turn up in Err.
func Dial(address, name, token string) *Conn {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Conn{cancel: cancel, wake: make(chan struct{}, 1)}
	c.Send(protocol.Request{Type: protocol.Hello, Version: protocol.Version, Name: name, Token: token})
	go func() {
		defer cancel()
		err := c.run(ctx, address)
		c.mu.Lock()
		c.err = err
		c.mu.Unlock()
	}()
	return c
}

func (c *Conn) run(ctx context.Context, address string) error {
	where, err := Address(address)
	if err != nil {
		return err
	}
	dialing, done := context.WithTimeout(ctx, dialTimeout)
	ws, _, err := websocket.Dial(dialing, where, nil)
	done()
	if err != nil {
		return fmt.Errorf("no answer from the server: %w", err)
	}
	defer ws.CloseNow()
	ws.SetReadLimit(protocol.MaxReply)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.mu.Lock()
	c.pinged = time.Now()
	c.mu.Unlock()
	go func() {
		defer cancel()
		c.write(ctx, ws)
	}()
	for {
		reading, done := context.WithTimeout(ctx, silence)
		kind, data, err := ws.Read(reading)
		done()
		if err != nil {
			return fmt.Errorf("connection lost: %w", err)
		}
		if err := c.receive(kind, data); err != nil {
			return err
		}
	}
}

func (c *Conn) receive(kind websocket.MessageType, data []byte) error {
	e := Event{Frame: data}
	if kind == websocket.MessageText {
		e = Event{Reply: &protocol.Reply{}}
		if err := json.Unmarshal(data, e.Reply); err != nil {
			return fmt.Errorf("strange answer from the server: %w", err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// The first question is the hello.
	if e.Reply != nil && (e.Reply.Type == protocol.Pong || e.Reply.Type == protocol.Welcome) {
		c.delay, c.pinged = time.Since(c.pinged), time.Time{}
	}
	if e.Reply != nil && e.Reply.Type == protocol.Pong {
		return nil
	}
	c.events = append(c.events, e)
	return nil
}

func (c *Conn) write(ctx context.Context, ws *websocket.Conn) {
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		c.mu.Lock()
		out := c.out
		c.out = nil
		c.mu.Unlock()
		for _, m := range out {
			timeout, done := context.WithTimeout(ctx, dialTimeout)
			err := ws.Write(timeout, m.kind, m.data)
			done()
			if err != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		case <-ping.C:
			c.mu.Lock()
			waiting := !c.pinged.IsZero()
			if !waiting {
				c.pinged = time.Now()
			}
			c.mu.Unlock()
			if !waiting {
				c.Send(protocol.Request{Type: protocol.Ping})
			}
		}
	}
}

func (c *Conn) push(m outgoing) {
	c.mu.Lock()
	c.out = append(c.out, m)
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Conn) Send(q protocol.Request) {
	data, err := json.Marshal(q)
	if err != nil {
		panic(err) // all fields can be written
	}
	c.push(outgoing{websocket.MessageText, data})
}

// SendInputs sends a packed list of inputs.
func (c *Conn) SendInputs(data []byte) { c.push(outgoing{websocket.MessageBinary, data}) }

// Take returns what has arrived since the last call.
func (c *Conn) Take() []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.events
	c.events = nil
	return e
}

// Err returns why the connection has ended, or nil.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Delay returns how long the server took to answer lately.
func (c *Conn) Delay() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.delay
}

func (c *Conn) Close() { c.cancel() }
