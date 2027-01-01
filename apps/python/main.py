"""Life — Conway's Game of Life, Python/tkinter implementation.

Usage:
  python apps/python/main.py
  python apps/python/main.py --check <scenario.json> --out <result.json>
"""
from __future__ import annotations

import json
import math
import sys
import time
from pathlib import Path

APP_DIR = Path(__file__).resolve().parent
if str(APP_DIR) not in sys.path:
    sys.path.insert(0, str(APP_DIR))

from core import (  # noqa: E402
    CAMERA_MIN_X, CAMERA_MAX_X, CAMERA_MIN_Y, CAMERA_MAX_Y, CELL,
    TICK_MS, VIEW_H, VIEW_W, WORLD_H, WORLD_W, Catalog, Engine, run_scenario,
)

BG = "#000000"
GRID = "#12301F"
ALIVE = "#00E676"
HUD_FG = "#FFFFFF"
FIREWORK_FG = "#FFCC00"
PALETTE = ["#FF3B30", "#FFCC00", "#34C759", "#00C7BE", "#5AC8FA", "#AF52DE", "#FF9500"]
FIREWORK_DURATION = 3.0
FIREWORK_PARTICLES = 28
FIREWORK_LEFT = (24, 384)
FIREWORK_RIGHT = (1000, 384)
GOLDEN = 0.6180339887


def parse_args(argv):
    """Return (mode, check_path, out_path). Raise ValueError on bad arguments."""
    if not argv:
        return "gui", None, None
    check_path = None
    out_path = None
    i = 0
    while i < len(argv):
        arg = argv[i]
        if arg == "--check":
            if i + 1 >= len(argv) or check_path is not None:
                raise ValueError("--check requires exactly one path")
            check_path = argv[i + 1]
            i += 2
        elif arg == "--out":
            if i + 1 >= len(argv) or out_path is not None:
                raise ValueError("--out requires exactly one path")
            out_path = argv[i + 1]
            i += 2
        else:
            raise ValueError(f"unknown argument: {arg}")
    if check_path is None or out_path is None:
        raise ValueError("--check and --out must be used together")
    return "check", check_path, out_path


