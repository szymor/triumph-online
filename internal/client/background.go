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
		var page image.Image
		if b.Image != nil {
			page = a.Pages[b.Image.Page]
		}
		for y := max(0, -b.Y); y < min(b.H, l.H-b.Y); y++ {
			for x := max(0, -b.X); x < min(b.W, l.W-b.X); x++ {
				src := color.NRGBA{b.Colour[0], b.Colour[1], b.Colour[2], 255}
				if b.Image != nil {
					src = pixel(page, b.Image.Rect.Min.X+x%b.Image.Rect.Dx(), b.Image.Rect.Min.Y+y%b.Image.Rect.Dy())
				}
				if src.A == 0 {
					continue
				}
				p := dst.Pix[dst.PixOffset(b.X+x, b.Y+y):]
				if src.A == 255 && b.Opacity == 1 && !b.Or {
					p[0], p[1], p[2] = src.R, src.G, src.B
					continue
				}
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

// pixel reads the usual kind of picture directly, because a level has a million pixels.
func pixel(p image.Image, x, y int) color.NRGBA {
	if n, ok := p.(*image.NRGBA); ok {
		c := n.Pix[n.PixOffset(x, y):]
		return color.NRGBA{c[0], c[1], c[2], c[3]}
	}
	return color.NRGBAModel.Convert(p.At(x, y)).(color.NRGBA)
}
