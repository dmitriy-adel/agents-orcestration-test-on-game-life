package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const fontPath = `C:\Windows\Fonts\consola.ttf`

const (
	colorBackground = 0x000000
	colorGrid       = 0x12301F
	colorCell       = 0x00E676
	colorHUDText    = 0xFFFFFF
	colorTitleText  = 0xFFCC00
)

var (
	hudTextUniform = image.NewUniform(color.RGBA{0xFF, 0xFF, 0xFF, 0xFF})
	titleUniform   = image.NewUniform(color.RGBA{0xFF, 0xCC, 0x00, 0xFF})
)

type fireworkAnim struct {
	Start  time.Time
	Epoch  int
	Figure string
}

type Game struct {
	eng       *Engine
	cat       *Catalog
	hudFace   font.Face
	titleFace font.Face
	pixel     *ebiten.Image

	leftLastX, leftLastY int
	leftActive           bool
	rightWasDown         bool
	panLastX, panLastY   int

	lastTime  time.Time
	haveTime  bool
	tickAccum time.Duration

	fireworks []fireworkAnim
}

func NewGame(cat *Catalog, hudFace, titleFace font.Face) *Game {
	return &Game{
		eng:       NewEngine(cat),
		cat:       cat,
		hudFace:   hudFace,
		titleFace: titleFace,
	}
}

func (g *Game) Update() error {
	now := time.Now()
	g.handleInput(now)
	g.advanceClock(now)
	g.pruneFireworks(now)
	return nil
}

func (g *Game) handleInput(now time.Time) {
	x, y := ebiten.CursorPosition()
	rightDown := ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight)
	if rightDown {
		if !g.rightWasDown {
			g.panLastX, g.panLastY = x, y
		}
		dx, dy := x-g.panLastX, y-g.panLastY
		if dx != 0 || dy != 0 {
			g.eng.Pan(dx, dy)
			g.panLastX, g.panLastY = x, y
		}
		g.rightWasDown = true
		// While the right button is held the left brush does not act.
		g.leftActive = ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
		g.leftLastX, g.leftLastY = x, y
		return
	}
	g.rightWasDown = false

	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.leftActive = true
		g.leftLastX, g.leftLastY = x, y
		g.eng.PaintScreenPoint(float64(x), float64(y))
	} else if g.leftActive && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if x != g.leftLastX || y != g.leftLastY {
			g.eng.Stroke([][2]float64{
				{float64(g.leftLastX), float64(g.leftLastY)},
				{float64(x), float64(y)},
			})
			g.leftLastX, g.leftLastY = x, y
		}
	} else if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		g.leftActive = false
	}
}

const tickInterval = TickMs * time.Millisecond

func (g *Game) advanceClock(now time.Time) {
	if !g.haveTime {
		g.haveTime = true
		g.lastTime = now
		return
	}
	dt := now.Sub(g.lastTime)
	g.lastTime = now
	if dt > time.Second {
		// Skip catch-up steps after a long stall, keeping the phase remainder.
		g.tickAccum = dt % tickInterval
	} else {
		g.tickAccum += dt
	}
	for g.tickAccum >= tickInterval {
		g.tickAccum -= tickInterval
		g.stepOnce(now)
	}
}

func (g *Game) stepOnce(now time.Time) {
	before := len(g.eng.Events)
	g.eng.Step(1)
	for _, ev := range g.eng.Events[before:] {
		if ev.Type == "firework" {
			g.fireworks = append(g.fireworks, fireworkAnim{
				Start:  now,
				Epoch:  ev.Epoch,
				Figure: ev.Figure,
			})
		}
	}
}

func (g *Game) pruneFireworks(now time.Time) {
	kept := g.fireworks[:0]
	for _, a := range g.fireworks {
		elapsed := now.Sub(a.Start)
		if elapsed >= 0 && elapsed.Seconds() < FireworkDuration {
			kept = append(kept, a)
		}
	}
	g.fireworks = kept
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ViewW, ViewH
}

func (g *Game) ensurePixel(screen *ebiten.Image) {
	if g.pixel == nil {
		g.pixel = ebiten.NewImage(1, 1)
		g.pixel.Fill(color.White)
	}
}

func (g *Game) fillRectRGB(dst *ebiten.Image, x, y, w, h float64, r, gr, b uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(w, h)
	op.GeoM.Translate(x, y)
	var cs ebiten.ColorScale
	cs.Scale(float32(r)/255, float32(gr)/255, float32(b)/255, 1)
	op.ColorScale = cs
	dst.DrawImage(g.pixel, &op)
}

func hexRGB(v uint32) (uint8, uint8, uint8) {
	return uint8((v >> 16) & 0xFF), uint8((v >> 8) & 0xFF), uint8(v & 0xFF)
}

func (g *Game) fillHex(dst *ebiten.Image, x, y, w, h float64, hex uint32) {
	r, gr, b := hexRGB(hex)
	g.fillRectRGB(dst, x, y, w, h, r, gr, b)
}

