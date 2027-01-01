"""Life v2 — Conway's Game of Life, Python/tkinter implementation.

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
    CELL, TICK_MS, VIEW_H, VIEW_W, Catalog, Engine, run_scenario,
)

BG = "#000000"
GRID = "#262626"
ALIVE = "#FFFFFF"
FG = "#FFFFFF"
PALETTE = ["#FFFFFF", "#D9D9D9", "#B3B3B3", "#8C8C8C", "#666666"]
FIREWORK_DURATION = 3.0
FIREWORK_PARTICLES = 28
FIREWORK_LEFT = (24, 744)
FIREWORK_RIGHT = (1000, 744)
GOLDEN = 0.6180339887
JOURNAL_MAX = 10
JOURNAL_FONT = ("Consolas", 10)
HUD_FONT = ("Consolas", 12)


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
        # created journal entries: list of (epoch, figure_id)
        self.created_log = []
        self._journal_signature = None
        self._hud_text = ""
        self._paused_at = None

        self.canvas.create_rectangle(
            0, 0, VIEW_W, 44, fill=BG, outline="",
            tags=("hud", "hud_panel"))
        self._hud_id = self.canvas.create_text(
            16, 12, anchor="nw", fill=FG, font=HUD_FONT, text="",
            tags=("hud", "hud_text"))

        self.canvas.bind("<Button-1>", self._on_left_press)
        self.canvas.bind("<B1-Motion>", self._on_left_motion)
        self.canvas.bind("<ButtonRelease-1>", self._on_left_release)
        self.canvas.bind("<Button-3>", self._on_right_press)
        self.canvas.bind("<B3-Motion>", self._on_right_motion)
        self.canvas.bind("<ButtonRelease-3>", self._on_right_release)
        self.canvas.bind("<MouseWheel>", self._on_wheel)
        self.canvas.bind("<Button-4>", self._on_wheel_up)
        self.canvas.bind("<Button-5>", self._on_wheel_down)
        root.bind_all("<KeyPress-space>", self._on_space)

        self._rebuild_world()
        self._update_hud()
        self._update_journal()

        now = time.monotonic()
        self._next_tick = now + TICK_MS / 1000.0
        root.after(16, self._frame)

    # --- drawing ------------------------------------------------------
    def _raise_layers(self):
        c = self.canvas
        c.tag_lower("grid")
        c.tag_raise("cell")
        c.tag_raise("firework")
        c.tag_raise("hud")
        c.tag_raise("journal_bg")
        c.tag_raise("journal_text")

    def _raise_overlays(self):
        c = self.canvas
        c.tag_raise("hud")
        c.tag_raise("journal_bg")
        c.tag_raise("journal_text")

    def _rebuild_world(self):
        c = self.canvas
        c.delete("grid")
        c.delete("cell")

        eng = self.engine
        cam_x, cam_y = eng.cam_x, eng.cam_y
        scale = CELL * eng.zoom

        # Infinite grid across the whole window.
        first_wx = math.floor((0 - cam_x) / scale)
        for wx in range(first_wx, first_wx + int(VIEW_W / scale) + 3):
            x = cam_x + wx * scale
            if -1 <= x <= VIEW_W + 1:
                c.create_line(x, 0, x, VIEW_H, fill=GRID, width=1,
                              tags=("grid",))
        first_wy = math.floor((0 - cam_y) / scale)
        for wy in range(first_wy, first_wy + int(VIEW_H / scale) + 3):
            y = cam_y + wy * scale
            if -1 <= y <= VIEW_H + 1:
                c.create_line(0, y, VIEW_W, y, fill=GRID, width=1,
                              tags=("grid",))

        # Live cells visible in the window (any integer coordinates).
        wx0 = math.floor((0 - cam_x) / scale)
        wx1 = math.floor((VIEW_W - cam_x) / scale)
        wy0 = math.floor((0 - cam_y) / scale)
        wy1 = math.floor((VIEW_H - cam_y) / scale)
        for wx, wy in eng.cells:
            if wx < wx0 or wx > wx1 or wy < wy0 or wy > wy1:
                continue
            sx = cam_x + wx * scale
            sy = cam_y + wy * scale
            c.create_rectangle(
                sx + 1, sy + 1, sx + scale - 1, sy + scale - 1,
                fill=ALIVE, outline="", width=0, tags=("cell",))
        self._raise_layers()

    def _update_hud(self):
        eng = self.engine
        text = (f"Создано: {eng.created}   Погибло: {eng.died}   "
                f"Эпох: {eng.epochs}")
        if eng.paused:
            text += "   ПАУЗА"
        if text != self._hud_text:
            self._hud_text = text
            self.canvas.itemconfigure(self._hud_id, text=text)

    def _update_journal(self):
        lines = self.created_log[-JOURNAL_MAX:]
        signature = tuple(lines)
        if signature == self._journal_signature:
            return
        self._journal_signature = signature
        c = self.canvas
        c.delete("journal_bg")
        c.delete("journal_text")
        for k, (epoch, figure) in enumerate(lines):
            text = f"эпоха {epoch} — {self.catalog.name(figure)}"
            item = c.create_text(
                1008, 12 + 20 * k, anchor="ne", text=text,
                fill=FG, font=JOURNAL_FONT, tags=("journal_text",))
            bbox = c.bbox(item)
            if bbox:
                c.create_rectangle(
                    bbox[0] - 3, bbox[1] - 1, bbox[2] + 3, bbox[3] + 1,
                    fill=BG, outline="", tags=("journal_bg",))
        self._raise_overlays()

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

    def _on_wheel(self, event):
        if event.delta == 0:
            return "break"
        steps = int(event.delta / 120)
        if steps == 0:
            steps = 1 if event.delta > 0 else -1
        self.engine.zoom_at(steps, event.x, event.y)
        self._rebuild_world()
        return "break"

    def _on_wheel_up(self, event):
        self.engine.zoom_at(1, event.x, event.y)
        self._rebuild_world()
        return "break"

    def _on_wheel_down(self, event):
        self.engine.zoom_at(-1, event.x, event.y)
        self._rebuild_world()
        return "break"

    def _on_space(self, event=None):
        now = time.monotonic()
        if not self.engine.paused:
            self.engine.set_paused(True)
            self._paused_at = now
        else:
            self.engine.set_paused(False)
            if self._paused_at is not None:
                delta = now - self._paused_at
                for anim in self.fireworks:
                    anim["start"] += delta
                self._paused_at = None
            self._next_tick = now + TICK_MS / 1000.0
        self._update_hud()
        return "break"

    # --- frame loop ---------------------------------------------------
    def _simulation_step(self):
        prev_events = len(self.engine.events)
        self.engine.step(1)
        new_events = self.engine.events[prev_events:]
        now = time.monotonic()
        log_changed = False
        for ev in new_events:
            if ev["type"] == "created":
                self.created_log.append((ev["epoch"], ev["figure"]))
                log_changed = True
            elif ev["type"] == "firework":
                self.fireworks.append({
                    "figure": ev["figure"],
                    "epoch": ev["epoch"],
                    "start": now,
                })
        self._rebuild_world()
        self._update_hud()
        if log_changed:
            self._update_journal()

    def _frame(self):
        now = time.monotonic()
        interval = TICK_MS / 1000.0
        if not self.engine.paused and now >= self._next_tick:
            lag = now - self._next_tick
            if lag > 1.0:
                # Skip catch-up steps: align timer to now minus remainder.
                self._next_tick = now - (lag % interval)
            self._simulation_step()
            self._next_tick += interval
        if self.engine.paused and self._paused_at is not None:
            anim_now = self._paused_at
        else:
            anim_now = now
        self._draw_fireworks(anim_now)
        self.root.after(16, self._frame)

    # --- fireworks ----------------------------------------------------
    def _draw_fireworks(self, eff_now):
        c = self.canvas
        c.delete("firework")

        active = []
        keep = []
        for anim in self.fireworks:
            t = eff_now - anim["start"]
            if t >= FIREWORK_DURATION:
                continue
            keep.append(anim)
            if t >= 0:
                active.append((anim, t))
        self.fireworks = keep

        for anim, t in active:
            epoch = anim["epoch"]
            for side, (ox, oy) in ((0, FIREWORK_LEFT), (1, FIREWORK_RIGHT)):
                for i in range(FIREWORK_PARTICLES):
                    u = i / (FIREWORK_PARTICLES - 1)
                    theta = (-2.0 * math.pi / 3.0) + (math.pi / 3.0) * u
                    z = i * GOLDEN + epoch * 0.137
                    frac = z - math.floor(z)
                    speed = 140.0 + 100.0 * frac
                    vx = speed * math.cos(theta)
                    vy = speed * math.sin(theta)
                    if side == 1:
                        vx = -vx
                    px = ox + vx * t
                    py = oy + vy * t + 120.0 * t * t
                    color = PALETTE[(i + epoch) % 5]
                    c.create_rectangle(
                        px - 2, py - 2, px + 2, py + 2,
                        fill=color, outline="", width=0,
                        tags=("firework",))
        if active:
            self._raise_overlays()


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
