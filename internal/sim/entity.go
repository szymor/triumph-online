package sim

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"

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
	Door
	Terminal
	Sign // shows whether a door is locked
	Alarm
	BreakableWall
	Glass
	Dust
	Blaze
	Chemical
	Slime
	Cannon
	DeadGunner
	GroundBot
	Jump   // a Krate that takes off
	Shadow // the shadow of a jumping Krate
	Landing
	SuitItem
	Suit // SMAC armour that a commander wears
	Telepad
	ZiplineDrop
	Crystal
	Beam
	ziplineCreator
	itemCreator
	groundSpawner
	bugSpawner
	bugSpawner2
	kinds
)

// objectNames are the names of the kinds in objects.json, without the number of a variant in brackets.
var objectNames = [kinds]string{"Commander1", "Troop", "Krate Ground Bug", "Advanced Krate Bug", "Evolving Bug", "Egg",
	"Tank", "Troop Carrier", "Air Support", "Drop troop", "bullet", "Plasma Ball", "Plasma Spark", "Plasma Flash", "Flame",
	"Trown Grenade", "Alien Spit", "Krate attack", "Grenade Explosion", "Big Explosion", "Smoke", "splat", "blood",
	"Small explosive canister", "Large explosive drum", "player SPAWN shield", "growplant", "Ground Reinforcements",
	"Airial Reinforcements", "Ground Support", "BLITZ!", "Auto Gun", "Plasma Gun", "Flame Gun", "1 Grenade",
	"Door", "computer area", "locked/open", "allarm", "Breakable wall", "glass", "dust", "blaze", "chemical", "slime",
	"cannon", "dead gunner", "ground bot", "alien jump", "alien shadow", "alien drop", "SMAC", "smac P1", "telepad",
	"zipline drop", "Crystal", "tracktor beam", "zipline creator", "ITEM CREATOR", "Ground spawner", "alien spawner",
	"alien spawner 2"}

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
	standing
	bouncing
	anims
)

var animNames = [anims]string{"stopped", "walking", "running", "appearing", "disappearing", "falling", "climbing",
	"crouch down", "stand up", "bouncing"}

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
	Team   int8  // -1 is nobody's, and only Versus has more than one
	Dir    uint8 // 0 is right, 8 up, 16 left, 24 down
	Weapon Weapon
	Order  Order
	rider  int8 // the player inside, plus one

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
	number      uint8 // tells doors and terminals apart
	locked      bool
	open        bool
	back        bool  // on the way back along a path
	ghost       bool  // passes through walls
	step, pause int16 // progress on a path
	entering    bool  // a bug that is still walking in over the level's edge
	left        int32 // distance left on this step of a path
	heading     uint8 // where a commander moves, which can differ from where they aim

	def     *definition
	script  *lua.LUserData // what stands for it in scripts
	picture *level.Image   // replaces the animations. For things that only a client knows about

	fading *level.Transition // nil if it is simply there
	fade   int16             // ticks since the transition began

	leaving bool // plays its last animation and no longer takes part in the game
	gone    bool
}

type definition struct {
	object *level.Object
	anims  [anims]*level.Animation
	brake  int32 // speed lost per tick
}

// brakes is the original's table for deceleration values, in 1/256 speed units per tick.
var brakes = [...]int32{2, 3, 4, 6, 8, 10, 12, 16, 20, 24, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120, 144, 160, 176, 192, 208, 224, 240,
	256, 272, 288, 320, 336, 352, 368, 384, 400, 416, 432, 448, 480, 512, 544, 560, 592, 624, 640, 672, 688, 720,
	736, 768, 784, 816, 848, 864, 896, 928, 944, 976, 992, 1024, 1120, 1216, 1312, 1440, 1536, 1632, 1728, 1824,
	1952, 2048, 2240, 2432, 2688, 2880, 3072, 3264, 3456, 3712, 3904, 4096, 6544, 4914, 5216, 5732, 6144, 6553,
	6962, 7366, 7780, 8192, 9836, 11672, 13316, 14960, 16604, 18248, 19892, 21504, 25600}

