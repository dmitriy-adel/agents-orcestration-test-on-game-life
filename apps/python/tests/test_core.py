"""Unit tests for the deterministic Life core."""
from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path

APP_DIR = Path(__file__).resolve().parents[1]
if str(APP_DIR) not in sys.path:
    sys.path.insert(0, str(APP_DIR))

import main as app_main  # noqa: E402
from core import (  # noqa: E402
    CAMERA_MAX_X, CAMERA_MAX_Y, CAMERA_MIN_X, CAMERA_MIN_Y, CAMERA_START,
    Catalog, Engine, life_step, run_scenario,
)


def cells_from_pattern(pattern, ox=0, oy=0):
    out = set()
    for y, row in enumerate(pattern):
        for x, ch in enumerate(row):
            if ch == "#":
                out.add((ox + x, oy + y))
    return out


BLOCK = ["##", "##"]
BLINKER_H = ["###"]
BLINKER_V = ["#", "#", "#"]
GLIDER = [".#.", "..#", "###"]
TOAD = [".###", "###."]
BEACON = ["##..", "##..", "..##", "..##"]


class LifeStepTest(unittest.TestCase):
    def test_block_still(self):
        self.assertEqual(life_step(cells_from_pattern(BLOCK)), cells_from_pattern(BLOCK))

    def test_blinker_period_two(self):
        h = cells_from_pattern(BLINKER_H)
        v = {(1, -1), (1, 0), (1, 1)}
        self.assertEqual(life_step(h), v)
        self.assertEqual(life_step(v), h)

    def test_lonely_dies(self):
        self.assertEqual(life_step({(5, 5)}), set())

    def test_birth_exactly_three(self):
        cells = {(0, 0), (1, 0), (0, 1), (10, 10)}
        nxt = life_step(cells)
        self.assertIn((1, 1), nxt)
        self.assertNotIn((10, 10), nxt)


class EngineTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.catalog = Catalog.load()

    def engine(self):
        return Engine(self.catalog)

    def test_initial_state(self):
        e = self.engine()
        self.assertEqual((e.cam_x, e.cam_y), (-1088, -816))
        self.assertEqual(e.epochs, 0)
        self.assertEqual(e.created, 0)
        self.assertEqual(e.died, 0)

    def test_set_cells_ignores_outside_world(self):
        e = self.engine()
        e.set_cells([(-1, 0), (200, 0), (0, 150), (5, 5)])
        self.assertEqual(e.cells, {(5, 5)})

    def test_draw_does_not_recognize_until_step(self):
        e = self.engine()
        e.set_cells(cells_from_pattern(BLOCK, 10, 10))
        self.assertEqual(e.created, 0)
        e.step(1)
        self.assertEqual(e.created, 1)
        self.assertEqual(e.instances[0]["figure"], "block")

    def test_all_five_figures_recognized_and_survive(self):
        shapes = [
            ("block", BLOCK, 5),
            ("blinker", BLINKER_H, 20),
            ("glider", GLIDER, 40),
            ("toad", TOAD, 60),
            ("beacon", BEACON, 80),
        ]
        e = self.engine()
        for _, pat, ox in shapes:
            e.set_cells(cells_from_pattern(pat, ox, 20))
        e.step(1)
        found = {i["figure"]: i for i in e.instances}
        self.assertEqual(set(found), {"block", "blinker", "glider", "toad", "beacon"})
        self.assertEqual(e.created, 5)
        self.assertEqual(e.died, 0)
        # One more step: oscillators change phase, still same identities.
        e.step(1)
        self.assertEqual(e.created, 5)
        self.assertEqual(e.died, 0)
        self.assertEqual({i["figure"]: i["age"] for i in e.instances},
                         {fid: 1 for fid in found})

    def test_unknown_group_does_not_count(self):
        e = self.engine()
        e.set_cells(cells_from_pattern([".#.", "#.#", ".#."], 30, 30))
        e.step(3)
        self.assertEqual(e.created, 0)
        self.assertEqual(e.died, 0)

    def test_glider_moves_and_keeps_identity(self):
        e = self.engine()
        e.set_cells(cells_from_pattern(GLIDER, 50, 50))
        e.step(1)
        self.assertEqual(e.created, 1)
        self.assertEqual(e.instances[0]["figure"], "glider")
        first_pos = (e.instances[0]["x"], e.instances[0]["y"])
        e.step(4)
        self.assertEqual(e.created, 1)
        self.assertEqual(e.died, 0)
        self.assertEqual(e.instances[0]["age"], 4)
        self.assertNotEqual((e.instances[0]["x"], e.instances[0]["y"]), first_pos)

    def test_firework_only_at_age_101(self):
        e = self.engine()
        e.set_cells(cells_from_pattern(BLOCK, 10, 10))
        e.step(1)  # created, age 0
        self.assertEqual(e.created, 1)
        e.step(100)  # age reaches 100
        self.assertEqual(e.instances[0]["age"], 100)
        self.assertFalse(any(ev["type"] == "firework" for ev in e.events))
        e.step(1)  # age 101
        self.assertEqual(e.instances[0]["age"], 101)
        fireworks = [ev for ev in e.events if ev["type"] == "firework"]
        self.assertEqual(len(fireworks), 1)
        self.assertEqual(fireworks[0]["age"], 101)
        e.step(5)
        fireworks = [ev for ev in e.events if ev["type"] == "firework"]
        self.assertEqual(len(fireworks), 1)

    def test_two_identical_figures_independent_ages(self):
        e = self.engine()
        e.set_cells(cells_from_pattern(BLOCK, 10, 10))
        e.step(1)
        e.set_cells(cells_from_pattern(BLOCK, 30, 10))
        e.step(1)
        ages = sorted(i["age"] for i in e.instances)
        self.assertEqual(ages, [0, 1])
        self.assertEqual(e.created, 2)

    def test_death_on_contact_and_rebirth(self):
        e = self.engine()
        e.set_cells(cells_from_pattern(BLOCK, 10, 10))
        e.step(1)
        self.assertEqual(e.created, 1)
        # Paint over the block to break it.
        e.set_cells(cells_from_pattern(["#"], 9, 10))
        e.step(1)
        self.assertEqual(e.created, 1)
        self.assertGreaterEqual(e.died, 1)

    def test_stroke_fast_interpolates_every_2px(self):
        e = self.engine()
        # Screen start (0,0) maps to world (-1088/16=-68 -> floor(-68)= -68)
        # Use screen coordinates that fall on a known cell away from borders.
        cam_x, cam_y = CAMERA_START
        sx0 = cam_x + 10 * 16 + 8
        sy0 = cam_y + 10 * 16 + 8
        e.stroke([(sx0, sy0), (sx0 + 32, sy0)])
        self.assertIn((10, 10), e.cells)
        self.assertIn((12, 10), e.cells)
        self.assertNotIn((10, 15), e.cells)

    def test_pan_clamps(self):
        e = self.engine()
        e.pan(100000, 100000)
        self.assertEqual((e.cam_x, e.cam_y), (CAMERA_MAX_X, CAMERA_MAX_Y))
        e.pan(-100000, -100000)
        self.assertEqual((e.cam_x, e.cam_y), (CAMERA_MIN_X, CAMERA_MIN_Y))

    def test_event_sort_order(self):
        scenario = json.loads(
            (Path(__file__).resolve().parent / "shared" / "scenarios"
             / "beacon_contact.json").read_text(encoding="utf-8"))
        result = run_scenario(self.catalog, scenario)
        keys = [(ev["epoch"],
                 {"created": 0, "died": 1, "firework": 2}[ev["type"]],
                 ev["figure"], ev["x"], ev["y"], ev["age"])
                for ev in result["events"]]
        self.assertEqual(keys, sorted(keys))

    def test_snapshot_and_final_state_shape(self):
        scenario = {
            "name": "shape",
            "ops": [
                {"op": "set_cells", "cells": [[1, 1]]},
                {"op": "snapshot", "label": "a"},
                {"op": "stroke", "points": [[500, 400]]},
                {"op": "pan", "dx": 10, "dy": -20},
                {"op": "step", "count": 2},
            ],
        }
        result = run_scenario(self.catalog, scenario)
        self.assertEqual(result["scenario"], "shape")
        self.assertIn("a", result["snapshots"])
        for state in (result["final"], result["snapshots"]["a"]):
            self.assertEqual(
                set(state),
                {"cells", "epochs", "created", "died", "instances", "camera"})
        self.assertEqual(result["final"]["epochs"], 2)


class ArgParsingTest(unittest.TestCase):
    def test_parse_args(self):
        self.assertEqual(app_main.parse_args([]), ("gui", None, None))
        self.assertEqual(
            app_main.parse_args(["--check", "s.json", "--out", "r.json"]),
            ("check", "s.json", "r.json"))
        self.assertEqual(
            app_main.parse_args(["--out", "r.json", "--check", "s.json"]),
            ("check", "s.json", "r.json"))

    def test_parse_args_errors(self):
        for argv in (["--x"], ["--check"], ["--out"], ["--check", "a"],
                     ["--check", "a", "--out"]):
            with self.assertRaises(ValueError):
                app_main.parse_args(argv)


if __name__ == "__main__":
    unittest.main()
