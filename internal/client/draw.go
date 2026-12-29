package client

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"

	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/sim"
)

var (
	white  = color.RGBA{255, 255, 255, 255}
	grey   = color.RGBA{190, 190, 190, 255}
	yellow = color.RGBA{255, 220, 90, 255}
	green  = color.RGBA{40, 235, 40, 255}
	shade  = color.RGBA{0, 0, 0, 170}
)

type fonts struct{ tiny, small, body, normal, menu, large, number, title *text.GoTextFace }

func loadFonts() (fonts, error) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(gobold.TTF))
	if err != nil {
		return fonts{}, err
	}
	face := func(size float64) *text.GoTextFace { return &text.GoTextFace{Source: src, Size: size} }
	return fonts{face(13), face(16), face(18), face(22), face(30), face(48), face(40), face(74)}, nil
}

func write(dst *ebiten.Image, s string, face *text.GoTextFace, x, y float64, align text.Align, c color.Color) {
	// The outline keeps text readable on sand and rock.
	for _, o := range [...][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {0, 0}} {
		op := &text.DrawOptions{}
		op.PrimaryAlign = align
		op.GeoM.Translate(x+o[0], y+o[1])
		if o == [2]float64{} {
			op.ColorScale.ScaleWithColor(c)
		} else {
			op.ColorScale.ScaleWithColor(color.Black)
		}
		text.Draw(dst, s, face, op)
	}
}

func (g *Game) picture(i *level.Image) *ebiten.Image {
	p := g.pictures[i]
	if p == nil {
		p = g.pages[i.Page].SubImage(i.Rect).(*ebiten.Image)
		g.pictures[i] = p
	}
	return p
}

func (g *Game) put(dst *ebiten.Image, i *level.Image, x, y, opacity float64) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x-float64(i.HotX), y-float64(i.HotY))
	op.ColorScale.ScaleAlpha(float32(opacity))
	dst.DrawImage(g.picture(i), op)
}

// appear draws a picture that has only partly appeared. shown is 1 when all of it is there.
func appear(dst, p *ebiten.Image, op *ebiten.DrawImageOptions, effect level.Effect, shown float64) {
	r := p.Bounds()
	w, h := float64(r.Dx()), float64(r.Dy())
	// part draws a rectangle of the picture in its place.
	part := func(x, y, w, h int) {
		o := *op
		o.GeoM.Reset()
		o.GeoM.Translate(float64(x), float64(y))
		o.GeoM.Concat(op.GeoM)
		at := image.Rect(x, y, x+w, y+h).Add(r.Min).Intersect(r)
		dst.DrawImage(p.SubImage(at).(*ebiten.Image), &o)
	}
	switch effect {
	case level.Fade:
		op.ColorScale.ScaleAlpha(float32(shown))
	case level.Burn:
		// Measured in the original: only red is left after the first half.
		cool := float32(max(0, 2*shown-1))
		op.ColorScale.Scale(1, cool, cool, 1)
		op.ColorScale.ScaleAlpha(float32(min(1, 2*shown)))
	case level.Zoom:
		if shown <= 0 {
			return
		}
		at := op.GeoM
		op.GeoM.Reset()
		op.GeoM.Translate(-w/2, -h/2)
		op.GeoM.Scale(shown, shown)
		op.GeoM.Translate(w/2, h/2)
		op.GeoM.Concat(at)
	case level.Door:
		if open := int(w * shown); open > 0 {
			part((r.Dx()-open)/2, 0, open, r.Dy())
		}
		return
	case level.Mosaic:
		const size = 8
		for y := 0; y < r.Dy(); y += size {
			for x := 0; x < r.Dx(); x += size {
				// Every square has its own fixed moment that looks random.
				n := uint32(x/size)*0x9E3779B1 ^ uint32(y/size)*0x85EBCA77
				n = (n ^ n>>15) * 0x2C1B3C6D
				if float64(n>>16)/(1<<16) < shown {
					part(x, y, size, size)
				}
			}
		}
		return
	}
	dst.DrawImage(p, op)
}

