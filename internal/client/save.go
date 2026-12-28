package client

import (
	"encoding/json"
	"log"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/protocol"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
	"github.com/szymor/triumph-online/internal/storage"
)

const maxVolume = 10

// settings are what the player chose in the options.
type settings struct {
	Difficulty int
	Cap        int
	Sound      int // 0 to maxVolume
	Music      int
	Muted      bool
	Mouse      bool `json:",omitempty"` // only in old files. Now it is a device
	Players    int  // at this computer
	Controls   [sim.MaxPlayers]controls
	Fullscreen bool
	Name       string // for online games
	Server     string
}

func defaults() settings {
	return settings{Difficulty: 3, Cap: 50, Sound: 5, Music: 4, Server: session.DefaultServer,
		Players: 1, Controls: defaultControls()}
}

func clamp(v, low, high int) int { return max(low, min(v, high)) }

// store reads and writes what the game remembers. Problems are logged, because the game can go on without it.
type store struct{ storage.Storage }

func (s store) save(name string, v any) {
	data, err := json.MarshalIndent(v, "", "\t")
	if err == nil {
		err = s.Write(name, data)
	}
	if err != nil {
		log.Printf("saving %s: %v", name, err)
	}
}

func (s store) load(name string, v any) bool {
	data, err := s.Read(name)
	if err == nil && data != nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		log.Printf("reading %s: %v", name, err)
	}
	return err == nil && data != nil
}

func (s store) settings() settings {
	v := defaults()
	if !s.load("settings", &v) {
		return defaults()
	}
	v.Difficulty = clamp(v.Difficulty, campaign.MinDifficulty, campaign.MaxDifficulty)
	v.Cap = clamp(v.Cap, campaign.MinCap, campaign.MaxCap)
	v.Sound, v.Music = clamp(v.Sound, 0, maxVolume), clamp(v.Music, 0, maxVolume)
	v.Players = clamp(v.Players, 1, sim.MaxPlayers)
	for n := range v.Controls {
		if !v.Controls[n].valid() {
			v.Controls[n] = defaultControls()[n]
		}
	}
	if v.Mouse {
		v.Mouse = false
		v.give(0, keyboardAndMouse)
	}
	for n := range v.Controls { // nobody shares a device
		v.give(n, v.Controls[n].Device)
	}
	v.Name = protocol.Clean(v.Name, protocol.MaxName)
	return v
}

// campaign returns the saved campaign, or nil if there is none.
func (s store) campaign() *campaign.State {
	var c campaign.State
	if !s.load("campaign", &c) || !c.Valid() {
		return nil
	}
	return &c
}
