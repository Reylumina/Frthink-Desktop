# Architecture

Frthink Desktop is a native Go and MyGo desktop writing studio. It reads and
writes the same JSON shapes as the Android `v0.8.236` client (`com.frthink.app`)
and keeps prompt text byte identical to the prompt library it was ported from.

## Layers

```mermaid
flowchart TB
  main["main.go: window, menu, keyring, deferred PC Core start"] --> app["internal/app: shell, router, session & subpackages"]
  app --> subviews["internal/app/{bookinfoview,branchesview,corpusview,libraryview,paletteview,promptsview,readerview,skillsview,translationview,universeview,usagechart}"]
  app --> updater["internal/updater: release discovery, download racing, system proxy (updater.go, download.go, proxy*.go)"]
  app --> design["internal/design"]
  app --> kit["internal/kit: controls, status, spinner, disclosure, hold-confirm, split, tabs, menu, topbar"]
  app --> filedialog["internal/filedialog"]
  app --> install["internal/install and internal/installer"]
  app --> core["internal/core"]
  core --> models["models (+ world_merge, corpus_extract)"]
  core --> prompts["prompts"]
  core --> llm["llm"]
  core --> store["store"]
  core --> archive["archive (+ settings_merge)"]
  core --> backup["backup: full store export/import & rollback"]
  core --> pccore["pccore: HTTP server, client & patch engine"]
  core --> diagnostics["diagnostics"]
```

Dependencies point inward. `internal/core/*` and `internal/updater` never import
`internal/app` or MyGo. Standalone UI subpackages under `internal/app/*`
(`bookinfoview`, `branchesview`, `corpusview`, `libraryview`, `paletteview`, `promptsview`, `readerview`, `skillsview`, `translationview`, `universeview`, `usagechart`)
render from plain `Props` structs and import only `mygo`, `internal/design`,
`internal/kit`, and `internal/core/models` with zero dependency on `package app`.

## Layout conventions

- `internal/kit` keeps small shared primitives (`primitives.go`, `styles.go`,
  `desk_styles.go`, `motion.go`, `icons.go`) separate from one cohesive file per
  component family: `status.go`, `spinner.go`, `collapsible.go`,
  `hold_confirm.go`, `split.go`, `tabs.go`, `boolean.go`, `select.go`,
  `input.go`, `slider.go`, `button.go`, `menu.go`, `titlebar.go`, and
  `topbar.go`.
- `internal/updater` splits release discovery (`updater.go`), installer
  download racing and stale-file cleanup (`download.go`), and proxy resolution
  (`proxy.go`, `proxy_windows.go`, `proxy_other.go`). `internal/installer` keeps
  wizard state (`installer.go`) separate from rendering (`view.go`) and native
  folder browsing (`browse_windows.go`, `browse_other.go`).
- For `internal/app`, keep `package app` as the composition shell and route
  coordinator, and place new logic in focused domain files beside the feature
  that owns it: `manuscript_find_engine.go` for pure search/replace indexing,
  `session_reader_prefix.go` for off-thread reader prefix scanning, and
  `writer_chat_text.go` for pure chat text and token-estimate helpers.
  Standalone rendering stays in `internal/app/<view>` subpackages built from
  `Props`, split by role (`page.go`, `list.go`, `detail.go`, `card.go`,
  `editor.go`); these subpackages must not import `package app`.
- Platform-specific helpers in these packages use `*_windows.go` /
  `*_other.go` suffixes. Further extraction of `internal/app` domain clusters
  (world, reader, manuscript, settings, writer) is a later-batch candidate once
  their state no longer depends on `App`; no `internal/app` files move in this
  batch.

## UI state, threading, and lifecycle

`App.View` runs on the UI thread using MyGo `v1.0.0-beta.15` retained UI.
Domain UI state is decomposed out of `App` into domain-owned embedded
sub-state structs co-located with their feature files (each exposing `reset()`
for project switch/close cleanup), keeping `App` focused on shell chrome,
routing, persistence, and lifecycle coordination; `Session` is likewise
decomposed into 4 embedded sub-states (`sessionStreamState`,
`sessionReaderState`, `sessionTranslationState`, `sessionSaveState`), the
auto-updater engine lives in `internal/updater` (with `updater_ui.go` as the UI
controller), and three async coalesced disk writers share generic
`coalescedWriter[T]`.

