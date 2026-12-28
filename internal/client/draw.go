package client

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"

	"github.com/szymor/triumph-online/internal/level"
	"github.com/szymor/triumph-online/internal/session"
	"github.com/szymor/triumph-online/internal/sim"
)

var (
	white  = color.RGBA{255, 255, 255, 255}
	grey   = color.RGBA{190, 190, 190, 255}
	yellow = color.RGBA{255, 220, 90, 255}
	green  = color.RGBA{40, 235, 40, 255}
	shade  = color.RGBA{0, 0, 0, 170}
)

type fonts struct{ small, body, normal, menu, large *text.GoTextFace }

func loadFonts() (fonts, error) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(gobold.TTF))
	if err != nil {
		return fonts{}, err
	}
	face := func(size float64) *text.GoTextFace { return &text.GoTextFace{Source: src, Size: size} }
	return fonts{face(16), face(18), face(22), face(30), face(48)}, nil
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

// banner remembers since when the result of a game is shown.
type banner struct {
	game session.Game
	from int // tick
}

// putBanner writes the result of the mission in the original's letters.
func (g *Game) putBanner(dst *ebiten.Image, f *sim.Frame, object string, x, y float64) {
	if g.banner.game != g.game {
		g.banner = banner{g.game, f.Tick}
	}
	o := g.assets.Objects[object]
	i := g.first(object, "stopped")
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x-float64(i.HotX), y-float64(i.HotY))
	const ms = 1000 / sim.TicksPerSecond
	age, left := (f.Tick-g.banner.from)*ms, (g.banner.from+sim.BannerTicks-f.Tick)*ms
	switch in, out := o.FadeIn, o.FadeOut; {
	case in != nil && age < in.MS:
		appear(dst, g.picture(i), op, in.Effect, float64(age)/float64(in.MS))
	case out != nil && left < out.MS:
		appear(dst, g.picture(i), op, out.Effect, float64(left)/float64(out.MS))
	default:
		dst.DrawImage(g.picture(i), op)
	}
}

// first returns an object's first picture in one of its animations.
func (g *Game) first(object, animation string) *level.Image {
	return g.assets.Objects[object].Animations[animation][0].Images[0]
}

func (g *Game) Draw(dst *ebiten.Image) {
	if g.screen != opening {
		g.draw(dst, g.screen)
		return
	}
	// Only a strip in the middle is seen. Drawing on a part of the picture leaves the rest black.
	shown, part := opening, float64(g.opened.ticks-closingTicks)/openingTicks
	if g.opened.next != nil {
		shown, part = g.opened.from, 1-float64(g.opened.ticks)/closingTicks
	}
	if half := int(part * ScreenWidth / 2); half > 0 {
		strip := image.Rect(ScreenWidth/2-half, 0, ScreenWidth/2+half, ScreenHeight)
		g.draw(dst.SubImage(strip).(*ebiten.Image), shown)
	}
}

