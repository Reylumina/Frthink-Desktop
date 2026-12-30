from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from scripts.frthink import checks, cli
from scripts.frthink.project import Project


class ChecksTest(unittest.TestCase):
    def test_full_adds_cross_builds_and_go_vet(self) -> None:
        names = {step.name for step in checks.build_steps(Project(), full=True)}
        self.assertIn(checks.StepName.ARCH, names)
        self.assertIn(checks.StepName.GO_VET, names)
        self.assertIn(checks.StepName.PY_TEST, names)
        self.assertIn(checks.StepName.CROSS_LINUX, names)
        self.assertIn(checks.StepName.CROSS_DARWIN, names)

    def test_changed_clean_tree_skips_go_steps(self) -> None:
        scope = checks.ChangedScope(
            go_files=(),
            go_packages=(),
            build_packages=(),
            ui_touched=False,
            config_touched=False,
            python_touched=False,
        )
        names = [step.name for step in checks.build_steps(Project(), full=False, changed=True, scope=scope)]
        self.assertEqual(names, [checks.StepName.ARCH])

    def test_changed_core_only_skips_mygo_vet_and_builds_dependents(self) -> None:
        scope = checks.ChangedScope(
            go_files=("internal/core/workflow/distill.go",),
            go_packages=("./internal/core/workflow",),
            build_packages=("./internal/core/workflow", "./internal/core/pccore"),
            ui_touched=False,
            config_touched=False,
            python_touched=False,
        )
        steps = checks.build_steps(Project(), full=False, changed=True, scope=scope)
        by_name = {step.name: step for step in steps}
        self.assertNotIn(checks.StepName.MYGO_VET, by_name)
        self.assertEqual(by_name[checks.StepName.GOLANGCI_LINT].command, ("golangci-lint", "run", "./internal/core/workflow"))
        self.assertEqual(by_name[checks.StepName.GO_BUILD].command, ("go", "build", "./internal/core/workflow", "./internal/core/pccore"))
        self.assertEqual(by_name[checks.StepName.GO_TEST].command, ("go", "test", "./internal/core/workflow", "./internal/core/pccore"))

    def test_changed_ui_and_python_includes_mygo_vet_and_py_test(self) -> None:
        scope = checks.ChangedScope(
            go_files=("internal/design/tokens.go",),
            go_packages=("./internal/design",),
            build_packages=("./internal/design",),
            ui_touched=True,
            config_touched=False,
            python_touched=True,
        )
        names = [step.name for step in checks.build_steps(Project(), full=False, changed=True, scope=scope)]
        self.assertIn(checks.StepName.PY_TEST, names)
        self.assertIn(checks.StepName.MYGO_VET, names)

    def test_expand_dependent_packages_includes_transitive_callers(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "internal/core/models").mkdir(parents=True)
            (root / "internal/core/workflow").mkdir(parents=True)
            (root / "internal/app").mkdir(parents=True)
            (root / "internal/core/models/m.go").write_text("package models\n", encoding="utf-8")
            (root / "internal/core/workflow/w.go").write_text(
                'package workflow\nimport "frthink/internal/core/models"\n',
                encoding="utf-8",
            )
            (root / "internal/app/a.go").write_text(
                'package app\nimport "frthink/internal/core/workflow"\n',
                encoding="utf-8",
            )
            expanded = checks.expand_dependent_packages(Project(root), ("./internal/core/models",))
            self.assertEqual(
                expanded,
                ("./internal/app", "./internal/core/models", "./internal/core/workflow"),
            )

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

    def test_cli_supports_fail_fast_boolean_optional_action(self) -> None:
        parser = cli.build_parser()
        self.assertTrue(parser.parse_args(["check"]).fail_fast)
        self.assertTrue(parser.parse_args(["check", "--fail-fast"]).fail_fast)
        self.assertFalse(parser.parse_args(["check", "--no-fail-fast"]).fail_fast)

    def test_format_result_tails_failure(self) -> None:
        step = checks.Step(checks.StepName.GO_TEST, ("go", "test"))
        result = checks.Result(step, False, "\n".join(f"line {i}" for i in range(30)), 0.5)
        rendered = checks.format_result(result)
        self.assertTrue(rendered.startswith("FAIL go test (0.5s)\n"))
        self.assertIn("line 29", rendered)
        self.assertNotIn("line 0", rendered)
