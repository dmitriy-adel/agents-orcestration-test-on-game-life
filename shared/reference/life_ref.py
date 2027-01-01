#!/usr/bin/env python3
"""Life reference oracle and generator of shared catalog / expected test data.

Owner: Life lead. Python 3 standard library only.

Usage:
  python shared/reference/life_ref.py generate   # rebuild shared/catalog.json and shared/expected/*.json
  python shared/reference/life_ref.py check <scenario.json>   # run one scenario, print JSON result

The reference model follows docs/life/SPEC.md exactly. Do not change this file
or the shared data from a worker workspace; ask the lead instead.
"""
from __future__ import annotations

import json
import math
import sys
from collections import Counter, deque
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SHARED = ROOT / "shared"
SCENARIOS_DIR = SHARED / "scenarios"
EXPECTED_DIR = SHARED / "expected"
CATALOG_PATH = SHARED / "catalog.json"

# ---------------------------------------------------------------- constants
WORLD_W = 200
WORLD_H = 150
CELL = 16
VIEW_W = 1024
VIEW_H = 768
TICK_MS = 200
CAMERA_START = (-1088, -816)
CAMERA_MIN_X = -(WORLD_W * CELL) + 160  # -3040
CAMERA_MAX_X = VIEW_W - 160              # 864
CAMERA_MIN_Y = -(WORLD_H * CELL) + 160  # -2240
CAMERA_MAX_Y = VIEW_H - 160              # 608
BRUSH_RADIUS = 1
BRUSH_STEP_PX = 2
FIREWORK_AGE = 101

# ---------------------------------------------------------------- catalog
# id, Russian display name, kind, period, canonical phases (normalized).
FIGURES = [
    ("beacon", "Маяк", "oscillator", 2, [
        ((0, 0), (0, 1), (1, 0), (1, 1), (2, 2), (2, 3), (3, 2), (3, 3)),
    ]),
    ("blinker", "Мигалка", "oscillator", 2, [
        ((0, 0), (1, 0), (2, 0)),
    ]),
    ("block", "Блок", "still", 1, [
        ((0, 0), (0, 1), (1, 0), (1, 1)),
    ]),
    ("glider", "Планер", "spaceship", 4, [
        ((1, 0), (2, 1), (0, 2), (1, 2), (2, 2)),
    ]),
    ("toad", "Жаба", "oscillator", 2, [
        ((1, 0), (2, 0), (3, 0), (0, 1), (1, 1), (2, 1)),
    ]),
]


def norm(cells):
    mx = min(x for x, y in cells)
    my = min(y for x, y in cells)
    return tuple(sorted((x - mx, y - my) for x, y in cells))


def d4_variants(cells):
    out = set()
    pts = list(cells)
    for flip in (False, True):
        for rot in range(4):
            t = []
            for x, y in pts:
                if flip:
                    x = -x
                for _ in range(rot):
                    x, y = -y, x
                t.append((x, y))
            out.add(norm(t))
    return out


def life_step(cells):
    """Conway B3/S23, unbounded dead outside."""
    alive = set(cells)
    cnt = Counter()
    for x, y in alive:
        for dx in (-1, 0, 1):
            for dy in (-1, 0, 1):
                if dx or dy:
                    cnt[(x + dx, y + dy)] += 1
    return {
        (x, y)
        for (x, y), n in cnt.items()
        if n == 3 or (n == 2 and (x, y) in alive)
    }


def build_catalog():
    figures = []
    for fid, name, kind, period, phases in FIGURES:
        cur = norm(phases[0])
        seen = []
        for _ in range(period):
            if cur in seen:
                break
            seen.append(cur)
            cur = norm(life_step(cur))
        if cur != seen[0]:
            raise SystemExit(f"catalog seed for {fid} does not have declared period")
        variants = set()
        for phase in seen:
            variants |= d4_variants(phase)
        figures.append({
            "id": fid,
            "name": name,
            "kind": kind,
            "period": period,
            "phases": [[[x, y] for x, y in ph] for ph in sorted(seen)],
            "variants": [[[x, y] for x, y in v] for v in sorted(variants)],
        })
    return {"version": "1.0", "figures": figures}


