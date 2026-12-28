package client

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/szymor/triumph-online/internal/campaign"
	"github.com/szymor/triumph-online/internal/sim"
)

// The briefing before a mission: the orders on the left and a map with the goals and the last results on the right.
const (
	briefingLeft   = 56
	briefingWidth  = 590
	briefingTop    = 194
	briefingBottom = 700
	briefingBar    = 60

	mapLeft  = 700
	mapWidth = 268
	mapScale = float64(mapWidth) / ScreenWidth
)

type sheet struct {
	ticks   int // since the briefing is seen
	face    *text.GoTextFace
	words   []word
	goals   []string
	marks   []mark
	letters []letter
	half    *ebiten.Image // the level in half the size
}

// mark is a unit on the map.
type mark struct {
	x, y  float64
	enemy bool
}

// orbit is the look of the planet behind the briefing.
var orbit = &look{top: arriving.top, bottom: arriving.bottom, label: arriving.label, edge: arriving.edge, motes: arriving.motes,
	hue: 95 * math.Pi / 180, saturation: 0.55, light: 0.4, red: 1, blue: 1}

var (
	friend = color.RGBA{110, 200, 255, 255}
	enemy  = color.RGBA{255, 84, 64, 255}
)

// markers are the units that the map shows.
var markers = map[string]bool{"Commander1": false, "Troop": false, "Tank": false, "cannon": false, "ground bot": false,
	"Krate Ground Bug": true, "Egg": true}

// names are the words that the briefings, which are written in capitals, need with a capital letter.
var names = strings.NewReplacer("brodiak empire", "Brodiak Empire", "brodiaks", "Brodiaks", "zala quadrant", "Zala Quadrant",
	"earth force", "Earth Force", "united nations space defense squads", "United Nations Space Defense Squads",
	"kratte", "Kratte")

// sentences turns a text in capitals into normal sentences.
func sentences(s string) string {
	out := []rune(names.Replace(strings.ToLower(s)))
	first := true
	for i, r := range out {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if first {
				out[i] = unicode.ToUpper(r)
			}
			first = false
		case r == '.' || r == '!' || r == '?' || r == '\n':
			first = true
		}
	}
	return string(out)
}

// newSheet lays out the briefing of the loaded mission.
func (g *Game) newSheet() sheet {
	s := sheet{}
	for _, t := range goals(g.orders) {
		s.goals = append(s.goals, sentences(t))
	}
	var paragraphs []string
	for _, p := range strings.Split(goal.ReplaceAllString(sentences(g.orders), ""), "\n") {
		if p = strings.TrimSpace(p); p != "" {
			paragraphs = append(paragraphs, p)
		}
	}
	// Short orders are written in larger letters.
	for _, s.face = range []*text.GoTextFace{g.text.normal, g.text.body} {
		s.words = nil
		y := float64(briefingTop)
		for _, p := range paragraphs {
			var words []word
			words, y = justified(p, s.face, briefingLeft, y, briefingWidth)
			s.words = append(s.words, words...)
			y += s.face.Size * 0.7
		}
		if y <= briefingBottom {
			break
		}
	}
	for _, o := range g.level.Objects {
		x, y := float64(o.X), float64(o.Y)
		if hostile, ok := markers[o.Object]; ok && x > 0 && y > 0 && x < ScreenWidth && y < ScreenHeight {
			s.marks = append(s.marks, mark{x, y, hostile})
		}
	}
	return s
}

