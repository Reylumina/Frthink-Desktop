# Status

Snapshot: 2026 年 12 月 20 日, `v0.5.56` (`main`). Release history lives in
`CHANGELOG.md`; architecture and storage details live in `docs/ARCHITECTURE.md`.

## Tree and verification

- **Codebase**: 17 Go packages, 210 production files (47,229 lines) and 145
  test files with 585 `Test*` functions.
- **`task check`**: `gofumpt`, `go vet`, `go build`, `golangci-lint` (0
  findings), `go test ./...`, `linux/amd64` and `darwin/arm64` cross builds all
  passed.
- **`go test -race`**: all 8 packages under `internal/core/...` and
  `internal/design/...` plus targeted Phase 2/3 & character-ingest `internal/app`
  tests passed with 0 races.
- **Windows release build** (`pwsh -NoProfile -File scripts/build-installer.ps1`):
  - `dist/windows-amd64/Frthink.exe`: `20,749,824` bytes
  - `dist/windows-amd64/FrthinkSetup.exe`: `22,154,752` bytes (SHA-256
    `8c57bc2c7d6cd6a02dc10627c0f634a07a2281054234a4ade4ba2a4120640e85`)
- **Key benchmarks** (`go test -run=^$ -bench=Benchmark -benchmem ./internal/app`):
  - `BenchmarkShelfFrameManyBooks`: `19,800 B/op`, `413 allocs/op` (down from
    `118,005 B/op`, `-83.2%`)
  - `BenchmarkOpenProject`: `726,304 B/op`, `1,832 allocs/op` (down from
    `947,808 B/op`, `-23.4%`)
  - `BenchmarkRequestMessages`: `492,298 ns/op`, `30 allocs/op` (down from
    `649,709 ns/op`, `61 allocs/op`, `-50.8%` allocs)
  - `BenchmarkFirstSendAfterOpen`: `248,384 B/op`, `31 allocs/op` (down from
    `268,512 B/op`, `61 allocs/op`)
  - `BenchmarkWriterFrame`: `85,329 B/op`, `1,420 allocs/op` (down from
    `87,601 B/op`, `1,560 allocs/op`)
  - `BenchmarkSaveNow`: `11.11 ms/op`, `2,326,788 B/op`, `1,967 allocs/op`
    (down from `12.85 ms/op`, `2,440,025 B/op`, `2,374 allocs/op`)
  - `BenchmarkReaderRebuildOnAPagedBook`: `18,029 ns/op`, `588 B/op`,
    `12 allocs/op` (down from `25,869 ns/op`)

## Re-measuring

```powershell
task check
go test ./... -count=1 -cover
go test -run=^$ -bench=Benchmark -benchmem ./internal/app ./internal/core/models
pwsh -NoProfile -File scripts/build-installer.ps1
```

## Manual checks still owed

- Installer on a clean Windows machine or profile: both shortcuts, uninstall
  cleanup, and the launch failure path.
- Real display dragging, maximize/restore, minimize/background memory trim, and
  close on Windows, macOS, and Linux.
- Android `v0.8.227` / `v0.8.236` pairing, body sync, and a full-backup round
  trip on a device.
- An iOS export and an iOS import of a desktop export.
- Live provider streaming and character-card ingest with real credentials.
