"""Build the Windows app and pack it into the setup program."""
from __future__ import annotations

import gzip
import hashlib
import os
import re
import shutil
import subprocess
import tempfile
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path

from . import process
from .project import Project

MYGO_MODULE = "github.com/egoist/mygo"
CHECKSUMS_NAME = "SHA256SUMS"
_CHECKSUM_LINE = re.compile(r"^([0-9a-f]{64})  (.+)$")


@dataclass(frozen=True, slots=True)
class Module:
    """Resolved MyGo module coordinates."""

    version: str
    path: Path


def mygo_module(project: Project) -> Module:
    """Resolve the pinned MyGo module version and source directory."""
    result = subprocess.run(
        ["go", "list", "-m", "-f", "{{.Version}}\t{{.Dir}}", MYGO_MODULE],
        cwd=project.root,
        capture_output=True,
        text=True,
        check=False,
    )
    match result.returncode:
        case 0:
            pass
        case _:
            raise SystemExit(f"{MYGO_MODULE} is not in the module graph")
    match result.stdout.strip().split("\t", 1):
        case [version, module_path]:
            return Module(version, Path(module_path))
        case _:
            raise SystemExit(f"cannot resolve {MYGO_MODULE}: {result.stdout.strip()!r}")


def mygo_cli(project: Project) -> Path:
    """Return a cached MyGo CLI matching the module version."""
    module = mygo_module(project)
    cache_dir = Path(tempfile.gettempdir()) / "frthink"
    cache_dir.mkdir(parents=True, exist_ok=True)
    suffix = ".exe" if os.name == "nt" else ""
    safe_version = re.sub(r"[^0-9A-Za-z._-]", "_", module.version)
    exe = cache_dir / f"mygo-{safe_version}{suffix}"
    match exe.is_file():
        case True:
            return exe
    process.run(["go", "build", "-o", str(exe), "./cmd/mygo"], cwd=module.path)
    match exe.is_file():
        case False:
            raise SystemExit("mygo CLI build failed")
        case True:
            return exe


def import_updater_key() -> None:
    """Load the local updater signing key when the environment has none."""
    match os.getenv("MYGO_UPDATER_PRIVATE_KEY"):
        case value if value:
            return
    match os.getenv("APPDATA"):
        case value if value:
            key_file = Path(value) / "mygo" / "update-keys" / "mygo-update.key"
            match key_file.is_file():
                case True:
                    os.environ["MYGO_UPDATER_PRIVATE_KEY"] = key_file.read_text(
                        encoding="utf-8"
                    ).strip()
        case _:
            return


def gzip_file(source: Path, destination: Path) -> None:
    """Write a deterministic, maximum-compression gzip payload."""
    destination.parent.mkdir(parents=True, exist_ok=True)
    with source.open("rb") as source_stream, destination.open("wb") as raw:
        with gzip.GzipFile(
            filename="",
            mode="wb",
            fileobj=raw,
            compresslevel=9,
            mtime=0,
        ) as compressed:
            shutil.copyfileobj(source_stream, compressed)


def sha256_file(path: Path) -> str:
    """Return the lowercase SHA-256 digest of a file."""
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def checksums_path(project: Project) -> Path:
    """Return the release-level SHA256SUMS path next to the dist output."""
    return project.root / "dist" / CHECKSUMS_NAME


def parse_checksums(text: str) -> dict[str, str]:
    """Parse well-formed sha256sum entries from an existing manifest."""
    entries: dict[str, str] = {}
    for line in text.splitlines():
        match = _CHECKSUM_LINE.fullmatch(line)
        if match is not None:
            entries[match.group(2)] = match.group(1)
    return entries


def format_checksums(entries: dict[str, str]) -> str:
    """Render a deterministic sha256sum manifest."""
    return "".join(f"{entries[name]}  {name}\n" for name in sorted(entries))


def write_sha256sums(setup_path: Path, manifest_path: Path) -> Path:
    """Cover the current setup executable and preserve other manifest entries."""
    existing = (
        parse_checksums(manifest_path.read_text(encoding="utf-8"))
        if manifest_path.is_file()
        else {}
    )
    existing[setup_path.name] = sha256_file(setup_path)
    manifest_path.parent.mkdir(parents=True, exist_ok=True)
    manifest_path.write_text(format_checksums(existing), encoding="utf-8", newline="\n")
    return manifest_path


def is_artifact(path: Path) -> bool:
    """Keep the signed update artifacts that the installer build must preserve."""
    match path.name:
        case "Frthink.exe":
            return True
        case name if name.startswith("update-") and name.endswith(".json"):
            return True
        case name if name.endswith((".tar.gz", ".delta")):
            return True
        case _:
            return False


def stage_artifacts(project: Project, stage: Path) -> None:
    """Copy release artifacts out of dist before the second MyGo build prunes it."""
    for path in (path for path in project.dist.iterdir() if path.is_file() and is_artifact(path)):
        shutil.copy2(path, stage / path.name)


def restore_stage(project: Project, stage: Path) -> None:
    """Move staged artifacts back after the installer build."""
    match project.dist.is_dir():
        case False:
            return
        case True:
            for path in filter(Path.is_file, stage.iterdir()):
                shutil.move(str(path), project.dist / path.name)


def run(project: Project) -> int:
    """Build the app, payload, and setup executable."""
    mygo = mygo_cli(project)
    import_updater_key()
    process.run(
        [str(mygo), "build", "-platform", "windows/amd64", "-skip-installer"],
        cwd=project.root,
    )

    app = project.dist / "Frthink.exe"
    match app.is_file():
        case False:
            raise SystemExit(f"missing {app}")

    with tempfile.TemporaryDirectory(prefix="frthink-release-") as temp_dir:
        stage = Path(temp_dir)
        try:
            stage_artifacts(project, stage)
            (project.payload.parent / "app.exe").unlink(missing_ok=True)
            gzip_file(app, project.payload)

            process.run(
                [
                    str(mygo),
                    "build",
                    "-platform",
                    "windows/amd64",
                    "-skip-installer",
                    str(project.root / "cmd" / "installer"),
                ],
                cwd=project.root,
            )
            built = project.dist / "Frthink Setup.exe"
            match built.is_file():
                case False:
                    raise SystemExit(f"missing {built}")
            setup_path = project.dist / "FrthinkSetup.exe"
            shutil.move(str(built), setup_path)
            restore_stage(project, stage)
        finally:
            restore_stage(project, stage)

    for stale in (project.root / "dist" / "Frthink.exe", project.root / "dist" / "FrthinkSetup.exe"):
        stale.unlink(missing_ok=True)
    write_sha256sums(setup_path, checksums_path(project))

    print(f"dist/windows-amd64/FrthinkSetup.exe {setup_path.stat().st_size:,} bytes")
    print(f"sha256 {sha256_file(setup_path)}")
    return 0