// first returns an object's first picture in one of its animations.
func (g *Game) first(object, animation string) *level.Image {
	return g.assets.Objects[object].Animations[animation][0].Images[0]
}

func (g *Game) Draw(dst *ebiten.Image) {
	if !g.started {
		g.started = true
		defer tellStarted()
	}
	if g.screen == opening {
		g.drawIntro(dst)
	} else {
		g.draw(dst, g.screen)
		g.fadeIn(dst)
	}
}

func (g *Game) draw(dst *ebiten.Image, s screen) {
	switch s {
	case starting, titled:
		g.drawTitle(dst)
	case optioned:
		g.drawOptions(dst)
	case tuned:
		g.drawTuning(dst)
	case aboutShown:
		g.drawAbout(dst)
	case helped:
		g.drawHelp(dst)
	case planned:
		g.drawPlan(dst)
	case arranged:
		g.drawSetup(dst)
	case reported:
		g.drawReport(dst)
	case briefed:
		g.drawBriefing(dst)
	case supplied:
		g.drawSupplies(dst)
	case failed:
		g.drawRetry(dst)
	case ended:
		g.drawEnding(dst)
	case lobbied:
		g.drawLobby(dst)
	case roomed:
		g.drawRoom(dst)
	case waited:
		g.drawWait(dst)
	case prompted:
		g.drawPrompt(dst)
	default:
		g.drawMission(dst)
	}
}

// drawBattle draws the battlefield between the panels.
func (g *Game) drawBattle(dst *ebiten.Image) {
	g.drawPanels(dst, 0)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(PanelWidth, 0)
	dst.DrawImage(g.field(), op)
}

// field draws everything that takes part in the battle, on a picture of its own.
func (g *Game) field() *ebiten.Image {
	if g.view == nil {
		g.view = ebiten.NewImage(FieldWidth, FieldHeight)
	}
	dst := g.view
	dst.DrawImage(g.background, nil)

	// The rules run 50 times a second. Drawing between two ticks keeps movement smooth on any screen.
	t := g.between()
	between := func(from, to float64) float64 { return from + (to-from)*t }

	f := g.game.Frame()
	for i := range f.Sprites {
		s := &f.Sprites[i]
		x, y := between(s.PrevX, s.X), between(s.PrevY, s.Y)
		g.putSprite(dst, s, x, y, f.Mode == sim.Versus && s.Team >= 0)
	}
	for n, p := range f.Players {
		if s := f.Body(n); s != nil {
			x, y := between(s.PrevX, s.X), between(s.PrevY, s.Y)
			g.commanderSigns(dst, n, p.Bubble, x, y)
			if i := n - g.game.Slot(); g.screen == playing && !g.finale.on && i >= 0 && i < len(g.aims) && g.aims[i] > 0 {
				drawAim(dst, x, y, g.aims[i])
			}
			if i := n - g.game.Slot(); g.screen == playing && !g.finale.on && i >= 0 && i < g.game.Here() {
				if o := f.Find(p.Reach); o != nil {
					g.drawHint(dst, g.orderButton(i)+": get in", o.X, o.Y-44)
				}
			}
			if g.net != nil && n < len(g.net.names) {
				top := y - float64(heads[s.Kind])
				if _, talking := bubbles[p.Bubble]; talking {
					top = min(top, y-32) // the bubble needs the space
				}
				g.drawName(dst, g.net.names[n], x, top, g.colourOf(n))
			}
		}
	}
	return dst
}

