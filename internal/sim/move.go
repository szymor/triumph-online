package sim

import "math"

func (w *World) overlapAt(e *Entity, x, y int, o *Entity) bool {
	a, b := w.image(e), w.image(o)
	dx := (o.px() - b.HotX) - (x - a.HotX)
	dy := (o.py() - b.HotY) - (y - a.HotY)
	return dx < a.Mask.W && dy < a.Mask.H && -dx < b.Mask.W && -dy < b.Mask.H && a.Mask.Overlap(&b.Mask, dx, dy)
}

func (w *World) overlap(a, b *Entity) bool { return w.overlapAt(a, a.px(), a.py(), b) }

func (w *World) wallAt(e *Entity, x, y int) bool {
	i := w.image(e)
	return w.solid.Overlap(&i.Mask, x-i.HotX, y-i.HotY)
}

func (w *World) onWall(e *Entity) bool { return w.wallAt(e, e.px(), e.py()) }

// outside reports whether nothing of the entity is inside the level.
func (w *World) outside(e *Entity) bool {
	i := w.image(e)
	x, y := e.px()-i.HotX, e.py()-i.HotY
	return x >= w.level.W || y >= w.level.H || x+i.Mask.W <= 0 || y+i.Mask.H <= 0
}

func (w *World) crossesEdgeAt(e *Entity, x, y int) bool {
	i := w.image(e)
	x, y = x-i.HotX, y-i.HotY
	return x < 0 || y < 0 || x+i.Mask.W > w.level.W || y+i.Mask.H > w.level.H
}

// advance moves an entity in the direction it faces.
func (w *World) advance(e *Entity) {
	step := float64(e.speed) / 256 / 8 * one
	e.x += int32(cos[e.Dir] * step)
	e.y -= int32(sin[e.Dir] * step)
	if b := e.def.brake; b > 0 {
		e.speed = max(0, e.speed-b)
	}
}

// obstacle returns the first blocker that the entity would touch at (x, y).
func (w *World) obstacle(e *Entity, x, y int, blockers []Kind) *Entity {
	for _, k := range blockers {
		for _, o := range w.units[k] {
			if o != e && !o.gone && !o.open && !(k == Advanced && o.is(crouching)) && w.overlapAt(e, x, y, o) {
				return o
			}
		}
	}
	return nil
}

// walk moves an entity that bounces off walls, the level's edges and the given kinds.
func (w *World) walk(e *Entity, blockers []Kind) {
	if e.speed == 0 {
		return
	}
	w.advance(e)
	x, y := e.px(), e.py()
	oldX, oldY := int(e.prevX>>16), int(e.prevY>>16)
	var nx, ny float64
	switch o := w.obstacle(e, x, y, blockers); {
	case !e.ghost && w.wallAt(e, x, y):
		// The way out is where a small step does not touch the wall.
		for d := 0; d < 32; d += 2 {
			if !w.wallAt(e, oldX+int(cos[d]*8), oldY-int(sin[d]*8)) {
				nx, ny = nx+cos[d], ny-sin[d]
			}
		}
	case w.crossesEdgeAt(e, x, y):
		i := w.image(e)
		left, top := x-i.HotX, y-i.HotY
		if left < 0 {
			nx = 1
		} else if left+i.Mask.W > w.level.W {
			nx = -1
		}
		if top < 0 {
			ny = 1
		} else if top+i.Mask.H > w.level.H {
			ny = -1
		}
		if nx*cos[e.Dir] > 0 || ny*-sin[e.Dir] > 0 {
			return // already on its way back in
		}
	case o != nil:
		if w.overlapAt(e, oldX, oldY, o) {
			return // they were already together, so let it leave
		}
		nx, ny = float64(oldX-o.px()), float64(oldY-o.py())
	default:
		return
	}
	e.x, e.y = e.prevX, e.prevY
	vx, vy := cos[e.Dir], -sin[e.Dir]
	if l := math.Hypot(nx, ny); l < 0.01 {
		vx, vy = -vx, -vy
	} else {
		nx, ny = nx/l, ny/l
		if dot := vx*nx + vy*ny; dot < 0 {
			vx, vy = vx-2*dot*nx, vy-2*dot*ny
		}
		if !e.ghost && w.onWall(e) {
			// Turning can push a picture into a wall. Step out of it.
			e.x += int32(nx * one)
			e.y += int32(ny * one)
		}
	}
	e.Dir = direction(vx, vy)
	if w.rand.IntN(100) < 20 {
		e.Dir = turned(e.Dir, w.rand.IntN(3)-1)
	}
}

