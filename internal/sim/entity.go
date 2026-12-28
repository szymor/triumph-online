package sim

import (
	"math"

	"github.com/szymor/triumph-online/internal/level"
)

// Kind is a type of thing in the game.
type Kind uint8

const (
	Commander Kind = iota
	Troop
	Krate
	Advanced
	Evolving
	Egg
	Tank
	Carrier
	AirSupport
	DropTroop
	Bullet
	PlasmaBall
	PlasmaSpark
	PlasmaFlash
	Flame
	Grenade
	Spit
	Bite
	Explosion
	BigExplosion
	Smoke
	Splat
	Blood
	Canister
	Drum
	Shield
	Growplant
	GroundReinforcements
	AerialReinforcements
	GroundSupport
	Blitz
	AutoGun
	PlasmaGun
	FlameGun
	GrenadeItem
	itemCreator
	groundSpawner
	kinds
)

// objectNames are the keys of the kinds in objects.json.
var objectNames = [kinds]string{"Commander1", "Troop", "Krate Ground Bug", "Advanced Krate Bug", "Evolving Bug", "Egg",
	"Tank", "Troop Carrier", "Air Support", "Drop troop", "bullet", "Plasma Ball", "Plasma Spark", "Plasma Flash", "Flame",
	"Trown Grenade", "Alien Spit", "Krate attack", "Grenade Explosion", "Big Explosion", "Smoke", "splat", "blood",
	"Small explosive canister", "Large explosive drum", "player SPAWN shield", "growplant", "Ground Reinforcements",
	"Airial Reinforcements", "Ground Support", "BLITZ!", "Auto Gun", "Plasma Gun", "Flame Gun", "1 Grenade",
	"ITEM CREATOR", "Ground spawner"}

// Anim is an animation of an entity.
type Anim uint8

const (
	stopped Anim = iota
	walking
	running
	appearing
	disappearing
	falling
	climbing
	crouching
	anims
)

var animNames = [anims]string{"stopped", "walking", "running", "appearing", "disappearing", "falling", "climbing",
	"crouch down"}

// Weapon is the gun that a soldier carries.
type Weapon uint8

const (
	Auto Weapon = iota
	Plasma
	Fire
)

// Order is what a commander told a troop to do.
type Order uint8

const (
	NoOrder Order = iota
	Normal
	Attack
	Follow
	Defend
)

// one is a pixel in the fixed-point numbers used for positions.
const one = 1 << 16

// Entity is a unit, shot, item or effect.
type Entity struct {
	ID     uint32
	Kind   Kind
	Player int8  // the commander's player, or the one a troop follows
	Dir    uint8 // 0 is right, 8 up, 16 left, 24 down
	Weapon Weapon
	Order  Order

	x, y         int32 // fixed point
	prevX, prevY int32
	speed        int32 // 1/8 pixels per tick, times 256
	saved        int32 // the speed to return to after a stop

	anim     Anim
	forced   bool // the animation plays to its end whatever the entity does
	finished bool // the animation ended this tick
	frame    uint8
	part     int16 // progress to the next frame, in percent
	loops    uint16

	damage      int16
	roll1       int16 // short-term random number that picks targets and attacks
	roll2       int16 // longer-term random number that picks behaviour
	flag        bool
	step, pause int16 // progress on a path
	left        int32 // distance left on this step of a path
	heading     uint8 // where a commander moves, which can differ from where they aim

	leaving bool // plays its last animation and no longer takes part in the game
	gone    bool
}

type definition struct {
	object *level.Object
	anims  [anims]*level.Animation
	brake  int32 // speed lost per tick
}

// brakes is the original's table for deceleration values, in 1/256 speed units per tick.
var brakes = [...]int32{2, 3, 4, 6, 8, 10, 12, 16, 20, 24, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120, 144, 160, 176, 192,
	208, 224, 240, 256, 272, 288, 320, 336, 352, 368, 384, 400, 416, 432, 448, 480, 512, 544, 560, 592, 624, 640, 672,
	688, 720, 736, 768}

func define(a *level.Assets) (d [kinds]definition) {
	for k := range d {
		o := a.Objects[objectNames[k]]
		d[k].object = o
		for n, name := range animNames {
			d[k].anims[n] = o.Animations[name]
		}
		// Most objects draw only one of these two.
		if d[k].anims[stopped] == nil {
			d[k].anims[stopped] = d[k].anims[walking]
		}
		if d[k].anims[walking] == nil {
			d[k].anims[walking] = d[k].anims[stopped]
		}
		if o.Deceleration > 0 {
			d[k].brake = brakes[o.Deceleration]
		}
	}
	return d
}

var cos, sin [level.Directions]float64

func init() {
	for d := range cos {
		sin[d], cos[d] = math.Sincos(float64(d) * math.Pi / 16)
	}
}

func (e *Entity) px() int { return int(e.x >> 16) }
func (e *Entity) py() int { return int(e.y >> 16) }

func (e *Entity) place(x, y int) {
	e.x, e.y = int32(x)*one, int32(y)*one
	e.prevX, e.prevY = e.x, e.y
}

func (e *Entity) stop() {
	if e.speed != 0 {
		e.saved, e.speed = e.speed, 0
	}
}

func (e *Entity) start() {
	if e.speed == 0 {
		e.speed = e.saved
	}
}

func (e *Entity) play(a Anim) {
	e.anim, e.forced, e.finished = a, true, false
	e.frame, e.part, e.loops = 0, 0, 0
}

func (e *Entity) restore() {
	e.forced = false
	e.anim, e.frame, e.part, e.loops = stopped, 0, 0, 0
}

// is reports whether a forced animation is playing.
func (e *Entity) is(a Anim) bool { return e.forced && e.anim == a }

func (w *World) sequence(e *Entity) *level.Sequence { return w.defs[e.Kind].anims[e.anim][e.Dir] }

func (w *World) image(e *Entity) *level.Image {
	s := w.sequence(e)
	return s.Images[min(int(e.frame), len(s.Images)-1)]
}

func (w *World) animate(e *Entity) {
	e.finished = false
	if !e.forced {
		a := stopped
		if e.speed != 0 {
			a = walking
		}
		if a != e.anim {
			e.anim, e.frame, e.part, e.loops = a, 0, 0, 0
		}
	}
	s := w.sequence(e)
	if s.Repeat != 0 && int(e.loops) >= s.Repeat {
		return
	}
	e.part += int16(s.Speed)
	for e.part >= 100 {
		e.part -= 100
		if e.frame++; int(e.frame) < len(s.Images) {
			continue
		}
		e.loops++
		if s.Repeat != 0 && int(e.loops) >= s.Repeat {
			e.frame, e.finished = uint8(len(s.Images)-1), true
			return
		}
		e.frame = uint8(s.BackTo)
	}
}

// Sprite is what the client needs to draw an entity.
type Sprite struct {
	ID           uint32
	Kind         Kind
	Image        *level.Image
	Opacity      float64
	X, Y         float64
	PrevX, PrevY float64 // where it was one tick ago
}

func (w *World) sprite(e *Entity) Sprite {
	return Sprite{e.ID, e.Kind, w.image(e), w.defs[e.Kind].object.Opacity, float64(e.x) / one, float64(e.y) / one,
		float64(e.prevX) / one, float64(e.prevY) / one}
}
