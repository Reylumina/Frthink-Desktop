"""Validate release metadata and optionally create the annotated release tag."""
from __future__ import annotations

import json
import re
import subprocess
from dataclasses import dataclass
from pathlib import Path

from .project import Project

SEMVER_RE = re.compile(r"\d+\.\d+\.\d+")
VERSION_RE = re.compile(r'Version\s*=\s*"([^"]+)"')


@dataclass(frozen=True, slots=True)
class Release:
    """Metadata derived from the checked-in release sources."""

    version: str
    tag: str
    message: str
    notes: Path


def get_release(project: Project) -> Release:
    """Read and validate the current version and release notes path."""
    source = project.version_file.read_text(encoding="utf-8")
    match VERSION_RE.search(source):
        case None:
            raise SystemExit("internal/version/version.go does not declare Version")
        case version_match:
            version = version_match.group(1)
    match SEMVER_RE.fullmatch(version):
        case None:
            raise SystemExit(f"version {version} is not semantic")
    return Release(
        version=version,
        tag=f"v{version}",
        message=f"Frthink {version}",
        notes=project.release_notes(version),
    )


def version_mismatches(project: Project, version: str) -> list[str]:
    """List every checked-in version source that disagrees with ``version``."""
    mismatches = [
        f"{path.relative_to(project.root)} says {data.get('version')}"
        for path in project.version_files
        if (data := json.loads(path.read_text(encoding="utf-8"))).get("version") != version
    ]
    changelog = project.changelog.read_text(encoding="utf-8")
    match re.search(rf"(?m)^## \[{re.escape(version)}\]", changelog):
        case None:
            return [*mismatches, f"CHANGELOG.md has no {version} entry"]
        case _:
            return mismatches


def git(project: Project, *arguments: str) -> str:
    """Run a Git command from the repository root."""
    result = subprocess.run(
        ["git", *arguments],
        cwd=project.root,
        capture_output=True,
        text=True,
        check=False,
    )
    match result.returncode:
        case 0:
            return result.stdout.strip()
        case code:
            detail = result.stderr.strip() or f"git {' '.join(arguments)} failed"
            raise SystemExit(f"{detail} (exit {code})")


def assert_git_root(project: Project) -> None:
    """Reject a parent repository that would tag the wrong tree."""
    toplevel = Path(git(project, "rev-parse", "--show-toplevel")).resolve()
    match toplevel != project.root.resolve():
        case True:
            raise SystemExit(
                f"the Git history here belongs to {toplevel}, not to {project.root}: "
                "the tag would name another tree"
            )


def assert_clean_tree(project: Project) -> None:
    """Refuse to tag uncommitted work."""
    match git(project, "status", "--porcelain"):
        case "":
            return
        case _:
            raise SystemExit("the tree has uncommitted changes: commit them before tagging")


def run(project: Project, *, apply: bool) -> int:
    """Validate release metadata and optionally create the tag."""
    release = get_release(project)
    match version_mismatches(project, release.version):
        case []:
            pass
        case mismatches:
            raise SystemExit(
                "the version is written in four places and they disagree: "
                + "; ".join(mismatches)
            )
    match release.notes.is_file():
        case False:
            raise SystemExit(f"dist/RELEASE-{release.version}.md is missing")

    assert_git_root(project)
    assert_clean_tree(project)
    match git(project, "tag", "--list", release.tag):
        case "":
            pass
        case _:
            raise SystemExit(f"{release.tag} already exists")

    match apply:
        case False:
            print(f"would tag: {release.tag}")
            print(f"message:   {release.message}")
            print(f"notes:     dist/RELEASE-{release.version}.md")
            return 0
        case True:
            git(project, "tag", "-a", release.tag, "-m", release.message)
            print(f"tagged {release.tag}; publish it with: git push origin {release.tag}")
            return 0
