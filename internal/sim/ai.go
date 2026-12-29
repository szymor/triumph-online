package sim

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

// The scripts in ai/ decide what soldiers and bugs do. This file connects them to the world: Go calls
// a script's function with the units that it controls, and the script reads and commands them.
//
//go:embed ai/*.lua
var scriptFiles embed.FS

// compile prepares the scripts. All worlds share the result. The scripts are part of the program, so
// a mistake in one is a mistake in the program.
func compile(fsys fs.FS) []*lua.FunctionProto {
	names, err := fs.Glob(fsys, "ai/*.lua")
	if err != nil {
		panic(err)
	}
	slices.Sort(names)
	var out []*lua.FunctionProto
	for _, name := range names {
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			panic(err)
		}
		tree, err := parse.Parse(strings.NewReader(string(src)), name)
		if err != nil {
			panic(err)
		}
		p, err := lua.Compile(tree, name)
		if err != nil {
			panic(err)
		}
		out = append(out, p)
	}
	return out
}

// scriptKinds are the kinds that scripts can name.
var scriptKinds = map[string]Kind{"Commander": Commander, "Troop": Troop, "Tank": Tank, "GroundBot": GroundBot,
	"Krate": Krate, "Advanced": Advanced, "Egg": Egg, "Shadow": Shadow, "Growplant": Growplant, "Bullet": Bullet,
	"PlasmaBall": PlasmaBall, "PlasmaFlash": PlasmaFlash, "Spit": Spit, "Splat": Splat}

var orderNames = [...]lua.LString{NoOrder: "none", Normal: "normal", Attack: "attack", Follow: "follow", Defend: "defend"}

// mind runs the scripts of one world. It is only ever used by the goroutine that runs the world.
type mind struct {
	w     *World
	l     *lua.LState
	units *lua.LTable // the metatable of all units
}

func newMind(w *World, scripts []*lua.FunctionProto) *mind {
	l := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 32, RegistrySize: 1024, RegistryMaxSize: 64 * 1024,
		RegistryGrowStep: 1024})
	m := &mind{w: w, l: l, units: l.NewTable()}
	l.Push(l.NewFunction(lua.OpenBase))
	l.Call(0, 0)
	// Scripts cannot reach files, and chance has to come from the world, so that a game can be repeated.
	for _, name := range [...]string{"dofile", "loadfile", "load", "loadstring", "require", "module", "collectgarbage", "print"} {
		l.SetGlobal(name, lua.LNil)
	}
	for name, f := range m.functions() {
		l.SetGlobal(name, l.NewFunction(f))
	}
	l.SetGlobal("PLAYERS", lua.LNumber(len(w.Players)))
	l.SetGlobal("CAP", lua.LNumber(w.cfg.Cap))
	l.SetGlobal("JUMPERS", lua.LNumber(w.mission.jumpers))
	methods := l.NewTable()
	for name, f := range m.methods() {
		methods.RawSetString(name, l.NewFunction(f))
	}
	l.SetField(m.units, "__index", l.NewFunction(func(l *lua.LState) int { return m.get(l, methods) }))
	l.SetField(m.units, "__newindex", l.NewFunction(m.set))
	for _, p := range scripts {
		l.Push(l.NewFunctionFromProto(p))
		l.Call(0, 0)
	}
	// A misspelled name is a mistake instead of nil.
	strict := l.NewTable()
	for _, event := range [...]string{"__index", "__newindex"} {
		l.SetField(strict, event, l.NewFunction(func(l *lua.LState) int {
			l.RaiseError("there is no global %s", l.CheckString(2))
			return 0
		}))
	}
	l.SetMetatable(l.Get(lua.GlobalsIndex), strict)
	return m
}

// run calls a script's function. The first argument is the list of units. It can be empty: a script
// may have to notice that there is nobody left.
func (m *mind) run(function string, units []*Entity, more ...lua.LValue) {
	all := m.l.CreateTable(len(units), 0)
	for _, e := range units {
		all.Append(m.value(e))
	}
	m.l.Push(m.l.GetGlobal(function))
	m.l.Push(all)
	for _, v := range more {
		m.l.Push(v)
	}
	m.l.Call(1+len(more), 0)
}

