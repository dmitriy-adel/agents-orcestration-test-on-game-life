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

func decodeJSONUseNumber(t *testing.T, data []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	return v
}

func TestEmbeddedCatalogMatchesShared(t *testing.T) {
	cat := mustCatalog(t)
	if len(cat.Figures) != 5 {
		t.Fatalf("figures = %d, want 5", len(cat.Figures))
	}
	if len(cat.Variants) != 31 {
		t.Fatalf("variants = %d, want 31", len(cat.Variants))
	}
	wantNames := map[string]string{
		"block":   "Блок",
		"blinker": "Мигалка",
		"glider":  "Планер",
		"toad":    "Жаба",
		"beacon":  "Маяк",
	}
	for id, name := range wantNames {
		if cat.Names[id] != name {
			t.Errorf("name[%s] = %q, want %q", id, cat.Names[id], name)
		}
	}
	sharedData, err := os.ReadFile(filepath.Join("..", "..", "shared", "catalog.json"))
	if err != nil {
		t.Fatalf("read shared catalog: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(sharedData), bytes.TrimSpace(catalogJSON)) {
		t.Fatalf("embedded catalog.json differs from shared/catalog.json")
	}
	sharedCat, err := parseCatalog(sharedData)
	if err != nil {
		t.Fatalf("parse shared catalog: %v", err)
	}
	if !reflect.DeepEqual(cat, sharedCat) {
		t.Fatalf("parsed embedded catalog differs from shared catalog")
	}
}

func TestAllScenariosAgainstExpected(t *testing.T) {
	cat := mustCatalog(t)
	scenarioDir := filepath.Join("..", "..", "shared", "scenarios")
	expectedDir := filepath.Join("..", "..", "shared", "expected")
	entries, err := filepath.Glob(filepath.Join(scenarioDir, "*.json"))
	if err != nil {
		t.Fatalf("glob scenarios: %v", err)
	}
	if len(entries) != 14 {
		t.Fatalf("scenario count = %d, want 14", len(entries))
	}
	for _, scenarioPath := range entries {
		name := filepath.Base(scenarioPath)
		t.Run(name, func(t *testing.T) {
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
			expectedPath := filepath.Join(expectedDir, sc.Name+".json")
			wantData, err := os.ReadFile(expectedPath)
			if err != nil {
				t.Fatalf("read expected: %v", err)
			}
			got := decodeJSONUseNumber(t, gotData)
			want := decodeJSONUseNumber(t, wantData)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("result differs from %s\ngot:  %s\nwant: %s", expectedPath, gotData, wantData)
			}
		})
	}
}