Shell and page regions are isolated into independent reactive signal domains:
- **Shell & overlays**: `sidebarRev`, `rev`, `dialogRev`,
  `themeMode`/`themeFamily`, `shellLayout` + `ui.DynamicOn` breakpoint gating
  (so pixel resizing never remounts active pages), reactive `kit.WindowTitleBar`
  (`SubtitleFunc` + window maximize events), native `ui.ToastViewportBase`
  toasts, modal boolean signals (`kit.Dialog` / `kit.ModalShell`),
  `confirmSpecSig` (reactive confirm dialog), persistent `ui.Signal[bool]`
  popover signals (`kit.PopoverBase` / `kit.PopoverIconButton`), and the shared
  `overflowMenuKey` (`*ui.Signal[string]`) for three-dot overflow menus
  (`kit.MoreMenuButton`).
- **Localized feature domains**: embedded feature sub-states own their own local
  revision and selection signals—provider settings and rail summary, composer
  model/thinking pill, appearance typography preview, About updater card,
  inline rewrite popover, writing agents editor, long-term rules card, chat
  shortcuts, corpus libraries/entries, shared universe and reference dialog,
  world characters/events/worldbook, and reader display/bookmarks/search
  highlights (`Session.readerBodyRev`/`readerFontRev`). Refreshing a domain
  preserves focused `TextInput`s and leaves surrounding pages mounted; writer
  chat multi-select uses `ui.Set[string]`.
- **Single-source signals & O(1) selection**: Pure UI selection, tab, draft,
  and search states live directly in persistent `ui.Signal[T]` instances
  (owned by value in embedded state, or by pointer when shared; zero mirror
  fields), bound via `ui.NewSelector` and localized `ui.Dynamic` detail panes so
  switching tabs or rows never rebuilds the page shell or list.
- **Native controls**: Sliders use `kit.SliderSignal` (`notchSliderSignal`)
  with reactive numeric readouts, search boxes use `kit.SearchField`, switches
  use `ui.SwitchBase` / `kit.SwitchSignal`, and thinking disclosures use
  `kit.Collapsible` (wrapping `ui.CollapsibleBase` with `style.GroupHover`).
  Shared component files `internal/kit/{status,spinner,collapsible,hold_confirm,split,tabs}.go`
  provide `StatusBadge`/`StatusPill`/`ProgressReadout`, `Spinner`,
  `Collapsible`, `HoldToConfirm`, `SplitPane`, and
  `SegmentedTabs`/`UnderlineTabs`.
- **Streaming & reply toggles**: When windowed, LLM streaming deltas
  (`EventDelta` / `EventReasoning`) coalesce per frame (~31 ms, immediate when
  headless) through a single `consumeGenerationStream` path, route to separate
  `Session.streamRev` (content) and `Session.reasoningStreamRev` (thinking)
  signals, and update live token counts in O(1) incrementally. Individual reply
  and thinking disclosures use per-row local `ui.Signal[bool]` toggles without
  full-page invalidation.
- **Writer split geometry**: `writer_split.go` uses MyGo `ui.Split` with a
  persistent desired-width signal, so a drag lays out the panes on every
  pointer sample. The manuscript editor is a `ui/richtext` virtual paragraph
  list, so only the paragraphs in view reflow while dragging. Each pane
  publishes its actual laid-out width to the paper/measure bindings, and
  neither side recomputes shell geometry or rewraps the whole book.
