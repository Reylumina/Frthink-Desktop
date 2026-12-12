# quick.ps1 is the repository gate: formatting, vet, lint, build and the whole
# test suite. `-Full` adds the cross-platform builds that lefthook runs before a
# commit. Each failing step prints its own last lines, so the Stop hook can hand
# back something actionable instead of a wall of output.
param([switch]$Full)

$ErrorActionPreference = 'Stop'
$env:PATH = (Join-Path (go env GOPATH) 'bin') + ';' + $env:PATH
$failures = [System.Collections.Generic.List[string]]::new()

function Write-StepResult([string]$Name, [bool]$Passed, [string]$Output) {
    if ($Passed) {
        Write-Host "ok   $Name"
        return
    }
    Write-Host "FAIL $Name"
    $failures.Add("$Name failed")
    ($Output -split "`r?`n" | Where-Object { $_.Trim() } | Select-Object -Last 20) |
        ForEach-Object { Write-Host "     $_"; $failures.Add("  $_") }
}

$unformatted = (& gofumpt -l internal main.go cmd 2>&1 | Out-String).Trim()
Write-StepResult 'gofumpt' ($unformatted -eq '') $unformatted

foreach ($step in @(
        @{ Name = 'go vet'; Command = 'go'; Arguments = @('vet', './...') },
        @{ Name = 'go build'; Command = 'go'; Arguments = @('build', './...') },
        @{ Name = 'golangci-lint'; Command = 'golangci-lint'; Arguments = @('run') },
        @{ Name = 'go test'; Command = 'go'; Arguments = @('test', './...', '-count=1') }
    )) {
    $output = (& $step.Command @($step.Arguments) 2>&1 | Out-String)
    Write-StepResult $step.Name ($LASTEXITCODE -eq 0) $output
}

if ($Full) {
    $saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH }
    foreach ($target in @(@('linux', 'amd64'), @('darwin', 'arm64'))) {
        $env:GOOS, $env:GOARCH = $target
        $output = (& go build ./... 2>&1 | Out-String)
        Write-StepResult "cross build $($target -join '/')" ($LASTEXITCODE -eq 0) $output
    }
    $env:GOOS, $env:GOARCH = $saved.GOOS, $saved.GOARCH
}

if ($failures.Count -gt 0) {
    exit 1
}
Write-Host 'all checks passed'
