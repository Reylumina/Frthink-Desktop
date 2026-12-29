"""Subprocess helpers shared by workflow commands."""
from __future__ import annotations

import subprocess
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path

type Command = Sequence[str]


@dataclass(frozen=True, slots=True)
class Output:
    """Captured command result."""

    code: int
    text: str


def run(command: Command, *, cwd: Path, env: Mapping[str, str] | None = None) -> None:
    """Run a command and surface a non-zero exit as a user-facing error."""
    try:
        subprocess.run(command, cwd=cwd, env=env, check=True)
    except subprocess.CalledProcessError as error:
        rendered = " ".join(command)
        raise SystemExit(f"{rendered} failed with exit code {error.returncode}") from error


def capture(
    command: Command,
    *,
    cwd: Path,
    env: Mapping[str, str] | None = None,
) -> Output:
    """Capture combined stdout/stderr from a command."""
    completed = subprocess.run(
        command,
        cwd=cwd,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    return Output(completed.returncode, completed.stdout)