- **Manuscript & source text model**: `internal/app/text_document.go` wraps a
  `ui/richtext` `Document` with its saved snapshot, cached text stats, selection
  and scroll state; `Session.Body` and `Session.Source` share it. Editing uses
  rune offsets internally while storage, anchors, receipts and chapter lists
  convert UTF-16 at the boundary. `models.NormalizeBody` owns the manuscript
  convention—one LF between non-empty paragraphs—and maps legacy UTF-16
  offsets during migration. `internal/plaintext` turns any richtext document
  into a plain-text editor: formatting shortcuts and commands are swallowed,
  and clipboard and context-menu operations transfer plain text only; body
  editors also collapse pasted blank lines and reject Enter input that would
  create an empty paragraph. The `richtext.Theme` is cached per window theme
  for both editors.

Background goroutines (LLM streaming, world refresh, long-term rules, character
ingest, corpus extract, rewrite, autosave, archive I/O, cover decode, reader
indexing/search, translation) marshal UI updates through `App.Update`
(`Window.Update`) and `writeSignal`.

- **Sessions & Save Pipeline** (`session.go`, `session_save.go`): `Session`
  owns one open book (`Body` and `Source` `textDocument` values, `Payload`,
  chat list, active stream, reader/translation state). `Session.Sync` tracks
  document versions (`scheduledBodyVersion` / `scheduledSourceVersion`) so 2 s
  debounced autosave only schedules when edits advance. `takeSnapshot(clone)`
  captures O(1) immutable `richtext.Text` snapshots (skipping full payload
  deep-cloning on synchronous `SaveNow`); string flattening, `ScanChapters`,
  and `TouchProject` run inside `writeSave` off the UI thread. `saveSeq`
  (`atomic.Uint64`) is checked inside `writeMu` so an older `SaveAsync` cannot
  overwrite a newer `SaveNow`. `commitBodySave` checks the document version
  before `MarkSaved()`, and saves use structured error fields rather than string
  matching. `applySave` takes `sessionSaveHost` and the translation save methods
  take `sessionTranslationSaveHost`; `*App` implements both.
- **Background Tasks** (`background_task.go`): `bgTask` owns cancellation and
  monotonic run IDs across world refresh, long-term rules, character ingest,
  corpus extract, rewrite, and PC Core distillation so stale callbacks are
  dropped on stop or book switch.
- **Window Memory Release** (`memory_trim.go`): `SetWindow` binds MyGo's
  `OnMinimize`, `OnHide`, `OnBlur` (15 s idle delay, cancelled on
  `OnFocus`/`OnRestore`/`OnShow`) hooks to drop reloadable UI caches (cover
  LRU, reader page/paragraph caches, view/world/chapter filter caches,
  `tokenCache`, closed dialog/rules caches), call `debug.FreeOSMemory()` off
  the UI thread, and trim the Windows process working set
  (`SetProcessWorkingSetSizeEx`).
- **Chrome, Motion & Menus**: `internal/kit/titlebar.go` renders the shared
  40 DIP app-drawn title bar for both `main.go` and `cmd/installer` with
  `HideWindowButtons`. Router swaps entries with `TransitionNone`; pushed/popped
  pages slide 40 DIP over `springPage` (350 ms), while top-level section
  switches replace in place. `kit.PopoverBase` takes a persistent
  `ui.Signal[bool]` directly. `kit.MoreMenuButton` (`internal/kit/menu.go`)
  keeps per-key `ui.MenuBase` signals in a `moreMenuHub` and reconciles them
  with the shared `overflowMenuKey` via `ui.Watch`, so opening or closing any
  popover or overflow menu never rebuilds main content. Writer
  popover triggers carry stable `c.Key(...)` identities and avoid shrinking
  outer hit boxes on press.

## Persistence

Data lives under `<root>` (`%AppData%\Frthink` on Windows):

