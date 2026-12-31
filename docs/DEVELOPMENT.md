# Development

## Toolchain

- **Go `1.27.3`** and **MyGo `v1.0.0-beta.15`** (`github.com/egoist/mygo`, retained UI) via `go.mod` (no Node, no frontend build, `CGO_ENABLED=0` on Windows release builds).
- **Task**, **`mygo` CLI (`v1.0.0-beta.15`)**, **`golangci-lint` v2**, **`gofumpt`**, **Python 3.12+** via **`uv`**, and **`lefthook`**.

Read the relevant MyGo source in the Go module cache
(`go list -m -f '{{.Dir}}' github.com/egoist/mygo`) or run
`go doc github.com/egoist/mygo/ui` before building a custom control or helper.
Prefer native MyGo primitives (`ui.Store`, `ui.ForStore`, `ui.Reconcile`,
`ui.Signal`, `ui.Set`, `ui.NewSelector`, writable `ui.NewMemo`, `ui.Show`,
`ui.Dynamic`, `ui.DynamicOn`, `ui.List`, `ui.GridView`, `ui.Split`,
`ui/richtext` `Document`/`Text`, `ui.SelectBase`, `ui.ComboboxBase`,
`ui.PopoverBase`, `ui.DialogFor`, `ui.AlertDialog`, `ui.ToastViewportBase`,
`ui.SwitchBase`, `ui.CollapsibleBase`, `ui.SearchField`, `ui.Watch`,
`ui.Untrack`, `ui.OnCleanup`, `ui.NewAsync`, `style.Of`/`style.Hover`/`style.Pressed`,
`mygo.Secrets`) and Go 1.27 stdlib utilities (`encoding/json/v2`,
`encoding/json/jsontext`, `os.Root`, `iter.Seq`, `slices`, `maps`, `cmp`,
`strings.SplitSeq`, `sync.Pool`, `sync.WaitGroup.Go`, `context.AfterFunc`,
`errors.AsType`, `new(expr)`, `log/slog`, `t.Context()`, `b.Loop()`,
`testing/synctest`).

## Commands

```sh
task arch          # 0.1s architecture boundary + coupling ratchet check
task arch-tighten  # lower ratchet ceilings in scripts/frthink/arch_budget.json
task fast          # incremental arch, format, build, lint & cached test (changed packages)
task quick         # full arch, format, build, vet, lint & uncached test across the repo
task check         # quick plus go vet, Python workflow tests & Linux/macOS cross builds
task fmt           # gofumpt -w via scripts.frthink
task lint          # golangci-lint run (v2)
task test          # go test ./... -count=1 (optional flags after --)
task hooks         # install the lefthook pre-commit hook
```

Build the Windows app and installer locally (writes to `dist/windows-amd64/`,
does not tag or publish):

```sh
uv run python -m scripts.frthink installer
```

### Testing on Windows

This Windows environment builds with `CGO_ENABLED=0` and without a C compiler,
so always run tests with `go test -count=1` and **omit `-race`**.

```sh
go test -count=1 ./internal/core/llm -run TestAnthropicStream -v
mygo vet .
```

### Linting & Architecture Gates

`.golangci.yml` (v2) enables Go's standard linters plus `depguard` (enforcing
the 4-layer inward dependency rules), `interfacebloat` (`max: 10`), `revive`,
`misspell`, `modernize`, and `gocritic` (diagnostic tag).

`scripts/frthink/arch.py` mirrors the `depguard` rules and enforces the
monotonic ratchet ceilings in `scripts/frthink/arch_budget.json` (`app_files`,
`app_methods`, `session_methods`, `app_invalidates`, `app_llm_calls`,
`app_store_calls`, `max_file_lines`).

## Headless UI Tests

All 17 `internal/app/*view` subpackages (including `roleplayview`) and
`internal/app` use `ui.NewTester` for headless testing, including reactive
hygiene checks (`tt.Untracked()`, `tt.StaticEffects()`, and remake isolation).
Add or extend a tester case for every new page, popover, or control flow. Only
the native Windows file dialog requires an `HWND`; without one the app falls
back to the in-window picker. Keep `a.window == nil` synchronous fallbacks in
async UI loaders so headless tests remain deterministic.