def run_check(scenario_path, out_path, catalog=None):
    if catalog is None:
        catalog = Catalog.load()
    scenario = json.loads(Path(scenario_path).read_text(encoding="utf-8"))
    result = run_scenario(catalog, scenario)
    out = Path(out_path)
    out.write_text(
        json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8")
    return result


class LifeApp:
    def __init__(self, root, catalog):
        import tkinter as tk

        self.tk = tk
        self.root = root
        self.engine = Engine(catalog)
        self.catalog = catalog

        root.title("Life — Python")
        root.configure(bg=BG)
        root.resizable(False, False)
        root.geometry(f"{VIEW_W}x{VIEW_H}")

        self.canvas = tk.Canvas(
            root, width=VIEW_W, height=VIEW_H, bg=BG,
            highlightthickness=0, bd=0, takefocus=0)
        self.canvas.pack(fill="none", expand=False)

        self.left_down = False
        self.right_down = False
        self.last_left = None
        self.last_pan = None

        # firework animations: list of dicts {figure, epoch, start}
        self.fireworks = []
        self._active_fireworks = []
        self._hud_text = ""

        # canvas item ids
        self._grid_items = []
        self._cell_items = []
        self._firework_items = []
        self._hud_panel = self.canvas.create_rectangle(
            0, 0, VIEW_W, 44, fill=BG, outline="", tags=("hud",))
        self._hud_id = self.canvas.create_text(
            16, 12, anchor="nw", fill=HUD_FG, font=("Consolas", 12), text="",
            tags=("hud",))

        self.canvas.bind("<Button-1>", self._on_left_press)
        self.canvas.bind("<B1-Motion>", self._on_left_motion)
        self.canvas.bind("<ButtonRelease-1>", self._on_left_release)
        self.canvas.bind("<Button-3>", self._on_right_press)
        self.canvas.bind("<B3-Motion>", self._on_right_motion)
        self.canvas.bind("<ButtonRelease-3>", self._on_right_release)

        self._rebuild_world()
        self._update_hud()

        now = time.monotonic()
        self._next_tick = now + TICK_MS / 1000.0
        self._last_frame = now
        root.after(16, self._frame)

    # --- drawing ------------------------------------------------------
    def _visible_cell_range(self):
        cam_x, cam_y = self.engine.cam_x, self.engine.cam_y
        wx0 = max(0, int(math.floor(-cam_x / CELL)))
        wy0 = max(0, int(math.floor(-cam_y / CELL)))
        wx1 = min(WORLD_W - 1, int(math.floor((VIEW_W - 1 - cam_x) / CELL)))
        wy1 = min(WORLD_H - 1, int(math.floor((VIEW_H - 1 - cam_y) / CELL)))
        return wx0, wy0, wx1, wy1

    def _rebuild_world(self):
        c = self.canvas
        for item in self._grid_items:
            c.delete(item)
        for item in self._cell_items:
            c.delete(item)
        self._grid_items = []
        self._cell_items = []

        cam_x, cam_y = self.engine.cam_x, self.engine.cam_y
        wx0, wy0, wx1, wy1 = self._visible_cell_range()

        # Grid lines inside the world only, visible portion.
        x_start = cam_x + wx0 * CELL
        x_end = cam_x + (min(WORLD_W, wx1 + 1)) * CELL
        y_start = cam_y + wy0 * CELL
        y_end = cam_y + (min(WORLD_H, wy1 + 1)) * CELL
        for wx in range(wx0, min(WORLD_W, wx1 + 1) + 1):
            x = cam_x + wx * CELL
            if x_start <= x <= x_end and x < VIEW_W:
                self._grid_items.append(c.create_line(
                    x, y_start, x, y_end, fill=GRID, width=1))
        for wy in range(wy0, min(WORLD_H, wy1 + 1) + 1):
            y = cam_y + wy * CELL
            if y_start <= y <= y_end and y < VIEW_H:
                self._grid_items.append(c.create_line(
                    x_start, y, x_end, y, fill=GRID, width=1))
        self._raise_grid_lower()

        # Live cells in view.
        for wx, wy in self.engine.cells:
            if wx < wx0 or wx > wx1 or wy < wy0 or wy > wy1:
                continue
            sx = wx * CELL + cam_x
            sy = wy * CELL + cam_y
            self._cell_items.append(c.create_rectangle(
                sx + 1, sy + 1, sx + 15, sy + 15,
                fill=ALIVE, outline="", width=0))
        self._raise_cells()
        self._raise_fireworks()

    def _raise_grid_lower(self):
        for item in self._grid_items:
            self.canvas.tag_lower(item)

    def _raise_cells(self):
        for item in self._cell_items:
            self.canvas.tag_raise(item)

    def _raise_fireworks(self):
        for item in self._firework_items:
            self.canvas.tag_raise(item)
        self.canvas.tag_raise("hud")

    def _update_hud(self):
        eng = self.engine
        text = (f"Создано: {eng.created}   Погибло: {eng.died}   "
                f"Эпох: {eng.epochs}")
        if text != self._hud_text:
            self._hud_text = text
            self.canvas.itemconfigure(self._hud_id, text=text)
            self.canvas.tag_raise("hud")

    # --- input --------------------------------------------------------
    def _on_left_press(self, event):
        if self.right_down:
            return
        self.left_down = True
        self.last_left = (event.x, event.y)
        self.engine.stroke([(float(event.x), float(event.y))])
        self._rebuild_world()

    def _on_left_motion(self, event):
        if not self.left_down or self.right_down:
            return
        if self.last_left is None:
            self.last_left = (event.x, event.y)
        prev = self.last_left
        cur = (event.x, event.y)
        if prev != cur:
            self.engine.stroke([(float(prev[0]), float(prev[1])),
                                (float(cur[0]), float(cur[1]))])
            self.last_left = cur
            self._rebuild_world()

    def _on_left_release(self, event):
        self.left_down = False
        self.last_left = None

    def _on_right_press(self, event):
        self.right_down = True
        self.last_left = None
        self.last_pan = (event.x, event.y)

    def _on_right_motion(self, event):
        if not self.right_down or self.last_pan is None:
            return
        dx = event.x - self.last_pan[0]
        dy = event.y - self.last_pan[1]
        if dx or dy:
            self.engine.pan(dx, dy)
            self.last_pan = (event.x, event.y)
            self._rebuild_world()

    def _on_right_release(self, event):
        self.right_down = False
        self.last_pan = None

    # --- frame loop ---------------------------------------------------
    def _simulation_step(self):
        prev_events = len(self.engine.events)
        self.engine.step(1)
        new_events = self.engine.events[prev_events:]
        now = time.monotonic()
        for ev in new_events:
            if ev["type"] == "firework":
                self.fireworks.append({
                    "figure": ev["figure"],
                    "epoch": ev["epoch"],
                    "start": now,
                })
        self._rebuild_world()
        self._update_hud()

    def _frame(self):
        now = time.monotonic()
        interval = TICK_MS / 1000.0
        if now >= self._next_tick:
            lag = now - self._next_tick
            if lag > 1.0:
                # Skip catch-up steps: align timer to now minus remainder.
                self._next_tick = now - (lag % interval)
            self._simulation_step()
            self._next_tick += interval
        self._draw_fireworks(now)
        self.root.after(16, self._frame)

    # --- fireworks ----------------------------------------------------
    def _draw_fireworks(self, now):
        for item in self._firework_items:
            self.canvas.delete(item)
        self._firework_items = []

        active = []
        for anim in self.fireworks:
            t = now - anim["start"]
            if t >= FIREWORK_DURATION:
                continue
            if t >= 0:
                active.append((anim, t))
        self._active_fireworks = active
        self.fireworks = [a for a in self.fireworks
                          if now - a["start"] < FIREWORK_DURATION]

        c = self.canvas
        for k, (anim, t) in enumerate(active):
            epoch = anim["epoch"]
            for side, (ox, oy) in ((0, FIREWORK_LEFT), (1, FIREWORK_RIGHT)):
                for i in range(FIREWORK_PARTICLES):
                    u = i / (FIREWORK_PARTICLES - 1)
                    theta = -math.pi / 3.0 + (2.0 * math.pi / 3.0) * u
                    if side == 1:
                        theta += math.pi
                    z = i * GOLDEN + epoch * 0.137
                    frac = z - math.floor(z)
                    speed = 140.0 + 100.0 * frac
                    px = ox + speed * math.cos(theta) * t
                    py = oy + speed * math.sin(theta) * t + 120.0 * t * t
                    color = PALETTE[(i + epoch) % 7]
                    item = c.create_rectangle(
                        px - 2, py - 2, px + 2, py + 2,
                        fill=color, outline="", width=0)
                    self._firework_items.append(item)
            name = self.catalog.name(anim["figure"])
            item = c.create_text(
                512, 300 + 28 * k, anchor="n", text=name,
                fill=FIREWORK_FG, font=("Consolas", 15))
            self._firework_items.append(item)
        self._raise_fireworks()


def main(argv=None):
    if argv is None:
        argv = sys.argv[1:]
    try:
        mode, check_path, out_path = parse_args(argv)
    except ValueError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2
    if mode == "check":
        try:
            run_check(check_path, out_path)
        except Exception as exc:
            print(f"error: {exc}", file=sys.stderr)
            return 1
        return 0

    import tkinter as tk
    catalog = Catalog.load()
    root = tk.Tk()
    LifeApp(root, catalog)
    root.mainloop()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