func (g *Game) drawBriefing(dst *ebiten.Image) {
	s := &g.sheet
	t := float64(s.ticks) / sim.TicksPerSecond
	if g.screen == briefed {
		t += min(1.0/sim.TicksPerSecond, time.Since(g.updated).Seconds())
	}
	g.camera(dst, g.scene(scenePlanet), orbit, 1, 1.25+0.08*math.Sin(t*0.07), ScreenWidth/2+90*math.Sin(t*0.05), ScreenHeight/2)
	orbit.drift(dst, t, 0.6)
	bars(dst, briefingBar)

	// The title
	if s.letters == nil {
		s.letters = cast(strings.ToUpper(g.level.Name), orbit, g.text.large)
	}
	write := func(s string, face *text.GoTextFace, x, y float64, align text.Align, c color.RGBA, at float64) {
		fadeAt(dst, s, face, x, y, align, c, part(t, at, at+0.3))
	}
	write(fmt.Sprintf("MISSION %d OF %d", g.campaign.Mission, campaign.Missions), g.text.body, briefingLeft, 84, text.AlignStart, orbit.label, 0)
	gap := 3 + 10*(1-ease(part(t, 0.1, 1.2)))
	drawLetters(dst, s.letters, briefingLeft-2, 102, gap, t-0.1, 1)
	vector.FillRect(dst, briefingLeft, 170, float32((mapLeft+mapWidth-briefingLeft)*ease(part(t, 0.2, 1))), 2, orbit.bottom, false)

	// The orders
	for _, w := range s.words {
		at := 0.3 + 0.0012*(w.y-briefingTop)
		p := part(t, at, at+0.35)
		fadeAt(dst, w.text, s.face, w.x+10*(1-ease(p)), w.y, text.AlignStart, white, p)
	}

	y := g.drawMap(dst, t)
	heading := func(s string, at float64) {
		write(s, g.text.body, mapLeft, y, text.AlignStart, orbit.label, at)
		y += 26
	}
	heading("OBJECTIVES", 0.7)
	for i, o := range s.goals {
		at := 0.8 + 0.15*float64(i)
		p := float32(part(t, at, at+0.3))
		vector.FillRect(dst, mapLeft+1, float32(y+7), 7*p, 7, orbit.bottom, false)
		for _, l := range wrapped(o, mapWidth-20, func(s string) float64 { return text.Advance(s, g.text.body) }) {
			write(l.text, g.text.body, mapLeft+20, y, text.AlignStart, white, at)
			y += 22
		}
		y += 3
	}
	if g.campaign.Mission > 1 {
		y += 9
		heading("LAST MISSION", 0.9)
		last := g.campaign.Last
		for i, r := range []number{{"Bug kills", last.Kills}, {"Troops lost", last.TroopsLost},
			{"Commanders lost", last.CommandersLost}, {"Merits", last.Merits()}, {"Total merits", g.campaign.Merits}} {
			at := 1 + 0.08*float64(i)
			c := white
			if i == 4 {
				y += 5
				vector.FillRect(dst, mapLeft, float32(y-3), mapWidth*float32(ease(part(t, at, at+0.4))), 1, orbit.bottom, false)
				c = yellow
			}
			value := math.Round(float64(r.value) * ease(part(t, at, at+0.6)))
			write(r.label, g.text.body, mapLeft, y, text.AlignStart, c, at)
			write(fmt.Sprintf("%.0f", value), g.text.body, mapLeft+mapWidth, y, text.AlignEnd, c, at)
			y += 22
		}
	}
	write("Press any key to begin", g.text.small, ScreenWidth/2, ScreenHeight-40, text.AlignCenter, grey, 1)
	vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, faded(color.RGBA{A: 255}, 1-part(t, 0, 0.35)), false)
}

// drawMap draws the level from above with the known units and returns the position below it.
func (g *Game) drawMap(dst *ebiten.Image, t float64) float64 {
	const (
		top    = briefingTop
		height = ScreenHeight * mapScale
	)
	tall := float32(height)
	shown := part(t, 0.3, 0.8)
	if g.sheet.half == nil {
		// Two steps keep the small picture smooth.
		g.sheet.half = ebiten.NewImage(ScreenWidth/2, ScreenHeight/2)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(0.5, 0.5)
		g.sheet.half.DrawImage(g.background, op)
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(2*mapScale, 2*mapScale)
	op.GeoM.Translate(mapLeft, top)
	op.ColorScale.Scale(0.78, 0.76, 0.84, 1)
	op.ColorScale.ScaleAlpha(float32(shown))
	dst.DrawImage(g.sheet.half, op)
	for i := 1; i < 8; i++ {
		c := faded(friend, 0.13*shown)
		vector.FillRect(dst, float32(mapLeft+mapWidth*i/8), top, 1, tall, c, false)
		if i < 6 {
			vector.FillRect(dst, mapLeft, float32(top+height*float64(i)/6), mapWidth, 1, c, false)
		}
	}

	// A scan goes over the map again and again, and the units light up when it passes.
	scan := math.Mod(max(0, t-0.6)/3.2, 1) * 1.15
	if shown == 1 {
		for i := range 24 {
			if x := scan*mapWidth - float64(i); x >= 0 && x < mapWidth {
				vector.FillRect(dst, float32(mapLeft+x), top, 1, tall, faded(friend, 0.35*(1-float64(i)/24)), false)
			}
		}
	}
	for _, m := range g.sheet.marks {
		c, size := friend, float32(3)
		if m.enemy {
			c = enemy
		}
		x, y := mapLeft+m.x*mapScale, top+m.y*mapScale
		since := scan - m.x/ScreenWidth
		glow := 0.0
		if since > 0 && since < 0.3 {
			glow = 1 - since/0.3
			size += float32(2 * glow)
		}
		vector.FillRect(dst, float32(x)-size/2, float32(y)-size/2, size, size, faded(mix(c, white, 0.6*glow), shown), false)
	}

	// The corners of the frame
	c := faded(orbit.bottom, shown)
	out := 5 + 14*(1-ease(part(t, 0.3, 0.9)))
	x0, y0, x1, y1 := float32(mapLeft-out), float32(top-out), float32(mapLeft+mapWidth+out), float32(top+height+out)
	const long, wide = 22, 2
	for _, p := range [][4]float32{{x0, y0, long, wide}, {x0, y0, wide, long}, {x1 - long, y0, long, wide}, {x1 - wide, y0, wide, long},
		{x0, y1 - wide, long, wide}, {x0, y1 - long, wide, long}, {x1 - long, y1 - wide, long, wide}, {x1 - wide, y1 - long, wide, long}} {
		vector.FillRect(dst, p[0], p[1], p[2], p[3], c, false)
	}
	return top + height + 20
}
