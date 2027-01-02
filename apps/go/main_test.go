package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func mustCatalog(t *testing.T) *Catalog {
	t.Helper()
	cat, err := loadEmbeddedCatalog()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return cat
}

func TestAllScenariosAgainstExpected(t *testing.T) {
	cat := mustCatalog(t)
	if len(cat.Figures) != 5 || len(cat.Variants) != 31 {
		t.Fatalf("catalog figures=%d variants=%d, want 5/31", len(cat.Figures), len(cat.Variants))
	}
	sharedData, err := os.ReadFile(filepath.Join("..", "..", "shared", "catalog.json"))
	if err != nil {
		t.Fatalf("read shared catalog: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(sharedData), bytes.TrimSpace(catalogJSON)) {
		t.Fatalf("embedded catalog.json differs from shared/catalog.json")
	}

	entries, err := filepath.Glob(filepath.Join("..", "..", "shared", "scenarios", "*.json"))
	if err != nil {
		t.Fatalf("glob scenarios: %v", err)
	}
	if len(entries) != 6 {
		t.Fatalf("scenario count = %d, want 6", len(entries))
	}
	for _, scenarioPath := range entries {
		t.Run(filepath.Base(scenarioPath), func(t *testing.T) {
			raw, err := os.ReadFile(scenarioPath)
			if err != nil {
				t.Fatalf("read scenario: %v", err)
			}
			var sc Scenario
			if err := json.Unmarshal(raw, &sc); err != nil {
				t.Fatalf("parse scenario: %v", err)
			}
			result, err := RunScenario(cat, sc)
			if err != nil {
				t.Fatalf("run scenario: %v", err)
			}
			gotData, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			wantData, err := os.ReadFile(filepath.Join("..", "..", "shared", "expected", sc.Name+".json"))
			if err != nil {
				t.Fatalf("read expected: %v", err)
			}
			var got, want any
			if err := json.Unmarshal(gotData, &got); err != nil {
				t.Fatalf("decode result: %v", err)
			}
			if err := json.Unmarshal(wantData, &want); err != nil {
				t.Fatalf("decode expected: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("result differs from expected\ngot:  %s\nwant: %s", gotData, wantData)
			}
		})
	}
}

func TestB3S23InfiniteNegativeCoords(t *testing.T) {
	// Blinker at negative coordinates near the origin.
	cells := map[Point]bool{
		{X: -10, Y: -20}: true,
		{X: -9, Y: -20}:  true,
		{X: -8, Y: -20}:  true,
	}
	next := lifeStepMap(cells)
	want := map[Point]bool{
		{X: -9, Y: -21}: true,
		{X: -9, Y: -20}: true,
		{X: -9, Y: -19}: true,
	}
	if !reflect.DeepEqual(next, want) {
		t.Fatalf("blinker step = %v, want %v", next, want)
	}
	next2 := lifeStepMap(next)
	if !reflect.DeepEqual(next2, cells) {
		t.Fatalf("blinker period 2 failed: %v", next2)
	}

	// Block at very large negative coordinates must not be clipped.
	far := map[Point]bool{
		{X: -1000000, Y: -2000000}: true,
		{X: -999999, Y: -2000000}:  true,
		{X: -1000000, Y: -1999999}: true,
		{X: -999999, Y: -1999999}:  true,
	}
	if got := lifeStepMap(far); !reflect.DeepEqual(got, far) {
		t.Fatalf("far block changed: %v", got)
	}

	// Isolated live cell dies; empty stays empty.
	if got := lifeStepMap(map[Point]bool{{X: 5, Y: 5}: true}); len(got) != 0 {
		t.Fatalf("isolated cell did not die: %v", got)
	}
	if got := lifeStepMap(map[Point]bool{}); len(got) != 0 {
		t.Fatalf("empty world became non-empty: %v", got)
	}
}

func TestRecognitionAgeAndFireworkThreshold(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	fig := cat.Figures["glider"]
	anchor := Point{X: -200, Y: -150}
	cells := make([][2]float64, 0, len(fig.Variants[0]))
	for _, c := range fig.Variants[0] {
		cells = append(cells, [2]float64{float64(anchor.X + c[0]), float64(anchor.Y + c[1])})
	}
	eng.SetCells(cells)
	eng.Step(1)
	if len(eng.Instances) != 1 || eng.Instances[0].Figure != "glider" || eng.Instances[0].Age != 0 {
		t.Fatalf("after first step instances = %+v", eng.Instances)
	}
	if eng.Created != 1 || eng.Died != 0 {
		t.Fatalf("created=%d died=%d, want 1/0", eng.Created, eng.Died)
	}
	countFireworks := func() int {
		n := 0
		for _, ev := range eng.Events {
			if ev.Type == "firework" {
				n++
			}
		}
		return n
	}
	eng.Step(100)
	if len(eng.Instances) != 1 || eng.Instances[0].Age != 100 || countFireworks() != 0 {
		t.Fatalf("age100 instances=%+v fireworks=%d", eng.Instances, countFireworks())
	}
	eng.Step(1)
	if len(eng.Instances) != 1 || eng.Instances[0].Age != 101 || countFireworks() != 1 {
		t.Fatalf("age101 instances=%+v fireworks=%d", eng.Instances, countFireworks())
	}
	eng.Step(10)
	if countFireworks() != 1 || eng.Created != 1 || eng.Died != 0 {
		t.Fatalf("firework repeated or counters changed: fw=%d created=%d died=%d",
			countFireworks(), eng.Created, eng.Died)
	}
}

func TestBrushStrokeZoomAndUnlimitedPan(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	if eng.CamX != 512 || eng.CamY != 384 || eng.Zoom != 1 {
		t.Fatalf("start camera = (%v,%v) zoom=%v", eng.CamX, eng.CamY, eng.Zoom)
	}

	// Click at window center paints 3x3 around world (0,0), including negative cells.
	eng.Stroke([][2]float64{{512, 384}})
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			if !eng.IsAlive(x, y) {
				t.Fatalf("click missing cell (%d,%d)", x, y)
			}
		}
	}
	if len(eng.State().Cells) != 9 {
		t.Fatalf("click painted %d cells, want 9", len(eng.State().Cells))
	}

	// Fast stroke uses 2 px interpolation: continuous 3-cell-wide trail at negative coords.
	eng2 := NewEngine(cat)
	eng2.Stroke([][2]float64{{100, 100}, {300, 100}})
	for y := -19; y <= -17; y++ {
		for x := -27; x <= -13; x++ {
			if !eng2.IsAlive(x, y) {
				t.Fatalf("stroke gap at (%d,%d)", x, y)
			}
		}
	}
	if len(eng2.State().Cells) != 45 {
		t.Fatalf("stroke painted %d cells, want 45", len(eng2.State().Cells))
	}

	// Zoom keeps the world point under the cursor fixed and clamps at levels.
	sx, sy := 300.0, 200.0
	wpxBefore := (sx - eng.CamX) / eng.Zoom
	wpyBefore := (sy - eng.CamY) / eng.Zoom
	eng.ZoomAt(2, sx, sy)
	if eng.Zoom != 2.0 {
		t.Fatalf("zoom after +2 = %v, want 2.0", eng.Zoom)
	}
	if math.Abs((sx-eng.CamX)/eng.Zoom-wpxBefore) > 1e-9 ||
		math.Abs((sy-eng.CamY)/eng.Zoom-wpyBefore) > 1e-9 {
		t.Fatalf("zoom anchor moved: cam=(%v,%v) zoom=%v", eng.CamX, eng.CamY, eng.Zoom)
	}
	eng.ZoomAt(10, sx, sy)
	if eng.Zoom != 3.0 {
		t.Fatalf("zoom clamp high = %v, want 3.0", eng.Zoom)
	}
	eng.ZoomAt(-20, sx, sy)
	if eng.Zoom != 0.5 {
		t.Fatalf("zoom clamp low = %v, want 0.5", eng.Zoom)
	}
	eng.ZoomAt(1, sx, sy)
	if eng.Zoom != 0.75 {
		t.Fatalf("next zoom level = %v, want 0.75", eng.Zoom)
	}

	// Pan is unlimited in both directions.
	eng.Pan(1e6, -1e6)
	eng.Pan(-2e6, 2e6)
	wantX := eng.CamX
	if wantX == 0 || math.Abs(wantX) < 1e5 {
		t.Fatalf("pan seems clamped: cam=(%v,%v)", eng.CamX, eng.CamY)
	}
}

