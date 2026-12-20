# Status

Snapshot: 2026 年 12 月 20 日, `main`. Release history lives in `CHANGELOG.md`;
this page records what the tree does today and how to verify it.

## Product and architecture

- Native Go and MyGo desktop studio with no webview or frontend build. The app
  speaks the JSON wire shapes of Android `v0.8.236` and keeps prompt bytes
  identical to the ported prompt library.
- Creation, reading, translation, world and universe tools, corpus, local
  references, shared sources, full backup, the built-in updater and PC Core
  (`lan` / `tailscale`) are implemented in this repository.
- The app and the Windows setup program share `kit.WindowTitleBar`: a 40 DIP
  app-drawn bar with custom minimize, maximize/restore and close buttons.
  Native window buttons are hidden with MyGo's `HideWindowButtons`.
- The setup wizard is `720×440` DIP (minimum `640×440`), creates Desktop and
  Start Menu `.lnk` shortcuts with the install directory as working directory,
  removes both on uninstall, and starts the installed program synchronously
  before closing. A launch failure keeps the wizard open with retry and close
  actions.

## Storage and memory design

- Manuscripts are split into encrypted `body.pages/*.bin` pages (at most 32,000
  UTF-16 units) with `body.meta.json`; a large book opens only its trailing
  window and joins prefix pages when a whole-body operation needs them.
- The reader keeps earlier pages as a virtual paragraph/page index with a
  six-page text LRU; only the live editor window's paragraphs stay
  materialized.
- Shared references store metadata in `shared-sources.json` and each document's
  text in its own encrypted file under `shared-sources/`; startup reads only
  the index. Legacy inline libraries migrate on first read.
- Project covers are externalized from `project.json` to `cover.b64` on save;
  legacy inline covers migrate on load. The shelf decodes covers on demand into
  a bounded bitmap LRU.
- Full backups stream through `archive.WriteFullJSON` and import book by book
  through `PlanFullImport` / `FullBackupPlan.EachProject` inside one rollback
  transaction. `.frthink` envelope archives still decode in memory.
- Large-file crypto uses in-place buffers (`Cipher.OpenInPlace`,
  `Cipher.SealInPlace`); streaming replies coalesce deltas in a per-stream
  buffer instead of concatenating on every event.

## Tree and verification (2026 年 12 月 20 日)

- 17 Go packages: 201 production files (43,133 lines including blanks) and 144
  test files with 566 `Test*` functions. The largest production files are
  `internal/app/full_backup.go` (778 lines), `internal/app/updater.go` (633) and
  `internal/app/world_refresh.go` (613); the earlier "under 500 lines"
  invariant no longer holds.
- `task check`: gofumpt, `go vet`, `go build`, `golangci-lint`,
  `go test ./...`, Linux/amd64 and darwin/arm64 cross builds passed.
- `pwsh -File scripts/build-installer.ps1` passed and produced `Frthink.exe`
  (`20,417,024` bytes) and `FrthinkSetup.exe` (`22,018,048` bytes, SHA-256
  `80a710a2d68a8a981834323022d3a71a314a153efdf951beb5ebed75f4192732`).
  Builds are local artifacts and do not create a release or tag.
- Benchmarks: `BenchmarkReaderRebuildOnAPagedBook` `77,548 B/op`, `16 allocs/op`
  (previous baseline `2,220,552 / 83`); `BenchmarkSaveNow` `2,675,756 B/op`,
  `2,385 allocs/op` (baseline `3,006,080 / 2,403`).
- Isolated real-process smoke test from `Downloads`: idle `98.3 MB` working set
  / `123.7 MB` private; the 561k-character book `163.8 MB` / `185.5 MB`.
  Working sets move with the MyGo/GPU cache; heap profiles are steadier.

Coverage (`go test ./... -count=1 -cover`):

```text
frthink                             17.6%
frthink/cmd/installer               22.8%
frthink/internal/app                69.0%
frthink/internal/core/archive       81.8%
frthink/internal/core/diagnostics   80.0%
frthink/internal/core/llm           62.9%
frthink/internal/core/models        60.3%
frthink/internal/core/pccore        53.3%
frthink/internal/core/prompts       69.1%
frthink/internal/core/store         72.6%
frthink/internal/design             82.4%
frthink/internal/filedialog         65.8%
frthink/internal/install            66.0%
frthink/internal/installer          80.1%
frthink/internal/kit                26.2%
frthink/internal/version            no statements
frthink/assets                      no test files
```

## Re-measuring

```powershell
task check
go test ./... -count=1 -cover
go test ./internal/app -run '^$' -bench 'BenchmarkReaderRebuildOnAPagedBook|BenchmarkSaveNow' -benchmem -benchtime=20x
pwsh -NoProfile -File scripts/build-installer.ps1
```

```powershell
$src = @(Get-ChildItem -Recurse -Filter *.go -Path internal,cmd -File) + @(Get-Item main.go)
$prod = @($src | Where-Object { $_.Name -notlike '*_test.go' })
$tst = @(Get-ChildItem -Recurse -Filter *_test.go -Path internal,cmd -File)
"production=$($prod.Count) tests=$($tst.Count) cases=$((Select-String -Path $tst.FullName -Pattern '^func Test' | Measure-Object).Count)"
```

## Manual checks still owed

- Installer on a clean Windows machine or profile: both shortcuts, uninstall
  cleanup and the launch failure path.
- Real display dragging, maximize/restore and close on Windows, macOS and Linux.
- Android `v0.8.227` / `v0.8.236` pairing, body sync and a full-backup round trip
  on a device.
- An iOS export and an iOS import of a desktop export.
- Live provider streaming with real credentials.
