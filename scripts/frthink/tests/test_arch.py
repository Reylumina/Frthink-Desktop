from __future__ import annotations

import json
import re
import tempfile
import unittest
from pathlib import Path

from scripts.frthink import arch
from scripts.frthink.project import DEFAULT, Project


class ArchTest(unittest.TestCase):
    def _make_repo(self, temp: str) -> Project:
        root = Path(temp)
        (root / "scripts" / "frthink").mkdir(parents=True)
        (root / "internal" / "core" / "models").mkdir(parents=True)
        (root / "internal" / "app" / "readerview").mkdir(parents=True)
        (root / "internal" / "kit").mkdir(parents=True)
        return Project(root)

    def test_boundary_violation_detected_for_core_and_subview(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            (project.root / "internal/core/models/bad.go").write_text(
                'package models\nimport "github.com/egoist/mygo/ui"\n',
                encoding="utf-8",
            )
            (project.root / "internal/app/readerview/bad.go").write_text(
                'package readerview\nimport (\n\t"frthink/internal/app"\n\t"frthink/internal/core/llm"\n)\n',
                encoding="utf-8",
            )
            errors = arch.check_boundaries(project)
            self.assertEqual(len(errors), 3)
            self.assertTrue(any("mygo/ui" in err for err in errors))
            self.assertTrue(any("internal/app" in err for err in errors))
            self.assertTrue(any("internal/core/llm" in err for err in errors))

    def test_measure_ignores_comments_and_strings_and_reports_oversized(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            budget = {"app_methods": 1, "app_invalidates": 1, "max_file_lines": 20}
            (project.root / arch.BUDGET_RELPATH).write_text(json.dumps(budget), encoding="utf-8")
            (project.root / "internal/app/one.go").write_text(
                "package app\n"
                "// a.Invalidate() in line comment\n"
                "/* func (a *App) Fake() { llm.Call() } */\n"
                'const note = "a.Invalidate() in string"\n'
                "type cb func(s *Session)\n"
                "func (a *App) Real() { a.Invalidate() }\n",
                encoding="utf-8",
            )
            (project.root / "internal/core/models/big.go").write_text(
                "package models\n" + "\n" * 25,
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            self.assertEqual(report.metrics["app_methods"], 1)
            self.assertEqual(report.metrics["app_invalidates"], 1)
            self.assertEqual(report.metrics["app_llm_calls"], 0)
            self.assertEqual(report.oversized, (("internal/core/models/big.go", 26),))
            self.assertFalse(report.passed)

    def test_ratchet_fails_on_regression_and_tightens_downward_only(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            budget = {
                "app_files": 2,
                "app_methods": 2,
                "session_methods": 1,
                "app_invalidates": 1,
                "app_llm_calls": 1,
                "app_store_calls": 1,
                "max_file_lines": 650,
            }
            (project.root / arch.BUDGET_RELPATH).write_text(json.dumps(budget), encoding="utf-8")
            (project.root / "internal/app/one.go").write_text(
                "package app\nfunc (a *App) A() { a.Invalidate() }\n",
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            self.assertTrue(report.passed)
            self.assertTrue(any("app_methods" in item for item in report.improvements))

            changes = arch.tighten_budget(project)
            self.assertTrue(any(c.startswith("app_methods: 2 -> 1") for c in changes))
            locked = arch.load_budget(project)
            self.assertEqual(locked["app_methods"], 1)
            self.assertEqual(locked["app_llm_calls"], 0)

            (project.root / "internal/app/one.go").write_text(
                "package app\nfunc (a *App) A() {}\nfunc (a *App) B() {}\n",
                encoding="utf-8",
            )
            regressed = arch.evaluate(project)
            self.assertFalse(regressed.passed)
            self.assertTrue(any("app_methods: 2 exceeds ratchet ceiling 1" in e for e in regressed.ratchet_errors))

    def test_boundary_rules_stay_in_sync_with_golangci_depguard(self) -> None:
        """Guard against drift between arch.BOUNDARY_RULES and .golangci.yml depguard."""
        golangci = (DEFAULT.root / ".golangci.yml").read_text(encoding="utf-8")
        # Extract each depguard rule block's denied packages.
        blocks = re.split(r"\n        ([a-z0-9-]+):\n", golangci.split("depguard:\n", 1)[1].split("\n    interfacebloat:", 1)[0])
        yaml_rules: dict[str, set[str]] = {}
        for idx in range(1, len(blocks), 2):
            rule_name, body = blocks[idx], blocks[idx + 1]
            yaml_rules[rule_name] = set(re.findall(r"pkg:\s*(\S+)", body))

        python_rules = {
            rule.name: set(rule.deny_exact) | set(rule.deny_prefixes)
            for rule in arch.BOUNDARY_RULES
        }
        self.assertEqual(python_rules, yaml_rules)
