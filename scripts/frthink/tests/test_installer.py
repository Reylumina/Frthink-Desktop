from __future__ import annotations

import unittest
from pathlib import Path

from scripts.frthink import installer


class InstallerTest(unittest.TestCase):
    def test_artifacts(self) -> None:
        names = {
            "Frthink.exe",
            "update-windows-amd64.json",
            "Frthink-windows-amd64.tar.gz",
            "notes.txt",
        }
        kept = {name for name in names if installer.is_artifact(Path(name))}
        self.assertEqual(
            kept,
            {"Frthink.exe", "update-windows-amd64.json", "Frthink-windows-amd64.tar.gz"},
        )