func TestPauseFreezesAndDrawOnPauseIsUsedOnResume(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	eng.SetCells([][2]float64{{20, 20}, {20, 21}, {21, 20}, {21, 21}})
	eng.SetPaused(true)
	eng.Step(5)
	if eng.Epochs != 0 || eng.Created != 0 || len(eng.Instances) != 0 {
		t.Fatalf("paused step was not a no-op: epochs=%d created=%d", eng.Epochs, eng.Created)
	}
	// Painting on pause changes cells immediately but not counters/epochs.
	eng.Stroke([][2]float64{{512, 384}})
	if len(eng.State().Cells) != 13 {
		t.Fatalf("cells after paused stroke = %d, want 13", len(eng.State().Cells))
	}
	eng.Step(3)
	if eng.Epochs != 0 || eng.Created != 0 {
		t.Fatalf("paused steps changed counters: epochs=%d created=%d", eng.Epochs, eng.Created)
	}
	eng.SetPaused(false)
	eng.Step(1)
	if eng.Epochs != 1 {
		t.Fatalf("epochs after resume = %d, want 1", eng.Epochs)
	}
	if eng.Created != 1 || len(eng.Instances) != 1 || eng.Instances[0].Figure != "block" {
		t.Fatalf("block not recognised after resume: created=%d instances=%+v", eng.Created, eng.Instances)
	}
	// The 3x3 painted on pause evolved on that first step (4 corner cells remain).
	for _, p := range []Point{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		if !eng.IsAlive(p.X, p.Y) {
			t.Fatalf("paused drawing was not simulated at (%d,%d)", p.X, p.Y)
		}
	}
}

