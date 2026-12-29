"""Repository gate: format, vet, lint, build and test the working tree."""
from __future__ import annotations

import itertools
import os
import shutil
import subprocess
import time
from collections.abc import Iterator, Sequence
from dataclasses import dataclass
from enum import StrEnum
from pathlib import Path

from . import process
from .project import Project

MAX_FILE_LINES = 650
FAILURE_TAIL_LINES = 20

type Command = tuple[str, ...]
type Environment = dict[str, str]


class StepName(StrEnum):
    """Names shown in output and accepted by ``--step``."""

    GOFUMPT = "gofumpt"
    GO_VET = "go vet"
    MYGO_VET = "mygo vet"
    GO_BUILD = "go build"
    GOLANGCI_LINT = "golangci-lint"
    GO_TEST = "go test"
    CROSS_LINUX = "cross linux/amd64"
    CROSS_DARWIN = "cross darwin/arm64"


@dataclass(frozen=True, slots=True)
class Step:
    """One external command and how its output decides success."""

    name: StepName
    command: Command
    fix_command: Command | None = None
    env: Environment | None = None
    output_means_failure: bool = False


@dataclass(frozen=True, slots=True)
class Result:
    """Captured outcome of one step."""

    step: Step
    passed: bool
    output: str
    elapsed: float


def build_steps(project: Project, *, full: bool) -> tuple[Step, ...]:
    """Return the gate in execution order."""
    roots = project.go_roots
    base = (
        Step(
            StepName.GOFUMPT,
            ("gofumpt", "-l", *roots),
            ("gofumpt", "-w", *roots),
            output_means_failure=True,
        ),
        Step(StepName.GO_VET, ("go", "vet", "./...")),
        Step(StepName.MYGO_VET, ("mygo", "vet", ".")),
        Step(StepName.GO_BUILD, ("go", "build", "./...")),
        Step(StepName.GOLANGCI_LINT, ("golangci-lint", "run")),
        Step(StepName.GO_TEST, ("go", "test", "./...", "-count=1")),
    )
    match full:
        case False:
            return base
        case True:
            return (
                *base,
                Step(
                    StepName.CROSS_LINUX,
                    ("go", "build", "./..."),
                    env={"GOOS": "linux", "GOARCH": "amd64"},
                ),
                Step(
                    StepName.CROSS_DARWIN,
                    ("go", "build", "./..."),
                    env={"GOOS": "darwin", "GOARCH": "arm64"},
                ),
            )


def select_steps(steps: Sequence[Step], names: Sequence[str]) -> tuple[Step, ...]:
    """Filter steps by display name or command name."""
    match list(names):
        case []:
            return tuple(steps)
    selected = tuple(step for step in steps if step.name in names or step.command[0] in names)
    match selected:
        case ():
            raise SystemExit(f"no check matches: {', '.join(names)}")
        case _:
            return selected


def add_go_bin(project: Project) -> None:
    """Put the Go install directory on PATH before resolving tools."""
    match shutil.which("go"):
        case None:
            raise SystemExit("go is not on PATH")
        case go:
            completed = subprocess.run(
                [go, "env", "GOPATH"],
                cwd=project.root,
                capture_output=True,
                text=True,
                check=False,
            )
    match completed.returncode:
        case 0:
            bin_dir = Path(completed.stdout.strip()) / "bin"
            match bin_dir.is_dir():
                case True:
                    path = os.environ.get("PATH", "")
                    os.environ["PATH"] = f"{bin_dir}{os.pathsep}{path}"
        case _:
            return


def run_step(project: Project, step: Step, *, fix: bool) -> Result:
    """Run one step and capture its combined output."""
    command = (step.fix_command if fix else None) or step.command
    env = os.environ | (step.env or {})
    started = time.perf_counter()
    try:
        output = process.capture(command, cwd=project.root, env=env)
        passed = output.code == 0
        text = output.text
    except FileNotFoundError:
        passed = False
        text = f"{command[0]} is not on PATH"
    match step.output_means_failure and not (fix and step.fix_command):
        case True:
            passed = passed and not text.strip()
    return Result(step, passed, text, time.perf_counter() - started)


def oversized(project: Project) -> Iterator[tuple[Path, int]]:
    """Yield Go files above the soft size limit."""
    roots = (project.root / "main.go", project.root / "internal", project.root / "cmd")
    paths = itertools.chain.from_iterable(
        (root,) if root.is_file() else root.rglob("*.go")
        for root in roots
    )
    return (
        (path.relative_to(project.root), lines)
        for path in paths
        if (lines := len(path.read_text(encoding="utf-8", errors="replace").splitlines()))
        > MAX_FILE_LINES
    )


def format_result(result: Result) -> str:
    """Render one step as a success line or an indented failure tail."""
    match result.passed:
        case True:
            return f"ok   {result.step.name} ({result.elapsed:.1f}s)"
    lines = [line for line in result.output.splitlines() if line.strip()]
    tail = "\n".join(f"     {line}" for line in lines[-FAILURE_TAIL_LINES:])
    return f"FAIL {result.step.name}" + (f"\n{tail}" if tail else "")


def run(
    project: Project,
    *,
    full: bool = False,
    fail_fast: bool = False,
    fix: bool = False,
    list_only: bool = False,
    steps: Sequence[str] = (),
) -> int:
    """Run the selected checks and return a process exit code."""
    selected = select_steps(build_steps(project, full=full), steps)
    match list_only:
        case True:
            print("\n".join(step.name for step in selected))
            return 0

    add_go_bin(project)
    match bool(steps):
        case False:
            for path, lines in oversized(project):
                print(f"warn {path.as_posix()} has {lines} lines (>{MAX_FILE_LINES})")

    results = list(
        itertools.takewhile(
            lambda result: result.passed or not fail_fast,
            (run_step(project, step, fix=fix) for step in selected),
        )
    )
    for result in results:
        print(format_result(result))
    match any(not result.passed for result in results):
        case True:
            return 1
        case False:
            print("all checks passed")
            return 0
