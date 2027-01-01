"""Compare --check output of the application core with all 14 reference scenarios."""
from __future__ import annotations

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

APP_DIR = Path(__file__).resolve().parents[1]
TESTS_DIR = Path(__file__).resolve().parent
SHARED_DIR = TESTS_DIR / "shared"
MAIN = APP_DIR / "main.py"

if str(APP_DIR) not in sys.path:
    sys.path.insert(0, str(APP_DIR))

from core import Catalog, run_scenario  # noqa: E402


class CheckScenariosTest(unittest.TestCase):
    def test_catalog_copy_has_five_figures_31_variants(self):
        catalog = Catalog.load(APP_DIR / "catalog.json")
        self.assertEqual(len(catalog.figures), 5)
        self.assertEqual(len(catalog.by_variant), 31)
        self.assertEqual(
            {fid: f["name"] for fid, f in catalog.figures.items()},
            {
                "block": "Блок",
                "blinker": "Мигалка",
                "glider": "Планер",
                "toad": "Жаба",
                "beacon": "Маяк",
            },
        )

    def test_all_scenarios_in_process(self):
        catalog = Catalog.load(APP_DIR / "catalog.json")
        scenarios = sorted((SHARED_DIR / "scenarios").glob("*.json"))
        self.assertEqual(len(scenarios), 14)
        for path in scenarios:
            with self.subTest(scenario=path.name):
                scenario = json.loads(path.read_text(encoding="utf-8"))
                result = run_scenario(catalog, scenario)
                expected_path = SHARED_DIR / "expected" / path.name
                expected = json.loads(expected_path.read_text(encoding="utf-8"))
                self.assertEqual(result, expected)

    def test_all_scenarios_via_cli(self):
        scenarios = sorted((SHARED_DIR / "scenarios").glob("*.json"))
        self.assertEqual(len(scenarios), 14)
        with tempfile.TemporaryDirectory() as tmp:
            for path in scenarios:
                with self.subTest(scenario=path.name):
                    out = Path(tmp) / path.name
                    proc = subprocess.run(
                        [sys.executable, str(MAIN), "--check", str(path),
                         "--out", str(out)],
                        capture_output=True, text=True, cwd=tmp,
                        encoding="utf-8")
                    self.assertEqual(proc.returncode, 0, proc.stderr)
                    result = json.loads(out.read_text(encoding="utf-8"))
                    expected = json.loads(
                        (SHARED_DIR / "expected" / path.name)
                        .read_text(encoding="utf-8"))
                    self.assertEqual(result, expected)

    def test_cli_rejects_unknown_arguments_with_code_2(self):
        proc = subprocess.run(
            [sys.executable, str(MAIN), "--bogus"],
            capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2)
        proc = subprocess.run(
            [sys.executable, str(MAIN), "--check", "x.json"],
            capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2)

    def test_app_works_without_shared_directory(self):
        # Copy only the application folder into a temp directory and run --check.
        with tempfile.TemporaryDirectory() as tmp:
            import shutil
            app_copy = Path(tmp) / "app"
            shutil.copytree(APP_DIR, app_copy,
                            ignore=shutil.ignore_patterns("tests", "__pycache__"))
            scenario = SHARED_DIR / "scenarios" / "firework_threshold.json"
            out = Path(tmp) / "out.json"
            proc = subprocess.run(
                [sys.executable, str(app_copy / "main.py"),
                 "--check", str(scenario), "--out", str(out)],
                capture_output=True, text=True, cwd=tmp, encoding="utf-8")
            self.assertEqual(proc.returncode, 0, proc.stderr)
            result = json.loads(out.read_text(encoding="utf-8"))
            expected = json.loads(
                (SHARED_DIR / "expected" / "firework_threshold.json")
                .read_text(encoding="utf-8"))
            self.assertEqual(result, expected)


if __name__ == "__main__":
    unittest.main()
