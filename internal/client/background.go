package client

import (
	"image"
	"image/color"

	"github.com/szymor/triumph-online/internal/level"
)

// paint draws everything in a level that never changes.
func paint(a *level.Assets, l *level.Level) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, l.W, l.H))
	for i := 0; i < len(dst.Pix); i += 4 {
		copy(dst.Pix[i:], []uint8{l.Colour[0], l.Colour[1], l.Colour[2], 255})
	}
	for _, b := range l.Backdrops {
		for y := max(0, -b.Y); y < min(b.H, l.H-b.Y); y++ {
			for x := max(0, -b.X); x < min(b.W, l.W-b.X); x++ {
				src := color.NRGBA{b.Colour[0], b.Colour[1], b.Colour[2], 255}
				if b.Image != nil {
					r := b.Image.Rect
					src = color.NRGBAModel.Convert(
						a.Pages[b.Image.Page].At(r.Min.X+x%r.Dx(), r.Min.Y+y%r.Dy())).(color.NRGBA)
				}
				p := dst.Pix[dst.PixOffset(b.X+x, b.Y+y):]
				alpha := float64(src.A) / 255 * b.Opacity
				for c, v := range [3]uint8{src.R, src.G, src.B} {
					if b.Or {
						v |= p[c]
					}
					p[c] = uint8(float64(p[c])*(1-alpha) + float64(v)*alpha + 0.5)
				}
			}
		}
	}
	return dst
}
