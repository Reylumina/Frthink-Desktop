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

    def test_measure_reports_coupling_and_view_contract_metrics(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            (project.root / "internal/app/one.go").write_text(
                "package app\n"
                'import (\n'
                '\t"frthink/internal/core/workflow"\n'
                '\t"frthink/internal/app/readerview"\n'
                ')\n'
                "type controller struct { app *App }\n"
                "func (s *Session) Save(a *App) { _ = a }\n",
                encoding="utf-8",
            )
            (project.root / "internal/app/readerview/page.go").write_text(
                "package readerview\n"
                "type Props struct {\n"
                "\tTitle string\n"
                "\tOnSave func()\n"
                "\tOnOpen func(id string)\n"
                "}\n",
                encoding="utf-8",
            )
            (project.root / "internal/engine/runtime").mkdir(parents=True)
            (project.root / "internal/engine/runtime/alias.go").write_text(
                "package runtime\ntype Client = pccore.Client\n",
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            self.assertEqual(report.metrics["app_backrefs"], 1)
            self.assertEqual(report.metrics["session_app_params"], 1)
            self.assertEqual(report.metrics["app_business_core_imports"], 1)
            self.assertEqual(report.metrics["app_internal_imports"], 2)
            self.assertEqual(report.metrics["engine_reexport_aliases"], 1)
            self.assertEqual(report.metrics["view_func_props"], 2)

    def test_struct_fields_cover_multiline_embedded_and_ignore_non_fields(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            (project.root / "internal/app/shapes.go").write_text(
                "package app\n"
                "type single struct { app *App }\n"
                "type multi struct {\n"
                "\tapp *App\n"
                "\tname string\n"
                "}\n"
                "type embedded struct {\n"
                "\t*App\n"
                "}\n"
                "type genericController[T any] struct {\n"
                "\tapp *App\n"
                "\tstate T\n"
                "}\n"
                "type negative struct {\n"
                "\t// app *App\n"
                "\t/* *App */\n"
                "\tother *AppState\n"
                "\tvalue App\n"
                '\tnote string `json:"app *App"`\n'
                "}\n"
                'var text = "app *App"\n'
                "var raw = `app *App`\n"
                "type callback func(a *App)\n"
                "func free(a *App) {}\n",
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            self.assertEqual(report.metrics["app_backrefs"], 4)

    def test_session_app_params_cover_multiline_generic_and_ignore_non_params(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            (project.root / "internal/app/sessions.go").write_text(
                "package app\n"
                "type Session[T any] struct{}\n"
                "func (s *Session) One(a *App) {}\n"
                "func (s *Session) Multi(\n"
                "\tctx context.Context,\n"
                "\ta *App,\n"
                "\tname string,\n"
                ") {}\n"
                "func (s *Session[T]) Generic(a *App) {}\n"
                "func (s *Session) Grouped(a, b *App) {}\n"
                "func (s *Session) Callback(cb func(*App)) {}\n"
                "func (s Session) Value(a *App) {}\n"
                "func (s *Session) Slice(xs []*App) {}\n"
                "func (s *Session) Plain(name string) {}\n"
                "func (s *App) Other(a *App) {}\n"
                "// func (s *Session) Commented(a *App) {}\n"
                'const note = "func (s *Session) String(a *App) {}"\n',
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            # One, Multi, Generic, and Grouped take a *App parameter directly.
            self.assertEqual(report.metrics["session_app_params"], 4)

    def test_view_func_props_counts_direct_fields_once_per_name(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            (project.root / "internal/app/readerview/page.go").write_text(
                "package readerview\n"
                "type InlineProps struct { OnSave func() }\n"
                "type MultiProps struct {\n"
                "\t// OnFake func()\n"
                '\tNote string `json:"OnFake func()"`\n'
                "\tOnRun func(func() error)\n"
                "\tOnOpen func(id string) error\n"
                "\tNested struct { OnInner func() }\n"
                "}\n"
                "type GenericProps[T any] struct {\n"
                "\tOnPick func(T)\n"
                "}\n"
                "type CombinedProps struct {\n"
                "\tOnA, OnB func()\n"
                "}\n"
                "type Holder struct { OnAny func() }\n",
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            self.assertEqual(report.metrics["view_func_props"], 6)

    def test_test_hygiene_metrics_ignore_comments_strings_and_production_code(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._make_repo(temp)
            budget = {"test_time_sleep": 0, "test_context_background": 0}
            (project.root / arch.BUDGET_RELPATH).write_text(json.dumps(budget), encoding="utf-8")
            nested = project.root / "internal/core/models/nested"
            nested.mkdir(parents=True)
            (project.root / "internal/app/sample_test.go").write_text(
                "package app\n"
                "// time.Sleep(time.Second) context.Background()\n"
                "/* time.Sleep(1); context.Background() */\n"
                'const note = "time.Sleep(1) context.Background()"\n'
                "func TestOne() {\n"
                "\ttime.Sleep(time.Millisecond)\n"
                "\t_ = context.Background()\n"
                "}\n",
                encoding="utf-8",
            )
            (nested / "nested_test.go").write_text(
                "package nested\n"
                "func TestTwo() {\n"
                "\ttime.Sleep(time.Millisecond)\n"
                "\t_ = context.Background()\n"
                "}\n",
                encoding="utf-8",
            )
            (project.root / "internal/app/prod.go").write_text(
                "package app\n"
                "func prod() {\n"
                "\ttime.Sleep(time.Second)\n"
                "\t_ = context.Background()\n"
                "}\n",
                encoding="utf-8",
            )
            report = arch.evaluate(project)
            self.assertEqual(report.metrics["test_time_sleep"], 2)
            self.assertEqual(report.metrics["test_context_background"], 2)
            self.assertFalse(report.passed)
            self.assertTrue(
                any("test_time_sleep: 2 exceeds ratchet ceiling 0" in err for err in report.ratchet_errors)
            )
            self.assertTrue(
                any(
                    "test_context_background: 2 exceeds ratchet ceiling 0" in err
                    for err in report.ratchet_errors
                )
            )
            formatted = arch.format_report(report)
            self.assertIn("test_time_sleep=2", formatted)
            self.assertIn("test_context_background=2", formatted)

    def test_real_repo_metrics_remain_measurable_and_tests_are_clean(self) -> None:
        report = arch.evaluate(DEFAULT)
        for key in (
            "app_files",
            "app_methods",
            "session_methods",
            "app_backrefs",
            "session_app_params",
            "app_business_core_imports",
            "app_internal_imports",
            "view_func_props",
        ):
            self.assertGreater(report.metrics[key], 0, key)
        self.assertEqual(report.metrics["engine_reexport_aliases"], 0)
        self.assertEqual(report.metrics["test_time_sleep"], 0)
        self.assertEqual(report.metrics["test_context_background"], 0)
        formatted = arch.format_report(report)
        self.assertIn("test_time_sleep=0", formatted)
        self.assertIn("test_context_background=0", formatted)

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