func (g *Game) drawMission(dst *ebiten.Image) {
	if g.finale.on {
		g.drawFinale(dst)
	} else {
		g.drawBattle(dst)
		g.drawNotes(dst)
	}
	if g.mouseUser() >= 0 && g.screen == playing && !g.finale.on {
		x, y := ebiten.CursorPosition()
		vector.StrokeCircle(dst, float32(x), float32(y), 8, 2, white, true)
	}
	g.drawBattleChat(dst)
	g.drawTrouble(dst)
	if g.screen == paused {
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, shade, false)
		title := "PAUSED"
		if g.net != nil {
			title = "THE GAME GOES ON"
		}
		pen(dst, title, g.text.large, ScreenWidth/2, 230, text.AlignCenter, white)
		if n := g.missing(); n >= 0 {
			pen(dst, fmt.Sprintf("Player %d: connect gamepad %d", n+1, g.playing()[n].Device.gamepad()+1), g.text.normal, ScreenWidth/2, 286,
				text.AlignCenter, yellow)
		}
		g.drawMenu(dst, &g.menu)
	}
}

// drawHint writes what a button does right now, on a dark plate that can be read on any ground.
func (g *Game) drawHint(dst *ebiten.Image, s string, x, y float64) {
	width := text.Advance(s, g.text.small) + 16
	x = min(max(x, width/2+4), FieldWidth-width/2-4)
	y = max(y, 4)
	vector.FillRect(dst, float32(x-width/2), float32(y), float32(width), 22, color.RGBA{A: 170}, false)
	write(dst, s, g.text.small, x, y+2, text.AlignCenter, yellow)
}

// drawAim shows where a gamepad points: a dotted line in front of the commander.
func drawAim(dst *ebiten.Image, x, y float64, aim uint8) {
	sin, cos := math.Sincos(float64(aim-1) * math.Pi / 16)
	for i := range 4 {
		away := 30 + 14*float64(i)
		px, py, size := float32(x+cos*away), float32(y-sin*away), 2.2+0.5*float32(i)
		vector.FillCircle(dst, px, py, size+1.5, color.RGBA{A: 150}, true)
		vector.FillCircle(dst, px, py, size, yellow, true)
	}
}

// heads are the heights of the bodies that players have.
var heads = map[sim.Kind]int{sim.Commander: 18, sim.Tank: 20, sim.Cannon: 20}

// drawName writes a name above a head, or below the feet if there is no space above.
func (g *Game) drawName(dst *ebiten.Image, name string, x, top float64, colour color.RGBA) {
	half := text.Advance(name, g.text.tiny)/2 + 3
	y := top - 17
	if y < 2 {
		y = top + 40
	}
	write(dst, name, g.text.tiny, min(max(x, half), FieldWidth-half), y, text.AlignCenter, colour)
}

// labels are the signs P1 to P4, which tell the players at one computer apart. Online, everyone has a name.
var labels = [sim.MaxPlayers]string{"P1", "P 2", "P 3", "P 4 (2)"}

// bubbles are the animations of the order bubble.
var bubbles = map[sim.Bubble]string{sim.Asking: "stopped", sim.Told + sim.Bubble(sim.Normal): "bouncing",
	sim.Told + sim.Bubble(sim.Attack): "stand up", sim.Told + sim.Bubble(sim.Follow): "climbing",
	sim.Told + sim.Bubble(sim.Defend): "crouch down"}

func (g *Game) commanderSigns(dst *ebiten.Image, n int, bubble sim.Bubble, x, y float64) {
	if g.net == nil {
		g.put(dst, g.first(labels[n], "stopped"), x, y, 1)
	}
	if name, ok := bubbles[bubble]; ok {
		g.put(dst, g.first("Word Bubble P1", name), x+10, y-15, 1)
	}
}

func sprint(v int) string { return strconv.Itoa(v) }

// drawBattleChat shows the last messages over the battlefield for a while, with the text box below them.
func (g *Game) drawBattleChat(dst *ebiten.Image) {
	const left, width, y = PanelWidth + 18, FieldWidth - 36, ScreenHeight - 34
	most, now := chatShort, time.Now()
	visible := func(l *chatLine) float64 { return l.visible(now) }
	if g.chat.open {
		most, visible = chatOpen, func(*chatLine) float64 { return 1 }
		vector.FillRect(dst, left-8, y-4, width+16, 28, shade, false)
		write(dst, g.chatEntry(width), g.text.small, left, y, text.AlignStart, white)
	}
	lines := g.heard()
	lines = lines[max(0, len(lines)-most):]
	for len(lines) > 0 && visible(&lines[0]) == 0 {
		lines = lines[1:]
	}
	g.drawChatLines(dst, lines, left, y-4, width, 0, visible, 0.6)
}

