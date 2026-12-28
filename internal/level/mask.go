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

func (m *Mask) Set(x, y int) {
	if x >= 0 && y >= 0 && x < m.W && y < m.H {
		m.bits[y*m.row+x>>6] |= 1 << (x & 63)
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
