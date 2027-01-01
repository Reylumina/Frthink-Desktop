# Development

## Toolchain

- **Go `1.27.5`** and **MyGo `v1.0.0-beta.20`** via `go.mod`; `GOTOOLCHAIN=auto`
  switches older local installs automatically. No Node/frontend build;
  Windows release builds use `CGO_ENABLED=0`.
- **`mygo` CLI (`v1.0.0-beta.20`)**, **`golangci-lint` v2**, and **`gofumpt`**.

Before building custom UI, read the relevant MyGo source
(`go list -m -f '{{.Dir}}' github.com/egoist/mygo`) or run
`go doc github.com/egoist/mygo/ui`. Prefer MyGo stores/signals, async loaders,
virtualized lists, dialogs/popovers, cleanup hooks, and keyring over hand-written
state; use Go 1.27 stdlib equivalents (`encoding/json/v2`, `os.Root`, `slices`,
`maps`, `cmp`, `sync.WaitGroup.Go`, `context.AfterFunc`, `errors.AsType`,
`t.Context()`, `testing/synctest`).

## Commands

```sh
go run ./tools/frthink arch           # architecture boundary + coupling ratchet check
go run ./tools/frthink arch --tighten # lower ratchet ceilings in internal/archcheck/arch_budget.json
go run ./tools/frthink check --changed # incremental arch, format, build, lint & cached test
go run ./tools/frthink check          # full arch, format, build, mygo vet, lint & uncached test
go run ./tools/frthink check --full   # check plus go vet & Linux/macOS cross builds
gofumpt -w internal main.go cmd tools # format the Go tree
golangci-lint run                     # golangci-lint run (v2)
go test ./... -count=1                # uncached test suite
go run ./tools/frthink installer      # build Windows app + installer under dist/windows-amd64/
```

On this Windows setup (`CGO_ENABLED=0`, no C compiler), omit `-race`; verify
with `go test -count=1`, e.g. `go test -count=1 ./internal/core/llm -run
TestBaseline -v`, plus `mygo vet .`.

`.golangci.yml` enables standard linters plus `bodyclose`, `exhaustive`,
`interfacebloat` (`max: 10`), `revive`, `misspell`, `modernize`, `gocritic`,
`gocyclo`/`gocognit` (`>= 15` via `lint_baseline.json` ratchet), `nilerr`, and
`unconvert`. `tools/frthink` (backed by `internal/archcheck`) is the single
source of truth for the four-layer dependency rules and
`internal/archcheck/arch_budget.json`.

## Testing Conventions

- Business/data tests are table-driven where inputs vary and cover nil
  arguments, empty slices/maps, zero-value structs, and error branches with
  `errors.Is` / `errors.As`; Golden Files under `testdata/` lock config, project
  payload, and PC Core JSON samples.
- Keep existing assertions unchanged. Fix confirmed bugs with separate
  regression tests before refactoring.
- All 17 `internal/app/*view` subpackages are pure Props-driven. Existing
  `ui.NewTester` suites cover settings, translation, writer, and shared `kit`;
  every suite asserts `tt.Untracked()`.
- Asynchronous UI tests use `testing/synctest` with the Tester's virtual clock;
  timers use `ui.Context.After` (advanced with `tt.Advance`), never `time.Sleep`.
  Pixel/typography rendering tests call `ui/golden.ResetTextFonts`.
- Only the native Windows file dialog requires an `HWND`; without one the app
  falls back to the in-window picker. Keep `a.window == nil` synchronous
  fallbacks in async loaders so headless tests stay deterministic.

## Provider Protocol Changes

1. Implement `llm.Client` in `internal/core/llm`, reusing `Request`, `Event`,
   `sendEvent`/`scanSSE`, `withNonStreamingTimeout`, `ResolveUsage`,
   `ThinkSplitter`, `fault.go`, and `stream_recovery.go`.
2. Wire it in `llm.NewClient`, keep provider settings in sync, and map thinking
   switches through `effectiveThinkingLevel`.
3. Add `httptest` SSE, cancellation, recovery, and non-streaming tests with
   exact headers and endpoint paths.

## Data, Storage & UI Rules

- Keep `internal/core/models` JSON tags and `internal/core/archive` keys aligned
  with Android `v0.8.405`; add round-trip tests for every new field and mark
  real-device round-trips unverified until run. Preserve prompt bytes verbatim.
- Full JSON backups stream through `PlanFullImport` / `EachProject` /
  `EachSharedSource`; `Session.Body` may hold only the trailing page window, so
  use `workspace` helpers for whole-book operations and `Body.Snapshot()` for
  immutable background reads.
- Chat history may be sharded (`ProjectChatRef`); use workspace book open/save
  transactions so shards hydrate and commit atomically. Snapshot
  `schemaVersion <= 20`; payload `schemaVersion <= 1`.
- Roleplay archives persist in encrypted `roleplay-archive.raw.json` and
  round-trip losslessly in `.frthink` v1/v2 exports. Remote PC Core pairing lives
  in machine-local `<root>/pccore-client.json` and is excluded from backups.
- Local data lives in `os.UserConfigDir()/Frthink`. Never point encryption
  debugging at a real `payload.json`; use a temp directory.
- Never import `internal/core/{llm,store,pccore,archive,backup}` directly from
  `internal/app/*.go`; route through `internal/engine/{runtime,workspace}`, and
  keep `internal/app/*view` free of `package app`.
- Use persistent `*ui.Signal[bool]` with `ui.PopoverBase` and
  `ui.DialogFor`/`ui.AlertDialog` for overlays; never call full-page
  `a.Invalidate()` inside text-input or slider callbacks.

## Documentation Language

UI strings, `README.md`, and `dist/RELEASE-*.md` are Simplified Chinese. Code
comments, commit messages, `PLAN.md`, `CHANGELOG.md`, and engineering docs
(`docs/*.md`) are English. `docs/apk-0.8.405/**` is preserved verbatim.
