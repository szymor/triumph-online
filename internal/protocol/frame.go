package protocol

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"math"
	"slices"

	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

// Everything in binary messages is a variable-length integer. Positions are in 1/scale pixels.
const (
	scale     = 8
	maxCount  = 5000 // of anything in one frame. More is a broken message
	maxInputs = 32   // in one message
)

var errBroken = errors.New("broken message")

// Inputs is what a player sends during a game.
type Inputs struct {
	First uint32      // the number of the first input. They are for consecutive ticks
	Seen  int         // the tick of the newest frame that has arrived
	List  []sim.Input // no more than maxInputs
}

func (v Inputs) Encode() []byte {
	b := binary.AppendUvarint(nil, uint64(v.First))
	b = binary.AppendUvarint(b, uint64(v.Seen))
	for _, in := range v.List {
		b = append(b, byte(in.Buttons), in.Aim)
	}
	return b
}

func DecodeInputs(b []byte) (v Inputs, err error) {
	r := &reader{b: b}
	v.First, v.Seen = uint32(r.uint(math.MaxUint32)), r.number()
	if r.broken || len(r.b)%2 != 0 || len(r.b) > 2*maxInputs {
		return Inputs{}, errBroken
	}
	for i := 0; i < len(r.b); i += 2 {
		if r.b[i] >= 64 || r.b[i+1] > level.Directions {
			return Inputs{}, errBroken
		}
		v.List = append(v.List, sim.Input{Buttons: sim.Buttons(r.b[i]), Aim: r.b[i+1]})
	}
	return v, nil
}

// Update is what a server sends to one player.
type Update struct {
	Frame sim.Frame
	Own   sim.Own
	Ack   uint32 // the number of the last input that the server has used
}

// sprite is what both sides remember about a sprite.
type sprite struct {
	kind    sim.Kind
	team    int8
	solid   bool
	opacity uint8
	effect  level.Effect
	shown   uint8
	image   int
	x, y    int32
}

const (
	hasLook = 1 << iota // kind, team, solid, opacity
	hasImage
	hasPlace
	hasEffect // and how far it has appeared
)

const (
	hasHeader = 1 << iota
	hasOwn
)

// Encoder packs frames for one player. It only writes what is different from the frame before, so
// the player has to receive every message.
type Encoder struct {
	sprites map[uint32]sprite
	header  []byte
}

func header(f *sim.Frame) []byte {
	b := []byte{byte(f.Mode), byte(f.Phase), flag(f.Over), byte(f.Winner), flag(f.SuddenDeath)}
	for _, v := range [...]int{f.Wave, f.Bugs, f.Score.Kills, f.Score.TroopsLost, f.Score.CommandersLost, len(f.Players)} {
		b = binary.AppendUvarint(b, uint64(v))
	}
	for _, p := range f.Players {
		b = append(b, byte(p.Team), p.Grenades, byte(p.Bubble))
		b = binary.AppendUvarint(b, uint64(p.Commander))
		b = binary.AppendUvarint(b, uint64(p.Suit))
		b = binary.AppendUvarint(b, uint64(p.Ride))
		b = binary.AppendUvarint(b, uint64(p.Reach))
		b = append(b, p.Armour)
	}
	for _, t := range f.Teams {
		for _, v := range [...]int{t.Kills, t.TroopsLost, t.CommandersLost, t.Troops, t.Reserves} {
			b = binary.AppendUvarint(b, uint64(v))
		}
		b = append(b, flag(t.Alive))
	}
	return b
}

