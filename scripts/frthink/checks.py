"""Repository gate: architecture guard, format, vet, lint, build and test."""
from __future__ import annotations

import os
import shutil
import subprocess
import sys
import time
from collections import defaultdict, deque
from collections.abc import Callable, Iterable, Sequence
from dataclasses import dataclass
from enum import StrEnum
from pathlib import Path

from . import arch, process
from .project import Project

FAILURE_TAIL_LINES = 25

_CONFIG_FILES = frozenset({"go.mod", "go.sum", ".golangci.yml", "mygo.json"})
_UI_PREFIXES = (
    "internal/app/",
    "internal/kit/",
    "internal/design/",
    "internal/filedialog/",
    "internal/installer/",
)

type Command = tuple[str, ...]
type Environment = dict[str, str]
type InternalRunner = Callable[[Project], tuple[bool, str, str]]


class StepName(StrEnum):
    """Names shown in output and accepted by ``--step``."""

    ARCH = "arch"
    GOFUMPT = "gofumpt"
    GO_VET = "go vet"
    MYGO_VET = "mygo vet"
    GO_BUILD = "go build"
    GOLANGCI_LINT = "golangci-lint"
    GO_TEST = "go test"
    PY_TEST = "py test"
    CROSS_LINUX = "cross linux/amd64"
    CROSS_DARWIN = "cross darwin/arm64"


@dataclass(frozen=True, slots=True)
class Step:
    """One external or internal check and how its output decides success."""

    name: StepName
    command: Command = ()
    fix_command: Command | None = None
    env: Environment | None = None
    output_means_failure: bool = False
    needs_go: bool = True
    runner: InternalRunner | None = None


@dataclass(frozen=True, slots=True)
class Result:
    """Captured outcome of one step."""

    step: Step
    passed: bool
    output: str
    elapsed: float
    note: str = ""


@dataclass(frozen=True, slots=True)
class ChangedScope:
    """Files and Go packages touched in the working tree."""

    go_files: tuple[str, ...]
    go_packages: tuple[str, ...]
    build_packages: tuple[str, ...]
    ui_touched: bool
    config_touched: bool
    python_touched: bool

    @property
    def has_go_changes(self) -> bool:
        return bool(self.go_files or self.config_touched)


def _run_arch_step(project: Project) -> tuple[bool, str, str]:
    report = arch.evaluate(project)
    note = ""
    if report.passed and report.improvements:
        note = f"{len(report.improvements)} metric(s) improved; run 'task arch-tighten'"
    return report.passed, arch.format_report(report), note


def _arch_step() -> Step:
    return Step(StepName.ARCH, command=("arch",), needs_go=False, runner=_run_arch_step)


def _py_test_step() -> Step:
    return Step(
        StepName.PY_TEST,
        command=(sys.executable, "-m", "unittest", "discover", "-s", "scripts/frthink/tests"),
        needs_go=False,
    )


def _git_changed_paths(project: Project) -> list[str] | None:
    """Return workspace-relative POSIX paths from git status, or None if git fails."""
    status = process.capture(("git", "status", "--porcelain", "-uall"), cwd=project.root)
    if status.code != 0:
        return None
    paths: list[str] = []
    for raw_line in status.text.splitlines():
        if len(raw_line) < 4:
            continue
        entry = raw_line[3:].strip()
        if " -> " in entry:
            entry = entry.split(" -> ", 1)[1].strip()
        entry = entry.strip('"').replace("\\", "/")
        if entry:
            paths.append(entry)
    return paths


def _pkg_spec_for_rel(rel: str) -> str:
    parent = Path(rel).parent.as_posix()
    return "." if parent in {"", "."} else f"./{parent}"


def expand_dependent_packages(project: Project, seed_packages: Iterable[str]) -> tuple[str, ...]:
    """Expand changed packages to include all local Go packages importing them transitively."""
    seeds = set(seed_packages)
    if not seeds or "./..." in seeds:
        return ("./...",) if "./..." in seeds else ()

    reverse_deps: dict[str, set[str]] = defaultdict(set)
    for root_name in project.go_roots:
        root = project.root / root_name
        candidates = (root,) if root.is_file() else sorted(root.rglob("*.go")) if root.is_dir() else ()
        for path in candidates:
            if path.suffix != ".go":
                continue
            rel = path.relative_to(project.root).as_posix()
            pkg = _pkg_spec_for_rel(rel)
            source = path.read_text(encoding="utf-8", errors="replace")
            for imp in arch.extract_imports(source):
                if imp.startswith(arch.MODULE_PREFIX):
                    dep_pkg = f"./{imp.removeprefix(arch.MODULE_PREFIX)}"
                    reverse_deps[dep_pkg].add(pkg)

    affected = set(seeds)
    queue: deque[str] = deque(seeds)
    while queue:
        current = queue.popleft()
        for caller in reverse_deps.get(current, ()):
            if caller not in affected:
                affected.add(caller)
                queue.append(caller)
    return tuple(sorted(affected))


