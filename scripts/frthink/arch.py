"""Architecture boundary and ratchet checks for Frthink Desktop."""
from __future__ import annotations

import json
import re
from collections.abc import Iterable, Iterator
from dataclasses import dataclass
from pathlib import Path

from .project import Project

BUDGET_RELPATH = Path("scripts/frthink/arch_budget.json")
MODULE_PREFIX = "frthink/"

_IMPORT_BLOCK_RE = re.compile(r"import\s*\((.*?)\)", re.DOTALL)
_IMPORT_SINGLE_RE = re.compile(r'^\s*import\s+(?:[A-Za-z0-9_.]+\s+)?"([^"]+)"', re.MULTILINE)
_IMPORT_PATH_RE = re.compile(r'"([^"]+)"')

# Matches Go line comments, block comments, raw strings, and interpreted strings
# in a single pass so metric regexes never count commented-out code or string literals.
_GO_NON_CODE_RE = re.compile(
    r"//[^\n]*"
    r"|/\*.*?\*/"
    r"|`[^`]*`"
    r'|"(?:\\.|[^"\\])*"',
    re.DOTALL,
)

_APP_METHOD_RE = re.compile(r"^func\s*\(\s*\w+\s*\*App\s*\)\s*[A-Za-z_]", re.MULTILINE)
_SESSION_METHOD_RE = re.compile(r"^func\s*\(\s*\w+\s*\*Session\s*\)\s*[A-Za-z_]", re.MULTILINE)
_INVALIDATE_RE = re.compile(r"\.Invalidate\(")
_LLM_CALL_RE = re.compile(r"\bllm\.")
_STORE_CALL_RE = re.compile(r"\bstore\.|\ba\.store\.")
_REACTIVE_PATTERNS: dict[str, re.Pattern[str]] = {
    "ui.NewStore": re.compile(r"\bui\.NewStore\b"),
    "ui.ForStore": re.compile(r"\bui\.ForStore\b"),
    "ui.NewMemo": re.compile(r"\bui\.NewMemo(?:Func)?\b"),
    "ui.NewSelector": re.compile(r"\bui\.NewSelector\b"),
    "ui.DialogFor": re.compile(r"\bui\.DialogFor\b"),
    "ui.Watch": re.compile(r"\bui\.Watch\b"),
}


@dataclass(frozen=True, slots=True)
class BoundaryRule:
    """Declarative layer import restriction mirroring .golangci.yml depguard rules."""

    name: str
    label: str
    roots: tuple[str, ...]
    direct_only: bool = False
    subpackages_only: bool = False
    deny_exact: frozenset[str] = frozenset()
    deny_prefixes: tuple[str, ...] = ()

    def denies(self, imp: str) -> bool:
        if imp in self.deny_exact:
            return True
        return any(imp == prefix or imp.startswith(f"{prefix}/") for prefix in self.deny_prefixes)


BOUNDARY_RULES: tuple[BoundaryRule, ...] = (
    BoundaryRule(
        name="core-no-ui",
        label="core/engine package",
        roots=("internal/core", "internal/engine"),
        deny_prefixes=(
            "github.com/egoist/mygo",
            "frthink/internal/app",
            "frthink/internal/kit",
            "frthink/internal/design",
            "frthink/internal/filedialog",
        ),
    ),
    BoundaryRule(
        name="app-no-direct-core-io",
        label="app package",
        roots=("internal/app",),
        direct_only=True,
        deny_prefixes=(
            "frthink/internal/core/llm",
            "frthink/internal/core/pccore",
            "frthink/internal/core/archive",
            "frthink/internal/core/backup",
            "frthink/internal/core/store",
        ),
    ),
    BoundaryRule(
        name="subviews-pure",
        label="view subpackage",
        roots=("internal/app",),
        subpackages_only=True,
        deny_exact=frozenset({"frthink/internal/app"}),
        deny_prefixes=(
            "frthink/internal/core/llm",
            "frthink/internal/core/store",
            "frthink/internal/core/pccore",
            "frthink/internal/core/archive",
            "frthink/internal/core/backup",
        ),
    ),
    BoundaryRule(
        name="kit-design-pure",
        label="shared UI layer",
        roots=("internal/kit", "internal/design"),
        deny_prefixes=(
            "frthink/internal/app",
            "frthink/internal/core/llm",
            "frthink/internal/core/store",
            "frthink/internal/core/pccore",
            "frthink/internal/core/archive",
            "frthink/internal/core/backup",
            "frthink/internal/core/prompts",
        ),
    ),
)


