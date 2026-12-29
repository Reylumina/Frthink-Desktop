# Status

Snapshot: 2026-12-29, `v0.5.62` (`main`, `mygo v1.0.0-beta.15`), unified prose
typography and single-newline manuscript storage. Release history lives in
`CHANGELOG.md`; architecture and storage details live in `docs/ARCHITECTURE.md`.

## Tree and verification

- **Build verification** (2026-12-29): `gofumpt -l internal main.go cmd`,
  `go vet ./...`, `mygo vet .`, `go build ./...`, `go test ./... -count=1`, and
  `golangci-lint run ./...` pass on Go 1.27.3; Windows release artifacts were
  built with `scripts/build-installer.ps1`.
- **Modularization & reactive hygiene** (`internal/app/reactive_hygiene_test.go`,
  `internal/app/retained_invalidation_test.go`, plus dedicated reactive suites
  for `chat_selection`, `confirm`, `rewrite`, `reader`, `agents_rules`,
  `corpus`, `universe_shared`, `world`, and standalone subpackages
  `bookinfoview`, `branchesview`, `corpusview`, `libraryview`, `paletteview`,
  `promptsview`, `readerview`, `skillsview`, `translationview`, `universeview`,
  `usagechart`):
  `Untracked()` and `StaticEffects()` empty across shell navigation, theme
  switching, toasts, modals, popovers, overflow menus, sliders, tabs/master-detail
  selections, chat multi-select (`ui.Set[string]`), streaming replies, inline
  rewrite, reader search/bookmarks/font, updater, agents, rules, corpus,
  universe, shared sources, world entities, and search boxes.
- **Windows release build** (`powershell -ExecutionPolicy Bypass -File scripts/build-installer.ps1`):
  - `dist/windows-amd64/Frthink.exe`: `26,780,160` bytes (SHA-256
    `a727b92e77dbfc838ca0d9d1c96570bb5070f9a6798def33b517326d9c13c759`)
  - `dist/windows-amd64/FrthinkSetup.exe`: `24,126,464` bytes (SHA-256
    `1afdda7a3e5e07281c48604bcfc3069175517aff7636d824cff8d45c1b91256d`)
- **Key benchmarks** (measured on `v0.5.59`; `go test -run=^$ -bench=Benchmark -benchmem ./internal/app`):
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
- An Android import of a desktop project export and a desktop import of an
  Android project export.
- Live provider streaming and character-card ingest with real credentials.