func (g *Game) Draw(screen *ebiten.Image) {
	g.ensurePixel(screen)
	screen.Fill(color.Black)

	g.drawWorld(screen)
	g.drawFireworks(screen, time.Now())
	g.drawHUD(screen)
}

func (g *Game) drawWorld(screen *ebiten.Image) {
	camX, camY := g.eng.CamX, g.eng.CamY
	worldPixW, worldPixH := WorldW*Cell, WorldH*Cell

	// Grid lines on cell boundaries, clipped to the visible part of the world.
	y0 := maxInt(0, camY)
	y1 := minInt(ViewH, camY+worldPixH)
	if y0 < y1 {
		for wx := 0; wx <= WorldW; wx++ {
			sx := camX + wx*Cell
			if sx < 0 || sx >= ViewW {
				continue
			}
			g.fillHex(screen, float64(sx), float64(y0), 1, float64(y1-y0), colorGrid)
		}
	}
	x0 := maxInt(0, camX)
	x1 := minInt(ViewW, camX+worldPixW)
	if x0 < x1 {
		for wy := 0; wy <= WorldH; wy++ {
			sy := camY + wy*Cell
			if sy < 0 || sy >= ViewH {
				continue
			}
			g.fillHex(screen, float64(x0), float64(sy), float64(x1-x0), 1, colorGrid)
		}
	}

	// Live cells: 14x14 square inset 1 px inside each 16x16 cell.
	for y := 0; y < WorldH; y++ {
		sy := camY + y*Cell
		if sy+Cell <= 0 || sy >= ViewH {
			continue
		}
		row := y * WorldW
		for x := 0; x < WorldW; x++ {
			if !g.eng.cells[row+x] {
				continue
			}
			sx := camX + x*Cell
			if sx+Cell <= 0 || sx >= ViewW {
				continue
			}
			g.fillHex(screen, float64(sx+1), float64(sy+1), 14, 14, colorCell)
		}
	}
}

func (g *Game) drawFireworks(screen *ebiten.Image, now time.Time) {
	active := make([]fireworkAnim, 0, len(g.fireworks))
	times := make([]float64, 0, len(g.fireworks))
	for _, a := range g.fireworks {
		t := now.Sub(a.Start).Seconds()
		if t < 0 || t >= FireworkDuration {
			continue
		}
		active = append(active, a)
		times = append(times, t)
	}
	if len(active) == 0 {
		return
	}
	// Particles first, in launch order (oldest first).
	for idx, a := range active {
		for _, p := range FireworkParticles(a.Epoch, times[idx]) {
			c := FireworkPalette[p.ColorIndex]
			g.fillRectRGB(screen, p.X-2, p.Y-2, 4, 4, c[0], c[1], c[2])
		}
	}
	// Figure names on top, one line per active animation.
	ascent := g.titleFace.Metrics().Ascent.Ceil()
	for k, a := range active {
		name := g.cat.Names[a.Figure]
		if name == "" {
			name = a.Figure
		}
		w := font.MeasureString(g.titleFace, name).Ceil()
		drawText(screen, g.titleFace, titleUniform, name, 512-w/2, 300+28*k+ascent)
	}
}

func (g *Game) drawHUD(screen *ebiten.Image) {
	// HUD panel covers the field; it is drawn last so fireworks never cover it.
	g.fillHex(screen, 0, 0, ViewW, 44, colorBackground)
	text := fmt.Sprintf("Создано: %d   Погибло: %d   Эпох: %d",
		g.eng.Created, g.eng.Died, g.eng.Epochs)
	ascent := g.hudFace.Metrics().Ascent.Ceil()
	drawText(screen, g.hudFace, hudTextUniform, text, 16, 12+ascent)
}

func drawText(dst *ebiten.Image, face font.Face, src image.Image, text string, x, baseline int) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  src,
		Face: face,
		Dot:  fixed.P(x, baseline),
	}
	d.DrawString(text)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func runGUI() int {
	fontData, err := os.ReadFile(fontPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось прочитать шрифт %s: %v\n", fontPath, err)
		return 1
	}
	ttf, err := opentype.Parse(fontData)
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось разобрать шрифт %s: %v\n", fontPath, err)
		return 1
	}
	hudFace, err := opentype.NewFace(ttf, &opentype.FaceOptions{Size: 16, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось создать шрифт 16 px: %v\n", err)
		return 1
	}
	titleFace, err := opentype.NewFace(ttf, &opentype.FaceOptions{Size: 20, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось создать шрифт 20 px: %v\n", err)
		return 1
	}
	cat, err := loadEmbeddedCatalog()
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось загрузить каталог: %v\n", err)
		return 1
	}

	game := NewGame(cat, hudFace, titleFace)
	ebiten.SetWindowTitle("Life — Go")
	ebiten.SetWindowSize(ViewW, ViewH)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeDisabled)
	if err := ebiten.RunGame(game); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка окна: %v\n", err)
		return 1
	}
	return 0
}
