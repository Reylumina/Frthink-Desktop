"""Single CLI entry point for repository workflows."""
from __future__ import annotations

import argparse
from collections.abc import Sequence

from . import checks, installer, release
from .project import DEFAULT, Project


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="frthink")
    commands = parser.add_subparsers(dest="command", required=True)

    check = commands.add_parser("check", help="format, vet, lint, build and test")
    check.add_argument("--full", action="store_true", help="include cross-platform builds")
    check.add_argument("--fail-fast", action="store_true", help="stop after the first failure")
    check.add_argument("--fix", action="store_true", help="format with gofumpt")
    check.add_argument("--list", action="store_true", help="list selected checks")
    check.add_argument("--step", action="append", default=[], metavar="NAME")

    commands.add_parser("installer", help="build the Windows app and setup program")

    tag = commands.add_parser("tag", help="validate and optionally create the release tag")
    tag.add_argument("--apply", action="store_true", help="create the annotated tag")
    return parser


def main(argv: Sequence[str] | None = None, project: Project = DEFAULT) -> int:
    args = build_parser().parse_args(argv)
    match args.command:
        case "check":
            return checks.run(
                project,
                full=args.full,
                fail_fast=args.fail_fast,
                fix=args.fix,
                list_only=args.list,
                steps=args.step,
            )
        case "installer":
            return installer.run(project)
        case "tag":
            return release.run(project, apply=args.apply)
        case _:
            raise SystemExit(f"unknown command: {args.command}")
