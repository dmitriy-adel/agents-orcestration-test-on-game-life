package main

import (
	"math"
	"sort"
)

const (
	WorldW = 200
	WorldH = 150
	Cell   = 16
	ViewW  = 1024
	ViewH  = 768
	TickMs = 200

	CameraStartX = -1088
	CameraStartY = -816
	CameraMinX   = -(WorldW * Cell) + 160 // -3040
	CameraMaxX   = ViewW - 160            // 864
	CameraMinY   = -(WorldH * Cell) + 160 // -2240
	CameraMaxY   = ViewH - 160            // 608

	BrushRadius = 1
	BrushStepPx = 2.0
	FireworkAge = 101
)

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
type Engine struct {
	cat   *Catalog
	cells []bool // dense world grid, index y*WorldW+x
	next  []bool
	count []uint8

	Epochs    int
	Created   int
	Died      int
	Instances []Instance
	Events    []Event

	CamX int
	CamY int
}

func NewEngine(cat *Catalog) *Engine {
	return &Engine{
		cat:       cat,
		cells:     make([]bool, WorldW*WorldH),
		next:      make([]bool, WorldW*WorldH),
		count:     make([]uint8, WorldW*WorldH),
		Instances: make([]Instance, 0),
		Events:    make([]Event, 0),
		CamX:      CameraStartX,
		CamY:      CameraStartY,
	}
}

// SetCells makes the listed cells alive, ignoring coordinates outside the world.
func (e *Engine) SetCells(cells [][2]float64) {
	for _, c := range cells {
		x, y := int(c[0]), int(c[1])
		if x >= 0 && x < WorldW && y >= 0 && y < WorldH {
			e.cells[y*WorldW+x] = true
		}
	}
}

// IsAlive reports whether a world cell is alive.
func (e *Engine) IsAlive(wx, wy int) bool {
	if wx < 0 || wx >= WorldW || wy < 0 || wy >= WorldH {
		return false
	}
	return e.cells[wy*WorldW+wx]
}

// PaintCell makes the 3x3 neighborhood around (wx, wy) alive, clipped to the world.
func (e *Engine) PaintCell(wx, wy int) {
	for dx := -BrushRadius; dx <= BrushRadius; dx++ {
		for dy := -BrushRadius; dy <= BrushRadius; dy++ {
			x, y := wx+dx, wy+dy
			if x >= 0 && x < WorldW && y >= 0 && y < WorldH {
				e.cells[y*WorldW+x] = true
			}
		}
	}
}

// PaintScreenPoint paints the cell under the logical screen point.
func (e *Engine) PaintScreenPoint(sx, sy float64) {
	wx := int(math.Floor((sx - float64(e.CamX)) / float64(Cell)))
	wy := int(math.Floor((sy - float64(e.CamY)) / float64(Cell)))
	e.PaintCell(wx, wy)
}

// Stroke paints a left-button stroke through the screen points, interpolating
// each segment with steps of at most BrushStepPx pixels.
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

// Pan moves the camera by (dx, dy) and clamps it to the world bounds.
func (e *Engine) Pan(dx, dy int) {
	e.CamX = clampInt(e.CamX+dx, CameraMinX, CameraMaxX)
	e.CamY = clampInt(e.CamY+dy, CameraMinY, CameraMaxY)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Step advances the simulation by count generations.
func (e *Engine) Step(count int) {
	for i := 0; i < count; i++ {
		e.oneStep()
	}
}

func (e *Engine) stepWorld() {
	clear(e.count)
	for y := 0; y < WorldH; y++ {
		row := y * WorldW
		for x := 0; x < WorldW; x++ {
			if !e.cells[row+x] {
				continue
			}
			for dy := -1; dy <= 1; dy++ {
				ny := y + dy
				if ny < 0 || ny >= WorldH {
					continue
				}
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					nx := x + dx
					if nx < 0 || nx >= WorldW {
						continue
					}
					e.count[ny*WorldW+nx]++
				}
			}
		}
	}
	clear(e.next)
	for i := range e.cells {
		n := e.count[i]
		if n == 3 || (n == 2 && e.cells[i]) {
			e.next[i] = true
		}
	}
	e.cells, e.next = e.next, e.cells
}

// lifeStepCells evolves an isolated set of cells with Conway B3/S23.
func lifeStepCells(cells []Point) []Point {
	alive := make(map[Point]bool, len(cells))
	for _, p := range cells {
		alive[p] = true
	}
	counts := make(map[Point]int, len(cells)*8)
	for _, p := range cells {
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				counts[Point{X: p.X + dx, Y: p.Y + dy}]++
			}
		}
	}
	out := make([]Point, 0, len(cells))
	for p, n := range counts {
		if n == 3 || (n == 2 && alive[p]) {
			out = append(out, p)
		}
	}
	sortPoints(out)
	return out
}

// recognized finds all isolated catalog placements in the current world.
func (e *Engine) recognized() []Placement {
	var found []Placement
	for vi := range e.cat.Variants {
		v := &e.cat.Variants[vi]
		for y := 0; y+v.MaxY < WorldH; y++ {
			for x := 0; x+v.MaxX < WorldW; x++ {
				ok := true
				for _, c := range v.Cells {
					if !e.cells[(y+c.Y)*WorldW+x+c.X] {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
				for _, n := range v.Isolation {
					nx, ny := x+n.X, y+n.Y
					if nx >= 0 && nx < WorldW && ny >= 0 && ny < WorldH && e.cells[ny*WorldW+nx] {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
				cells := make([]Point, len(v.Cells))
				for i, c := range v.Cells {
					cells[i] = Point{X: x + c.X, Y: y + c.Y}
				}
				found = append(found, Placement{
					Figure: v.Figure,
					X:      x,
					Y:      y,
					Cells:  cells,
					Key:    placementKey(Point{X: x, Y: y}, v.Cells),
				})
			}
		}
	}
	return found
}

func (e *Engine) oneStep() {
	e.stepWorld()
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
}

type InstanceJSON struct {
	Figure string `json:"figure"`
	Age    int    `json:"age"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

type CameraJSON struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// State returns the current engine state in the contract format.
func (e *Engine) State() StateSnapshot {
	cells := make([][2]int, 0)
	for x := 0; x < WorldW; x++ {
		for y := 0; y < WorldH; y++ {
			if e.cells[y*WorldW+x] {
				cells = append(cells, [2]int{x, y})
			}
		}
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
		Camera:    CameraJSON{X: e.CamX, Y: e.CamY},
	}
}

// SortedEvents returns a copy of all events sorted by the contract key.
func (e *Engine) SortedEvents() []Event {
	events := make([]Event, len(e.Events))
	copy(events, e.Events)
	sortEvents(events)
	return events
}
