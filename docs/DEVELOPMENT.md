# Development

## Toolchain

- Go 1.27.3.
- MyGo v0.10.0 at HEAD `ad4b874` (2026-11-27) in `third_party/mygo`, wired with a `replace` directive.
- No Node, no frontend build, no cgo.

The UI toolkit is the vendored MyGo copy. Read its `README.md` and the
examples under `third_party/mygo/examples` before using a new widget. The
everyday controls used here are `ui.Row`, `ui.Column`, `ui.List`,
`ui.TextArea`, `ui.SplitPercent`, `ui/editor`, `ui/markdown`, `ui.Select`,
`mygo.Dialog` and `mygo.Secrets`.

## Commands

```sh
gofmt -w internal main.go
go vet ./...
go build ./...
go test ./...
```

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

Dialogs need a real window. The app methods check `a.window == nil` and
short-circuit confirmation dialogs in tests; do not call a dialog directly
from a tester path.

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

The envelope and snapshot rules live in `internal/core/archive`. Before
changing a key, read `internal/core/archive/archive.go`, the iOS
`Archive.swift`/`ArchiveSnapshot.swift`, and the archive test. Keep the
Android-shaped keys for cross-client reading. Add a round-trip assertion for
every new field, including variants, summaries, character cards and worldbook
entries.

A real compatibility check needs an iOS export and an iOS import of a desktop
export. That cannot run in this repository; mark it unverified until done.
The translation source and cache travel in the same backup payload as
`sourceText` and `translations`; round-trip tests in
`internal/core/archive/archive_test.go` cover both. Full backups add a
`settings` object and are tested in `internal/core/archive/full_test.go`;
settings merge tests live in `internal/app/app_test.go`.

## Body paging

`internal/core/store/body.go` owns the page format. A page is at most 32,000
UTF-16 units and never splits a surrogate pair. `SaveBodyWindow` keeps pages
before the window and rewrites the suffix; `body.meta.json` is written last.
Tests in `internal/core/store/body_test.go` cover UTF-16 boundaries, window
saves, stale-page removal and prefix preservation.

When changing the writer, remember that `Session.Editor` may hold only the
tail. Use `Session.FullManuscript(a)` for reader, whole-body prompts, export
and checks; use the editor directly only for tail-window operations. A missing
page must set `Session.BodyError` and block saves instead of writing an empty
payload over the book.

## Style sampling

`internal/core/narrative/style_distiller.go` owns the local fingerprint,
MMR exemplar selection and corpus reference scoring. `PreservedStyleDistillation`
is stored inside `narrative.json`; `extractStyleSamples` in
`internal/app/style_samples.go` selects at most five manuscript windows and
records the first as the centroid. The writer injects the centroid and one
scene-matched excerpt wrapped in `do_not_continue` markers, so the model
imitates cadence without continuing quoted characters or plot.

`internal/core/narrative/bm25_index.go` is the in-memory page cache used by
early-manuscript recall. `Session.bm25IndexFor` splits the full manuscript at
32,000 UTF-16 units and calls `UpdatePage`; unchanged hashes skip tokenization,
and `RemovePages` clears stale suffix pages when a book shrinks.

## Legacy narrative seeding

`SeedLegacyWorld` in `internal/core/narrative/legacy_seed.go` converts a payload
world into one root delta: character pages, goal/personality/relation/snapshot
facts, personal-memory beliefs, enabled worldbook lore, long-term and assistant
directives, open threads and preserved style. `Session.seedLegacyNarrative`
runs it only when the narrative state is empty and writes both
`narrative.json` and `story_graph.json`; repeated opens replay the root instead
of seeding again.

## Local data and reset

`os.UserConfigDir()/Frthink` holds settings and books. To test from a clean
state without touching the real library, point the app at another directory in
a test or move the folder aside. Never delete a user's real `payload.json`
while debugging encryption; use a temp root. A paged book also has
`body.meta.json` and `body.pages/*.bin`; keep them together.

## Style

Code comments explain intent and compatibility constraints, not the mechanics
of a loop. Prompt strings and JSON tags are compatibility data, not prose to
edit. UI strings are Chinese; repository files, comments and commit messages
are English.
