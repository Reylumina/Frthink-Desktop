# Builds the application and packs it into the setup program.
#
#   pwsh -File scripts/build-installer.ps1
#
# The result is dist/windows-amd64/FrthinkSetup.exe, which installs per user into
# %LOCALAPPDATA%\Programs\Frthink and registers an uninstall entry.

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $mygo = Join-Path $env:TEMP "mygo.exe"
    if (-not (Test-Path $mygo)) {
        # The MyGo CLI ships in the framework module the app already requires;
        # build it from there so the packer matches the framework version.
        $mygoDir = go list -m -f "{{.Dir}}" github.com/egoist/mygo
        if ($LASTEXITCODE -ne 0 -or -not $mygoDir) {
            throw "github.com/egoist/mygo is not in the module graph"
        }
        Push-Location $mygoDir
        try {
            go build -o $mygo ./cmd/mygo
        }
        finally {
            Pop-Location
        }
        if ($LASTEXITCODE -ne 0) { throw "mygo CLI build failed" }
    }

    # Load the local updater signing key if present so `mygo build` emits
    # signed update-<target>.json manifests alongside the release binaries.
    if (-not $env:MYGO_UPDATER_PRIVATE_KEY) {
        $keyFile = Join-Path $env:APPDATA "mygo\update-keys\mygo-update.key"
        if (Test-Path $keyFile) {
            $env:MYGO_UPDATER_PRIVATE_KEY = (Get-Content -Raw $keyFile).Trim()
        }
    }

    & $mygo build -platform windows/amd64 -skip-installer
    if ($LASTEXITCODE -ne 0) { throw "mygo build failed" }

    $app = Join-Path $root "dist\windows-amd64\Frthink.exe"
    if (-not (Test-Path $app)) { throw "missing $app" }
    # Preserve Frthink.exe and signed update artifacts across the second mygo build,
    # which prunes prior targets listed in dist/windows-amd64/.mygo-files.
    $stageDir = Join-Path $env:TEMP "frthink_release_stage"
    if (Test-Path $stageDir) { Remove-Item $stageDir -Recurse -Force }
    New-Item -ItemType Directory -Path $stageDir | Out-Null
    $outWin = Join-Path $root "dist\windows-amd64"
    Get-ChildItem $outWin -File | Where-Object {
        $_.Name -eq "Frthink.exe" -or $_.Name -like "update-*.json" -or $_.Name -like "*.tar.gz" -or $_.Name -like "*.delta"
    } | ForEach-Object { Copy-Item $_.FullName (Join-Path $stageDir $_.Name) -Force }

    $rawPayload = Join-Path $root "cmd\installer\payload\app.exe"
    if (Test-Path $rawPayload) { Remove-Item $rawPayload -Force }
    $payload = Join-Path $root "cmd\installer\payload\app.exe.gz"
    # Compress at maximum gzip level (level 9) via Go's compress/gzip to keep
    # FrthinkSetup.exe compact (under 20 MB) with zero external tool dependencies.
    $gzScript = Join-Path $env:TEMP "frthink_gzip9.go"
    @'
package main
import (
	"compress/gzip"
	"io"
	"os"
)
func main() {
	in, err := os.Open(os.Args[1])
	if err != nil { panic(err) }
	defer in.Close()
	out, err := os.Create(os.Args[2])
	if err != nil { panic(err) }
	w, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil { panic(err) }
	if _, err := io.Copy(w, in); err != nil { panic(err) }
	if err := w.Close(); err != nil { panic(err) }
	if err := out.Close(); err != nil { panic(err) }
}
'@ | Set-Content -Path $gzScript -Encoding UTF8
    go run $gzScript $app $payload
    if ($LASTEXITCODE -ne 0) { throw "gzip compression failed" }
    Remove-Item $gzScript -Force -ErrorAction SilentlyContinue

    # The setup program is built through MyGo as well, so it carries the same
    # per-monitor DPI manifest and icon as the application. Without the manifest
    # Windows would bitmap-scale the wizard on a high-DPI screen.
    & $mygo build -platform windows/amd64 -skip-installer (Join-Path $root "cmd\installer")
    if ($LASTEXITCODE -ne 0) { throw "installer build failed" }

    $built = Join-Path $root "dist\windows-amd64\Frthink Setup.exe"
    if (-not (Test-Path $built)) { throw "missing $built" }
    $setupPath = Join-Path $root "dist\windows-amd64\FrthinkSetup.exe"
    Move-Item $built $setupPath -Force
    Get-ChildItem $stageDir -File | ForEach-Object {
        Move-Item $_.FullName (Join-Path $outWin $_.Name) -Force
    }
    Remove-Item $stageDir -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $root "dist\Frthink.exe"), (Join-Path $root "dist\FrthinkSetup.exe")

    $setup = Get-Item $setupPath
    # The hash is computed with .NET rather than Get-FileHash, which a nested
    # PowerShell without the management module cannot resolve.
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $stream = [System.IO.File]::OpenRead($setup.FullName)
        try {
            $hash = ([System.BitConverter]::ToString($sha.ComputeHash($stream)) -replace '-', '').ToLower()
        }
        finally { $stream.Dispose() }
    }
    finally { $sha.Dispose() }

    # Writing the output under the repository keeps the build reproducible;
    # artifact publishing stays a separate, explicit step.
    Write-Output ("dist/windows-amd64/FrthinkSetup.exe {0:N0} bytes" -f $setup.Length)
    Write-Output ("sha256 {0}" -f $hash)
}
finally {
    Pop-Location
}