```text
<root>/settings.json                          settings and provider records (keys in the OS keyring)
<root>/shared-sources.json                    shared reference index (AES-256-GCM)
<root>/shared-sources/<hash>.bin              shared reference text per document (AES-256-GCM)
<root>/deletion_tombstones.json               project deletion tombstones
<root>/task-diagnostics.json                  diagnostic event ring buffer (async coalesced)
<root>/window-state.json                      remembered window position
<root>/projects/<id>/project.json             project metadata
<root>/projects/<id>/cover.b64                cover image payload (AES-256-GCM)
<root>/projects/<id>/payload.json             payload and source documents (AES-256-GCM)
<root>/projects/<id>/body.meta.json           manuscript metadata & page hashes (AES-256-GCM)
<root>/projects/<id>/body.pages/*.bin         paged manuscript content (AES-256-GCM)
<root>/projects/<id>/body-locks.json          PC Core body sync locks (AES-256-GCM)
<root>/projects/<id>/draft-journal.json       incremental draft journal (AES-256-GCM)
<root>/projects/<id>/source.txt               translation source text (AES-256-GCM)
<root>/projects/<id>/translations.json        translation segments (AES-256-GCM)
```

All durable writes route through `store.WriteFileAtomic` (temp file, `fsync`,
atomic rename). `LoadPayload` and `LoadBodyMeta` distinguish missing files from
wrong keys or corruption (`ErrCorrupted`) and never replace unreadable data
with empty state. Encryption uses a `sync.Pool` pre-headed buffer (`withSealed`)
and `Cipher.OpenInPlace` to avoid redundant full-buffer copies. `LoadPayload`
and `readSharedSourcesFile` both go through `readEncryptedFile`; legacy plaintext
is accepted only there. `LoadPayload` rejects negative or future `schemaVersion`
(`CurrentProjectSchemaVersion = 1`).

The 32-byte payload key lives in the OS keyring and mirrors to
`<root>/.payload-key` (mode `0600`) for recovery across keyring outages.
`main.go` installs `store.Store.Cipher` before `app.New` and before PC Core
starts. `diagnostics.Recorder` keeps a 500-event ring buffer with zero-alloc
`Count()`, coalesces compact JSON writes asynchronously with monotonic
sequencing, and flushes cleanly via `Flush()`/`Close()`.

## Credential profiles

`AppSettings.Credentials` holds named `ApiCredentialProfile` records, and each
provider points at one through `CredentialID`. Secrets live only in the OS
keyring (`mygo.Secrets`), negative-cached in memory per session (`App.APIKey`)
so missing entries do not repeat OS keychain lookups per frame.
`ensureCredentialProfiles` repairs missing/duplicate IDs and migrates legacy
keys; backups strip all credential fields.

## Prompt assembly and token budget

`prompts.From` assembles context in a fixed 13-block prefix (`WritingBlocks`)
followed by trimmed chat history (the 14th segment in UI copy):

```text
project supplement, global preset, skills, global review rules,
universe entries, imitation template, plot outline, corpus,
local source documents, worldbook entries, character cards,
conversation summary, authoritative body
```

`session_prompt.go` builds the writing prefix once (including
`AgentSystemPrompt` when Agent mode is on), trims history once against
`llm.MakeBudget` (counting content and `ReasoningContent`, keeping the latest
user turn and populating `OmittedHistoryMessages`), and runs off the UI thread
when windowed. Each request records an exact `RequestSnapshot` for prompt
review. Shared sources are linked by ID (`SharedSourceIDs`) and loaded on
demand.

## LLM protocols

All clients implement `llm.Client` (`Stream`, `Complete`, `CompleteToolCall`,
`ListModels`, `TestConnection`), apply `nonStreamingTimeout` on non-streaming
paths, and use a shared cancellable SSE loop (`sendEvent`/`scanSSE`):

- **OpenAI Chat Completions**: `/chat/completions`, SSE `choices[].delta`,
  `strings.Builder` tool-argument accumulation, optional
  `stream_options.include_usage`, multi-vendor reasoning dialects, 4xx feature
  fallback, and automatic thinking-off retry in `CompleteToolCall` when a
  reasoning model emits only `reasoning_content` without `tool_calls`.
- **OpenAI Responses**: `/v1/responses`, SSE `response.output_text.delta`,
  `response.reasoning_summary_text.delta`, function tool calls, and 4xx
  parameter fallback.
- **Anthropic Messages**: `/v1/messages` (version `2026-10-21`), adaptive
  thinking with `display: summarized` and `output_config.effort`, SSE
  `content_block_delta`/`thinking_delta`/`partial_json`, prompt cache
  breakpoints, and 400 thinking-shape fallback.
