package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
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
	colorGrid       = 0x262626
	colorCell       = 0xFFFFFF
	colorText       = 0xFFFFFF
)

var textUniform = image.NewUniform(color.RGBA{0xFF, 0xFF, 0xFF, 0xFF})

type fireworkAnim struct {
	Start time.Duration
	Epoch int
}

type journalEntry struct {
	Epoch int
	Name  string
}

type Game struct {
	eng         *Engine
	cat         *Catalog
	hudFace     font.Face
	journalFace font.Face
	pixel       *ebiten.Image

	leftLastX, leftLastY int
	leftActive           bool
	rightWasDown         bool
	panLastX, panLastY   int

	lastTime  time.Time
	haveTime  bool
	tickAccum time.Duration
	animTime  time.Duration

	fireworks []fireworkAnim
	journal   []journalEntry
}

func NewGame(cat *Catalog, hudFace, journalFace font.Face) *Game {
	return &Game{
		eng:         NewEngine(cat),
		cat:         cat,
		hudFace:     hudFace,
		journalFace: journalFace,
	}
}

const tickInterval = TickMs * time.Millisecond

func wheelSteps(yoff float64) int {
	if yoff == 0 {
		return 0
	}
	return int(math.Round(yoff))
}

func (g *Game) Update() error {
	now := time.Now()
	if !g.haveTime {
		g.haveTime = true
		g.lastTime = now
	}
	dt := now.Sub(g.lastTime)
	g.lastTime = now

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if g.eng.Paused {
			// Resume: restart the 200 ms timer from this moment, no catch-up.
			g.eng.SetPaused(false)
			g.tickAccum = 0
			dt = 0
		} else {
			g.eng.SetPaused(true)
			dt = 0
		}
	}

	g.handleInput()

	if g.eng.Paused {
		return nil
	}
	if dt > time.Second {
		// Skip catch-up steps after a long stall, keeping the phase remainder.
		g.tickAccum = dt % tickInterval
	} else {
		g.tickAccum += dt
	}
	if dt > 0 {
		g.animTime += dt
	}
	for g.tickAccum >= tickInterval {
		g.tickAccum -= tickInterval
		g.stepOnce()
	}
	g.pruneFireworks()
	return nil
}

func (g *Game) handleInput() {
	x, y := ebiten.CursorPosition()
	fx, fy := float64(x), float64(y)

	// Mouse wheel zoom works at any time, including on pause and while panning.
	_, yoff := ebiten.Wheel()
	if steps := wheelSteps(yoff); steps != 0 {
		g.eng.ZoomAt(steps, fx, fy)
	}

	rightDown := ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight)
	if rightDown {
		if !g.rightWasDown {
			g.panLastX, g.panLastY = x, y
		}
		dx, dy := x-g.panLastX, y-g.panLastY
		if dx != 0 || dy != 0 {
			g.eng.Pan(float64(dx), float64(dy))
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
		g.eng.PaintScreenPoint(fx, fy)
	} else if g.leftActive && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if x != g.leftLastX || y != g.leftLastY {
			g.eng.Stroke([][2]float64{
				{float64(g.leftLastX), float64(g.leftLastY)},
				{fx, fy},
			})
			g.leftLastX, g.leftLastY = x, y
		}
	} else if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		g.leftActive = false
	}
}

func (g *Game) stepOnce() {
	before := len(g.eng.Events)
	g.eng.Step(1)
	for _, ev := range g.eng.Events[before:] {
		switch ev.Type {
		case "created":
			name := g.cat.Names[ev.Figure]
			if name == "" {
				name = ev.Figure
			}
			g.journal = append(g.journal, journalEntry{Epoch: ev.Epoch, Name: name})
		case "firework":
			g.fireworks = append(g.fireworks, fireworkAnim{Start: g.animTime, Epoch: ev.Epoch})
		}
	}
}

