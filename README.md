# Trama

Trama is a cross-platform desktop port of the Frthink writing app, published under
the same name as the iOS client after the narrative engine update. It is written in
Go and uses the native MyGo UI toolkit, so there is no
webview, no frontend build and no JavaScript bridge. The app reads and writes
the same book, prompt and `.frthink` archive shapes as the iOS client.

The release target is Windows 10 and 11 on x64 with per-monitor DPI v2. The
Go and MyGo code also cross-compiles for macOS and Linux, but Windows is the
supported desktop target for this build.

The current build is a working writing slice, not a full feature-parity port.
The Margin desk interface, including the app-drawn title bar and the oxide-red
accent, is specified in `docs/DESIGN.md` and tracked in
`PLAN.md`. The iOS feature matrix and PC equivalents are in
`docs/IOS-PARITY.md`, and `docs/STATUS.md` maps each workstream to the test or
command that shows it. What can only be checked on an unlocked desktop, the
installer rehearsal and the release tag are written down in
`docs/ACCEPTANCE.md`. The shelf, the manuscript editor, the chat panel, the reader, the
world book, the translation workspace, the narrative workspace, the shared
universe and skill libraries, provider settings and `.frthink` import/export are
implemented.
Remaining work includes platform review, packaging, the Android full-backup
cross-check and the external-client checks listed in `PLAN.md`.

## Working features

- Shelf: create, open, list, trash/restore, parallel branches and `.frthink`
  import.
- Writing desk: native editor with autosave, word count, streaming chat, stop,
  insert at the caret and one-step undo/redo of that insertion, with a local
  narrative commit node that follows the same undo/redo. The `正文` menu
  sets the model context range (whole book or a tail), places or clears a
  continuation anchor at the cursor, isolates a new scene from the text
  before it, and imports or exports plain text. The header also selects the
  narrative POV, opens a read-only writing-materials summary, and rewrites a
  selected passage with the active provider. A message can also be folded to
  a neutral summary or excluded from the request while its local text stays
  untouched.
- Reading: chapter index scanned from headings, paragraph search, chapter jump,
  a saved reading bookmark, and shared typography controls for body size, line
  height, paragraph gap and a dark page.
- Branches: a dedicated page lists the main draft and every parallel branch,
  marks the current one, opens any of them and creates a new copy.
- Revision: message variants (regenerate, switch, delete with tombstones) and
  a prompt-review page backed by the stored request snapshots.
- Translation: source editing, UTF-8/UTF-16 text import, copy the manuscript
  into the source, deterministic sentence segmentation, a SHA-256 cache keyed
  by source text, batch translate/stop and per-segment retranslation. Source
  and translations travel in `.frthink` archives.
- Narrative workspace: author-directive ledger, objective facts, entity
  pages, prospective-thread lifecycle, conflict warnings, story-graph
  lineage/replay/checkpoints and a manual MyGo page with node checkout and
  branch creation. Entity pages have an expandable editor for aliases,
  identity, summary, voice and hard boundaries. The page can also ask the
  active provider for a grounded delta from the manuscript tail, or merge a
  separate entity-page pass for characters, locations, artifacts and lore; speculative plans are dropped
  and quotes are checked against the saved text. State and graph are encrypted
  in `narrative.json` and `story_graph.json`. The page also runs the local
  dreaming audit and prose style lint and can append a cleanup node. The
  writer has a `剧情走向` panel that generates 2-3 divergent branches from the
  current rules, threads and entity state; a branch can fill the composer or
  append a scene card and start writing immediately. Writer prompts now carry
  a Query-Cone block with on-stage facts, POV-safe beliefs, one-hop off-stage
  relations, ready threads, causal ancestors and recent pyramid memory. The
  narrative page also
  consolidates overflowing scene cards into stage summaries and stage
  summaries into volume one-liners, with an offline fallback. Opening an older
  book without narrative data seeds entity pages, directives, facts, memories,
  threads and preserved style from its world book. A resumable full-book sync
  records its UTF-16 position on the project, extracts chunks of about 6,000
  runes at paragraph breaks, and can be stopped from the narrative page. An
  accepted insertion also starts a background extraction for just that passage
  and merges the delta into the same commit node. A completed full-book sync
  runs the existing scene-to-stage or stage-to-volume rollup when its threshold
  is met, with the offline fallback.
