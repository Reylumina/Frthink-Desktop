from __future__ import annotations

import json
import tempfile
import unittest
from pathlib import Path

from scripts.frthink import release
from scripts.frthink.project import Project


class ReleaseTest(unittest.TestCase):
    def _project(self, root: Path, version: str) -> Project:
        (root / "internal" / "version").mkdir(parents=True)
        (root / "internal" / "version" / "version.go").write_text(
            f'package version\nconst Version = "{version}"\n',
            encoding="utf-8",
        )
        for relative in ("mygo.json", "cmd/installer/mygo.json"):
            path = root / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(json.dumps({"version": version}), encoding="utf-8")
        (root / "CHANGELOG.md").write_text(f"## [{version}]\n", encoding="utf-8")
        return Project(root)

    def test_release_matches_all_sources(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._project(Path(temp), "0.5.63")
            self.assertEqual(release.version_mismatches(project, "0.5.63"), [])

    def test_release_reports_mismatch(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            project = self._project(Path(temp), "0.5.63")
            (project.root / "mygo.json").write_text('{"version":"0.5.62"}', encoding="utf-8")
            self.assertEqual(
                release.version_mismatches(project, "0.5.63"),
                ["mygo.json says 0.5.62"],
            )