func flag(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// Encode packs an update. The frame's sounds are all that were heard since the last one.
func (e *Encoder) Encode(u *Update) []byte {
	if e.sprites == nil {
		e.sprites = map[uint32]sprite{}
	}
	f := &u.Frame
	h := header(f)
	var flags byte
	if !bytes.Equal(h, e.header) {
		flags |= hasHeader
	}
	if u.Own.Alive {
		flags |= hasOwn
	}
	b := make([]byte, 0, 512)
	b = append(b, flags)
	b = binary.AppendUvarint(b, uint64(f.Tick))
	b = binary.AppendUvarint(b, uint64(u.Ack))
	if u.Own.Alive {
		b = append(b, byte(u.Own.Kind))
		b = binary.AppendUvarint(b, uint64(u.Own.ID))
		b = binary.AppendVarint(b, int64(u.Own.X))
		b = binary.AppendVarint(b, int64(u.Own.Y))
		b = binary.AppendVarint(b, int64(u.Own.Speed))
		b = append(b, u.Own.Heading, u.Own.Dir)
	}
	if flags&hasHeader != 0 {
		b = append(b, h...)
		e.header = h
	}
	b = binary.AppendUvarint(b, uint64(len(f.Sounds)))
	for _, s := range f.Sounds {
		b = append(b, byte(slices.Index(sim.AllSounds[:], s)))
	}

	now := make(map[uint32]sprite, len(f.Sprites))
	ids := make([]uint32, 0, len(f.Sprites))
	for i := range f.Sprites {
		s := &f.Sprites[i]
		now[s.ID] = sprite{s.Kind, s.Team, s.Solid, uint8(math.Round(s.Opacity * 255)), s.Effect,
			uint8(math.Round(s.Shown * 255)), s.Image.Number,
			int32(math.Round(s.X * scale)), int32(math.Round(s.Y * scale))}
		ids = append(ids, s.ID)
	}
	var gone []uint32
	for id := range e.sprites {
		if _, still := now[id]; !still {
			gone = append(gone, id)
		}
	}
	slices.Sort(gone)
	slices.Sort(ids)
	last := uint32(0)
	id := func(v uint32) {
		b = binary.AppendUvarint(b, uint64(v-last))
		last = v
	}
	b = binary.AppendUvarint(b, uint64(len(gone)))
	for _, v := range gone {
		id(v)
	}
	last = 0
	changed := slices.DeleteFunc(ids, func(v uint32) bool {
		old, known := e.sprites[v]
		return known && old == now[v]
	})
	b = binary.AppendUvarint(b, uint64(len(changed)))
	for _, v := range changed {
		id(v)
		old, known := e.sprites[v]
		s := now[v]
		var has byte
		if !known || old.kind != s.kind || old.team != s.team || old.solid != s.solid || old.opacity != s.opacity {
			has |= hasLook
		}
		if !known || old.image != s.image {
			has |= hasImage
		}
		if old.x != s.x || old.y != s.y {
			has |= hasPlace
		}
		if !known && s.effect != level.NoEffect || known && (old.effect != s.effect || old.shown != s.shown) {
			has |= hasEffect
		}
		b = append(b, has)
		if has&hasLook != 0 {
			b = append(b, byte(s.kind), byte(s.team), flag(s.solid), s.opacity)
		}
		if has&hasImage != 0 {
			b = binary.AppendUvarint(b, uint64(s.image))
		}
		if has&hasPlace != 0 {
			b = binary.AppendVarint(b, int64(s.x-old.x))
			b = binary.AppendVarint(b, int64(s.y-old.y))
		}
		if has&hasEffect != 0 {
			b = append(b, byte(s.effect), s.shown)
		}
	}
	e.sprites = now
	return b
}

// Decoder unpacks what an Encoder has packed.
type Decoder struct {
	images  map[int]*level.Image
	sprites map[uint32]sprite
	last    sim.Frame // only the parts from the header
	known   bool
}

func NewDecoder(a *level.Assets) *Decoder {
	return &Decoder{images: a.Images, sprites: map[uint32]sprite{}}
}

// reader takes values from a message. After the first mistake it only returns zeros.
type reader struct {
	b      []byte
	broken bool
}

func (r *reader) byte() byte {
	if len(r.b) == 0 {
		r.broken = true
		return 0
	}
	v := r.b[0]
	r.b = r.b[1:]
	return v
}

func (r *reader) uint(most uint64) uint64 {
	v, n := binary.Uvarint(r.b)
	if n <= 0 || v > most {
		r.b, r.broken = nil, true
		return 0
	}
	r.b = r.b[n:]
	return v
}

func (r *reader) int() int32 {
	v, n := binary.Varint(r.b)
	if n <= 0 || v > math.MaxInt32 || v < math.MinInt32 {
		r.b, r.broken = nil, true
		return 0
	}
	r.b = r.b[n:]
	return int32(v)
}

func (r *reader) number() int { return int(r.uint(math.MaxInt32)) }

// index reads a byte that has to be below a limit.
func (r *reader) index(limit int) byte {
	v := r.byte()
	if int(v) >= limit {
		r.broken = true
		return 0
	}
	return v
}

func (r *reader) header() (f sim.Frame) {
	f.Mode, f.Phase, f.Over = sim.Mode(r.index(int(sim.Versus)+1)), sim.Phase(r.index(int(sim.Lost)+1)), r.byte() != 0
	f.Winner, f.SuddenDeath = int8(r.byte()), r.byte() != 0
	for _, v := range [...]*int{&f.Wave, &f.Bugs, &f.Score.Kills, &f.Score.TroopsLost, &f.Score.CommandersLost} {
		*v = r.number()
	}
	players := r.uint(sim.MaxPlayers)
	if players == 0 {
		r.broken = true
	}
	for range players {
		f.Players = append(f.Players, sim.PlayerFrame{Team: int8(r.index(sim.MaxPlayers)),
			Grenades: r.index(sim.MaxGrenades + 1), Bubble: sim.Bubble(r.byte()),
			Commander: uint32(r.uint(math.MaxUint32)), Suit: uint32(r.uint(math.MaxUint32)),
			Ride: uint32(r.uint(math.MaxUint32)), Reach: uint32(r.uint(math.MaxUint32)), Armour: r.byte()})
	}
	for i := range f.Teams {
		t := &f.Teams[i]
		for _, v := range [...]*int{&t.Kills, &t.TroopsLost, &t.CommandersLost, &t.Troops, &t.Reserves} {
			*v = r.number()
		}
		t.Alive = r.byte() != 0
	}
	return f
}

// Decode unpacks an update. After an error the decoder cannot be used any more.
func (d *Decoder) Decode(b []byte) (*Update, error) {
	r := &reader{b: b}
	flags := r.byte()
	tick := r.number()
	u := &Update{Ack: uint32(r.uint(math.MaxUint32))}
	if flags&hasOwn != 0 {
		u.Own = sim.Own{Alive: true, Kind: sim.Kind(r.byte()), ID: uint32(r.uint(math.MaxUint32)), X: r.int(), Y: r.int(), Speed: r.int(), Heading: r.index(level.Directions),
			Dir: r.index(level.Directions)}
		if !u.Own.Kind.Led() {
			r.broken = true
			return nil, errBroken
		}
	}
	if flags&hasHeader != 0 {
		d.last, d.known = r.header(), true
	}
	u.Frame = d.last
	u.Frame.Tick = tick
	for range r.uint(uint64(len(sim.AllSounds))) {
		u.Frame.Sounds = append(u.Frame.Sounds, sim.AllSounds[r.index(len(sim.AllSounds))])
	}
	last := uint32(0)
	for range r.uint(maxCount) {
		last += uint32(r.uint(math.MaxUint32))
		delete(d.sprites, last)
	}
	last = 0
	for range r.uint(maxCount) {
		last += uint32(r.uint(math.MaxUint32))
		s, known := d.sprites[last]
		if !known {
			s.shown = 255
		}
		has := r.byte()
		if !known && has&(hasLook|hasImage) != hasLook|hasImage {
			r.broken = true
		}
		if has&hasLook != 0 {
			s.kind, s.team, s.solid, s.opacity = sim.Kind(r.byte()), int8(r.byte()), r.byte() != 0, r.byte()
			if !s.kind.Valid() || s.team < -1 || s.team >= sim.MaxPlayers {
				r.broken = true
			}
		}
		if has&hasImage != 0 {
			s.image = r.number()
			if d.images[s.image] == nil {
				r.broken = true
			}
		}
		if has&hasPlace != 0 {
			s.x += r.int()
			s.y += r.int()
		}
		if has&hasEffect != 0 {
			s.effect, s.shown = level.Effect(r.index(int(level.Effects))), r.byte()
		}
		if r.broken {
			return nil, errBroken
		}
		d.sprites[last] = s
	}
	if r.broken || len(r.b) > 0 || !d.known || len(d.sprites) > maxCount {
		return nil, errBroken
	}
	for id, s := range d.sprites {
		x, y := float64(s.x)/scale, float64(s.y)/scale
		u.Frame.Sprites = append(u.Frame.Sprites, sim.Sprite{ID: id, Kind: s.kind, Team: s.team, Solid: s.solid,
			Opacity: float64(s.opacity) / 255, Effect: s.effect, Shown: float64(s.shown) / 255, Image: d.images[s.image], X: x, Y: y, PrevX: x, PrevY: y})
	}
	// The order in which the simulation draws: slime lies on the ground, and newer things are on top.
	slices.SortFunc(u.Frame.Sprites, func(a, b sim.Sprite) int {
		if (a.Kind == sim.Slime) != (b.Kind == sim.Slime) {
			if a.Kind == sim.Slime {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return u, nil
}