## Adding a Provider Protocol

1. Implement `llm.Client` under `internal/core/llm`, reusing `Request`,
   `Event`, `sendEvent`/`scanSSE`, `withNonStreamingTimeout`, `ResolveUsage`,
   `ThinkSplitter`, `fault.go`, and `stream_recovery.go`.
2. Wire it in `llm.NewClient` and keep provider settings in sync.
3. Add `httptest` SSE, cancellation, recovery, and non-streaming tests with
   exact headers and endpoint paths.
4. Map native thinking switches through `effectiveThinkingLevel`.

## Archive & Storage Rules

- JSON wire tags in `internal/core/models` and keys in `internal/core/archive`
  align with Android **`v0.8.405`** backups and the desktop local storage
  format. Add round-trip tests for every new field; real Android device
  round-trips must be marked unverified until run.
- Preserve prompt text in `internal/core/prompts` verbatim from Android
  `v0.8.405` so model behaviour and parity tests match exact bytes.
- Full JSON backups (including `gzip+base64` compressed JSON backups) stream
  through `PlanFullImport` / `EachProject` / `EachSharedSource`.
- `Session.Body` may hold only the trailing page window on paged books: use
  `workspace` helpers for whole-book operations and `Body.Snapshot()` for
  immutable background reads.
- Chat history may be sharded (`ProjectChatRef` / `store/chat_shards.go`); use
  `workspace` book open/save transactions (`book_tx.go`) so shards hydrate and
  commit atomically.
- Snapshot `schemaVersion` must be `<= archive.SnapshotSchemaVersion` (20);
  payload `schemaVersion` must be `<= models.CurrentProjectSchemaVersion` (1).
- Roleplay archives persist per book in encrypted `roleplay-archive.raw.json`
  (`engine/workspace/roleplay.go`) and round-trip losslessly inside `.frthink`
  v1/v2 exports; remote PC Core pairing lives in machine-local
  `<root>/pccore-client.json` (`engine/workspace/pccore_client.go`) and is
  excluded from portable backups.
- Local data lives in `os.UserConfigDir()/Frthink` (see `docs/ARCHITECTURE.md`).
  Never delete a user's real `payload.json` while debugging encryption; always
  use a temp directory.

## UI & Layering Gotchas

- **Layer boundaries**: Never import `internal/core/{llm,store,pccore,archive,backup}`
  directly from `internal/app/*.go`; route through `internal/engine/{runtime,workspace}`.
  Keep `internal/app/*view` subpackages pure Props-driven with zero dependency
  on `package app`.
- **Menus & Popovers**: Pass persistent `*ui.Signal[bool]` values to
  `kit.PopoverBase` and use `ui.DialogFor` / `ui.AlertDialog` so opening or
  closing overlays never rebuilds the page. Give conditionally adjacent popover
  anchors stable `c.Key(...)` keys, keep a `6 DIP` margin on popovers
  (`stylePopover`), and never shrink a trigger's outer hit box on press.
- **Inputs & Sliders**: Never call full-page `a.Invalidate()` inside a
  `TextInput.OnChange` or slider drag callback — rebuilding the page tears down
  the focused input (breaking CJK IME composition) or mid-drag slider.
- **Reactive lists & selections**: Use `ui.Store` + `ui.ForStore` +
  `ui.Reconcile` for mutable lists, `ui.DynamicOn` for key-scoped regions,
  `ui.NewSelector` for row/tab selection, and writable `ui.NewMemo` for derived
  or two-way state.

## Documentation Language

UI strings, `README.md`, and `dist/RELEASE-*.md` are Simplified Chinese. Code
comments, commit messages, `PLAN.md`, `CHANGELOG.md`, and engineering docs
(`docs/ARCHITECTURE.md`, `docs/DESIGN.md`, `docs/DEVELOPMENT.md`,
`docs/STATUS.md`) are English. `docs/apk-0.8.405/**` contains decompiled
reference specs preserved verbatim.
