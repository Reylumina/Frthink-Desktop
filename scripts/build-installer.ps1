# Builds the application and packs it into the setup program.
#
#   pwsh -File scripts/build-installer.ps1
#
# The result is dist/FrthinkSetup.exe, which installs per user into
# %LOCALAPPDATA%\Programs\Frthink and registers an uninstall entry.

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $mygo = Join-Path $env:TEMP "mygo.exe"
    if (-not (Test-Path $mygo)) {
        Push-Location (Join-Path $root "third_party\mygo")
        go build -o $mygo ./cmd/mygo
        Pop-Location
    }

    & $mygo build -platform windows/amd64 -skip-installer
    if ($LASTEXITCODE -ne 0) { throw "mygo build failed" }

    $app = Join-Path $root "dist\windows-amd64\Frthink.exe"
    if (-not (Test-Path $app)) { throw "missing $app" }
    $payload = Join-Path $root "cmd\installer\payload\app.exe"
    Copy-Item $app $payload -Force

    # The setup program is built through MyGo as well, so it carries the same
    # per-monitor DPI manifest and icon as the application. Without the manifest
    # Windows would bitmap-scale the wizard on a high-DPI screen.
    & $mygo build -platform windows/amd64 -skip-installer (Join-Path $root "cmd\installer")
    if ($LASTEXITCODE -ne 0) { throw "installer build failed" }

    $built = Join-Path $root "dist\windows-amd64\Frthink Setup.exe"
    if (-not (Test-Path $built)) { throw "missing $built" }
    $setupPath = Join-Path $root "dist\FrthinkSetup.exe"
    Copy-Item $built $setupPath -Force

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
    Write-Output ("dist/FrthinkSetup.exe {0:N0} bytes" -f $setup.Length)
    Write-Output ("sha256 {0}" -f $hash)
}
finally {
    Pop-Location
}
