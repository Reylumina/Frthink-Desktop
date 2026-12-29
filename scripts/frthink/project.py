"""Single project model shared by every workflow command."""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent


@dataclass(frozen=True, slots=True)
class Project:
    """Repository paths and build conventions."""

    root: Path = ROOT

    @property
    def go_roots(self) -> tuple[str, ...]:
        return ("internal", "main.go", "cmd")

    @property
    def dist(self) -> Path:
        return self.root / "dist" / "windows-amd64"

    @property
    def payload(self) -> Path:
        return self.root / "cmd" / "installer" / "payload" / "app.exe.gz"

    @property
    def version_file(self) -> Path:
        return self.root / "internal" / "version" / "version.go"

    @property
    def version_files(self) -> tuple[Path, ...]:
        return (
            self.root / "mygo.json",
            self.root / "cmd" / "installer" / "mygo.json",
        )

    @property
    def changelog(self) -> Path:
        return self.root / "CHANGELOG.md"

    def release_notes(self, version: str) -> Path:
        return self.root / "dist" / f"RELEASE-{version}.md"


DEFAULT = Project()
