// Package protocol defines what clients and servers say to each other.
//
// Text messages are JSON: a Request from the client or a Reply from the server. They set up games.
// Binary messages carry the games themselves: inputs from the client and frames from the server.
package protocol

import (
	"strings"
	"unicode"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/sim"
)

// Version changes whenever clients and servers of different builds can no
// longer play together.
const Version = 6

const (
	Path = "/play" // of the WebSocket

	MaxRequest = 4 << 10 // bytes in one message from a client
	MaxReply   = 1 << 20 // bytes in one message from a server
	MaxName    = 16      // runes
	MaxChat    = 100     // runes
	CodeLength = 5
)

// What clients ask for.
const (
	Hello    = "hello"    // Version, Name, and Token to come back after a lost connection
	Create   = "create"   // a room. Private
	Join     = "join"     // Code of any room
	Leave    = "leave"    // the room
	Change   = "settings" // Settings. Host only
	SetTeam  = "team"     // Seat, Team. The own seat, or the host for bots
	AddBot   = "bot"      // host only
	Kick     = "kick"     // Seat. Host only
	SetReady = "ready"    // Ready
	Buy      = "buy"      // Supply, Back to give it back. Host only, between the missions of a campaign
	Begin    = "start"    // host only
	Loaded   = "loaded"   // ready to receive frames
	Say      = "chat"     // Text, Private for the own team only
	Ping     = "ping"
)

// What servers answer.
const (
	Welcome = "welcome" // ID, Token, Release, Released
	Rooms   = "rooms"   // Rooms
	InRoom  = "room"    // Room
	Left    = "left"    // the room. Error says why if it was not the player's own wish
	Started = "started" // Start
	Said    = "said"    // Chat
	Pong    = "pong"
	Refused = "refused" // Error
)

// Request is a message from a client. Which fields count depends on the type.
type Request struct {
	Type     string    `json:"type"`
	Version  int       `json:"version,omitempty"`
	Name     string    `json:"name,omitempty"`
	Token    string    `json:"token,omitempty"`
	Code     string    `json:"code,omitempty"`
	Private  bool      `json:"private,omitempty"`
	Settings *Settings `json:"settings,omitempty"`
	Seat     int       `json:"seat,omitempty"`
	Team     int       `json:"team,omitempty"`
	Ready    bool      `json:"ready,omitempty"`
	Text     string    `json:"text,omitempty"`
	Supply   int       `json:"supply,omitempty"`
	Back     bool      `json:"back,omitempty"`
}

// Reply is a message from a server.
type Reply struct {
	Type  string     `json:"type"`
	ID    int        `json:"id,omitempty"`
	Token string     `json:"token,omitempty"`
	Rooms []RoomInfo `json:"rooms,omitempty"`
	Room  *Room      `json:"room,omitempty"`
	Start *Start     `json:"start,omitempty"`
	Chat  *Chat      `json:"chat,omitempty"`
	Error string     `json:"error,omitempty"`

	Release  string `json:"release,omitempty"`  // the server's version of the game, with Welcome and Refused
	Released int64  `json:"released,omitempty"` // when it was made, in seconds since 1970
}

// Settings are what the host of a room chooses.
type Settings struct {
	Mode       sim.Mode `json:"mode"`
	Level      int      `json:"level"`
	Difficulty int      `json:"difficulty"`
	Cap        int      `json:"cap"`
}

// Valid reports whether a game can be played with these settings.
func (s Settings) Valid() bool {
	return s.Mode <= sim.Versus && s.Level >= 1 && s.Level <= campaign.Missions && s.Difficulty >= campaign.MinDifficulty &&
		s.Difficulty <= campaign.MaxDifficulty && s.Cap >= campaign.MinCap && s.Cap <= campaign.MaxCap && (s.Mode != sim.Versus || sim.Bases(s.Level) > 0)
}

// RoomInfo is a line in the list of public rooms.
type RoomInfo struct {
	Code     string   `json:"code"`
	Host     string   `json:"host"`
	Settings Settings `json:"settings"`
	Players  int      `json:"players"`
	Playing  bool     `json:"playing,omitempty"`
}

// Room is what its members see.
type Room struct {
	Code     string       `json:"code"`
	Private  bool         `json:"private,omitempty"`
	Playing  bool         `json:"playing,omitempty"`
	Settings Settings     `json:"settings"`
	Merits   int          `json:"merits,omitempty"` // of a campaign
	Failed   bool         `json:"failed,omitempty"` // the last mission of a campaign was lost
	Supplies sim.Supplies `json:"supplies"`         // for the next one
	Seats    []Seat       `json:"seats"`
}

// Seat is a player or a bot in a room.
type Seat struct {
	ID      int    `json:"id,omitempty"` // 0 for a bot
	Name    string `json:"name"`
	Team    int    `json:"team"`
	Host    bool   `json:"host,omitempty"`
	Ready   bool   `json:"ready,omitempty"`
	Offline bool   `json:"offline,omitempty"`
}

// Start announces a game. The client loads the level and answers with Loaded.
type Start struct {
	Settings Settings `json:"settings"`
	Slot     int      `json:"slot"`
	Names    []string `json:"names"`
	Running  bool     `json:"running,omitempty"` // the player comes back to a game
}

type Chat struct {
	ID   int    `json:"id,omitempty"` // 0 is the server
	From string `json:"from,omitempty"`
	Text string `json:"text"`
	Team bool   `json:"team,omitempty"`
}

// Clean removes everything from a text that is not meant to be seen, and shortens it.
func Clean(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r == unicode.ReplacementChar || !unicode.IsPrint(r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	r := []rune(strings.Join(strings.Fields(s), " "))
	return strings.TrimSpace(string(r[:min(len(r), most)]))
}