// value returns what stands for an entity in scripts.
func (m *mind) value(e *Entity) lua.LValue {
	if e == nil {
		return lua.LNil
	}
	if e.script == nil {
		e.script = &lua.LUserData{Value: e, Metatable: m.units}
	}
	return e.script
}

// entity returns what a value from a script stands for, or nil.
func entity(v lua.LValue) *Entity {
	if u, ok := v.(*lua.LUserData); ok {
		e, _ := u.Value.(*Entity)
		return e
	}
	return nil
}

func unit(l *lua.LState, n int) *Entity {
	e := entity(l.Get(n))
	if e == nil {
		l.ArgError(n, "unit expected")
	}
	return e
}

func kind(l *lua.LState, n int) Kind {
	k, ok := scriptKinds[l.CheckString(n)]
	if !ok {
		l.ArgError(n, "unknown kind "+l.CheckString(n))
	}
	return k
}

// commander returns a living commander, or nil. Scripts count from 1.
func (m *mind) commander(n int) *Entity {
	if n < 1 || n > len(m.w.Players) {
		return nil
	}
	return m.w.Players[n-1].commander
}

func (m *mind) functions() map[string]lua.LGFunction {
	w := m.w
	return map[string]lua.LGFunction{
		"every": func(l *lua.LState) int {
			l.Push(lua.LBool(w.every(l.CheckInt(1))))
			return 1
		},
		"during": func(l *lua.LState) int {
			l.Push(lua.LBool(w.while(l.CheckString(1), l.CheckInt(2), l.OptInt(3, 0))))
			return 1
		},
		"random": func(l *lua.LState) int {
			l.Push(lua.LNumber(w.rand.IntN(l.CheckInt(1))))
			return 1
		},
		"seconds": func(l *lua.LState) int {
			l.Push(lua.LNumber(float64(w.tick) / TicksPerSecond))
			return 1
		},
		"say": func(l *lua.LState) int {
			s := Sound(l.CheckString(1))
			if !slices.Contains(AllSounds[:], s) {
				l.ArgError(1, "unknown sound "+string(s))
			}
			w.say(s)
			return 0
		},
		"count": func(l *lua.LState) int {
			l.Push(lua.LNumber(w.count(kind(l, 1))))
			return 1
		},
		"newest": func(l *lua.LState) int {
			var e *Entity
			if all := w.units[kind(l, 1)]; len(all) > 0 {
				e = all[len(all)-1]
			}
			l.Push(m.value(e))
			return 1
		},
		"commander": func(l *lua.LState) int {
			l.Push(m.value(m.commander(l.CheckInt(1))))
			return 1
		},
		// just_touched picks the units that touch another one now but did not one tick ago.
		"just_touched": func(l *lua.LState) int {
			all, other, out := l.CheckTable(1), unit(l, 2), l.CreateTable(0, 0)
			if other.Kind == Commander && w.Players[other.Player].ride != nil {
				other = w.Players[other.Player].ride
			}
			for i := range all.Len() {
				if u := all.RawGetInt(i + 1); w.contact(entity(u), other) {
					out.Append(u)
				}
			}
			l.Push(out)
			return 1
		},
		// touched_troops picks the units that have just touched a troop, and those that touch one at all.
		"touched_troops": func(l *lua.LState) int {
			all, first, touching := l.CheckTable(1), l.CreateTable(0, 0), l.CreateTable(0, 0)
			for i := range all.Len() {
				u := all.RawGetInt(i + 1)
				meets, touches := w.meetsTroops(entity(u))
				if meets {
					first.Append(u)
				}
				if touches {
					touching.Append(u)
				}
			}
			l.Push(first)
			l.Push(touching)
			return 2
		},
		"each_order": func(l *lua.LState) int {
			f := l.CheckFunction(2)
			w.ordered(kind(l, 1), func(e *Entity, player int, o Order) {
				l.Push(f)
				l.Push(m.value(e))
				l.Push(orderNames[o])
				l.Push(lua.LNumber(player + 1))
				l.Call(3, 0)
			})
			return 0
		},
	}
}