func TestFireworkParticlesFormula(t *testing.T) {
	parts := FireworkParticles(7, 0)
	if len(parts) != 56 {
		t.Fatalf("particles = %d, want 56", len(parts))
	}
	wantPalette := [5]uint8{255, 217, 179, 140, 102}
	for i, c := range FireworkPalette {
		if c[0] != wantPalette[i] || c[1] != wantPalette[i] || c[2] != wantPalette[i] {
			t.Fatalf("palette[%d] = %v, want gray %d", i, c, wantPalette[i])
		}
	}
	for i := 0; i < 28; i++ {
		left, right := parts[2*i], parts[2*i+1]
		if math.Abs(left.X-24) > 1e-9 || math.Abs(left.Y-744) > 1e-9 {
			t.Fatalf("left origin i=%d: %+v", i, left)
		}
		if math.Abs(right.X-1000) > 1e-9 || math.Abs(right.Y-744) > 1e-9 {
			t.Fatalf("right origin i=%d: %+v", i, right)
		}
		if left.ColorIndex != (i+7)%5 || right.ColorIndex != (i+7)%5 {
			t.Fatalf("color idx i=%d: %d/%d", i, left.ColorIndex, right.ColorIndex)
		}
	}
	p1 := FireworkParticles(0, 1)
	for i := 0; i < 28; i++ {
		u := float64(i) / 27
		theta := -2*math.Pi/3 + (math.Pi/3)*u
		z := float64(i) * 0.6180339887
		s := 140 + 100*(z-math.Floor(z))
		vx, vy := s*math.Cos(theta), s*math.Sin(theta)
		wantLeft := FireworkParticle{X: 24 + vx, Y: 744 + vy + 120, ColorIndex: i % 5}
		wantRight := FireworkParticle{X: 1000 - vx, Y: 744 + vy + 120, ColorIndex: i % 5}
		if math.Abs(p1[2*i].X-wantLeft.X) > 1e-9 || math.Abs(p1[2*i].Y-wantLeft.Y) > 1e-9 {
			t.Fatalf("left particle i=%d = %+v, want %+v", i, p1[2*i], wantLeft)
		}
		if math.Abs(p1[2*i+1].X-wantRight.X) > 1e-9 || math.Abs(p1[2*i+1].Y-wantRight.Y) > 1e-9 {
			t.Fatalf("right particle i=%d = %+v, want %+v", i, p1[2*i+1], wantRight)
		}
	}
}

func TestCLIAndCheckOutput(t *testing.T) {
	opts, err := parseCLI([]string{"--check", "in.json", "--out", "out.json"})
	if err != nil || opts.checkPath != "in.json" || opts.outPath != "out.json" {
		t.Fatalf("parseCLI basic: %+v, %v", opts, err)
	}
	opts, err = parseCLI([]string{"--out=out.json", "--check=in.json"})
	if err != nil || opts.checkPath != "in.json" || opts.outPath != "out.json" {
		t.Fatalf("parseCLI equals: %+v, %v", opts, err)
	}
	for _, args := range [][]string{
		{"--unknown"}, {"--check", "in.json"}, {"--out", "out.json"}, {"--check"},
		{"--check", "in.json", "--out"}, {"--check", "a", "--out", "b", "extra"},
	} {
		if _, err := parseCLI(args); err == nil {
			t.Errorf("parseCLI(%v) succeeded, want error", args)
		}
	}

	dir := t.TempDir()
	scenarioPath := filepath.Join(dir, "empty.json")
	outPath := filepath.Join(dir, "out.json")
	if err := os.WriteFile(scenarioPath, []byte(`{"name":"empty","ops":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RunCheckFiles(scenarioPath, outPath); err != nil {
		t.Fatalf("RunCheckFiles: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	final := raw["final"].(map[string]any)
	camera := final["camera"].(map[string]any)
	if camera["x"].(float64) != 512 || camera["y"].(float64) != 384 || camera["zoom"].(float64) != 1 {
		t.Fatalf("initial camera = %v", camera)
	}
	if paused, ok := final["paused"].(bool); !ok || paused {
		t.Fatalf("initial paused = %v", final["paused"])
	}
	if _, ok := final["cells"].([]any); !ok {
		t.Fatalf("cells is not an array: %T", final["cells"])
	}
	if _, ok := raw["events"].([]any); !ok {
		t.Fatalf("events is not an array: %T", raw["events"])
	}
}