func TestGliderAgeAndFireworkThreshold(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	fig := cat.Figures["glider"]
	if len(fig.Variants) == 0 {
		t.Fatal("glider has no variants")
	}
	anchor := Point{X: 50, Y: 50}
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
		t.Fatalf("after first step created=%d died=%d", eng.Created, eng.Died)
	}
	fireworks := func() int {
		n := 0
		for _, ev := range eng.Events {
			if ev.Type == "firework" {
				n++
			}
		}
		return n
	}

	eng.Step(100)
	if len(eng.Instances) != 1 || eng.Instances[0].Age != 100 {
		t.Fatalf("at age 100 instances = %+v", eng.Instances)
	}
	if fireworks() != 0 {
		t.Fatalf("firework appeared at age 100")
	}

	eng.Step(1)
	if len(eng.Instances) != 1 || eng.Instances[0].Age != 101 {
		t.Fatalf("at age 101 instances = %+v", eng.Instances)
	}
	if fireworks() != 1 {
		t.Fatalf("fireworks at age 101 = %d, want 1", fireworks())
	}
	last := eng.SortedEvents()
	found := false
	for _, ev := range last {
		if ev.Type == "firework" {
			if ev.Age != 101 || ev.Figure != "glider" || ev.Epoch != 102 {
				t.Fatalf("unexpected firework event: %+v", ev)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no firework event recorded")
	}

	eng.Step(10)
	if fireworks() != 1 {
		t.Fatalf("firework repeated: count %d", fireworks())
	}
}

func TestUnknownGroupDoesNotChangeCounters(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	eng.SetCells([][2]float64{{10, 10}, {11, 10}})
	eng.Step(1)
	if eng.Created != 0 || eng.Died != 0 {
		t.Fatalf("created=%d died=%d, want 0/0", eng.Created, eng.Died)
	}
	if len(eng.Instances) != 0 {
		t.Fatalf("instances = %+v, want none", eng.Instances)
	}
}

func TestBlockRecognizedAndSurvives(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	eng.SetCells([][2]float64{{20, 20}, {20, 21}, {21, 20}, {21, 21}})
	eng.Step(1)
	if eng.Created != 1 || eng.Died != 0 || len(eng.Instances) != 1 {
		t.Fatalf("after step created=%d died=%d instances=%+v", eng.Created, eng.Died, eng.Instances)
	}
	eng.Step(5)
	if eng.Created != 1 || eng.Died != 0 {
		t.Fatalf("block died: created=%d died=%d", eng.Created, eng.Died)
	}
	if eng.Instances[0].Age != 5 || eng.Instances[0].X != 20 || eng.Instances[0].Y != 20 {
		t.Fatalf("block instance = %+v", eng.Instances[0])
	}
}

func TestBrushClickAndFastStroke(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	// One click at screen (100,100) with camera (-1088,-816):
	// wx=floor(1188/16)=74, wy=floor(916/16)=57; 3x3 around it.
	eng.Stroke([][2]float64{{100, 100}})
	for y := 56; y <= 58; y++ {
		for x := 73; x <= 75; x++ {
			if !eng.IsAlive(x, y) {
				t.Fatalf("cell (%d,%d) should be painted", x, y)
			}
		}
	}
	if len(eng.State().Cells) != 9 {
		t.Fatalf("click painted %d cells, want 9", len(eng.State().Cells))
	}

	// Fast stroke (100,100)->(300,100): 2 px interpolation must leave a
	// continuous 3-cell-wide trail with no gaps.
	eng2 := NewEngine(cat)
	eng2.Stroke([][2]float64{{100, 100}, {300, 100}})
	for x := 73; x <= 87; x++ {
		for y := 56; y <= 58; y++ {
			if !eng2.IsAlive(x, y) {
				t.Fatalf("stroke gap at (%d,%d)", x, y)
			}
		}
	}
	if len(eng2.State().Cells) != 45 {
		t.Fatalf("stroke painted %d cells, want 45", len(eng2.State().Cells))
	}
}

func TestPanAndCameraClamp(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	if eng.CamX != -1088 || eng.CamY != -816 {
		t.Fatalf("start camera = (%d,%d)", eng.CamX, eng.CamY)
	}
	eng.Pan(160, 80)
	if eng.CamX != -928 || eng.CamY != -736 {
		t.Fatalf("camera after pan = (%d,%d)", eng.CamX, eng.CamY)
	}
	// Paint lands under the cursor after panning: (100,100) -> (64,52).
	eng.Stroke([][2]float64{{100, 100}})
	for y := 51; y <= 53; y++ {
		for x := 63; x <= 65; x++ {
			if !eng.IsAlive(x, y) {
				t.Fatalf("post-pan paint missing (%d,%d)", x, y)
			}
		}
	}
	eng.Pan(5000, -5000)
	if eng.CamX != 864 || eng.CamY != -2240 {
		t.Fatalf("camera at top-right = (%d,%d)", eng.CamX, eng.CamY)
	}
	eng.Pan(-99999, 99999)
	if eng.CamX != -3040 || eng.CamY != 608 {
		t.Fatalf("camera at bottom-left = (%d,%d)", eng.CamX, eng.CamY)
	}
}

func TestSetCellsIgnoresOutOfWorld(t *testing.T) {
	cat := mustCatalog(t)
	eng := NewEngine(cat)
	eng.SetCells([][2]float64{{-1, 0}, {0, -1}, {200, 0}, {0, 150}, {0, 0}, {199, 149}})
	cells := eng.State().Cells
	if len(cells) != 2 || cells[0] != [2]int{0, 0} || cells[1] != [2]int{199, 149} {
		t.Fatalf("cells = %v", cells)
	}
}

func TestParseCLI(t *testing.T) {
	opts, err := parseCLI([]string{"--check", "in.json", "--out", "out.json"})
	if err != nil || opts.checkPath != "in.json" || opts.outPath != "out.json" {
		t.Fatalf("parseCLI basic: %+v, %v", opts, err)
	}
	opts, err = parseCLI([]string{"--out=out.json", "--check=in.json"})
	if err != nil || opts.checkPath != "in.json" || opts.outPath != "out.json" {
		t.Fatalf("parseCLI equals: %+v, %v", opts, err)
	}
	bad := [][]string{
		{"--unknown"},
		{"--check", "in.json"},
		{"--out", "out.json"},
		{"--check"},
		{"--check", "in.json", "--out"},
		{"--check", "a", "--out", "b", "extra"},
		{"--check", "", "--out", "b"},
	}
	for _, args := range bad {
		if _, err := parseCLI(args); err == nil {
			t.Errorf("parseCLI(%v) succeeded, want error", args)
		}
	}
}

func TestRunCheckFilesWritesUTF8AndArrays(t *testing.T) {
	cat := mustCatalog(t)
	_ = cat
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
	if _, ok := final["cells"].([]any); !ok {
		t.Fatalf("cells is not an array: %T", final["cells"])
	}
	if _, ok := final["instances"].([]any); !ok {
		t.Fatalf("instances is not an array: %T", final["instances"])
	}
	if _, ok := raw["events"].([]any); !ok {
		t.Fatalf("events is not an array: %T", raw["events"])
	}
	if _, ok := raw["snapshots"].(map[string]any); !ok {
		t.Fatalf("snapshots is not an object: %T", raw["snapshots"])
	}
}

func TestFireworkParticlesFormula(t *testing.T) {
	parts := FireworkParticles(7, 0)
	if len(parts) != 56 {
		t.Fatalf("particles = %d, want 56", len(parts))
	}
	for i := 0; i < 28; i++ {
		left := parts[2*i]
		right := parts[2*i+1]
		if math.Abs(left.X-24) > 1e-9 || math.Abs(left.Y-384) > 1e-9 {
			t.Fatalf("left origin i=%d: %+v", i, left)
		}
		if math.Abs(right.X-1000) > 1e-9 || math.Abs(right.Y-384) > 1e-9 {
			t.Fatalf("right origin i=%d: %+v", i, right)
		}
		wantIdx := (i + 7) % 7
		if left.ColorIndex != wantIdx || right.ColorIndex != wantIdx {
			t.Fatalf("color idx i=%d: %d/%d, want %d", i, left.ColorIndex, right.ColorIndex, wantIdx)
		}
	}
	// At t=1 particles must follow px=ox+s*cos(theta)*t, py=oy+s*sin(theta)*t+120.
	p1 := FireworkParticles(0, 1)
	for i := 0; i < 28; i++ {
		u := float64(i) / 27
		theta := -math.Pi/3 + (2*math.Pi/3)*u
		z := float64(i) * 0.6180339887
		s := 140 + 100*(z-math.Floor(z))
		wantLX := 24 + s*math.Cos(theta)
		wantLY := 384 + s*math.Sin(theta) + 120
		if math.Abs(p1[2*i].X-wantLX) > 1e-9 || math.Abs(p1[2*i].Y-wantLY) > 1e-9 {
			t.Fatalf("left particle i=%d = %+v, want (%v,%v)", i, p1[2*i], wantLX, wantLY)
		}
		wantRX := 1000 + s*math.Cos(theta+math.Pi)
		wantRY := 384 + s*math.Sin(theta+math.Pi) + 120
		if math.Abs(p1[2*i+1].X-wantRX) > 1e-9 || math.Abs(p1[2*i+1].Y-wantRY) > 1e-9 {
			t.Fatalf("right particle i=%d = %+v, want (%v,%v)", i, p1[2*i+1], wantRX, wantRY)
		}
	}
}