@dataclass(frozen=True, slots=True)
class ArchReport:
    """Measured architectural metrics and boundary violations."""

    metrics: dict[str, int]
    reactive: dict[str, int]
    boundary_errors: tuple[str, ...]
    ratchet_errors: tuple[str, ...]
    improvements: tuple[str, ...]
    oversized: tuple[tuple[str, int], ...]

    @property
    def passed(self) -> bool:
        return not (self.boundary_errors or self.ratchet_errors)


def strip_go_comments_and_strings(source: str) -> str:
    """Replace Go comments and string literals with spaces while preserving line structure."""
    return _GO_NON_CODE_RE.sub(" ", source)


def extract_imports(source: str) -> list[str]:
    """Return Go import paths from a source file."""
    found: list[str] = []
    for block in _IMPORT_BLOCK_RE.findall(source):
        for line in block.splitlines():
            code_part = line.split("//", 1)[0]
            found.extend(_IMPORT_PATH_RE.findall(code_part))
    found.extend(_IMPORT_SINGLE_RE.findall(source))
    return found


def iter_prod_go_files(root: Path, *, recursive: bool = True) -> Iterator[Path]:
    """Yield non-test Go source files under root in deterministic order."""
    if root.is_file():
        if root.suffix == ".go" and not root.name.endswith("_test.go"):
            yield root
        return
    if not root.is_dir():
        return
    pattern = root.rglob("*.go") if recursive else root.glob("*.go")
    for path in sorted(pattern):
        if not path.name.endswith("_test.go"):
            yield path


def _rule_target_files(project: Project, rule: BoundaryRule) -> Iterator[Path]:
    for rel_root in rule.roots:
        base = project.root / rel_root
        if not base.exists():
            continue
        if rule.subpackages_only:
            for sub in sorted(p for p in base.iterdir() if p.is_dir()):
                yield from iter_prod_go_files(sub)
        elif rule.direct_only:
            yield from iter_prod_go_files(base, recursive=False)
        else:
            yield from iter_prod_go_files(base)


def load_budget(project: Project) -> dict[str, int]:
    """Load ratchet ceilings from scripts/frthink/arch_budget.json."""
    path = project.root / BUDGET_RELPATH
    if not path.exists():
        return {}
    raw = json.loads(path.read_text(encoding="utf-8"))
    return {str(k): int(v) for k, v in raw.items()}


def save_budget(project: Project, budget: dict[str, int]) -> None:
    """Write ratchet ceilings deterministically."""
    path = project.root / BUDGET_RELPATH
    path.write_text(json.dumps(budget, indent=2) + "\n", encoding="utf-8")


def check_boundaries(
    project: Project,
    rules: Iterable[BoundaryRule] = BOUNDARY_RULES,
) -> list[str]:
    """Verify inward layer dependency rules across internal/ packages."""
    errors: list[str] = []
    for rule in rules:
        for path in _rule_target_files(project, rule):
            rel = path.relative_to(project.root).as_posix()
            source = path.read_text(encoding="utf-8", errors="replace")
            for imp in extract_imports(source):
                if rule.denies(imp):
                    errors.append(f"{rel}: {rule.label} must not import {imp}")
    return errors


