from __future__ import annotations

import hashlib
import tempfile
import unittest
from pathlib import Path

from scripts.frthink import installer
from scripts.frthink.project import Project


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

    def test_write_sha256sums_content_and_path(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            setup = root / "dist" / "windows-amd64" / "FrthinkSetup.exe"
            setup.parent.mkdir(parents=True)
            content = b"MZsetup"
            setup.write_bytes(content)

            manifest = installer.write_sha256sums(setup, installer.checksums_path(Project(root)))

            self.assertEqual(manifest, root / "dist" / "SHA256SUMS")
            digest = hashlib.sha256(content).hexdigest()
            self.assertEqual(manifest.read_text(encoding="utf-8"), f"{digest}  FrthinkSetup.exe\n")

    def test_write_sha256sums_preserves_other_entries_and_replaces_setup(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            setup = root / "dist" / "windows-amd64" / "FrthinkSetup.exe"
            setup.parent.mkdir(parents=True)
            setup.write_bytes(b"MZnew")
            manifest = root / "dist" / "SHA256SUMS"
            manifest.parent.mkdir(parents=True, exist_ok=True)
            manifest.write_text(
                "0" * 64 + "  frthink-windows-amd64.tar.gz\n"
                + "1" * 64 + "  FrthinkSetup.exe\n",
                encoding="utf-8",
            )

            installer.write_sha256sums(setup, manifest)

            digest = hashlib.sha256(b"MZnew").hexdigest()
            self.assertEqual(
                manifest.read_text(encoding="utf-8"),
                f"{digest}  FrthinkSetup.exe\n" + "0" * 64 + "  frthink-windows-amd64.tar.gz\n",
            )

    def test_write_sha256sums_is_idempotent(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            setup = root / "dist" / "windows-amd64" / "FrthinkSetup.exe"
            setup.parent.mkdir(parents=True)
            setup.write_bytes(b"MZfirst")
            manifest = installer.checksums_path(Project(root))

            installer.write_sha256sums(setup, manifest)
            first = manifest.read_bytes()
            installer.write_sha256sums(setup, manifest)
            self.assertEqual(manifest.read_bytes(), first)

            setup.write_bytes(b"MZsecond")
            installer.write_sha256sums(setup, manifest)
            lines = manifest.read_text(encoding="utf-8").splitlines()
            self.assertEqual(len(lines), 1)
            self.assertEqual(
                lines[0],
                f"{hashlib.sha256(b'MZsecond').hexdigest()}  FrthinkSetup.exe",
            )
