"""Deterministic engine and constants for Life v2 (Python implementation).

Standard library only. No GUI imports here: the same core is used by the
tkinter window and by the headless ``--check`` mode.
"""
from __future__ import annotations

import json
import math
from collections import Counter
from pathlib import Path

CELL = 16
VIEW_W = 1024
VIEW_H = 768
TICK_MS = 200
ZOOM_LEVELS = (0.5, 0.75, 1.0, 1.5, 2.0, 3.0)
ZOOM_DEFAULT = 1.0
CAMERA_START = (512.0, 384.0)
BRUSH_RADIUS = 1
BRUSH_STEP_PX = 2
FIREWORK_AGE = 101

CATALOG_PATH = Path(__file__).resolve().parent / "catalog.json"

TYPE_ORDER = {"created": 0, "died": 1, "firework": 2}


def life_step(cells):
    """One generation of Conway's B3/S23 on an unbounded dead field."""
    alive = set(cells)
    counts = Counter()
    for x, y in alive:
        for dx in (-1, 0, 1):
            for dy in (-1, 0, 1):
                if dx or dy:
                    counts[(x + dx, y + dy)] += 1
    return {
        (x, y)
        for (x, y), n in counts.items()
        if n == 3 or (n == 2 and (x, y) in alive)
    }


class Catalog:
    def __init__(self, data):
        self.figures = {f["id"]: f for f in data["figures"]}
        self.by_variant = {}
        for fig in data["figures"]:
            for variant in fig["variants"]:
                key = tuple((int(x), int(y)) for x, y in variant)
                self.by_variant[key] = fig["id"]
        total = sum(len(f["variants"]) for f in data["figures"])
        if len(self.by_variant) != total:
            raise ValueError("catalog variants are not unique across figures")

    @classmethod
    def load(cls, path=CATALOG_PATH):
        data = json.loads(Path(path).read_text(encoding="utf-8"))
        return cls(data)

    def name(self, fid):
        return self.figures[fid]["name"]


class Engine:
    def __init__(self, catalog):
        self.catalog = catalog
        self.cells = set()
        self.epochs = 0
        self.created = 0
        self.died = 0
        self.instances = []
        self.events = []
        self.cam_x, self.cam_y = CAMERA_START
        self.zoom = ZOOM_DEFAULT
        self.paused = False

    # --- manual edits: infinite world, no boundaries ------------------
    def set_cells(self, cells):
        for x, y in cells:
            self.cells.add((int(x), int(y)))

    def paint_cell(self, wx, wy):
        for dx in range(-BRUSH_RADIUS, BRUSH_RADIUS + 1):
            for dy in range(-BRUSH_RADIUS, BRUSH_RADIUS + 1):
                self.cells.add((wx + dx, wy + dy))

    def paint_screen_point(self, sx, sy):
        scale = CELL * self.zoom
        wx = math.floor((sx - self.cam_x) / scale)
        wy = math.floor((sy - self.cam_y) / scale)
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
        self.cam_x += dx
        self.cam_y += dy

    def zoom_at(self, steps, sx, sy):
        if steps == 0:
            return
        idx = min(range(len(ZOOM_LEVELS)),
                  key=lambda i: abs(ZOOM_LEVELS[i] - self.zoom))
        sign = 1 if steps > 0 else -1
        for _ in range(abs(int(steps))):
            ni = min(max(idx + sign, 0), len(ZOOM_LEVELS) - 1)
            if ni == idx:
                continue
            wpx = (sx - self.cam_x) / self.zoom
            wpy = (sy - self.cam_y) / self.zoom
            idx = ni
            self.zoom = ZOOM_LEVELS[idx]
            self.cam_x = sx - wpx * self.zoom
            self.cam_y = sy - wpy * self.zoom

    def set_paused(self, value):
        self.paused = bool(value)

    # --- simulation ---------------------------------------------------
    def _recognized(self):
        live = self.cells
        found = {}
        for fid, fig in self.catalog.figures.items():
            for variant in fig["variants"]:
                vs = [(int(x), int(y)) for x, y in variant]
                vset = set(vs)
                neigh = set()
                for vx, vy in vs:
                    for dx in (-1, 0, 1):
                        for dy in (-1, 0, 1):
                            p = (vx + dx, vy + dy)
                            if p not in vset:
                                neigh.add(p)
                if not live:
                    continue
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
                    if cells in found:
                        if found[cells] != (fid, x, y):
                            raise ValueError(f"ambiguous recognition at {x},{y}")
                    else:
                        found[cells] = (fid, x, y)
        seen_cells = set()
        for cells, (fid, x, y) in found.items():
            if seen_cells & cells:
                raise ValueError(f"overlapping recognised placements near {x},{y}")
            seen_cells |= cells
        return [(cells, fid, x, y) for cells, (fid, x, y) in found.items()]

    def step(self, count=1):
        if self.paused:
            return
        for _ in range(int(count)):
            self._one_step()

    def _one_step(self):
        self.cells = life_step(self.cells)
        self.epochs += 1
        epoch = self.epochs

        matched = self._recognized()
        matched_by_cells = {cells: (fid, x, y) for cells, fid, x, y in matched}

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

        events.sort(key=_event_key)
        self.events.extend(events)
        self.instances = sorted(
            survivors, key=lambda i: (i["figure"], i["x"], i["y"], i["age"]))

    # --- output -------------------------------------------------------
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
            "camera": {
                "x": round(self.cam_x, 3),
                "y": round(self.cam_y, 3),
                "zoom": self.zoom,
            },
            "paused": self.paused,
        }


def _event_key(e):
    return (e["epoch"], TYPE_ORDER[e["type"]], e["figure"], e["x"], e["y"], e["age"])


def run_scenario(catalog, scenario):
    eng = Engine(catalog)
    snapshots = {}
    for op in scenario["ops"]:
        kind = op["op"]
        if kind == "set_cells":
            eng.set_cells(op["cells"])
        elif kind == "stroke":
            eng.stroke([(float(x), float(y)) for x, y in op["points"]])
        elif kind == "pan":
            eng.pan(float(op["dx"]), float(op["dy"]))
        elif kind == "zoom":
            eng.zoom_at(int(op["delta"]), float(op["x"]), float(op["y"]))
        elif kind == "set_paused":
            eng.set_paused(bool(op["value"]))
        elif kind == "step":
            eng.step(int(op.get("count", 1)))
        elif kind == "snapshot":
            snapshots[op["label"]] = eng.state()
        else:
            raise ValueError(f"unknown op {kind!r}")
    return {
        "scenario": scenario["name"],
        "final": eng.state(),
        "snapshots": snapshots,
        "events": sorted(eng.events, key=_event_key),
    }