func (m *mind) methods() map[string]lua.LGFunction {
	w := m.w
	do := func(f func(e *Entity)) lua.LGFunction {
		return func(l *lua.LState) int {
			f(unit(l, 1))
			return 0
		}
	}
	ask := func(f func(e, other *Entity) bool) lua.LGFunction {
		return func(l *lua.LState) int {
			l.Push(lua.LBool(f(unit(l, 1), unit(l, 2))))
			return 1
		}
	}
	return map[string]lua.LGFunction{
		"start": do((*Entity).start),
		"stop":  do((*Entity).stop),
		"march": do(w.march),
		"bite":  do(func(e *Entity) { e.play(climbing) }),
		"hatch": do(func(e *Entity) {
			if !e.is(running) {
				e.play(running)
			}
		}),
		"jump": do(func(e *Entity) {
			w.from(Jump, e).Dir = e.Dir
			e.gone = true
		}),
		"overlaps": ask(w.overlap),
		"near":     ask(func(e, commander *Entity) bool { return w.near(commander, e) }),
		"touches": func(l *lua.LState) int {
			e := unit(l, 1)
			l.Push(lua.LBool(slices.ContainsFunc(w.units[kind(l, 2)], func(o *Entity) bool {
				return !o.leaving && w.overlap(e, o)
			})))
			return 1
		},
		"turn_to": func(l *lua.LState) int {
			e := unit(l, 1)
			if x, ok := l.Get(2).(lua.LNumber); ok {
				e.turn(int(x), l.CheckInt(3))
			} else {
				o := unit(l, 2)
				e.turn(o.px(), o.py())
			}
			return 0
		},
		"aim": func(l *lua.LState) int {
			w.aim(unit(l, 1), kind(l, 2))
			return 0
		},
		"fire": func(l *lua.LState) int {
			w.fire(unit(l, 1), troopGuns, l.CheckInt(2), l.CheckInt(3), l.CheckInt(4))
			return 0
		},
		"shoot": func(l *lua.LState) int {
			w.shoot(kind(l, 2), unit(l, 1))
			return 0
		},
		"spawn": func(l *lua.LState) int {
			w.from(kind(l, 2), unit(l, 1))
			return 0
		},
	}
}

// numbers holds the usual values of dice, because every new one costs a piece of memory.
var numbers = func() (n [100]lua.LValue) {
	for i := range n {
		n[i] = lua.LNumber(i)
	}
	return n
}()

func number(v int16) lua.LValue {
	if v >= 0 && int(v) < len(numbers) {
		return numbers[v]
	}
	return lua.LNumber(v)
}

// get reads a unit's field or returns a method.
func (m *mind) get(l *lua.LState, methods *lua.LTable) int {
	e := l.Get(1).(*lua.LUserData).Value.(*Entity)
	name := l.CheckString(2)
	var v lua.LValue
	switch name {
	case "mood":
		v = number(e.roll2)
	case "whim":
		v = number(e.roll1)
	case "order":
		v = orderNames[e.Order]
	case "leader":
		v = m.value(m.commander(int(e.Player) + 1))
	case "manned":
		v = lua.LBool(e.flag)
	case "biting":
		v = lua.LBool(e.is(climbing))
	case "outside":
		v = lua.LBool(m.w.outside(e))
	default:
		if v = methods.RawGetString(name); v == lua.LNil {
			l.RaiseError("units have no %s", name)
		}
	}
	l.Push(v)
	return 1
}

func (m *mind) set(l *lua.LState) int {
	e := l.Get(1).(*lua.LUserData).Value.(*Entity)
	switch name := l.CheckString(2); name {
	case "mood":
		e.roll2 = int16(l.CheckInt(3))
	case "whim":
		e.roll1 = int16(l.CheckInt(3))
	case "order":
		o := slices.Index(orderNames[:], lua.LString(l.CheckString(3)))
		if o < 0 {
			l.ArgError(3, fmt.Sprintf("unknown order %s", l.CheckString(3)))
		}
		e.Order = Order(o)
	case "player":
		e.Player = int8(l.CheckInt(3) - 1)
	default:
		l.RaiseError("scripts cannot change %s", name)
	}
	return 0
}