func define(o *level.Object) *definition {
	d := &definition{object: o}
	for n, name := range animNames {
		d.anims[n] = o.Animations[name]
	}
	// Most objects draw only one of these two.
	for _, a := range [...]Anim{walking, crouching} {
		if d.anims[stopped] == nil {
			d.anims[stopped] = d.anims[a]
		}
	}
	if d.anims[walking] == nil {
		d.anims[walking] = d.anims[stopped]
	}
	if o.Deceleration > 0 {
		d.brake = brakes[min(o.Deceleration, len(brakes)-1)]
	}
	return d
}

var variant = regexp.MustCompile(` \(\d+\)$`)

// kindOf returns the kind of an object and its number. "Door 7 (2)" is a Door with number 7.
func kindOf(object string) (k Kind, number uint8, ok bool) {
	name := variant.ReplaceAllString(object, "")
	for k, n := range objectNames {
		if n == name {
			return Kind(k), 1, true
		}
	}
	switch name {
	case "ITEM CREATOR 2":
		return itemCreator, 1, true
	case "telepad 2":
		return Telepad, 2, true
	case "Breakable wall 2":
		return BreakableWall, 2, true
	}
	for prefix, k := range map[string]Kind{"Door ": Door, "computer area ": Terminal, "glass ": Glass} {
		if digits, found := strings.CutPrefix(name, prefix); found {
			n, err := strconv.Atoi(digits)
			return k, uint8(n), err == nil
		}
	}
	return 0, 0, false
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

func sequence(e *Entity) *level.Sequence { return e.def.anims[e.anim][e.Dir] }

func (w *World) image(e *Entity) *level.Image {
	if e.picture != nil {
		return e.picture
	}
	s := sequence(e)
	return s.Images[min(int(e.frame), len(s.Images)-1)]
}

func (w *World) animate(e *Entity) {
	e.finished = false
	if e.fading != nil {
		if e.fade++; int(e.fade)*msPerTick >= e.fading.MS {
			e.gone, e.fading = e.leaving, nil
		}
		if e.leaving {
			return // the last picture stays
		}
	}
	if !e.forced {
		a := stopped
		if e.speed != 0 {
			a = walking
		}
		if a != e.anim {
			e.anim, e.frame, e.part, e.loops = a, 0, 0, 0
		}
	}
	s := sequence(e)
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
	Team         int8
	Image        *level.Image
	Solid        bool // blocks commanders or their tanks, or slows them down
	Opacity      float64
	Effect       level.Effect // how it appears or disappears at the moment
	Shown        float64      // how far it has appeared, from 0 to 1
	X, Y         float64
	PrevX, PrevY float64 // where it was one tick ago
}

func (w *World) sprite(e *Entity) Sprite {
	s := Sprite{ID: e.ID, Kind: e.Kind, Team: e.Team, Image: w.image(e), Solid: solid(e), Opacity: e.def.object.Opacity,
		X: float64(e.x) / one, Y: float64(e.y) / one, PrevX: float64(e.prevX) / one, PrevY: float64(e.prevY) / one, Shown: 1}
	if e.fading != nil {
		s.Effect, s.Shown = e.fading.Effect, float64(e.fade)*msPerTick/float64(e.fading.MS)
		if e.leaving {
			s.Shown = 1 - s.Shown
		}
	}
	return s
}

func solid(e *Entity) bool {
	if e.gone || e.leaving || e.open || e.Kind == Advanced && e.is(crouching) {
		return false
	}
	return slices.Contains(barriers[:], e.Kind) || slices.Contains(commanderBlockers, e.Kind) ||
		slices.Contains(hinderers, e.Kind) || slices.Contains(driverBlockers, e.Kind)
}

// Valid reports whether there is such a kind.
func (k Kind) Valid() bool { return k < kinds }