class Catalog:
    def __init__(self, data):
        self.figures = {f["id"]: f for f in data["figures"]}
        self.by_variant = {}
        for f in data["figures"]:
            for v in f["variants"]:
                key = tuple((x, y) for x, y in v)
                self.by_variant[key] = f["id"]
        if len(self.by_variant) != sum(len(f["variants"]) for f in data["figures"]):
            raise SystemExit("catalog variants are not unique across figures")

    def name(self, fid):
        return self.figures[fid]["name"]


# ---------------------------------------------------------------- engine
TYPE_ORDER = {"created": 0, "died": 1, "firework": 2}


class Engine:
    def __init__(self, catalog):
        self.catalog = catalog
        self.cells = set()
        self.epochs = 0
        self.created = 0
        self.died = 0
        self.instances = []  # dicts: figure, age, cells(set), x, y
        self.events = []
        self.cam_x, self.cam_y = CAMERA_START

    # --- manual edits
    def paint_cell(self, wx, wy):
        for dx in range(-BRUSH_RADIUS, BRUSH_RADIUS + 1):
            for dy in range(-BRUSH_RADIUS, BRUSH_RADIUS + 1):
                x, y = wx + dx, wy + dy
                if 0 <= x < WORLD_W and 0 <= y < WORLD_H:
                    self.cells.add((x, y))

    def paint_screen_point(self, sx, sy):
        wx = math.floor((sx - self.cam_x) / CELL)
        wy = math.floor((sy - self.cam_y) / CELL)
        self.paint_cell(wx, wy)

    def stroke(self, points):
        if not points:
            return
        px, py = points[0]
        self.paint_screen_point(px, py)
        for qx, qy in points[1:]:
            dx, dy = qx - px, qy - py
            dist = math.hypot(dx, dy)
            n = math.ceil(dist / BRUSH_STEP_PX)
            for k in range(1, n + 1):
                self.paint_screen_point(px + dx * k / n, py + dy * k / n)
            px, py = qx, qy

    def pan(self, dx, dy):
        self.cam_x = min(max(self.cam_x + dx, CAMERA_MIN_X), CAMERA_MAX_X)
        self.cam_y = min(max(self.cam_y + dy, CAMERA_MIN_Y), CAMERA_MAX_Y)

    # --- simulation
    def _recognized(self):
        """Isolated recognised placements: (frozenset(cells), figure, x, y).

        A placement (figure variant V at x,y) is recognised when every cell of V
        is alive and every 8-neighbour of V outside V is dead. Recognised
        placements are pairwise non-adjacent by construction; a conflict is a
        data error and raises.
        """
        live = self.cells
        found = {}
        for fid, fig in self.catalog.figures.items():
            for v in fig["variants"]:
                vs = [(x, y) for x, y in v]
                vset = set(vs)
                neigh = set()
                for vx, vy in vs:
                    for dx in (-1, 0, 1):
                        for dy in (-1, 0, 1):
                            p = (vx + dx, vy + dy)
                            if p not in vset:
                                neigh.add(p)
                cand = set()
                for ax, ay in live:
                    for vx, vy in vs:
                        cand.add((ax - vx, ay - vy))
                for x, y in cand:
                    cells = frozenset((x + vx, y + vy) for vx, vy in vs)
                    if not cells <= live:
                        continue
                    if any((x + nx, y + ny) in live for nx, ny in neigh):
                        continue
                    key = frozenset(cells)
                    if key in found and found[key] != (fid, x, y):
                        raise SystemExit(f"ambiguous recognition at {x},{y}")
                    found[key] = (fid, x, y)
        # sanity: placements must not share live cells
        seen_cells = set()
        for cells, (fid, x, y) in found.items():
            if seen_cells & cells:
                raise SystemExit(f"overlapping recognised placements near {x},{y}")
            seen_cells |= cells
        return [(cells, fid, x, y) for cells, (fid, x, y) in found.items()]

    def step(self, count=1):
        for _ in range(count):
            self._one_step()

    def _one_step(self):
        self.cells = {
            (x, y)
            for x, y in life_step(self.cells)
            if 0 <= x < WORLD_W and 0 <= y < WORLD_H
        }
        self.epochs += 1
        epoch = self.epochs

        # 1. recognised isolated placements
        matched = self._recognized()
        matched_by_cells = {cells: (fid, x, y) for cells, fid, x, y in matched}

        # 2. continue tracked instances: exact evolved cell set == recognised placement
        claimed = set()
        survivors = []
        events = []
        for inst in self.instances:
            evolved = life_step(inst["cells"])
            key = frozenset(evolved)
            hit = matched_by_cells.get(key)
            if hit is not None and hit[0] == inst["figure"] and key not in claimed:
                fid, px, py = hit
                claimed.add(key)
                nxt = {
                    "figure": fid,
                    "age": inst["age"] + 1,
                    "cells": set(evolved),
                    "x": px,
                    "y": py,
                }
                survivors.append(nxt)
                if nxt["age"] == FIREWORK_AGE:
                    events.append({
                        "epoch": epoch, "type": "firework", "figure": fid,
                        "age": FIREWORK_AGE, "x": nxt["x"], "y": nxt["y"],
                    })
            else:
                self.died += 1
                events.append({
                    "epoch": epoch, "type": "died", "figure": inst["figure"],
                    "age": inst["age"], "x": inst["x"], "y": inst["y"],
                })

        # 3. new recognised placements not claimed by a predecessor
        for cells, fid, px, py in matched:
            if cells in claimed:
                continue
            self.created += 1
            inst = {
                "figure": fid, "age": 0, "cells": set(cells),
                "x": px, "y": py,
            }
            survivors.append(inst)
            events.append({
                "epoch": epoch, "type": "created", "figure": fid,
                "age": 0, "x": px, "y": py,
            })

        events.sort(key=lambda e: (
            e["epoch"], TYPE_ORDER[e["type"]], e["figure"], e["x"], e["y"], e["age"]))
        self.events.extend(events)
        self.instances = sorted(
            survivors, key=lambda i: (i["figure"], i["x"], i["y"], i["age"]))

    # --- output
    def state(self):
        return {
            "cells": [[x, y] for x, y in sorted(self.cells)],
            "epochs": self.epochs,
            "created": self.created,
            "died": self.died,
            "instances": [
                {"figure": i["figure"], "age": i["age"], "x": i["x"], "y": i["y"]}
                for i in self.instances
            ],
            "camera": {"x": self.cam_x, "y": self.cam_y},
        }


