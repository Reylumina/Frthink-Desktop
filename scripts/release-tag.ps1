# Tag the release that ships the current artifacts
#
# The project keeps its own history: the parent directory is a different
# repository whose tags would name the wrong tree. This script refuses to tag
# from there, checks that every place the version is written agrees, and only
# then creates the annotated tag.
#
#   .\scripts\release-tag.ps1            # checks and prints the tag it would make
#   .\scripts\release-tag.ps1 -Apply     # creates the tag
#
# A tag is published separately, because a push is the owner's decision:
#
#   git push origin v0.3.0
[CmdletBinding()]
param(
    [switch]$Apply
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $versionSource = Get-Content (Join-Path $root 'internal\version\version.go') -Raw
    if ($versionSource -notmatch 'Version\s*=\s*"([^"]+)"') {
        throw 'internal/version/version.go does not declare Version'
    }
    $version = $Matches[1]
    if ($version -notmatch '^\d+\.\d+\.\d+$') {
        throw "version $version is not semantic"
    }

    $mismatches = @()
    foreach ($file in @('mygo.json', 'cmd\installer\mygo.json')) {
        $json = Get-Content (Join-Path $root $file) -Raw | ConvertFrom-Json
        if ($json.version -ne $version) {
            $mismatches += "$file says $($json.version)"
        }
    }
    $changelog = Get-Content (Join-Path $root 'CHANGELOG.md') -Raw
    if ($changelog -notmatch "(?m)^## \[$([regex]::Escape($version))\]") {
        $mismatches += "CHANGELOG.md has no $version entry"
    }
    if ($mismatches.Count -gt 0) {
        throw ("the version is written in four places and they disagree: " + ($mismatches -join '; '))
    }

    $notes = Join-Path $root "dist\RELEASE-$version.md"
    if (-not (Test-Path $notes)) {
        throw "dist/RELEASE-$version.md is missing"
    }

    $toplevel = (git rev-parse --show-toplevel 2>$null)
    if (-not $toplevel) {
        throw "no Git history here: run 'git init' in $root first"
    }
    $toplevel = $toplevel.Trim() -replace '\\', '/'
    $here = $root.TrimEnd('\') -replace '\\', '/'
    if ($toplevel -ne $here) {
        throw "the Git history here belongs to $toplevel, not to ${root}: the tag would name another tree"
    }
    if (git status --porcelain) {
        throw 'the tree has uncommitted changes: commit them before tagging'
    }
    if (git tag --list "v$version") {
        throw "v$version already exists"
    }

    $message = "Frthink $version"
    if (-not $Apply) {
        Write-Output "would tag: v$version"
        Write-Output "message:   $message"
        Write-Output "notes:     dist/RELEASE-$version.md"
        return
    }
    git tag -a "v$version" -m $message
    Write-Output "tagged v$version; publish it with: git push origin v$version"
}
finally {
    Pop-Location
}
