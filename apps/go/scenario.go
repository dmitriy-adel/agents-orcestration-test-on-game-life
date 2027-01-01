package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

type Scenario struct {
	Name string       `json:"name"`
	Ops  []ScenarioOp `json:"ops"`
}

type ScenarioOp struct {
	Op     string       `json:"op"`
	Cells  [][2]float64 `json:"cells"`
	Points [][2]float64 `json:"points"`
	DX     float64      `json:"dx"`
	DY     float64      `json:"dy"`
	Delta  int          `json:"delta"`
	X      float64      `json:"x"`
	Y      float64      `json:"y"`
	Value  bool         `json:"value"`
	Count  *int         `json:"count"`
	Label  string       `json:"label"`
}

type Result struct {
	Scenario  string                   `json:"scenario"`
	Final     StateSnapshot            `json:"final"`
	Snapshots map[string]StateSnapshot `json:"snapshots"`
	Events    []Event                  `json:"events"`
}

// RunScenario executes a headless scenario with the deterministic core.
func RunScenario(cat *Catalog, scenario Scenario) (*Result, error) {
	eng := NewEngine(cat)
	snapshots := make(map[string]StateSnapshot)
	for i, op := range scenario.Ops {
		switch op.Op {
		case "set_cells":
			eng.SetCells(op.Cells)
		case "stroke":
			eng.Stroke(op.Points)
		case "pan":
			eng.Pan(op.DX, op.DY)
		case "zoom":
			eng.ZoomAt(op.Delta, op.X, op.Y)
		case "set_paused":
			eng.SetPaused(op.Value)
		case "step":
			count := 1
			if op.Count != nil {
				count = *op.Count
			}
			eng.Step(count)
		case "snapshot":
			snapshots[op.Label] = eng.State()
		default:
			return nil, fmt.Errorf("op %d: unknown op %q", i, op.Op)
		}
	}
	return &Result{
		Scenario:  scenario.Name,
		Final:     eng.State(),
		Snapshots: snapshots,
		Events:    eng.SortedEvents(),
	}, nil
}

// RunCheckFiles loads a scenario file, runs it and writes the result JSON.
func RunCheckFiles(scenarioPath, outPath string) error {
	data, err := os.ReadFile(scenarioPath)
	if err != nil {
		return fmt.Errorf("read scenario: %w", err)
	}
	var scenario Scenario
	if err := json.Unmarshal(data, &scenario); err != nil {
		return fmt.Errorf("parse scenario: %w", err)
	}
	cat, err := loadEmbeddedCatalog()
	if err != nil {
		return err
	}
	result, err := RunScenario(cat, scenario)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		return fmt.Errorf("encode result: %w", err)
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write result: %w", err)
	}
	return nil
}
