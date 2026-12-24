# Status

Snapshot: 2026-12-24, `v0.5.58+` (`main`, `mygo v1.0.0-beta.15`). Release history lives in
`CHANGELOG.md`; architecture and storage details live in `docs/ARCHITECTURE.md`.

## Tree and verification

- **Verification gate** (2026-12-24):
  `go build ./...`, `go vet ./...`, `golangci-lint run ./...` (`0 issues.`), and
  `go test -count=1 ./...` (29/29 packages) all passed.
- **Recent completed work** (Batches 1–9):
  - Installer atomic temp-file replace with backoff retry + `WaitForProcessExit` `bool` + updater `Relaunch() error`, `MZ` header check, mirror cleanup, HTTP 403 message, and stale temp installer pruning.
  - Unified `internal/kit/status.go` primitives, vertical installer stepper, updater progress card, manuscript find/replace (pure `manuscript_find_engine.go` + named undo steps), reader shortcuts, native scrollbars, decoupled `manuscript_position.go` + live `manuscriptProgressBar` (`上一章` / `第 X/Y 章` / `下一章` + `%.1f%%` scroll % + `ScrollTo` jump + `ContinuationAnchor` → `ReaderOffset` → latest-chapter-end initial positioning), and unified wide/narrow chapter TOC.
  - Rewrote chapter heading matching (`internal/core/models/chapters.go`) to allow half-width/full-width spaces with shared `forEachLine`; unified `body_window.go` onto `expandBodyTo` + `loadPrefixPages`, removed manual `加载更早` / `显示全部` UI buttons, cleaned all `·` separators from production code, and kept sidebar navigation entries visible without an open book.
  - Upgraded `github.com/egoist/mygo` to `v1.0.0-beta.15`, migrated all 43 lazy signals in `internal/app` to zero-value `ui.Signal[T]`, and ported 5 Onevra MIT components (`Spinner`, `Collapsible`, `HoldToConfirm`, `SplitPane`, `SegmentedTabs`/`UnderlineTabs`).
  - Fixed `MoreMenuButton` bidirectional `ui.Watch` race (`moreMenuHub`), `closeWriterPopovers()` clearing `overflowMenuKey`, and symmetric `StylePopover` flip spacing.
  - Structural splits and naming/comment cleanup (`updater/download.go`, `session_reader_prefix.go`, `writer_chat_text.go`, `universeview`, `libraryview`, `corpusview`, `installer/view.go`, `kit/desk_styles.go`, and `docs/ARCHITECTURE.md`).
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
  - `dist/windows-amd64/Frthink.exe`: `26,989,568` bytes
  - `dist/windows-amd64/FrthinkSetup.exe`: `24,261,120` bytes (SHA-256
    `20ffeb62f398c461201b53647f01f0236fb6845fff3dbe318675eddeb68e881a`)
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
- An Android import of a desktop project export and a desktop import of an
  Android project export.
- Live provider streaming and character-card ingest with real credentials.