// heard returns the messages without those of muted players.
func (g *Game) heard() []chatLine {
	lines := make([]chatLine, 0, len(g.chat.lines))
	for _, l := range g.chat.lines {
		if l.id == 0 || !g.muted[l.id] {
			lines = append(lines, l)
		}
	}
	return lines
}

// drawChatBox shows the chat next to a menu.
func (g *Game) drawChatBox(dst *ebiten.Image, y, height float64) {
	bottom := y + height
	pen(dst, "CHAT", g.text.body, sideLeft, y, text.AlignStart, orbit.label)
	vector.FillRect(dst, sideLeft, float32(y+28), sideWidth, float32(height-28), faded(color.RGBA{A: 255}, 0.45), false)
	vector.FillRect(dst, sideLeft, float32(bottom-34), sideWidth, 1, orbit.bottom, false)
	if g.chat.open {
		pen(dst, g.chatEntry(sideWidth-24), g.text.small, sideLeft+12, bottom-26, text.AlignStart, white)
	} else {
		pen(dst, "Press T to write", g.text.small, sideLeft+12, bottom-26, text.AlignStart, faded(grey, 0.6))
	}
	g.drawChatLines(dst, g.heard(), sideLeft+12, bottom-40, sideWidth-24, y+34, func(*chatLine) float64 { return 1 }, 0)
}

// chatEntry is the text box. Only the end of a long text fits.
func (g *Game) chatEntry(width float64) string {
	to := "Say: "
	if g.teamChat() {
		to = "To all (Tab: team): "
		if g.chat.team {
			to = "To your team (Tab: all): "
		}
	}
	return to + tail(g.chat.text+blink(), g.text.small, width-text.Advance(to, g.text.small))
}

// drawChatLines writes messages upwards from a position, as long as there is room. Behind them is a plate, which is as dark
// as told.
func (g *Game) drawChatLines(dst *ebiten.Image, lines []chatLine, x, y, width, top float64, visible func(*chatLine) float64,
	plate float64) {
	const height = 22
	face := g.text.small
	for i := len(lines) - 1; i >= 0; i-- {
		l := &lines[i]
		type piece struct {
			text   string
			colour color.RGBA
		}
		var sender []piece
		body := white
		switch colour := g.colourOf(l.slot); {
		case l.from == "":
			body = color.RGBA{215, 215, 215, 255}
		case l.team:
			sender = []piece{{l.from, colour}, {" (team)", green}, {": ", colour}}
		default:
			sender = []piece{{l.from, colour}, {": ", colour}}
		}
		s := ""
		for _, p := range sender {
			s += p.text
		}
		parts := wrapped(s+l.text, width, func(s string) float64 { return text.Advance(s, face) })
		if y -= height * float64(len(parts)); y < top {
			return
		}
		a := visible(l)
		for n, p := range parts {
			at, y := x, y+height*float64(n)
			if plate > 0 {
				vector.FillRect(dst, float32(x-8), float32(y), float32(text.Advance(p.text, face)+16), height, faded(color.RGBA{A: 255}, plate*a), false)
			}
			rest := p.text
			for len(sender) > 0 && rest != "" {
				after, whole := strings.CutPrefix(rest, sender[0].text)
				if !whole {
					break // the line ends within the name
				}
				fadeAt(dst, sender[0].text, face, at, y+1, text.AlignStart, sender[0].colour, a)
				at += text.Advance(sender[0].text, face)
				rest, sender = after, sender[1:]
			}
			fadeAt(dst, rest, face, at, y+1, text.AlignStart, body, a)
		}
	}
}
