package level

// Mask marks the solid pixels of a picture, one bit each.
type Mask struct {
	W, H int
	row  int // words per row
	bits []uint64
}

func NewMask(w, h int) Mask {
	// The spare word lets Overlap read past the last pixel of a row.
	row := (w+63)/64 + 1
	return Mask{w, h, row, make([]uint64, row*h)}
}

func (m *Mask) Set(x, y int, solid bool) {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return
	}
	if word := &m.bits[y*m.row+x>>6]; solid {
		*word |= 1 << (x & 63)
	} else {
		*word &^= 1 << (x & 63)
	}
}

func (m *Mask) At(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.W && y < m.H && m.bits[y*m.row+x>>6]>>(x&63)&1 != 0
}

// Overlap reports whether both masks have a solid pixel in the same place
// when b's top left corner is at (dx, dy) of m.
func (m *Mask) Overlap(b *Mask, dx, dy int) bool {
	if dx < 0 {
		m, b, dx, dy = b, m, -dx, -dy
	}
	if dx >= m.W {
		return false
	}
	shift, first := uint(dx&63), dx>>6
	words := min(m.row-1-first, b.row)
	for y := max(0, dy); y < min(m.H, dy+b.H); y++ {
		mr := m.bits[y*m.row+first:]
		br := b.bits[(y-dy)*b.row:]
		for i := range words {
			if (mr[i]>>shift|mr[i+1]<<(64-shift))&br[i] != 0 {
				return true
			}
		}
	}
	return false
}

// Clone returns a copy that can be changed on its own.
func (m *Mask) Clone() Mask {
	c := *m
	c.bits = append([]uint64(nil), m.bits...)
	return c
}

// CopyFrom makes m the same as another mask of the same size.
func (m *Mask) CopyFrom(o *Mask) { copy(m.bits, o.bits) }

// Stamp adds b's solid pixels, with b's top left corner at (x, y).
func (m *Mask) Stamp(b *Mask, x, y int) {
	for by := range b.H {
		for bx := range b.W {
			if b.At(bx, by) {
				m.Set(x+bx, y+by, true)
			}
		}
	}
}