- **Gemini**: `{base}/v1beta/models/{model}:streamGenerateContent?alt=sse`,
  `x-goog-api-key`, `parts[].text`/`parts[].thought`, and TTL-bounded explicit
  cache registry.

Loopback URLs require no API key. `ResolveUsage` prefers provider-reported
usage (including KV cache hit/miss counters) and falls back to the local
estimator.

## Archive format

Single-book backups (`Frthink-<title>-YYYYMMDD-HHmm.json`) and full backups
stream Android `v0.8.236`-compatible `gzip+base64` JSON (`writing-workspace-backup`
/ `frthink-full-backup`, `version = 1`) via `ExportProjectJSON` and
`WriteFullJSON`. Full backups add `settings`, `activeProjectId`,
`corpusLibrary`, `projectDeletionTombstones`, and `sharedSources`.

On import (`ReadFile`, `Parse`, `PlanFullImport`, `FullBackupPlan.EachProject`,
`EachSharedSource`), compressed `gzip+base64` JSON backups (`*-backup` formats
including `chapleap-full-backup`) are detected key-order-independently and
unwrapped via streaming `base64.NewDecoder` → `gzip.NewReader` → temporary
file, while uncompressed JSON backups remain readable. Imports merge deletion
tombstones and timestamps transactionally, page large imported manuscripts via
`store.ShouldPageBody` (`store.InlineBodyPageLimit`), and roll back touched
files (`body.pages/`, `shared-sources/*.bin`, settings) via streaming `io.Copy`
and `WriteFileAtomic` on failure.

Export writes Android `authoritativeBody` / `projectAssistantPrompt` only;
import still accepts legacy `manuscript` / `assistantSupplement` as fallback.
Snapshot `schemaVersion` is validated against `SnapshotSchemaVersion` (20).

## Shelf, branches, corpus, and shared universe

- `visibleProjects` / `cachedVisibleProjects` filter `Project.TrashedAt`;
  `purgeExpiredTrash` removes expired books and writes tombstones. Trash uses
  MyGo's virtualized `ui.GridView`.
- `CreateBranch` flushes the active session (`SaveNow`) and clones world book,
  chat history, translation source, and re-keyed segments under `BranchRootID`
  with an empty manuscript.
- `UniverseEntries` and `CorpusLibraries` live in `AppSettings`. Corpus entries
  render in a virtualized master-detail `ui.List` from `corpusview/{page,list,editor}.go`;
  shared universe rendering lives in `universeview/{page,list,detail}.go`, and
  the shelf/card layout lives in `libraryview/{page,card}.go`. Each view
  subpackage keeps `page.go` for the page shell and Props contract, and one
  cohesive file per list, detail, card, or editor concern.
- Shared references keep metadata in `shared-sources.json` and per-document
  encrypted text in `shared-sources/*.bin` (legacy inline libraries migrate on
  first read).
- Project covers externalize to `cover.b64` and decode asynchronously on demand
  with negative caching (`coverLoading`/`coverReady`/`coverFailed`) into a
  bounded 24-entry / 24 MiB LRU pruned incrementally on refresh.

## Character ingest

The reply menu calls `create_character_card` through `CompleteToolCall` via
`characterIngestRequest` (thinking disabled, `max(provider.MaxTokens, 4096)`,
`FailOnLength: true`). `characterCardFromToolCall` decodes snake_case arguments
into a `CharacterCard`, `mergeCharacterCard` updates matching characters in
place, unknown fields become custom entries, and `a.ingestTask` (`bgTask`)
guards cancellation.

## Writer chat text helpers

`writer_chat_text.go` isolates the writer chat's pure helpers from rendering and
interaction code in `writer_chat.go` / `writer_chat_reply.go`: cached
per-message token estimates (`estimateMessageTokens`, `bufferedMessageTokens`)
for live stats, chapter-title splitting, user-bubble and prose paragraph
splitting, plain-prose detection, and pane-fill checks.

## World refresh, long-term rules, and PC Core