def detect_changed_scope(project: Project) -> ChangedScope:
    """Inspect git status to determine changed files, affected packages, and UI/script impact."""
    paths = _git_changed_paths(project)
    if paths is None:
        return ChangedScope((), ("./...",), ("./...",), True, True, False)

    go_files: list[str] = []
    packages: set[str] = set()
    ui_touched = False
    config_touched = False
    python_touched = False

    for rel in paths:
        if rel in _CONFIG_FILES:
            config_touched = True
            ui_touched = True
        if rel.startswith("scripts/frthink/") and rel.endswith((".py", ".json")):
            python_touched = True
        if not rel.endswith(".go"):
            continue
        full = project.root / rel
        if full.exists():
            go_files.append(rel)
        pkg = _pkg_spec_for_rel(rel)
        pkg_dir = project.root if pkg == "." else project.root / pkg.removeprefix("./")
        if pkg_dir.is_dir() and any(pkg_dir.glob("*.go")):
            packages.add(pkg)
        if pkg == "." or rel.startswith(_UI_PREFIXES):
            ui_touched = True

    if config_touched:
        changed_pkgs: tuple[str, ...] = ("./...",)
        build_pkgs: tuple[str, ...] = ("./...",)
    else:
        changed_pkgs = tuple(sorted(packages))
        build_pkgs = expand_dependent_packages(project, changed_pkgs)
        if any(pkg == "." or pkg.removeprefix("./").startswith(_UI_PREFIXES) for pkg in build_pkgs):
            ui_touched = True

    return ChangedScope(
        go_files=tuple(sorted(go_files)),
        go_packages=changed_pkgs,
        build_packages=build_pkgs,
        ui_touched=ui_touched,
        config_touched=config_touched,
        python_touched=python_touched,
    )


def _build_changed_steps(project: Project, scope: ChangedScope) -> tuple[Step, ...]:
    steps: list[Step] = [_arch_step()]
    if scope.python_touched:
        steps.append(_py_test_step())
    if not scope.has_go_changes:
        return tuple(steps)

    fmt_targets = scope.go_files or project.go_roots
    lint_targets = scope.go_packages or ("./...",)
    build_targets = scope.build_packages or lint_targets

    steps.extend(
        (
            Step(
                StepName.GOFUMPT,
                ("gofumpt", "-l", *fmt_targets),
                ("gofumpt", "-w", *fmt_targets),
                output_means_failure=True,
            ),
            Step(StepName.GO_BUILD, ("go", "build", *build_targets)),
        )
    )
    if scope.ui_touched:
        steps.append(Step(StepName.MYGO_VET, ("mygo", "vet", ".")))
    steps.extend(
        (
            Step(StepName.GOLANGCI_LINT, ("golangci-lint", "run", *lint_targets)),
            Step(StepName.GO_TEST, ("go", "test", *build_targets)),
        )
    )
    return tuple(steps)


def build_steps(
    project: Project,
    *,
    full: bool,
    changed: bool = False,
    scope: ChangedScope | None = None,
) -> tuple[Step, ...]:
    """Return the gate in execution order."""
    if changed:
        active = scope if scope is not None else detect_changed_scope(project)
        return _build_changed_steps(project, active)

    roots = project.go_roots
    base = (
        _arch_step(),
        Step(
            StepName.GOFUMPT,
            ("gofumpt", "-l", *roots),
            ("gofumpt", "-w", *roots),
            output_means_failure=True,
        ),
        Step(StepName.GO_BUILD, ("go", "build", "./...")),
        Step(StepName.MYGO_VET, ("mygo", "vet", ".")),
        Step(StepName.GOLANGCI_LINT, ("golangci-lint", "run")),
        Step(StepName.GO_TEST, ("go", "test", "./...", "-count=1")),
    )
    if not full:
        return base
    return (
        base[0],
        base[1],
        Step(StepName.GO_VET, ("go", "vet", "./...")),
        *base[2:],
        _py_test_step(),
        Step(StepName.CROSS_LINUX, ("go", "build", "./..."), env={"GOOS": "linux", "GOARCH": "amd64"}),
        Step(StepName.CROSS_DARWIN, ("go", "build", "./..."), env={"GOOS": "darwin", "GOARCH": "arm64"}),
    )


