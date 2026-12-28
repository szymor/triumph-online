// Package level loads the game's images, objects and levels.
package level

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"strconv"
)

// Directions is the number of directions an object can face. 0 is right, 8 up.
const Directions = 32

// Image is one picture of the sprite pages.
type Image struct {
	Number           int
	Page             int
	Rect             image.Rectangle // on the page
	HotX, HotY       int             // the point that is placed at the object's position
	ActionX, ActionY int             // where shots start
	Mask             Mask
}

// Sequence is an animation in one direction.
type Sequence struct {
	Speed  int // percent of one image per tick
	Repeat int // 0 means for ever
	BackTo int
	Images []*Image
}

// Animation has a sequence for every direction. Directions that the original
// did not draw use the nearest one that it did.
type Animation [Directions]*Sequence

type Step struct{ Speed, DX, DY, Pause int }

type Counter struct {
	Start, Min, Max int
	Style           string
	Images          []*Image
}

// Object describes a kind of unit, shot, item or display.
type Object struct {
	Name         string
	Speed        int // in 1/8 pixels per tick
	Deceleration int
	Directions   uint32 // possible starting directions
	Steps        []Step
	Loops        bool
	BackAndForth bool
	Opacity      float64
	Animations   map[string]*Animation
	FadeIn       *Transition // nil if it simply appears
	FadeOut      *Transition
	Counter      *Counter
	Text         []string
}

// Effect is a way to appear or disappear.
type Effect uint8

const (
	NoEffect Effect = iota
	Fade            // turns transparent
	Zoom            // shrinks to its centre
	Mosaic          // vanishes in small squares
	Door            // closes from the sides
	Burn            // turns red, then transparent
	Effects
)

var effectNames = map[string]Effect{"fade": Fade, "zoom": Zoom, "mosaic": Mosaic, "door": Door, "burn": Burn}

type Transition struct {
	Effect Effect
	MS     int
}

func (t *Transition) UnmarshalJSON(b []byte) error {
	var src struct {
		Effect string
		MS     int
	}
	if err := json.Unmarshal(b, &src); err != nil {
		return err
	}
	t.Effect, t.MS = effectNames[src.Effect], src.MS
	if t.Effect == NoEffect || t.MS <= 0 {
		return fmt.Errorf("bad transition %s", b)
	}
	return nil
}

// Assets holds everything that is shared between levels.
type Assets struct {
	Images  map[int]*Image
	Objects map[string]*Object
	Pages   []image.Image
}

type Backdrop struct {
	X, Y    int
	Image   *Image // nil for a plain colour
	Colour  [3]uint8
	W, H    int
	Opacity float64
	Or      bool // combine the colour bits with what is behind
}

type Placement struct {
	Object string
	X, Y   int
}

type Level struct {
	Name      string
	Number    int // the mission's place in the campaign, or 0 for other screens
	W, H      int
	Music     string
	Colour    [3]uint8
	Backdrops []Backdrop
	Objects   []Placement
	Templates []string // objects that only the rules create
	Solid     Mask
}

func read(fsys fs.FS, name string, v any) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// LoadAssets reads the images and objects.
func LoadAssets(fsys fs.FS) (*Assets, error) {
	a := &Assets{Images: map[int]*Image{}, Objects: map[string]*Object{}}

	var images map[int][9]int
	if err := read(fsys, "images.json", &images); err != nil {
		return nil, err
	}
	pages := 0
	for _, i := range images {
		pages = max(pages, i[0]+1)
	}
	for n := range pages {
		f, err := fsys.Open(fmt.Sprintf("sprites-%d.png", n))
		if err != nil {
			return nil, err
		}
		page, err := png.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("sprites-%d.png: %w", n, err)
		}
		a.Pages = append(a.Pages, page)
	}
	for id, i := range images {
		img := &Image{Number: id, Page: i[0], Rect: image.Rect(i[1], i[2], i[1]+i[3], i[2]+i[4]),
			HotX: i[5], HotY: i[6], ActionX: i[7], ActionY: i[8], Mask: NewMask(i[3], i[4])}
		page := a.Pages[i[0]]
		for y := range i[4] {
			for x := range i[3] {
				if _, _, _, alpha := page.At(i[1]+x, i[2]+y).RGBA(); alpha != 0 {
					img.Mask.Set(x, y, true)
				}
			}
		}
		a.Images[id] = img
	}
	return a, a.loadObjects(fsys)
}

// LoadNumber reads the level of a mission.
func (a *Assets) LoadNumber(fsys fs.FS, n int) (*Level, error) {
	names, err := fs.Glob(fsys, fmt.Sprintf("levels/%d-*.json", n))
	if err != nil {
		return nil, err
	}
	if len(names) != 1 {
		return nil, fmt.Errorf("found %d levels for mission %d", len(names), n)
	}
	return a.Load(fsys, names[0])
}

