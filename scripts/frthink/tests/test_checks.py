from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from scripts.frthink import checks
from scripts.frthink.project import Project


class ChecksTest(unittest.TestCase):
    def test_full_adds_cross_builds(self) -> None:
        names = {step.name for step in checks.build_steps(Project(), full=True)}
        self.assertIn(checks.StepName.CROSS_LINUX, names)
        self.assertIn(checks.StepName.CROSS_DARWIN, names)

    def test_select_by_name_or_command(self) -> None:
        steps = checks.build_steps(Project(), full=False)
        selected = checks.select_steps(steps, ["go test", "golangci-lint"])
        self.assertEqual(
            [step.name for step in selected],
            [checks.StepName.GOLANGCI_LINT, checks.StepName.GO_TEST],
        )

    def test_unknown_step_fails(self) -> None:
        steps = checks.build_steps(Project(), full=False)
        with self.assertRaises(SystemExit):
            checks.select_steps(steps, ["missing"])

    def test_oversized_reports_only_large_go_files(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "internal").mkdir()
            (root / "internal" / "big.go").write_text("\n" * 651, encoding="utf-8")
            (root / "internal" / "small.go").write_text("\n", encoding="utf-8")
            found = list(checks.oversized(Project(root)))
            self.assertEqual(found, [(Path("internal/big.go"), 651)])

    def test_format_result_tails_failure(self) -> None:
        step = checks.Step(checks.StepName.GO_TEST, ("go", "test"))
        result = checks.Result(step, False, "\n".join(f"line {i}" for i in range(30)), 0.5)
        rendered = checks.format_result(result)
        self.assertTrue(rendered.startswith("FAIL go test\n"))
        self.assertIn("line 29", rendered)
        self.assertNotIn("line 0", rendered)