func (g *Game) draw(dst *ebiten.Image, s screen) {
	switch s {
	case starting:
		dst.DrawImage(g.scene(sceneTitle), nil)
		write(dst, "Press any key", g.text.menu, ScreenWidth/2, 560, text.AlignCenter, yellow)
	case titled:
		dst.DrawImage(g.scene(sceneTitle), nil)
		g.drawMenu(dst, &g.menu)
	case optioned:
		g.drawOptions(dst)
	case helped:
		g.drawHelp(dst)
	case arranged:
		g.drawSetup(dst)
	case reported:
		g.drawReport(dst)
	case briefed:
		g.drawBriefing(dst)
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

func (g *Game) drawMission(dst *ebiten.Image) {
	dst.DrawImage(g.background, nil)

	// The rules run 50 times a second. Drawing between two ticks keeps movement smooth on any screen.
	t := 1.0
	if g.screen == playing {
		t = min(1, time.Since(g.updated).Seconds()*sim.TicksPerSecond)
	}
	between := func(from, to float64) float64 { return from + (to-from)*t }

	f := g.game.Frame()
	for i := range f.Sprites {
		s := &f.Sprites[i]
		x, y := between(s.PrevX, s.X), between(s.PrevY, s.Y)
		g.putSprite(dst, s, x, y, f.Mode == sim.Versus && s.Team >= 0)
	}
	for n, p := range f.Players {
		if s := f.Find(p.Commander); s != nil {
			x, y := between(s.PrevX, s.X), between(s.PrevY, s.Y)
			g.commanderSigns(dst, n, p.Bubble, x, y)
			if g.net != nil && n < len(g.net.names) {
				write(dst, g.net.names[n], g.text.small, x, y+22, text.AlignCenter, white)
			}
		}
	}
	g.hud(dst)
	if g.settings.Mouse && g.screen == playing {
		x, y := ebiten.CursorPosition()
		vector.StrokeCircle(dst, float32(x), float32(y), 8, 2, white, true)
	}
	g.drawChat(dst, ScreenHeight-34)
	g.drawTrouble(dst)
	if g.screen == paused {
		vector.FillRect(dst, 0, 0, ScreenWidth, ScreenHeight, shade, false)
		title := "PAUSED"
		if g.net != nil {
			title = "THE GAME GOES ON"
		}
		write(dst, title, g.text.large, ScreenWidth/2, 200, text.AlignCenter, yellow)
		g.drawMenu(dst, &g.menu)
	}
}

var labels = [sim.MaxPlayers]string{"P1", "P 2", "P 3", "P 4 (2)"}

// bubbles are the animations of the order bubble.
var bubbles = map[sim.Bubble]string{sim.Asking: "stopped", sim.Told + sim.Bubble(sim.Normal): "bouncing",
	sim.Told + sim.Bubble(sim.Attack): "stand up", sim.Told + sim.Bubble(sim.Follow): "climbing",
	sim.Told + sim.Bubble(sim.Defend): "crouch down"}

func (g *Game) commanderSigns(dst *ebiten.Image, n int, bubble sim.Bubble, x, y float64) {
	g.put(dst, g.first(labels[n], "stopped"), x, y, 1)
	if name, ok := bubbles[bubble]; ok {
		g.put(dst, g.first("Word Bubble P1", name), x+10, y-15, 1)
	}
}

func (g *Game) hud(dst *ebiten.Image) {
	f := g.game.Frame()
	for i, object := range [...]string{"P 5 (2)", "P 6 (2)", "P 7 (2)", "P 8", "P 9"} {
		x := [...]float64{297, 402, 506, 609, 14}[i]
		g.put(dst, g.first(object, "stopped"), x, 3, 1)
	}
	counter := g.assets.Objects["Grenades P1"].Counter
	for i := range sim.MaxPlayers {
		grenades := 0
		if i < len(f.Players) {
			grenades = int(f.Players[i].Grenades)
		}
		g.put(dst, counter.Images[grenades], [...]float64{356, 461, 565, 668}[i], 15, 1)
	}
	digits := g.assets.Objects["Counter 2"].Counter.Images
	x := 99
	for _, c := range []byte(reverse(fmt.Sprint(f.Team(g.game.Slot()).Troops))) {
		i := digits[c-'0']
		x -= i.Rect.Dx()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), float64(32-i.Rect.Dy()))
		dst.DrawImage(g.picture(i), op)
	}
	s := f.Tick / sim.TicksPerSecond
	write(dst, fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60), g.text.small, 910, 4, text.AlignStart, green)
	if g.fps {
		s := fmt.Sprintf("%.0f FPS  %.0f TPS  %d bugs", ebiten.ActualFPS(), ebiten.ActualTPS(), f.Bugs)
		if g.net != nil {
			s += fmt.Sprintf("  %d ms", g.net.conn.Delay().Milliseconds())
		}
		write(dst, s,
			g.text.small, ScreenWidth-10, 24, text.AlignEnd, white)
	}
	g.drawModeStatus(dst)
	switch result := f.Result(g.game.Slot()); {
	case result == sim.Playing:
		g.banner = banner{} // the next game can use the same connection
	case f.Mode == sim.Versus && f.Winner < 0:
		write(dst, "DRAW", g.text.large, ScreenWidth/2, 321, text.AlignCenter, yellow)
	case result == sim.Won:
		g.putBanner(dst, f, "Mission Complete", 331, 321)
	case result == sim.Lost:
		g.putBanner(dst, f, "Mission Failed", 356, 320)
	}
}

func reverse(s string) string {
	b := []byte(s)
	for i := range len(b) / 2 {
		b[i], b[len(b)-1-i] = b[len(b)-1-i], b[i]
	}
	return string(b)
}

// drawChat writes the last messages, with the text box below them.
func (g *Game) drawChat(dst *ebiten.Image, y float64) {
	if g.chat.open {
		vector.FillRect(dst, 10, float32(y-4), ScreenWidth-20, 28, shade, false)
		cursor := ""
		if time.Now().UnixMilli()/500%2 == 0 {
			cursor = "_"
		}
		to := "Say: "
		if g.teamChat() {
			to = "Say to everyone (Tab: team): "
			if g.chat.team {
				to = "Say to your team (Tab: everyone): "
			}
		}
		write(dst, to+g.chat.text+cursor, g.text.small, 18, y, text.AlignStart, white)
	}
	for i := len(g.chat.lines) - 1; i >= 0; i-- {
		l := g.chat.lines[i]
		if !g.chat.open && g.screen != lobbied && g.screen != roomed && time.Since(l.at) > chatShown {
			break
		}
		y -= 24
		s, c := l.from+": "+l.text, color.Color(yellow)
		switch {
		case l.from == "":
			s, c = l.text, grey
		case l.team:
			s, c = l.from+" (team): "+l.text, green
		}
		write(dst, s, g.text.small, 18, y, text.AlignStart, c)
	}
}