func (a *Assets) images(ids []int) ([]*Image, error) {
	out := make([]*Image, len(ids))
	for n, id := range ids {
		if out[n] = a.Images[id]; out[n] == nil {
			return nil, fmt.Errorf("no image %d", id)
		}
	}
	return out, nil
}

func (a *Assets) loadObjects(fsys fs.FS) error {
	var objects map[string]struct {
		Name     string
		Opacity  *float64
		Text     []string
		Movement struct {
			Speed, Deceleration int
			Directions          uint32
			Steps               [][4]int
			Loops, BackAndForth bool
		}
		FadeIn, FadeOut *Transition
		Animations      map[string]map[string]struct {
			Speed          [2]int
			Repeat, BackTo int
			Images         []int
		}
		Counter *struct {
			Start, Min, Max int
			Style           string
			Images          []int
		}
	}
	if err := read(fsys, "objects.json", &objects); err != nil {
		return err
	}
	for key, src := range objects {
		o := &Object{Name: src.Name, Speed: src.Movement.Speed, Deceleration: src.Movement.Deceleration,
			Directions: src.Movement.Directions, Loops: src.Movement.Loops,
			BackAndForth: src.Movement.BackAndForth, Opacity: 1, Text: src.Text, Animations: map[string]*Animation{},
			FadeIn: src.FadeIn, FadeOut: src.FadeOut}
		if src.Opacity != nil {
			o.Opacity = *src.Opacity
		}
		for _, s := range src.Movement.Steps {
			o.Steps = append(o.Steps, Step{s[0], s[1], s[2], s[3]})
		}
		for name, directions := range src.Animations {
			anim := &Animation{}
			for direction, s := range directions {
				d, err := strconv.Atoi(direction)
				if err != nil || d < 0 || d >= Directions {
					return fmt.Errorf("object %s: bad direction %q", key, direction)
				}
				images, err := a.images(s.Images)
				if err != nil {
					return fmt.Errorf("object %s: %w", key, err)
				}
				anim[d] = &Sequence{s.Speed[1], s.Repeat, s.BackTo, images}
			}
			o.Animations[name] = anim.filled()
		}
		if c := src.Counter; c != nil {
			images, err := a.images(c.Images)
			if err != nil {
				return fmt.Errorf("object %s: %w", key, err)
			}
			o.Counter = &Counter{c.Start, c.Min, c.Max, c.Style, images}
		}
		a.Objects[key] = o
	}
	return nil
}

func (a *Animation) filled() *Animation {
	out := &Animation{}
	for d := range Directions {
		for off := 0; off <= Directions/2 && out[d] == nil; off++ {
			if out[d] = a[(d+off)%Directions]; out[d] == nil {
				out[d] = a[(d-off+Directions)%Directions]
			}
		}
	}
	return out
}

// Load reads one level, for example "levels/1-desert-canyon.json".
func (a *Assets) Load(fsys fs.FS, name string) (*Level, error) {
	var src struct {
		Name       string
		Size       [2]int
		Background [3]uint8
		Music      string
		Backdrops  []struct {
			X, Y    int
			Image   *int
			Colour  [3]uint8
			Size    *[2]int
			Opacity *float64
			Blend   string
			Solid   string
		}
		Objects []struct {
			Object   string
			X, Y     int
			Template bool
		}
	}
	if err := read(fsys, name, &src); err != nil {
		return nil, err
	}
	l := &Level{Name: src.Name, W: src.Size[0], H: src.Size[1], Music: src.Music, Colour: src.Background,
		Solid: NewMask(src.Size[0], src.Size[1])}
	fmt.Sscanf(name, "levels/%d-", &l.Number)
	for _, b := range src.Backdrops {
		d := Backdrop{X: b.X, Y: b.Y, Colour: b.Colour, Opacity: 1, Or: b.Blend == "or"}
		if b.Image != nil {
			if d.Image = a.Images[*b.Image]; d.Image == nil {
				return nil, fmt.Errorf("%s: no image %d", name, *b.Image)
			}
			d.W, d.H = d.Image.Rect.Dx(), d.Image.Rect.Dy()
		}
		if b.Size != nil {
			d.W, d.H = b.Size[0], b.Size[1]
		}
		if b.Opacity != nil {
			d.Opacity = *b.Opacity
		}
		l.Backdrops = append(l.Backdrops, d)
		// Floor on top of a wall opens it. The caves are cut out of one big wall this way.
		for y := range d.H {
			for x := range d.W {
				if b.Solid == "box" || d.Image == nil ||
					d.Image.Mask.At(x%d.Image.Rect.Dx(), y%d.Image.Rect.Dy()) {
					l.Solid.Set(d.X+x, d.Y+y, b.Solid != "")
				}
			}
		}
	}
	for _, o := range src.Objects {
		if a.Objects[o.Object] == nil {
			return nil, fmt.Errorf("%s: no object %q", name, o.Object)
		}
		if o.Template {
			l.Templates = append(l.Templates, o.Object)
		} else {
			l.Objects = append(l.Objects, Placement{o.Object, o.X, o.Y})
		}
	}
	return l, nil
}