- Corpus: per-library enable, rules, entry editing and a project/global scope.
- World book: setting, current state, plot outline, long-term rules, style
  template, character cards, event cards and worldbook entries. World refresh
  sizes overlapping chunks from the active input budget, extracts character
  cards and style/plot notes, resumes from the saved offset, merges new fields
  without overwriting existing prose and can be stopped from the header.
- Shared libraries: routed `宇宙` and `技能与预设` pages edit global presets,
  shared worldbooks, skills and AI-flavor rules; universe entries can be
  enabled globally and per book.
- Providers: DeepSeek, OpenRouter, OpenAI-compatible gateways, Anthropic
  Messages and Gemini native REST. API keys live in the OS credential store.
- Persistence: `project.json` plus an AES-256-GCM encrypted `payload.json`,
  `source.txt`, `translations.json`, `body.meta.json` and fixed-size
  `body.pages/*.bin`. Books longer than two pages open in a tail window and
  save only the rewritten suffix.
- Archive: gzip + base64 `.frthink` envelope compatible with the iOS reader,
  with Android-shaped snapshot keys for older clients. Full backups carry
  every book, the translation and narrative workspaces, and merged settings.
- Native menus, light/dark/system theme, provider connection testing, a
  `Cmd/Ctrl+K` command palette, rail toggle (`Cmd/Ctrl+B`), focus mode
  (`Cmd/Ctrl+Shift+F`), in-window book context menus, an in-window open/save
  picker for archives, manuscripts, covers and backups, and a three-tab
  settings page whose appearance tab previews body size, line height and
  paragraph gap while you change them.

## Build

Requirements: Go 1.27.3 or newer. MyGo v0.10.0 (HEAD `ad4b874`, 2026-11-27) is
vendored in `third_party/mygo` and wired with a `replace` directive, so the build does not
download UI code.

```sh
go build ./...
go run .
go test ./...
go vet ./...
golangci-lint run
```

`golangci-lint` reads `.golangci.yml`. It must report zero issues; the config
excludes only the vendored MyGo module, test-only style checks, the two theme
data tables, and an explicit list of functions whose complexity split is
tracked in `PLAN.md`.

The development executable has no Windows resources. For a release executable
with the per-monitor DPI manifest, the icon and version information, build with
MyGo's CLI from the vendored source:

```sh
cd third_party/mygo
go build -o ../../tmp/mygo.exe ./cmd/mygo
cd ../..
tmp/mygo.exe build -platform windows/amd64 -skip-installer
```

The result is `dist/windows-amd64/Trama.exe`; copy it to `dist/TramaDesktop.exe` if
that is the name the launcher expects. The configuration is in `mygo.json`
(product name `Trama`).

Cross-compilation was checked from Windows for Linux and macOS:

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

MyGo is pure Go (no cgo), so those builds produce native binaries without a
toolchain switch. Linux runtime may still need the platform libraries MyGo
loads at startup; the build and headless tests do not.

## Installer

The release ships two programs: the application and a setup program that
embeds it. Build the setup program with:

```sh
pwsh -File scripts/build-installer.ps1
```

The script builds the application, copies it to `cmd/installer/payload/app.exe`
and compiles `cmd/installer` into `dist/TramaSetup.exe`. A checkout without
`app.exe` still builds; the wizard then reports that the setup package is
incomplete instead of installing nothing.

The setup program installs per user, so it never asks for elevation:

- files go to `%LOCALAPPDATA%\Programs\Trama` (changeable in the wizard);
- a shortcut goes to the Start menu unless the user clears the switch;
- an entry appears under `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall`,
  and `uninstall.cmd` beside the program removes both the entry and the files.

The installation itself lives in `internal/install` behind a `Host` interface and
reports progress through a channel, so the window never blocks on the disk; the
wizard in `internal/installer` is driven headlessly in the tests.

## Data location

`os.UserConfigDir()/Frthink`:

- Windows: `%AppData%\Frthink`
- macOS: `~/Library/Application Support/Frthink`
- Linux: `$XDG_CONFIG_HOME/Frthink` or `~/.config/Frthink`

`payload.json` is encrypted with a key stored under the `frthink.payload-key`
secret in the OS keyring, with a mode-0600 recovery copy at
`<root>/.payload-key`. The recovery copy keeps a temporary keyring failure
from generating a new key over existing books. A book whose payload cannot be
decrypted is reported as corrupted and is never overwritten with an empty one.
Translation source and cache live beside it as `source.txt` and
`translations.json`, encrypted with the same key. Large manuscripts add
`body.meta.json` and encrypted `body.pages/*.bin`; keep the header and pages
together when copying a book directory. `window-state.json` remembers the
window position and size; the first launch centers on the display under the
pointer, and later launches restore the last normal bounds when that display is
still connected.

