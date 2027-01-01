package main

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// catalogJSON is a copy of shared/catalog.json embedded at build time. The
// application never reads shared/ at runtime.
//
//go:embed catalog.json
var catalogJSON []byte

type catalogData struct {
	Version string          `json:"version"`
	Figures []catalogFigure `json:"figures"`
}

type catalogFigure struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Period   int        `json:"period"`
	Phases   [][][2]int `json:"phases"`
	Variants [][][2]int `json:"variants"`
}

// Variant is one normalized rotation/reflection of a figure phase, prepared
// for fast recognition in the dense world grid.
type Variant struct {
	Figure     string
	Cells      []Point // sorted by (x, y), relative to the placement anchor
	Isolation  []Point // 8-neighbors outside Cells, relative to the anchor
	MaxX, MaxY int
}

type Catalog struct {
	Figures     map[string]catalogFigure
	FigureOrder []string
	Names       map[string]string
	Variants    []Variant
	Version     string
}

func loadEmbeddedCatalog() (*Catalog, error) {
	return parseCatalog(catalogJSON)
}

func parseCatalog(data []byte) (*Catalog, error) {
	var raw catalogData
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("catalog JSON: %w", err)
	}
	cat := &Catalog{
		Figures: make(map[string]catalogFigure, len(raw.Figures)),
		Names:   make(map[string]string, len(raw.Figures)),
		Version: raw.Version,
	}
	seenKeys := make(map[string]string)
	variantCount := 0
	for _, fig := range raw.Figures {
		if _, dup := cat.Figures[fig.ID]; dup {
			return nil, fmt.Errorf("duplicate figure id %q", fig.ID)
		}
		cat.Figures[fig.ID] = fig
		cat.FigureOrder = append(cat.FigureOrder, fig.ID)
		cat.Names[fig.ID] = fig.Name
		for _, rawVariant := range fig.Variants {
			v := Variant{Figure: fig.ID}
			cellSet := make(map[Point]bool, len(rawVariant))
			for _, c := range rawVariant {
				p := Point{X: c[0], Y: c[1]}
				if p.X < 0 || p.Y < 0 {
					return nil, fmt.Errorf("variant of %s is not normalized: %v", fig.ID, p)
				}
				if cellSet[p] {
					return nil, fmt.Errorf("duplicate cell in variant of %s: %v", fig.ID, p)
				}
				cellSet[p] = true
				v.Cells = append(v.Cells, p)
				if p.X > v.MaxX {
					v.MaxX = p.X
				}
				if p.Y > v.MaxY {
					v.MaxY = p.Y
				}
			}
			sortPoints(v.Cells)
			isolationSet := make(map[Point]bool)
			for _, c := range v.Cells {
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						if dx == 0 && dy == 0 {
							continue
						}
						n := Point{X: c.X + dx, Y: c.Y + dy}
						if !cellSet[n] {
							isolationSet[n] = true
						}
					}
				}
			}
			for n := range isolationSet {
				v.Isolation = append(v.Isolation, n)
			}
			sortPoints(v.Isolation)
			key := relativeKey(v.Cells)
			if prev, dup := seenKeys[key]; dup {
				return nil, fmt.Errorf("catalog variants are not unique: %s and %s", prev, fig.ID)
			}
			seenKeys[key] = fig.ID
			cat.Variants = append(cat.Variants, v)
			variantCount++
		}
	}
	if variantCount == 0 {
		return nil, fmt.Errorf("catalog has no variants")
	}
	return cat, nil
}

// Point is a cell coordinate or pixel offset.
type Point struct {
	X int
	Y int
}

func sortPoints(points []Point) {
	sort.Slice(points, func(i, j int) bool {
		if points[i].X != points[j].X {
			return points[i].X < points[j].X
		}
		return points[i].Y < points[j].Y
	})
}

func writeKeyPoint(buf []byte, p Point) {
	binary.LittleEndian.PutUint64(buf[0:8], uint64(int64(p.X)))
	binary.LittleEndian.PutUint64(buf[8:16], uint64(int64(p.Y)))
}

// relativeKey encodes sorted points relative to the origin.
func relativeKey(points []Point) string {
	var b strings.Builder
	b.Grow(len(points) * 16)
	var buf [16]byte
	for _, p := range points {
		writeKeyPoint(buf[:], p)
		b.Write(buf[:])
	}
	return b.String()
}

// cellsKey encodes an absolute cell set so two sets compare equal only when
// they contain exactly the same coordinates.
func cellsKey(cells []Point) string {
	cp := make([]Point, len(cells))
	copy(cp, cells)
	sortPoints(cp)
	var b strings.Builder
	b.Grow(len(cp) * 16)
	var buf [16]byte
	for _, p := range cp {
		writeKeyPoint(buf[:], p)
		b.Write(buf[:])
	}
	return b.String()
}

// placementKey encodes an anchor plus a variant's sorted relative cells.
func placementKey(anchor Point, rel []Point) string {
	var b strings.Builder
	b.Grow(len(rel) * 16)
	var buf [16]byte
	for _, p := range rel {
		writeKeyPoint(buf[:], Point{X: anchor.X + p.X, Y: anchor.Y + p.Y})
		b.Write(buf[:])
	}
	return b.String()
}
