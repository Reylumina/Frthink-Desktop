# Development

## Toolchain

- Go 1.27.3.
- MyGo (`github.com/egoist/mygo`) via `go.mod`.
- Task, golangci-lint 2.x, gofumpt and lefthook. The session Stop hook runs
  `task quick`; on a commit lefthook runs `task check`.
- No Node, no frontend build, no cgo.

The UI toolkit is `github.com/egoist/mygo`. Read its package source in the Go module cache before using a new widget. The
everyday controls used here are `ui.Row`, `ui.Column`, `ui.List`,
`ui.TextArea`, `ui.Split`, `ui/editor`, `ui/markdown`, `ui.SelectBase`,
`ui.DialogBase` and `mygo.Secrets`.

## Commands

```sh
task quick      # gofumpt, go vet, go build, golangci-lint, go test
task check      # quick plus the Linux and macOS cross builds
task fmt        # gofumpt -w
task lint       # golangci-lint run
task hooks      # install the lefthook pre-commit hook
```

Build the Windows installer locally (it does not create a release or tag):

```powershell
pwsh -File scripts/build-installer.ps1
```

The script builds `Frthink.exe`, writes the gzip payload to
`cmd/installer/payload/app.exe.gz`, and embeds it into
`dist/windows-amd64/FrthinkSetup.exe`.

The raw commands are still available:

```sh
gofumpt -l internal main.go cmd
go vet ./...
go build ./...
go test ./...
golangci-lint run
```

`.golangci.yml` enables Go's default linters plus `revive`, `misspell`,
`modernize` and `gocritic`'s diagnostic tag, and checks `gofmt` and
`goimports`. gofumpt stays the formatter of record through the format hook and
`tools/quick.ps1`, because golangci-lint's bundled gofumpt disagrees with the
CLI on import grouping.

Run one package with more detail:

```sh
go test ./internal/core/llm -run TestAnthropicStream -v
```

Cross-builds:

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

## Headless UI tests

`internal/app/app_test.go` uses `ui.NewTester`. A test builds the real
`App.View`, clicks labels and inspects `Texts()`. This catches layout panics,
unbound state and missing labels without a display. New pages should add a
tester case that switches the route and asserts the important headings.

In-window dialogs do not need a real window. `kit.Dialog` and `kit.ModalShell`
build on `ui.DialogBase`, so a tester can open, click and close them headlessly;
`internal/kit/dialog_test.go` covers the entrance and `internal/app` covers the
confirmation flows. Only the native Windows file dialog needs an `HWND`; without
one the app falls back to the in-window picker.
`internal/kit/titlebar_test.go` covers the shared app and setup title bar.

## Adding a provider protocol

1. Add the client under `internal/core/llm`. Implement `llm.Client`.
2. Reuse `Request`, `Event`, `ResolveUsage`, `ThinkSplitter` and `Error`.
3. Add a branch in `llm.NewClient`.
4. Add an `httptest` SSE test and a non-streaming test with the exact headers
   and endpoint path.
5. If the provider has a native thinking switch, map it through
   `effectiveThinkingLevel` rather than duplicating it in the app.

Do not route a native provider through the OpenAI-compatible client just
because the settings row exists. The settings list and `NewClient` must stay in
sync.

## Archive work

The archive rules live in `internal/core/archive`. The desktop
writes readable JSON, the same document the phone clients write. Before
changing a key, read `internal/core/archive/archive.go`, `full.go` and
`full_stream.go`, and keep the Android-shaped keys for cross-client reading.
Add a round-trip assertion for every new field, including variants, summaries,
character cards and worldbook entries.

A real compatibility check needs an iOS export and an iOS import of a desktop
export. That cannot run in this repository; mark it unverified until done.
The translation source and cache travel in the same backup payload as
`sourceText` and `translations`; round-trip tests in
`internal/core/archive/archive_test.go` cover both. Full backups add a
`settings` object: `WriteFullJSON` streams export output, `PlanFullImport` and
`FullBackupPlan.EachProject` decode one book at a time on import, and
`ReadFull` / `ParseFull` remain for in-memory callers and `.frthink` envelope
archives. `full_test.go`, `full_stream_test.go` and
`internal/app/full_backup_stream_test.go` cover the streaming paths; settings
merge tests live in `internal/app/app_test.go`.

## Menus and settings sections

MyGo closes a menu inside `Popup` for Escape, Tab, an outside press and a chosen
item, writing the closed state into the `open` flag it was given. Copy that flag
back into app state only after `Popup` returns; reading a value written before it
reopens the menu on the next frame. `writer_reply_menu_test.go` covers all four
close paths.

Settings sections are app state, not routes. `settingsTabState` selects the body
from the rail, so a section switch keeps the rail mounted, retains focus and does
not run a router transition. The active rail pill is `IgnoreInput(true)`; without
that, the pill swallows presses for the length of its 280 ms match animation.
Deep links such as `/storage` and `/appearance` still select their section.

## Body paging

`internal/core/store/body.go` owns the page format. A page is at most 32,000
UTF-16 units and never splits a surrogate pair. `SaveBodyWindow` keeps pages
before the window and rewrites the suffix; `body.meta.json` is written last.
Tests in `internal/core/store/body_test.go` cover UTF-16 boundaries, window
saves, stale-page removal and prefix preservation.

When changing the writer, remember that `Session.Editor` may hold only the
tail. The reader uses `Session.SyncReader(a)` to maintain its virtual
paragraph/page index over the prefix pages plus the live tail. Whole-body
prompts and checks use `Session.FullManuscript(a)`; world refresh and PC Core
jobs use `manuscriptFromEditorSnapshot` off the UI thread; exports and backups
use `ensurePayloadBodyIn` or the store readers. Use the editor directly only
for tail-window operations. A missing page must set `Session.BodyError` and
block saves instead of writing an empty payload over the book.

## Local data and reset

`os.UserConfigDir()/Frthink` holds settings and books. To test from a clean
state without touching the real library, point the app at another directory in
a test or move the folder aside. Never delete a user's real `payload.json`
while debugging encryption; use a temp root. The root keeps
`shared-sources.json` beside `shared-sources/*.bin`, and each project directory
keeps `project.json`, `cover.b64`, `payload.json`, `body.meta.json`,
`body.pages/*.bin`, `body-locks.json`, `draft-journal.json`, `source.txt` and
`translations.json` together. Legacy inline covers and shared-source text
migrate automatically on load; do not remove one side of a split by hand.

## Style

Code comments explain intent and compatibility constraints, not the mechanics
of a loop. Prompt strings and JSON tags are compatibility data, not prose to
edit. UI strings, `README.md` and `dist/RELEASE-*.md` are Simplified Chinese;
code comments, commit messages, `PLAN.md`, `CHANGELOG.md` and the engineering
docs (`ARCHITECTURE.md`, `DESIGN.md`, `DEVELOPMENT.md`, `STATUS.md`) are
English. `docs/UI_DESIGN_REFERENCES.md` and `docs/UI_REDESIGN_PLAN.md` are
Chinese historical research and redesign archives.
