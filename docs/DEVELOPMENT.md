# Development

## Toolchain

- Go 1.27.3 and MyGo `v1.0.0-beta.15` (`github.com/egoist/mygo`, retained UI)
  via `go.mod` (no Node, no frontend build, no cgo for release builds).
- Task, `mygo` CLI (`v1.0.0-beta.15`), `golangci-lint` 2.x, `gofumpt`,
  Python 3.12+ via `uv`, and `lefthook`. The session Stop hook runs
  `task quick`; commits run `task check`.

Read the relevant MyGo source in the Go module cache
(`go list -m -f '{{.Dir}}' github.com/egoist/mygo`) before building a custom
control or helper. Prefer native MyGo 1.0 primitives (`ui.Signal`,
`ui.Set`, `ui.NewSelector`, `ui.Show`, `ui.Dynamic`, `ui.DynamicOn`, `ui.List`,
`ui.GridView`, `ui.Split`, `ui/richtext` `Document`/`Text`, `ui.SelectBase`, `ui.ComboboxBase`,
`ui.PopoverBase`, `ui.DialogBase`, `ui.ToastViewportBase`, `ui.SwitchBase`,
`ui.CollapsibleBase`, `ui.SearchField`, `kit.SliderSignal`, `kit.SwitchSignal`,
`kit.SelectField`, `kit.PopoverIconButton`, `kit.MoreMenuButton`,
`kit.WorkbenchTopBar`, `style.Of`/`style.Hover`/`style.Pressed`,
`mygo.Secrets`) and Go 1.27 stdlib utilities (`log/slog`, `slices`, `maps`,
`cmp`, `strings.SplitSeq`, `sync.Pool`, `sync.WaitGroup.Go`, `sync/atomic`,
`errors.AsType`, `new(expr)`, `for b.Loop()`, `t.Context()`) over hand-rolled
implementations.

## Commands

```sh
task quick      # gofumpt, go vet, mygo vet, go build, golangci-lint, go test
task check      # quick plus Linux/amd64 and darwin/arm64 cross builds
task fmt        # gofumpt -w internal main.go cmd
task lint       # golangci-lint run
task test       # go test ./... -count=1 (optional flags after --)
task hooks      # install the lefthook pre-commit hook
```

Build the Windows app and installer locally (writes to `dist/windows-amd64/`,
does not tag or publish):

```sh
uv run python -m scripts.frthink installer
```

`.golangci.yml` enables Go's default linters plus `revive`, `misspell`,
`modernize`, `gocritic`'s diagnostic tag, `funlen` (`lines: 150`, `statements: 95`),
and `nestif` (`min-complexity: 8`) on production code. `scripts/frthink/checks.py` also
prints a non-blocking warning for any Go file over 650 lines. Keep `gofumpt` as
the formatter of record through `task fmt` / `scripts.frthink`.

Run targeted tests and MyGo reactive checks:

```sh
go test ./internal/core/llm -run TestAnthropicStream -v
mygo vet .
```

## Headless UI tests

`internal/app/*_test.go` uses `ui.NewTester` against the real `App.View`,
including reactive hygiene checks (`tt.Untracked()`, `tt.StaticEffects()`, and
remake isolation in `reactive_hygiene_test.go`). Add or extend a tester case
for every new page, popover, or control flow. Only the native Windows file
dialog requires an `HWND`; without one the app falls back to the in-window
picker. Keep `a.window == nil` synchronous fallbacks in async UI loaders so
headless tests remain deterministic.

## Adding a provider protocol

1. Implement `llm.Client` under `internal/core/llm`, reusing `Request`,
   `Event`, `sendEvent`/`scanSSE`, `withNonStreamingTimeout`, `ResolveUsage`,
   `ThinkSplitter`, and `Error`.
2. Wire it in `llm.NewClient` and keep provider settings in sync.
3. Add `httptest` SSE, cancellation, and non-streaming tests with exact headers
   and endpoint paths.