def select_steps(steps: Sequence[Step], names: Sequence[str]) -> tuple[Step, ...]:
    """Filter steps by display name or command name."""
    if not names:
        return tuple(steps)
    wanted = set(names)
    selected = tuple(
        step for step in steps if step.name in wanted or (step.command and step.command[0] in wanted)
    )
    if not selected:
        raise SystemExit(f"no check matches: {', '.join(names)}")
    return selected


def add_go_bin(project: Project) -> None:
    """Put the Go install directory on PATH before resolving tools."""
    go = shutil.which("go")
    if go is None:
        raise SystemExit("go is not on PATH")
    completed = subprocess.run(
        [go, "env", "GOPATH"],
        cwd=project.root,
        capture_output=True,
        text=True,
        check=False,
    )
    if completed.returncode != 0:
        return
    bin_dir = Path(completed.stdout.strip()) / "bin"
    if bin_dir.is_dir():
        path = os.environ.get("PATH", "")
        os.environ["PATH"] = f"{bin_dir}{os.pathsep}{path}"


def run_step(project: Project, step: Step, *, fix: bool) -> Result:
    """Run one step and capture its combined output."""
    started = time.perf_counter()
    if step.runner is not None:
        passed, text, note = step.runner(project)
        return Result(step, passed, text, time.perf_counter() - started, note=note)

    command = (step.fix_command if fix else None) or step.command
    env = os.environ | (step.env or {})
    try:
        output = process.capture(command, cwd=project.root, env=env)
        passed = output.code == 0
        text = output.text
    except FileNotFoundError:
        passed = False
        text = f"{command[0]} is not on PATH"
    if step.output_means_failure and not (fix and step.fix_command):
        passed = passed and not text.strip()
    return Result(step, passed, text, time.perf_counter() - started)


def format_result(result: Result) -> str:
    """Render one step as a success line or an indented failure tail."""
    if result.passed:
        suffix = f"  [{result.note}]" if result.note else ""
        return f"ok   {result.step.name} ({result.elapsed:.1f}s){suffix}"
    lines = [line for line in result.output.splitlines() if line.strip()]
    tail = "\n".join(f"     {line}" for line in lines[-FAILURE_TAIL_LINES:])
    return f"FAIL {result.step.name} ({result.elapsed:.1f}s)" + (f"\n{tail}" if tail else "")


def _print_scope(scope: ChangedScope) -> None:
    if not scope.has_go_changes:
        print(
            "scope: clean Go tree (skipped Go build/lint/test; use 'task quick' for full run)",
            flush=True,
        )
        return
    extra = len(scope.build_packages) - len(scope.go_packages)
    dep_note = f", +{extra} dependent pkg(s)" if extra > 0 else ""
    print(
        f"scope: changed ({len(scope.go_files)} Go file(s), "
        f"{len(scope.go_packages)} pkg(s){dep_note}: {' '.join(scope.go_packages)})",
        flush=True,
    )


def run(
    project: Project,
    *,
    full: bool = False,
    changed: bool = False,
    fail_fast: bool = True,
    fix: bool = False,
    list_only: bool = False,
    steps: Sequence[str] = (),
) -> int:
    """Run the selected checks with streaming output and return an exit code."""
    scope = detect_changed_scope(project) if changed else None
    all_steps = build_steps(project, full=full, changed=changed, scope=scope)
    selected = select_steps(all_steps, steps)
    if list_only:
        print("\n".join(step.name for step in selected))
        return 0

    if changed and scope is not None:
        _print_scope(scope)
    if any(step.needs_go for step in selected):
        add_go_bin(project)

    any_failed = False
    for step in selected:
        result = run_step(project, step, fix=fix)
        print(format_result(result), flush=True)
        if not result.passed:
            any_failed = True
            if fail_fast:
                return 1

    if any_failed:
        return 1
    print("all checks passed", flush=True)
    return 0
