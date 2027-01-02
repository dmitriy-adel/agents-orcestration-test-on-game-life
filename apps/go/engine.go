package main

import (
	"math"
	"sort"
)

const (
	Cell   = 16
	ViewW  = 1024
	ViewH  = 768
	TickMs = 200

	CameraStartX = 512.0
	CameraStartY = 384.0
	ZoomDefault  = 1.0

	BrushRadius = 1
	BrushStepPx = 2.0
	FireworkAge = 101
)

// ZoomLevels are the discrete mouse-wheel zoom steps from SPEC v2.
var ZoomLevels = []float64{0.5, 0.75, 1.0, 1.5, 2.0, 3.0}

// Instance is a currently tracked recognised figure.
type Instance struct {
	Figure string
	Age    int
	Cells  []Point // absolute cells at the current step
	X, Y   int     // bounding box anchor
}

// Event is a statistic or firework event emitted by a simulation step.
type Event struct {
	Epoch  int    `json:"epoch"`
	Type   string `json:"type"`
	Figure string `json:"figure"`
	Age    int    `json:"age"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

type Placement struct {
	Figure string
	X, Y   int
	Cells  []Point
	Key    string
}

// Engine is the pure deterministic Life core shared by the window and --check.
// The world is an unbounded, sparse map of live cells.
type Engine struct {
	cat   *Catalog
	cells map[Point]bool

	Epochs    int
	Created   int
	Died      int
	Instances []Instance
	Events    []Event

	CamX, CamY float64
	Zoom       float64
	Paused     bool
}

func NewEngine(cat *Catalog) *Engine {
	return &Engine{
		cat:       cat,
		cells:     make(map[Point]bool),
		Instances: make([]Instance, 0),
		Events:    make([]Event, 0),
		CamX:      CameraStartX,
		CamY:      CameraStartY,
		Zoom:      ZoomDefault,
	}
}

// SetCells makes the listed cells alive anywhere on the infinite plane.
func (e *Engine) SetCells(cells [][2]float64) {
	for _, c := range cells {
		e.cells[Point{X: int(c[0]), Y: int(c[1])}] = true
	}
}

// IsAlive reports whether a world cell is alive.
func (e *Engine) IsAlive(wx, wy int) bool {
	return e.cells[Point{X: wx, Y: wy}]
}

// PaintCell makes the 3x3 neighborhood around (wx, wy) alive; there are no borders.
func (e *Engine) PaintCell(wx, wy int) {
	for dx := -BrushRadius; dx <= BrushRadius; dx++ {
		for dy := -BrushRadius; dy <= BrushRadius; dy++ {
			e.cells[Point{X: wx + dx, Y: wy + dy}] = true
		}
	}
}

// PaintScreenPoint paints the cell under the logical screen point.
func (e *Engine) PaintScreenPoint(sx, sy float64) {
	scale := float64(Cell) * e.Zoom
	wx := int(math.Floor((sx - e.CamX) / scale))
	wy := int(math.Floor((sy - e.CamY) / scale))
	e.PaintCell(wx, wy)
}

// Stroke paints a left-button stroke through the screen points, interpolating
// each segment with steps of at most BrushStepPx screen pixels.
func (e *Engine) Stroke(points [][2]float64) {
	if len(points) == 0 {
		return
	}
	px, py := points[0][0], points[0][1]
	e.PaintScreenPoint(px, py)
	for _, q := range points[1:] {
		qx, qy := q[0], q[1]
		dx, dy := qx-px, qy-py
		dist := math.Hypot(dx, dy)
		n := int(math.Ceil(dist / BrushStepPx))
		for k := 1; k <= n; k++ {
			f := float64(k) / float64(n)
			e.PaintScreenPoint(px+dx*f, py+dy*f)
		}
		px, py = qx, qy
	}
}

// Pan moves the camera without any bounds.
func (e *Engine) Pan(dx, dy float64) {
	e.CamX += dx
	e.CamY += dy
}

// ZoomAt zooms by the given number of wheel steps around screen point (sx, sy).
// Positive delta zooms in (up), negative zooms out (down).
func (e *Engine) ZoomAt(steps int, sx, sy float64) {
	if steps == 0 {
		return
	}
	idx := 0
	best := math.Inf(1)
	for i, z := range ZoomLevels {
		if d := math.Abs(z - e.Zoom); d < best {
			best = d
			idx = i
		}
	}
	sign := 1
	if steps < 0 {
		sign = -1
	}
	n := steps
	if n < 0 {
		n = -n
	}
	for i := 0; i < n; i++ {
		ni := idx + sign
		if ni < 0 {
			ni = 0
		}
		if ni >= len(ZoomLevels) {
			ni = len(ZoomLevels) - 1
		}
		if ni == idx {
			continue
		}
		wpx := (sx - e.CamX) / e.Zoom
		wpy := (sy - e.CamY) / e.Zoom
		idx = ni
		e.Zoom = ZoomLevels[idx]
		e.CamX = sx - wpx*e.Zoom
		e.CamY = sy - wpy*e.Zoom
	}
}

func (e *Engine) SetPaused(value bool) {
	e.Paused = value
}

// Step advances the simulation by count generations; on pause it is a no-op.
func (e *Engine) Step(count int) {
	if e.Paused {
		return
	}
	for i := 0; i < count; i++ {
		e.oneStep()
	}
}

// lifeStepMap applies Conway B3/S23 to a sparse unbounded set of live cells.
func lifeStepMap(alive map[Point]bool) map[Point]bool {
	counts := make(map[Point]uint8, len(alive)*8)
	for p := range alive {
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				counts[Point{X: p.X + dx, Y: p.Y + dy}]++
			}
		}
	}
	next := make(map[Point]bool, len(alive))
	for p, n := range counts {
		if n == 3 || (n == 2 && alive[p]) {
			next[p] = true
		}
	}
	return next
}

// lifeStepCells evolves an isolated set of cells with Conway B3/S23.
func lifeStepCells(cells []Point) []Point {
	alive := make(map[Point]bool, len(cells))
	for _, p := range cells {
		alive[p] = true
	}
	next := lifeStepMap(alive)
	out := make([]Point, 0, len(next))
	for p := range next {
		out = append(out, p)
	}
	sortPoints(out)
	return out
}

// recognized finds all isolated catalog placements anywhere on the infinite world.
func (e *Engine) recognized() []Placement {
	found := make([]Placement, 0)
	foundKeys := make(map[string]bool)
	for vi := range e.cat.Variants {
		v := &e.cat.Variants[vi]
		candidates := make(map[Point]bool)
		for p := range e.cells {
			for _, c := range v.Cells {
				candidates[Point{X: p.X - c.X, Y: p.Y - c.Y}] = true
			}
		}
		for anchor := range candidates {
			ok := true
			for _, c := range v.Cells {
				if !e.cells[Point{X: anchor.X + c.X, Y: anchor.Y + c.Y}] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			for _, n := range v.Isolation {
				if e.cells[Point{X: anchor.X + n.X, Y: anchor.Y + n.Y}] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			key := placementKey(anchor, v.Cells)
			if foundKeys[key] {
				continue
			}
			foundKeys[key] = true
			cells := make([]Point, len(v.Cells))
			for i, c := range v.Cells {
				cells[i] = Point{X: anchor.X + c.X, Y: anchor.Y + c.Y}
			}
			found = append(found, Placement{
				Figure: v.Figure,
				X:      anchor.X,
				Y:      anchor.Y,
				Cells:  cells,
				Key:    key,
			})
		}
	}
	return found
}

func (e *Engine) oneStep() {
	e.cells = lifeStepMap(e.cells)
	e.Epochs++
	epoch := e.Epochs

	matched := e.recognized()
	matchedByKey := make(map[string]Placement, len(matched))
	for _, p := range matched {
		matchedByKey[p.Key] = p
	}

	claimed := make(map[string]bool, len(matched))
	survivors := make([]Instance, 0, len(e.Instances)+len(matched))
	events := make([]Event, 0)

	for _, inst := range e.Instances {
		evolved := lifeStepCells(inst.Cells)
		key := cellsKey(evolved)
		hit, ok := matchedByKey[key]
		if ok && hit.Figure == inst.Figure && !claimed[key] {
			claimed[key] = true
			age := inst.Age + 1
			survivors = append(survivors, Instance{
				Figure: hit.Figure,
				Age:    age,
				Cells:  hit.Cells,
				X:      hit.X,
				Y:      hit.Y,
			})
			if age == FireworkAge {
				events = append(events, Event{
					Epoch: epoch, Type: "firework", Figure: hit.Figure,
					Age: FireworkAge, X: hit.X, Y: hit.Y,
				})
			}
		} else {
			e.Died++
			events = append(events, Event{
				Epoch: epoch, Type: "died", Figure: inst.Figure,
				Age: inst.Age, X: inst.X, Y: inst.Y,
			})
		}
	}

	for _, p := range matched {
		if claimed[p.Key] {
			continue
		}
		e.Created++
		survivors = append(survivors, Instance{
			Figure: p.Figure,
			Age:    0,
			Cells:  p.Cells,
			X:      p.X,
			Y:      p.Y,
		})
		events = append(events, Event{
			Epoch: epoch, Type: "created", Figure: p.Figure,
			Age: 0, X: p.X, Y: p.Y,
		})
	}

	sortEvents(events)
	e.Events = append(e.Events, events...)
	sortInstances(survivors)
	e.Instances = survivors
}

func eventTypeOrder(t string) int {
	switch t {
	case "created":
		return 0
	case "died":
		return 1
	case "firework":
		return 2
	default:
		return 3
	}
}

func eventLess(a, b Event) bool {
	if a.Epoch != b.Epoch {
		return a.Epoch < b.Epoch
	}
	ta, tb := eventTypeOrder(a.Type), eventTypeOrder(b.Type)
	if ta != tb {
		return ta < tb
	}
	if a.Figure != b.Figure {
		return a.Figure < b.Figure
	}
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.Age < b.Age
}

func sortEvents(events []Event) {
	sort.Slice(events, func(i, j int) bool { return eventLess(events[i], events[j]) })
}

func instanceLess(a, b Instance) bool {
	if a.Figure != b.Figure {
		return a.Figure < b.Figure
	}
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.Age < b.Age
}

func sortInstances(instances []Instance) {
	sort.Slice(instances, func(i, j int) bool { return instanceLess(instances[i], instances[j]) })
}

// StateSnapshot is the serializable state used by snapshots, final and --check.
type StateSnapshot struct {
	Cells     [][2]int       `json:"cells"`
	Epochs    int            `json:"epochs"`
	Created   int            `json:"created"`
	Died      int            `json:"died"`
	Instances []InstanceJSON `json:"instances"`
	Camera    CameraJSON     `json:"camera"`
	Paused    bool           `json:"paused"`
}

type InstanceJSON struct {
	Figure string `json:"figure"`
	Age    int    `json:"age"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

type CameraJSON struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

func round3(v float64) float64 {
	r := math.Round(v*1000) / 1000
	if r == 0 {
		return 0
	}
	return r
}

// State returns the current engine state in the contract format.
func (e *Engine) State() StateSnapshot {
	pts := make([]Point, 0, len(e.cells))
	for p := range e.cells {
		pts = append(pts, p)
	}
	sortPoints(pts)
	cells := make([][2]int, len(pts))
	for i, p := range pts {
		cells[i] = [2]int{p.X, p.Y}
	}
	insts := make([]InstanceJSON, len(e.Instances))
	for i, inst := range e.Instances {
		insts[i] = InstanceJSON{Figure: inst.Figure, Age: inst.Age, X: inst.X, Y: inst.Y}
	}
	return StateSnapshot{
		Cells:     cells,
		Epochs:    e.Epochs,
		Created:   e.Created,
		Died:      e.Died,
		Instances: insts,
		Camera: CameraJSON{
			X:    round3(e.CamX),
			Y:    round3(e.CamY),
			Zoom: e.Zoom,
		},
		Paused: e.Paused,
	}
}

// SortedEvents returns a copy of all events sorted by the contract key.
func (e *Engine) SortedEvents() []Event {
	events := make([]Event, len(e.Events))
	copy(events, e.Events)
	sortEvents(events)
	return events
}