func (g *Game) pruneFireworks() {
	kept := g.fireworks[:0]
	for _, a := range g.fireworks {
		if (g.animTime - a.Start).Seconds() < FireworkDuration {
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
	g.drawFireworks(screen)
	g.drawHUD(screen)
	g.drawJournal(screen)
}

func (g *Game) drawWorld(screen *ebiten.Image) {
	cs := float64(Cell) * g.eng.Zoom
	camX, camY := g.eng.CamX, g.eng.CamY

	// Infinite grid across the whole window, anchored to world coordinates.
	x0 := int(math.Floor((0 - camX) / cs))
	x1 := int(math.Ceil((float64(ViewW) - camX) / cs))
	for wx := x0; wx <= x1; wx++ {
		x := camX + float64(wx)*cs
		g.fillHex(screen, x, 0, 1, ViewH, colorGrid)
	}
	y0 := int(math.Floor((0 - camY) / cs))
	y1 := int(math.Ceil((float64(ViewH) - camY) / cs))
	for wy := y0; wy <= y1; wy++ {
		y := camY + float64(wy)*cs
		g.fillHex(screen, 0, y, ViewW, 1, colorGrid)
	}

	// Live cells: 16*zoom square, inset 1 px on all sides.
	side := cs - 2
	for p := range g.eng.cells {
		sx := camX + float64(p.X)*cs
		sy := camY + float64(p.Y)*cs
		if sx+cs <= 0 || sx >= ViewW || sy+cs <= 0 || sy >= ViewH {
			continue
		}
		g.fillHex(screen, sx+1, sy+1, side, side, colorCell)
	}
}

func (g *Game) drawFireworks(screen *ebiten.Image) {
	for _, a := range g.fireworks {
		t := (g.animTime - a.Start).Seconds()
		if t < 0 || t >= FireworkDuration {
			continue
		}
		for _, p := range FireworkParticles(a.Epoch, t) {
			c := FireworkPalette[p.ColorIndex]
			g.fillRectRGB(screen, p.X-2, p.Y-2, 4, 4, c[0], c[1], c[2])
		}
	}
}

func (g *Game) drawHUD(screen *ebiten.Image) {
	g.fillHex(screen, 0, 0, ViewW, 44, colorBackground)
	text := fmt.Sprintf("Создано: %d   Погибло: %d   Эпох: %d",
		g.eng.Created, g.eng.Died, g.eng.Epochs)
	if g.eng.Paused {
		text += "   ПАУЗА"
	}
	ascent := g.hudFace.Metrics().Ascent.Ceil()
	drawText(screen, g.hudFace, text, 16, 12+ascent)
}

func (g *Game) drawJournal(screen *ebiten.Image) {
	entries := g.journal
	if len(entries) == 0 {
		return
	}
	if len(entries) > 10 {
		entries = entries[len(entries)-10:]
	}
	type row struct {
		text  string
		width int
		top   int
	}
	rows := make([]row, 0, len(entries))
	maxW := 0
	for i, en := range entries {
		text := fmt.Sprintf("эпоха %d — %s", en.Epoch, en.Name)
		w := font.MeasureString(g.journalFace, text).Ceil()
		rows = append(rows, row{text: text, width: w, top: 12 + 20*i})
		if w > maxW {
			maxW = w
		}
	}
	panelLeft := 1008 - maxW - 4
	if panelLeft < 0 {
		panelLeft = 0
	}
	panelTop := 8
	panelBottom := 12 + 20*len(rows)
	g.fillHex(screen, float64(panelLeft), float64(panelTop),
		float64(1012-panelLeft), float64(panelBottom-panelTop), colorBackground)

	ascent := g.journalFace.Metrics().Ascent.Ceil()
	for _, r := range rows {
		drawText(screen, g.journalFace, r.text, 1008-r.width, r.top+ascent)
	}
}

func drawText(dst *ebiten.Image, face font.Face, text string, x, baseline int) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  textUniform,
		Face: face,
		Dot:  fixed.P(x, baseline),
	}
	d.DrawString(text)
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
	journalFace, err := opentype.NewFace(ttf, &opentype.FaceOptions{Size: 14, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось создать шрифт 14 px: %v\n", err)
		return 1
	}
	cat, err := loadEmbeddedCatalog()
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось загрузить каталог: %v\n", err)
		return 1
	}

	game := NewGame(cat, hudFace, journalFace)
	ebiten.SetWindowTitle("Life — Go")
	ebiten.SetWindowSize(ViewW, ViewH)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeDisabled)
	if err := ebiten.RunGame(game); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка окна: %v\n", err)
		return 1
	}
	return 0
}