def measure(project: Project) -> tuple[dict[str, int], dict[str, int], list[tuple[str, int]]]:
    """Measure coupling metrics, reactive usage, and max file size."""
    app_files = list(iter_prod_go_files(project.root / "internal" / "app", recursive=False))
    app_methods = 0
    session_methods = 0
    app_invalidates = 0
    app_llm_calls = 0
    app_store_calls = 0
    reactive = dict.fromkeys(_REACTIVE_PATTERNS, 0)

    for path in app_files:
        code = strip_go_comments_and_strings(path.read_text(encoding="utf-8", errors="replace"))
        app_methods += len(_APP_METHOD_RE.findall(code))
        session_methods += len(_SESSION_METHOD_RE.findall(code))
        app_invalidates += len(_INVALIDATE_RE.findall(code))
        app_llm_calls += len(_LLM_CALL_RE.findall(code))
        app_store_calls += len(_STORE_CALL_RE.findall(code))
        for name, pattern in _REACTIVE_PATTERNS.items():
            reactive[name] += len(pattern.findall(code))

    line_limit = load_budget(project).get("max_file_lines", 650)
    max_lines = 0
    oversized: list[tuple[str, int]] = []
    for root_name in project.go_roots:
        for path in iter_prod_go_files(project.root / root_name):
            lines = len(path.read_text(encoding="utf-8", errors="replace").splitlines())
            max_lines = max(max_lines, lines)
            if lines > line_limit:
                oversized.append((path.relative_to(project.root).as_posix(), lines))

    metrics = {
        "app_files": len(app_files),
        "app_methods": app_methods,
        "session_methods": session_methods,
        "app_invalidates": app_invalidates,
        "app_llm_calls": app_llm_calls,
        "app_store_calls": app_store_calls,
        "max_file_lines": max_lines,
    }
    return metrics, reactive, oversized


def evaluate(project: Project) -> ArchReport:
    """Evaluate architecture boundaries and ratchet ceilings."""
    budget = load_budget(project)
    boundary_errors = check_boundaries(project)
    metrics, reactive, oversized = measure(project)

    ratchet_errors: list[str] = []
    improvements: list[str] = []
    for key, ceiling in budget.items():
        current = metrics.get(key)
        if current is None:
            continue
        if current > ceiling:
            ratchet_errors.append(
                f"{key}: {current} exceeds ratchet ceiling {ceiling} (+{current - ceiling})"
            )
        elif key != "max_file_lines" and current < ceiling:
            improvements.append(f"{key}: {ceiling} -> {current} (-{ceiling - current})")

    return ArchReport(
        metrics=metrics,
        reactive=reactive,
        boundary_errors=tuple(boundary_errors),
        ratchet_errors=tuple(ratchet_errors),
        improvements=tuple(improvements),
        oversized=tuple(oversized),
    )


def tighten_budget(project: Project) -> list[str]:
    """Lower ratchet ceilings to match improved metrics (never raises ceilings)."""
    budget = load_budget(project)
    metrics, _, _ = measure(project)
    changes: list[str] = []
    for key, ceiling in list(budget.items()):
        if key == "max_file_lines":
            continue
        current = metrics.get(key)
        if current is not None and current < ceiling:
            budget[key] = current
            changes.append(f"{key}: {ceiling} -> {current}")
    if changes:
        save_budget(project, budget)
    return changes


def format_report(report: ArchReport) -> str:
    """Format an architecture check report for CLI output."""
    lines: list[str] = []
    if report.boundary_errors:
        lines.append("boundary violations:")
        lines.extend(f"  {err}" for err in report.boundary_errors)
    if report.ratchet_errors:
        lines.append("ratchet regressions:")
        lines.extend(f"  {err}" for err in report.ratchet_errors)
    if report.oversized:
        lines.append("oversized production files:")
        lines.extend(f"  {path}: {count} lines" for path, count in report.oversized)
    if report.improvements:
        lines.append("ratchet improvements (run 'task arch-tighten' to lock in):")
        lines.extend(f"  {item}" for item in report.improvements)
    return "\n".join(lines)


def run(project: Project, *, tighten: bool = False, verbose: bool = False) -> int:
    """CLI entrypoint for `frthink arch`."""
    if tighten:
        changes = tighten_budget(project)
        if not changes:
            print("arch budget already tight")
            return 0
        print("tightened arch budget:")
        for change in changes:
            print(f"  {change}")
        return 0

    report = evaluate(project)
    if verbose or not report.passed:
        summary = ", ".join(f"{k}={v}" for k, v in report.metrics.items())
        reactive = ", ".join(f"{k}={v}" for k, v in report.reactive.items())
        print(f"metrics:  {summary}")
        print(f"reactive: {reactive}")
    body = format_report(report)
    if body:
        print(body)
    if not report.passed:
        return 1
    print("arch gate passed")
    return 0
