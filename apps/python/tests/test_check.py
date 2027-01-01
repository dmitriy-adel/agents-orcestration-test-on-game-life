"""Check --check v2 output against all 6 reference scenarios."""
from __future__ import annotations

import json
import shutil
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
    def test_all_six_scenarios_match_expected(self):
        catalog = Catalog.load(APP_DIR / "catalog.json")
        self.assertEqual(len(catalog.figures), 5)
        self.assertEqual(len(catalog.by_variant), 31)
        scenarios = sorted((SHARED_DIR / "scenarios").glob("*.json"))
        self.assertEqual(len(scenarios), 6)
        for path in scenarios:
            with self.subTest(scenario=path.name):
                scenario = json.loads(path.read_text(encoding="utf-8"))
                result = run_scenario(catalog, scenario)
                expected = json.loads(
                    (SHARED_DIR / "expected" / path.name)
                    .read_text(encoding="utf-8"))
                self.assertEqual(result, expected)

    def test_cli_self_contained_and_errors(self):
        scenarios = sorted((SHARED_DIR / "scenarios").glob("*.json"))
        self.assertEqual(len(scenarios), 6)
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            app_copy = tmp_path / "app"
            shutil.copytree(
                APP_DIR, app_copy,
                ignore=shutil.ignore_patterns("tests", "__pycache__"))
            for path in scenarios:
                with self.subTest(scenario=path.name):
                    out = tmp_path / path.name
                    proc = subprocess.run(
                        [sys.executable, str(app_copy / "main.py"),
                         "--check", str(path), "--out", str(out)],
                        capture_output=True, text=True, cwd=tmp,
                        encoding="utf-8")
                    self.assertEqual(proc.returncode, 0, proc.stderr)
                    result = json.loads(out.read_text(encoding="utf-8"))
                    expected = json.loads(
                        (SHARED_DIR / "expected" / path.name)
                        .read_text(encoding="utf-8"))
                    self.assertEqual(result, expected)
            bad = subprocess.run(
                [sys.executable, str(MAIN), "--bogus"],
                capture_output=True, text=True)
            self.assertEqual(bad.returncode, 2)
            incomplete = subprocess.run(
                [sys.executable, str(MAIN), "--check", "x.json"],
                capture_output=True, text=True)
            self.assertEqual(incomplete.returncode, 2)


if __name__ == "__main__":
    unittest.main()
