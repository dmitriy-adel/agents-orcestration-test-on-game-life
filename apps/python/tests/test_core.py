"""Essential unit tests for the deterministic Life v2 core."""
from __future__ import annotations

import math
import sys
import unittest
from pathlib import Path

APP_DIR = Path(__file__).resolve().parents[1]
if str(APP_DIR) not in sys.path:
    sys.path.insert(0, str(APP_DIR))

import main as app_main  # noqa: E402
from core import Catalog, Engine, life_step  # noqa: E402


def pattern(rows, ox=0, oy=0):
    return {
        (ox + x, oy + y)
        for y, row in enumerate(rows)
        for x, ch in enumerate(row)
        if ch == "#"
    }


class CoreTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.catalog = Catalog.load()

    def test_life_b3_s23_and_negative_coordinates(self):
        block = pattern(["##", "##"], -5, -7)
        self.assertEqual(life_step(block), block)
        h = pattern(["###"])
        self.assertEqual(life_step(h), {(1, -1), (1, 0), (1, 1)})
        self.assertEqual(life_step({(0, 0)}), set())
        birth = life_step({(0, 0), (1, 0), (0, 1), (-10, -20)})
        self.assertIn((1, 1), birth)
        self.assertNotIn((-10, -20), birth)

    def test_recognition_isolation_and_unknown_groups(self):
        e = Engine(self.catalog)
        e.set_cells(pattern(["##", "##"], -3, -4))
        e.step(1)
        self.assertEqual(e.created, 1)
        self.assertEqual(e.instances[0]["figure"], "block")
        # Touching cell breaks isolation: old dies, nothing new is created.
        e.set_cells([(-1, -4)])
        e.step(1)
        self.assertEqual(e.died, 1)
        self.assertEqual(e.created, 1)

        e2 = Engine(self.catalog)
        e2.set_cells(pattern([".#.", "#.#", ".#."], 30, 30))
        e2.step(3)
        self.assertEqual((e2.created, e2.died), (0, 0))

    def test_identity_ages_and_death(self):
        e = Engine(self.catalog)
        glider = pattern([".#.", "..#", "###"], 50, 50)
        e.set_cells(glider)
        e.step(1)
        pos = (e.instances[0]["x"], e.instances[0]["y"])
        e.step(4)
        self.assertEqual(e.created, 1)
        self.assertEqual(e.died, 0)
        self.assertEqual(e.instances[0]["age"], 4)
        self.assertNotEqual((e.instances[0]["x"], e.instances[0]["y"]), pos)

        e.set_cells(pattern(["##", "##"], 80, 80))
        e.step(1)
        e.set_cells(pattern(["###"], 120, 80))
        e.step(1)
        ages = sorted(i["age"] for i in e.instances)
        self.assertEqual(ages, [0, 1, 6])
        # Break blinker by touching it -> died increases.
        e.set_cells([(120, 79)])
        died_before = e.died
        e.step(1)
        self.assertGreater(e.died, died_before)

    def test_firework_threshold_101(self):
        e = Engine(self.catalog)
        e.set_cells(pattern(["##", "##"], 10, 10))
        e.step(1)
        e.step(100)
        self.assertEqual(e.instances[0]["age"], 100)
        self.assertFalse(any(ev["type"] == "firework" for ev in e.events))
        e.step(1)
        fireworks = [ev for ev in e.events if ev["type"] == "firework"]
        self.assertEqual(len(fireworks), 1)
        self.assertEqual(fireworks[0]["age"], 101)
        e.step(5)
        self.assertEqual(
            len([ev for ev in e.events if ev["type"] == "firework"]), 1)

    def test_camera_zoom_brush_and_pan(self):
        e = Engine(self.catalog)
        self.assertEqual((e.cam_x, e.cam_y, e.zoom), (512.0, 384.0, 1.0))
        # Click at world origin cell center paints 3x3 including negatives.
        e.stroke([(512.0, 384.0)])
        expected = {(dx, dy) for dx in (-1, 0, 1) for dy in (-1, 0, 1)}
        self.assertEqual(e.cells, expected)
        # Zoom anchors the world point under cursor; sequential levels.
        e.zoom_at(1, 300.0, 200.0)
        self.assertEqual(e.zoom, 1.5)
        self.assertAlmostEqual(e.cam_x, 300 - ((300 - 512) / 1.0) * 1.5)
        self.assertAlmostEqual(e.cam_y, 200 - ((200 - 384) / 1.0) * 1.5)
        e.zoom_at(10, 0.0, 0.0)
        self.assertEqual(e.zoom, 3.0)
        e.zoom_at(-1, 0.0, 0.0)
        self.assertEqual(e.zoom, 2.0)
        # Pan is unbounded.
        before_x, before_y = e.cam_x, e.cam_y
        e.pan(1e6, -1e6)
        self.assertEqual((e.cam_x, e.cam_y),
                         (before_x + 1e6, before_y - 1e6))
        # Fast stroke interpolates every <=2 px on screen: continuous band.
        f = Engine(self.catalog)
        f.stroke([(512.0, 384.0), (560.0, 384.0)])
        for wx in range(-1, 5):
            for dy in (-1, 0, 1):
                self.assertIn((wx, dy), f.cells)

    def test_pause_state_and_args(self):
        e = Engine(self.catalog)
        e.set_cells(pattern(["##", "##"], 10, 10))
        e.step(1)
        self.assertEqual((e.epochs, e.created), (1, 1))
        e.set_paused(True)
        # Paint while paused: cells change visually, nothing else moves.
        e.stroke([(12 * 16 + 512.0, 10 * 16 + 384.0)])
        self.assertTrue(any((x, 10) in e.cells for x in (11, 12, 13)))
        e.set_cells(pattern(["##", "##"], 30, 30))
        e.step(5)
        self.assertEqual((e.epochs, e.created, e.died), (1, 1, 0))
        self.assertEqual(e.instances[0]["age"], 0)
        state = e.state()
        self.assertTrue(state["paused"])
        self.assertEqual(set(state["camera"]), {"x", "y", "zoom"})
        e.cam_x, e.cam_y = 100.123456, -50.987654
        self.assertEqual(e.state()["camera"]["x"], 100.123)
        self.assertEqual(e.state()["camera"]["y"], -50.988)
        # Resume: first step sees paused edits (old block dies, new created).
        e.set_paused(False)
        e.step(1)
        self.assertEqual(e.epochs, 2)
        self.assertEqual(e.died, 1)
        self.assertEqual(e.created, 2)
        self.assertEqual([i["figure"] for i in e.instances], ["block"])

        self.assertEqual(app_main.parse_args([]), ("gui", None, None))
        for argv in (["--x"], ["--check", "a"], ["--out", "b"]):
            with self.assertRaises(ValueError):
                app_main.parse_args(argv)


if __name__ == "__main__":
    unittest.main()