## Verification

The checked-in tests cover the parts that can be verified without a display:

- prompt block order and P11 field filtering;
- token estimation, tail trimming and the think-tag stream splitter;
- OpenAI-compatible, Anthropic and Gemini streaming and non-streaming replies
  against `httptest` servers;
- store encryption, wrong-key rejection and settings round trips;
- body page splitting at UTF-16 boundaries, suffix-window saves, stale-page
  removal and prefix preservation across reopen;
- mechanical anchors for entity mentions, time markers and counted objects,
  including causal-limit queries and incremental page replacement;
- read-only manuscript grep, entity-page rendering, reversible history folding
  and step-range restoration;
- opt-in native read-tool generation: a tool-capable provider receives
  `grep_manuscript`, `read_entity_page` and `restore_turn`, the writer executes
  up to two local turns and sends the results back before the final prose;
- writer context assembly with the frozen system prefix from presets, skills,
  universes, worldbook and character cards, verbatim author rules, Query-Cone
  narrative state, CJK-bigram BM25 recall with an incremental page cache,
  mechanical-anchor recall, a capped entity/thread book index, preserved-style
  exemplar and centroid sampling, and re-fold of long chat history against the
  input budget;
- `.frthink` envelope, gzip payload, project round trips, full-backup
  round trips, and source plus translation cache round trips;
- narrative directive scope JSON, authority arbitration, thread lifecycle,
  story-graph lineage/replay/checkpoints, delta extraction, entity-page
  extraction, story-choice prompt and parsing, pyramid rollup, quote
  grounding, dreaming audit and style lint, and state round trips;
- headless MyGo view builds for the shelf, writer, reader, translation,
  narrative, settings and world pages;
- design previews at 1440 and 640 points, written with
  `FRTHINK_PREVIEW=1 go test ./internal/app -run TestDesignPreview`;
- frame benchmarks for the shelf, writer and narrative pages
  (`go test ./internal/app -run '^$' -bench Frame`).

Current result on Windows with Go 1.27.3:

```text
ok   frthink/internal/app
ok   frthink/internal/core/archive
ok   frthink/internal/core/llm
ok   frthink/internal/core/models
ok   frthink/internal/core/narrative
ok   frthink/internal/core/prompts
ok   frthink/internal/core/store
```

On this machine the headless frame benchmarks measured about 1.2–1.8 ms per
frame at 1280×820 (`BenchmarkShelfFrame`, `BenchmarkWriterFrame` and
`BenchmarkNarrativeFrame`, 20 iterations each); a 300-book shelf measured
about 6–7 ms (`BenchmarkShelfFrameManyBooks`) because branch counts are indexed
once instead of rescanning the shelf per visible row.

## Known limits

- Manuscript and chat share one payload file, but manuscript text is paged
  separately for large books. Chat history still loads from the payload.
- Mechanical anchors, read-only tool execution and reversible history folding
  are tested core APIs. Native tool calls are available through the settings
  checkbox `先查阅正文（慢）`, because the first tool round cannot
  stream while its result is pending. Recalled anchors and early excerpts are
  injected into the writer context.
- The narrative UI covers directives, entities, facts, threads, graph
  checkout, branch creation, manuscript-tail delta extraction, entity-page
  extraction, dreaming audit and style lint. Cleanup appends a visible
  `整理` node, while the iOS client applies the ledger delta without a plot
  node.
- `.frthink` import maps the snapshot fields the desktop app uses. Android
  full-backup-only fields outside that snapshot are ignored.
- Full backup import merges settings keys that are present and keeps local
  values for missing keys. API keys are never written into the archive;
  top-level Android corpus nodes merge when they contain entries.
- The archive round trip is covered by generated fixtures. A real iOS export
  imported on desktop and a desktop export imported on iOS are still
  unverified.
- Provider protocols are covered by local `httptest` servers. Live DeepSeek,
  Anthropic and Gemini calls need keys and have not been run here.
- Provider model lists are not fetched into the settings UI; model ids are
  typed or taken from the built-in catalog.
- UI interaction is verified with `ui.NewTester`; a visual review on macOS and
  Linux is still pending.
