"""Single CLI entry point for repository workflows."""
from __future__ import annotations

import argparse
from collections.abc import Sequence

from . import arch, checks, installer, release
from .project import DEFAULT, Project


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="frthink")
    commands = parser.add_subparsers(dest="command", required=True)

    check = commands.add_parser("check", help="arch guard, format, vet, lint, build and test")
    check.add_argument("--full", action="store_true", help="include go vet and cross-platform builds")
    check.add_argument(
        "--changed",
        action="store_true",
        help="only check modified/untracked files and affected packages",
    )
    check.add_argument(
        "--fail-fast",
        action=argparse.BooleanOptionalAction,
        default=True,
        help="stop after the first failure (default: enabled)",
    )
    check.add_argument("--fix", action="store_true", help="format with gofumpt")
    check.add_argument("--list", action="store_true", help="list selected checks")
    check.add_argument("--step", action="append", default=[], metavar="NAME")

    arch_cmd = commands.add_parser("arch", help="check architecture boundaries and ratchet metrics")
    arch_cmd.add_argument(
        "--tighten",
        action="store_true",
        help="lower ratchet ceilings to match improved metrics",
    )
    arch_cmd.add_argument("-v", "--verbose", action="store_true", help="always print metric summary")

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
                changed=args.changed,
                fail_fast=args.fail_fast,
                fix=args.fix,
                list_only=args.list,
                steps=args.step,
            )
        case "arch":
            return arch.run(project, tighten=args.tighten, verbose=args.verbose)
        case "installer":
            return installer.run(project)
        case "tag":
            return release.run(project, apply=args.apply)
        case _:
            raise SystemExit(f"unknown command: {args.command}")