- **World refresh** (`world_refresh.go`): chunks the manuscript via
  `llm.MakeBudget` and `SummaryModel`, tracks incremental progress via
  `AnalysisSourceHash` / `RefreshedUpTo`, merges via normalized lookup maps,
  and gates writes with `requestAgentApproval(agentApprovalWorld, ...)`.
- **Long-term rules** (`long_term_rules.go`): manual and threshold-triggered
  `maybeAutoSummarize` record evaluated turn keys (including `NO_ADDITIONS`) so
  covered turns are never resent.
- **PC Core** (`internal/core/pccore`, `pccore_runtime.go`,
  `pccore_distill.go`): optional HTTP server (`lan`/`tailscale`, ≥32-char
  token, 60 s `IdleTimeout`) using Go 1.22+ `http.ServeMux` method/path routing
  and generic `boundedCache[V]` for source/patch memory budgets, exposing
  `/v1/health`, `/v1/launcher/health`, `/v1/events*`, `/v1/distillation/*`,
  `/v1/body-sync/*`, and `/v1/tombstones`. The UI thread publishes
  open-project and provider snapshots via `atomic.Pointer[coreRuntimeState]`
  and runs start/stop off the UI thread, eliminating UI ↔ HTTP deadlocks.
  `Server.Stop` sets `stopping`, runs `Shutdown` (with `Close` fallback), then
  cancels jobs and waits.

## Manuscript paging, reader, and translation

- **Manuscript paging** (`internal/core/store/body.go`): splits manuscripts
  into encrypted pages of ≤32,000 UTF-16 units under `body.pages/`, with
  `body.meta.json` storing counts, chapter headings, page offsets, and
  `PageHashes` so unchanged pages skip disk rewrites. `ParagraphFormat`
  records the single-newline body format; paged books written before it was
  present are rewritten once on open with all stored UTF-16 offsets remapped.
  Books exceeding `store.InlineBodyPageLimit` pages auto-page
  (`store.BodyInline` / `ShouldPageBody`) on save/import and open only the
  trailing 2-page window (`Session.BodyWindow`); expanding earlier pages loads
  off the UI thread without triggering a save.
- **Manuscript find/replace** (`manuscript_find.go`,
  `manuscript_find_engine.go`): `Session.find` owns find-bar UI state and match
  stepping (no global registry), while `manuscript_find_engine.go` holds the
  pure match/replace helpers (`findTextMatches`, `findFoldedMatches`,
  `matchCursor`, `replacementEdits`, `replaceAllText`).
- **Reader** (`reader.go`, `readerview/{page,body,popovers,typography}.go`,
  `session_reader.go`, `session_reader_prefix.go`, `body_page_cache.go`):
  virtualized `ui.List` over UTF-16-indexed paragraphs for both original and
  translated text. Paged books build prefix indexes asynchronously off the UI
  thread via `scanReaderPrefix`/`lineSpanScanner` (`session_reader_prefix.go`)
  and debounced search matches, sharing `bodyPageCache` (6-page UI LRU /
  4-page search LRU) for cross-page paragraph resolution.
- **Translation** (`models/translation.go`, `session_translation.go`,
  `translation.go`): splits text on blank lines and punctuation (40–600 runes),
  decodes UTF-8/UTF-16/GB18030, indexes segments by `SourceHash` in O(1), and
  coalesces `SaveTranslations` asynchronously under `writeMu`.

## Testing strategy

- `internal/core/*` tests are pure Go with `httptest` SSE/HTTP servers and
  isolated AES temp stores.
- `internal/app` tests build real MyGo view trees through `ui.NewTester` to
  verify layout, contrast, focus, popovers, virtualization, retained-UI
  invalidation (`retained_invalidation_test.go`), reactive remake isolation
  (`reactive_hygiene_test.go`), and user flows headlessly.
- `task quick` runs `gofumpt`, `go vet`, `mygo vet`, `go build`,
  `golangci-lint` (zero findings), and `go test ./...`; `task check` adds
  Linux/amd64 and darwin/arm64 cross builds.