// direction returns the nearest of the 32 directions. y points down.
func direction(x, y float64) uint8 {
	return uint8(int(math.Round(math.Atan2(-y, x)*16/math.Pi)) & 31)
}

func turned(d uint8, by int) uint8 { return uint8((int(d) + by) & 31) }

// turn faces an entity one step closer to a point.
func (e *Entity) turn(x, y int) {
	want := direction(float64(x-e.px()), float64(y-e.py()))
	switch diff := (want - e.Dir) & 31; {
	case diff == 0:
	case diff <= 16:
		e.Dir = turned(e.Dir, 1)
	default:
		e.Dir = turned(e.Dir, -1)
	}
}

// turnTo turns entities toward the newest of the targets. Everyone picks the same one, so soldiers
// concentrate their fire. Of the choices tried, this one matches recordings of the original best.
func turnTo(who, targets []*Entity) {
	if len(targets) == 0 {
		return
	}
	t := targets[len(targets)-1]
	for _, e := range who {
		e.turn(t.px(), t.py())
	}
}

// blockedAt reports whether a wall or the level's edge stops a commander at (x, y). It uses one
// picture for every direction, so that turning cannot push the commander into a wall.
func (w *World) blockedAt(x, y int) bool {
	i := w.defs[Commander].anims[stopped][8].Images[0]
	x, y = x-i.HotX, y-i.HotY
	return x < 0 || y < 0 || x+i.Mask.W > w.level.W || y+i.Mask.H > w.level.H || w.solid.Overlap(&i.Mask, x, y)
}

// steer moves a commander, sliding along whatever is in the way.
func (w *World) steer(e *Entity, dir int, blockers []Kind) {
	const max, change = 9 * 256, 3 * 256
	if dir >= 0 {
		e.speed = min(max, e.speed+change)
		e.heading = uint8(dir)
	} else if e.speed = e.speed - change; e.speed < 0 {
		e.speed = 0
	}
	if e.speed == 0 {
		return
	}
	step := float64(e.speed) / 256 / 8 * one
	dx, dy := int32(cos[e.heading]*step), -int32(sin[e.heading]*step)
	free := func(x, y int32) bool {
		px, py := int(x>>16), int(y>>16)
		if o := w.obstacle(e, px, py, blockers); o != nil && !w.overlapAt(e, e.px(), e.py(), o) {
			return false
		}
		return !w.blockedAt(px, py)
	}
	switch {
	case free(e.x+dx, e.y+dy):
		e.x, e.y = e.x+dx, e.y+dy
	case dx != 0 && free(e.x+dx, e.y):
		e.x += dx
	case dy != 0 && free(e.x, e.y+dy):
		e.y += dy
	}
}

// patrol moves an entity along a path that never ends.
func (e *Entity) patrol() {
	o := e.def.object
	if len(o.Steps) == 0 {
		return
	}
	s := o.Steps[e.step]
	length := math.Hypot(float64(s.DX), float64(s.DY))
	if e.left == 0 {
		e.left = int32(length * one)
	}
	move := min(e.left, int32(s.Speed)*(one/8))
	along := float64(move) / length
	if e.back {
		along = -along
	}
	e.x += int32(along * float64(s.DX))
	e.y += int32(along * float64(s.DY))
	if e.left -= move; e.left > 0 {
		return
	}
	last := int16(len(o.Steps) - 1)
	switch {
	case e.back && e.step == 0:
		e.back = false
	case e.back:
		e.step--
	case e.step < last:
		e.step++
	case o.BackAndForth:
		e.back = true
	default:
		e.step = 0
	}
}

// follow moves an entity along its path and reports whether it has arrived.
func (w *World) follow(e *Entity) bool {
	steps := e.def.object.Steps
	if int(e.step) >= len(steps) {
		return true
	}
	if e.pause > 0 {
		if e.pause--; e.pause > 0 {
			return false
		}
		if e.step++; int(e.step) >= len(steps) {
			return true
		}
		e.left = 0
	}
	s := steps[e.step]
	length := math.Hypot(float64(s.DX), float64(s.DY))
	if e.left == 0 {
		e.left = int32(length * one)
		e.speed = int32(s.Speed) * 256
		e.Dir = direction(float64(s.DX), float64(s.DY))
	}
	move := min(e.left, e.speed*(one/256/8))
	e.x += int32(float64(move) * float64(s.DX) / length)
	e.y += int32(float64(move) * float64(s.DY) / length)
	if e.left -= move; e.left > 0 {
		return false
	}
	if s.Pause > 0 {
		e.speed = 0
		// Measured: 50 is about five seconds.
		e.pause = int16(s.Pause * TicksPerSecond / 10)
		return false
	}
	e.step++
	return int(e.step) >= len(steps)
}