def run_scenario(catalog, scenario):
    eng = Engine(catalog)
    snapshots = {}
    for op in scenario["ops"]:
        kind = op["op"]
        if kind == "set_cells":
            for x, y in op["cells"]:
                eng.cells.add((int(x), int(y)))
        elif kind == "stroke":
            eng.stroke([(float(x), float(y)) for x, y in op["points"]])
        elif kind == "pan":
            eng.pan(int(op["dx"]), int(op["dy"]))
        elif kind == "step":
            eng.step(int(op.get("count", 1)))
        elif kind == "snapshot":
            snapshots[op["label"]] = eng.state()
        else:
            raise SystemExit(f"unknown op {kind!r}")
    return {
        "scenario": scenario["name"],
        "final": eng.state(),
        "snapshots": snapshots,
        "events": sorted(eng.events, key=lambda e: (
            e["epoch"], TYPE_ORDER[e["type"]], e["figure"], e["x"], e["y"], e["age"])),
    }


def generate():
    catalog_data = build_catalog()
    SHARED.mkdir(parents=True, exist_ok=True)
    EXPECTED_DIR.mkdir(parents=True, exist_ok=True)
    CATALOG_PATH.write_text(
        json.dumps(catalog_data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    catalog = Catalog(catalog_data)
    made = []
    for path in sorted(SCENARIOS_DIR.glob("*.json")):
        scenario = json.loads(path.read_text(encoding="utf-8"))
        result = run_scenario(catalog, scenario)
        out = EXPECTED_DIR / f"{scenario['name']}.json"
        out.write_text(
            json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
            encoding="utf-8")
        made.append(out.name)
    print(f"catalog: {len(catalog.figures)} figures, {len(catalog.by_variant)} variants")
    print("expected:", ", ".join(made))


def main(argv):
    catalog = Catalog(build_catalog())
    if len(argv) >= 2 and argv[1] == "generate":
        generate()
        return 0
    if len(argv) >= 3 and argv[1] == "check":
        scenario = json.loads(Path(argv[2]).read_text(encoding="utf-8"))
        result = run_scenario(catalog, scenario)
        print(json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True))
        return 0
    print(__doc__)
    return 2


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