4. Map native thinking switches through `effectiveThinkingLevel`.

## Archive & storage rules

- JSON wire tags in `internal/core/models` and keys in `internal/core/archive`
  mirror Android `v0.8.236` backups and the desktop local storage format. Add
  round-trip tests for every new field; real Android device round-trips must be
  marked unverified until run.
- Full JSON backups (including `gzip+base64` compressed JSON backups) stream
  through `PlanFullImport` / `EachProject` / `EachSharedSource`
  (`full_stream.go`, `envelope.go`).
- Remember `Session.Body` may hold only the trailing 2-page window on paged
  books: use `Session.FullManuscript(a)` / `snapshotManuscript` /
  `backup.EnsurePayloadBody` for whole-book operations, and `Body.Snapshot()`
  for immutable background reads.
- Snapshot `schemaVersion` must be `<= archive.SnapshotSchemaVersion` (20);
  payload `schemaVersion` must be `<= models.CurrentProjectSchemaVersion` (1).
  Legacy plaintext reads go through `store.readEncryptedFile` only.
- Local data lives in `os.UserConfigDir()/Frthink` (see
  `docs/ARCHITECTURE.md` for directory layout). Never delete a user's real
  `payload.json` while debugging encryption; always use a temp directory.

## UI gotchas

- **Menus & Popovers**: Pass persistent `*ui.Signal[bool]` values to
  `kit.PopoverBase` and `kit.Dialog` so opening or closing overlays never
  rebuilds the page. `moreMenuButton` syncs its `ui.MenuBase` signal with
  `App.overflowMenuKey` via `ui.Watch`. Give conditionally adjacent popover
  anchors stable `c.Key(...)` keys before construction, keep a `6 DIP` margin
  on popovers (`stylePopover`), and never shrink a trigger's outer hit box on
  press.
- **Inputs & Sliders**: Never call full-page `a.Invalidate()` inside a
  `TextInput.OnChange` or slider drag callback — rebuilding the page tears down
  the focused input (breaking CJK IME composition) or mid-drag slider. Use
  `kit.SliderSignal` with reactive text readouts (`settingSliderDynamic`) and
  localized signals (`worldIndexRev`, `corpusLibraryNameSig`,
  `appearancePreviewRev`, `Session.readerBodyRev`) for linked labels/previews.
- **Tabs & Master-Detail Lists**: Drive section tabs and list selections with
  persistent signals + `ui.NewSelector` + localized `ui.Dynamic` detail panes
  (e.g. `worldSectionSig`, `skillsSelectedSig`,
  `universeSelectedSig`, `corpusSelectedSig`, `selectedPromptSig`,
  `activeAgentSig`, `archiveProjectSig`); keep `railSelectionPill` marked
  `IgnoreInput(true)` so it never swallows presses.
- **State ownership & UI subpackages**: Put new feature UI fields in a
  domain-owned embedded sub-state struct beside the feature file (on `App` or
  `Session`) rather than adding flat fields to `App` in `internal/app/app.go`.
  Build self-contained views as `Props`-driven subpackages under
  `internal/app/*` (following `bookinfoview`, `branchesview`, `corpusview`,
  `libraryview`, `paletteview`, `promptsview`, `readerview`, `skillsview`,
  `translationview`, `universeview`, `usagechart`) importing only `mygo`,
  `internal/design`, `internal/kit`, and `internal/core/models` with zero
  dependency on `package app`. Reuse `coalescedWriter[T]` for single-flight
  async disk persistence.

## Documentation language

UI strings, `README.md`, and `dist/RELEASE-*.md` are Simplified Chinese. Code
comments, commit messages, `PLAN.md`, `CHANGELOG.md`, and engineering docs
(`docs/ARCHITECTURE.md`, `docs/DESIGN.md`, `docs/DEVELOPMENT.md`,
`docs/STATUS.md`) are English. `docs/UI_DESIGN_REFERENCES.md` and
`docs/UI_REDESIGN_PLAN.md` are Chinese historical research archives.
