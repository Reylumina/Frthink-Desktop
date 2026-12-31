# Architecture

Frthink Desktop is a native Go (`1.27.3`) and MyGo (`v1.0.0-beta.15`) desktop
writing studio. It targets parity with the Android **`v0.8.405`** client
(`com.frthink.app`), preserves compatible JSON wire formats and archive
envelopes, and keeps prompt text verbatim from the Android prompt library.

## Four-Layer Architecture

Dependencies point strictly inward and are enforced by both `.golangci.yml`
(`depguard`) and `scripts/frthink/arch.py` (`task arch` / `scripts/frthink/arch_budget.json`):

```mermaid
flowchart TB
  main["main.go: window, menu, keyring, PC Core startup"] --> app["Layer 3 · internal/app: thin App shell + named domain controllers"]
  app --> subviews["Layer 4 · internal/app/*view (17 pure Props subpackages) + internal/kit + internal/design"]
  app --> engine["Layer 2 · internal/engine/{runtime,workspace}: zero-UI orchestration & storage transactions"]
  engine --> core["Layer 1 · internal/core/* (14 zero-UI domain packages)"]
  app --> support["internal/updater, filedialog, install, installer, plaintext, textutil, version"]
```

### Enforced boundaries (`depguard` + `arch.py`)

| Rule | Scope | Denied imports |
| --- | --- | --- |
| `core-no-ui` | `internal/core/**`, `internal/engine/**` | `github.com/egoist/mygo`, `internal/app`, `internal/kit`, `internal/design`, `internal/filedialog` |
| `app-no-direct-core-io` | `internal/app/*.go` | `internal/core/{llm,pccore,archive,backup,store}` (must go through `internal/engine/{runtime,workspace}`) |
| `subviews-pure` | `internal/app/*/**` | `internal/app`, `internal/core/{llm,store,pccore,archive,backup}` |
| `kit-design-pure` | `internal/kit/**`, `internal/design/**` | `internal/app`, `internal/core/{llm,store,pccore,archive,backup,prompts}` |

### Layer breakdown

- **Layer 1 — `internal/core/*` (14 zero-UI domain packages)**
  - `models`: wire-stable structs aligned with Android `v0.8.405`, 7-role model routing (`model_roles.go`), `WritingPlan`, `StyleLibrary`, `TranslationGlossary`, `ForbiddenWords`, `ReaderBookmark`, `ProjectChatRef`, `Distillation`, GB18030 text decoding, and `BodyText`/`Chapters` normalization.
  - `store`: AES-256-GCM encrypted persistence (`WriteFileAtomic`), paged manuscript storage (`body.meta.json` + `body.pages/*.bin`), sharded chat storage (`chat_shards.go`), encrypted raw roleplay archive (`roleplay_raw.go`), shared sources, covers, draft journal, deletion tombstones, and body sync locks.
  - `llm`: multi-protocol clients (OpenAI Chat Completions, OpenAI Responses, Anthropic Messages, Gemini), DeepSeek `thinking`/`stream_options` exclusion, `create_character_card` thinking-disabled 400 retry, cancellable SSE loop, `fault.go` classification, and 5-tier `stream_recovery.go` backoff recovery.
  - `prompts`: verbatim Android `v0.8.405` prompt library, 14-slot 405 block compiler (`compiler.go`), always-on `task:writing-pov` (`pov.go`), `task:continuation-anchor`, user-tail `WritingPlan` injection (`writing_plan.go`), system-tail longest-first glossary, and agent prompts.
  - `archive`: streaming JSON backup export/import (`gzip+base64`, `formatVersion = 1`) preserving 405 writing plans, glossary, evidence facts, and `roleplayArchive`, plus declarative settings merging.
  - `backup`: full-store export/import orchestration with 7-role preservation and transactional rollback.
  - `pccore`: HTTP server, client, and patch engine supporting LAN/Tailscale pairing and full Android `v0.8.405` endpoints.
  - `workflow`: pure domain workflows (`world_refresh` with P32–P34 dedupe, `material_extract`, `long_term_rules`, `character_ingest`, `corpus_extract`, `rewrite`, `translation`, `style_learning`, `import_convert`, `writing_plan`, `distill`).
  - `taskrun`: unified background task registry with single-map lifecycle + cancel callbacks (`Summary()`, `SetCancel`, `RequestCancel`, `ClearFinished`) and slot cancellation (`slot.go`).
  - `diagnostics`: bounded 500-event async coalesced ring buffer.
  - `revision`: Bubble Self-Revision prompt assembly, split/pack, read-only context injection, and cross-batch hard validation (`validate.go`).
  - `enhance`: Enhanced Writing 5-stage pipeline, creative NPC reasoning (`npc.go`), forbidden-word scan, and output validation.
  - `distill`: Evidence-First Distillation v2 (`evidence.go`, `quick.go`, `heavy.go`) with reread feedback and knower grounding.
  - `roleplay`: Roleplay / World Simulation zero-UI engine (`models.go`, `codec.go` v1/v2 archive compatibility, `actions.go` 18-action protocol, `prompts.go` director/NPC POV isolation, `settlement.go`, `engine.go`, `simulation.go` schedules/story arcs/topics/time-locks/background interactions/worldbook trigger filtering).

- **Layer 2 — `internal/engine/{runtime,workspace}` (zero-UI orchestration)**
  - `runtime`: headless chat/generation engine (`chat_engine.go`, `pipeline.go`), stream recovery, role routing (`provider.go`), prompt assembly and `RequestSnapshot` recording, PC Core server bridge (`pccore.go`) and remote PC Core client wrapper (`pccore_client.go`), roleplay runtime (`roleplay.go`), and checkpointed runners for `distill`, `enhance`, `revision`, `style_library`, and `writing_plan`.
  - `workspace`: book open/save transactions (`book_tx.go`), settings persistence, archive/backup integration, encrypted roleplay archive load/save (`roleplay.go`), machine-local remote PC Core client config (`pccore_client.go`), paged body window and LRU cache (`body_window.go`, `body_page_cache.go`), continuation anchors, cover loading, shared sources, generic `coalescedWriter[T]`, and crash dump read/clear support (`crash.go`).

- **Layer 3 — `internal/app` (thin `App` shell + named domain controllers)**
  - `App` holds shell wiring (`ws *workspace.Service`, `window`, `router`, `session`, `*settingsService`, `*settingsSaver`, `themes themeCacheState`, and core shell signals `rev`, `sidebarRev`, `tasksRev`, `tasksOpen`, `overflowMenuKey`) plus domain controllers (`shelf`, `writer`, `world`, `roleplay`, `universe`, `skills`, `corpus`, `promptReview`, `pcCore`, `providerCtrl`, `settingsCtrl`, `confirm`).
  - Domain controllers and reactive signals own UI state without flat embedded state structs on `App`.
  - Direct `app -> core/llm`, `app -> core/store`, `app -> core/pccore`, `app -> core/archive`, and `app -> core/backup` imports are forbidden and enforced at `0`.

- **Layer 4 — 17 pure Props-driven view subpackages + shared UI layers**
  - `internal/app/{bookinfoview,branchesview,corpusview,libraryview,paletteview,promptsview,readerview,roleplayview,settingsview,sidebarview,skillsview,stylelibview,translationview,universeview,usagechart,worldview,writerview}` — every subpackage has headless `ui.NewTester` tests and zero dependency on `package app`.
  - `internal/design`: 6 light/dark theme families, typography tokens, and procedural covers.
  - `internal/kit`: reusable native MyGo controls, title bar, workbench top bar, menus, dialogs, tabs, split panes, status badges, and motion tokens.

## Architecture Ratchet Budget

`scripts/frthink/arch_budget.json` locks down coupling ceilings so refactors stay monotonic (`task arch` verifies, `task arch-tighten` lowers ceilings after improvements):

| Metric | Current | Budget |
| --- | ---: | ---: |
| `app_files` | 105 | 105 |
| `app_methods` | 141 | 141 |
| `session_methods` | 87 | 87 |
| `app_invalidates` | 7 | 7 |
| `app_llm_calls` | 0 | 0 |
| `app_store_calls` | 0 | 0 |
| `max_file_lines` | 699 | 700 |

## Reactive UI, Threading, and Lifecycle

`App.View` runs on the UI thread using MyGo `v1.0.0-beta.15` retained UI:

- **Fine-grained reactivity**: Lists use `ui.Store` + `ui.ForStore` + `ui.Reconcile` (e.g., providers, projects, global presets, AI flavor rules); key-scoped regions use `ui.DynamicOn`; selection state uses `ui.NewSelector`; derived and two-way state uses writable `ui.NewMemo`; modal overlays use `ui.DialogFor` / `ui.AlertDialog`; effects and lifecycles use `ui.Watch` / `ui.Untrack` / `ui.OnCleanup`.
- **Current reactive counts** (`task arch`): `ui.NewStore=9`, `ui.ForStore=4`, `ui.NewMemo=15`, `ui.NewSelector=3`, `ui.DialogFor=2`, `ui.Watch=3`.
- **Streaming & recovery**: LLM streaming deltas coalesce per frame on windowed runs and update content/reasoning signals incrementally. Stream interruptions trigger backoff recovery through `internal/core/llm/stream_recovery.go` and `internal/engine/runtime`, surfacing fault diagnostics without tearing down the active view.
- **Sessions & save transactions**: `Session` manages the active book's documents (`Body`, `Source`), draft versions, and stream state, delegating durable book open/save transactions to `internal/engine/workspace` (`book_tx.go`). `coalescedWriter[T]` serializes async disk writes with monotonic sequence checks.
- **Background task center & crash dumps**: `internal/core/taskrun` tracks active background jobs (world refresh, long-term rules, character ingest, corpus extract, rewrite, distillation, enhanced writing, translation, style learning) and drives the sidebar task popover (`tasksRev`/`tasksOpen`). `internal/engine/workspace/crash.go` writes crash diagnostics for unexpected failures.
- **Window memory release**: Window minimize/hide/idle-blur hooks release reloadable caches (covers, reader pages, view filters, token caches), call `debug.FreeOSMemory()` off the UI thread, and trim the Windows working set.
- **Background thread marshaling**: All background goroutines marshal UI updates onto the UI thread via `App.Update` (`Window.Update`) and `writeSignal`.

## Persistence & Security

Data lives under `<root>` (`%AppData%\Frthink` on Windows):

```text
<root>/settings.json                          settings, 7-role model mapping, presets, rules, forbidden words, providers
<root>/pccore-client.json                     machine-local remote PC Core client pairing config
<root>/shared-sources.json                    shared reference index (AES-256-GCM)
<root>/shared-sources/<hash>.bin              shared reference document text (AES-256-GCM)
<root>/deletion_tombstones.json               project deletion tombstones
<root>/task-diagnostics.json                  diagnostic event ring buffer (async coalesced)
<root>/last_crash.txt                         latest panic/crash report (readable & clearable in Settings)
<root>/window-state.json                      remembered window position
<root>/projects/<id>/project.json             project metadata & chat shard refs
<root>/projects/<id>/cover.b64                cover image payload (AES-256-GCM)
<root>/projects/<id>/payload.json             payload and source documents (AES-256-GCM)
<root>/projects/<id>/roleplay-archive.raw.json roleplay sessions, world & branches (AES-256-GCM)
<root>/projects/<id>/body.meta.json           manuscript metadata & page hashes (AES-256-GCM)
<root>/projects/<id>/body.pages/*.bin         paged manuscript content (AES-256-GCM)
<root>/projects/<id>/body-locks.json          PC Core body sync locks (AES-256-GCM)
<root>/projects/<id>/draft-journal.json       incremental draft journal (AES-256-GCM)
<root>/projects/<id>/source.txt               translation source text (AES-256-GCM)
<root>/projects/<id>/translations.json        translation segments (AES-256-GCM)
```

All durable writes route through `store.WriteFileAtomic` (temp file, `fsync`,
atomic rename). `LoadPayload` and `LoadBodyMeta` distinguish missing files from
wrong keys or corruption (`ErrCorrupted`) and never overwrite unreadable data.
Chat history supports encrypted sharding (`ProjectChatRef`, `store/chat_shards.go`)
with incremental tail writes and archive hydration.

API keys live exclusively in the OS keyring (`mygo.Secrets`), referenced via
`CredentialID` on provider records, and are stripped from all backups. The
32-byte payload key lives in the OS keyring with a `0600` recovery mirror at
`<root>/.payload-key`.

## Prompt Compiler & Token Budget

`internal/core/prompts` implements the Android `v0.8.405` prompt compiler:
- Assembles prompt blocks in the 14-slot 405 order by category, `PromptBlockPreference`, scope, and budget, omitting removed legacy P01/P02 blocks from main writing turns.
- Always emits `task:writing-pov` (`pov.go`) and emits `task:continuation-anchor` (P14) when an anchor is active.
- Supports structured global presets (eager `official-compliance-default`), project skills, selected style skills, the 9th category **AI Flavor Rules** (`preference:style`), and `ForbiddenWords`.
- Appends active `WritingPlan` hard constraints to the current turn's `user` message (`writing_plan.go`) and appends up to 16 longest-first translation glossary hits to the `system` message tail.
- Records an exact `RequestSnapshot` per request for Prompt Review.

## LLM Protocols

All clients implement `llm.Client` (`Stream`, `Complete`, `CompleteToolCall`,
`ListModels`, `TestConnection`) with a shared cancellable SSE loop and
non-streaming timeout:
- **OpenAI Chat Completions** (`/chat/completions`): reasoning dialects, optional `stream_options.include_usage`, 4xx compatibility fallback, and thinking-off retry for `CompleteToolCall`.
- **OpenAI Responses** (`/v1/responses`): reasoning summaries, function tool calls, 4xx parameter fallback.
- **Anthropic Messages** (`/v1/messages`): adaptive thinking, prompt cache breakpoints, thinking-shape fallback.
- **Gemini** (`streamGenerateContent?alt=sse`): `parts[].text`/`parts[].thought`, TTL-bounded explicit cache registry.

`ResolveUsage` prefers provider-reported usage (including KV cache hit/miss counters) and falls back to local estimation.

## PC Core HTTP API & Remote Client

`internal/core/pccore` exposes an optional LAN/Tailscale HTTP server (≥32-char device token) with `v0.8.405` endpoints wired through `engine/runtime/pccore.go`, plus a remote client wrapper (`engine/runtime/pccore_client.go`, `engine/workspace/pccore_client.go`) for pairing desktop to another PC Core host:
- **Health & Events**: `GET /v1/health`, `GET /v1/launcher/health`, `GET /v1/events`, `GET /v1/events/replay`.
- **Body Sync & Tombstones**: `GET/POST /v1/body-sync/locks`, `GET /v1/body-sync/session`, `POST /v1/body-sync/operations`, `GET/POST /v1/tombstones`.
- **Distillation**: `GET /v1/distillation/capabilities`, `GET/POST /v1/distillation/sources`, `GET/DELETE /v1/distillation/sources/{id}`, `GET/POST /v1/distillation/jobs`, `GET/DELETE /v1/distillation/jobs/{id}`, `GET /v1/distillation/jobs/{id}/metrics`, `GET /v1/distillation/jobs/{id}/patch`, `POST /v1/distillation/jobs/{id}/pause`, `POST /v1/distillation/jobs/{id}/resume`, `POST /v1/distillation/jobs/{id}/cancel`, `POST /v1/distillation/conflicts/{id}/resolve`.
- **Enhanced Writing**: `POST /v1/writing/enhanced/jobs`, `GET /v1/writing/enhanced/jobs/{id}`, `POST /v1/writing/enhanced/jobs/{id}/cancel`.
- **Managed Translations**: `GET/POST /v1/translations/tasks`, `GET /v1/translations/tasks/{id}`, `POST /v1/translations/tasks/{id}/pause`, `POST /v1/translations/tasks/{id}/resume`.
- **Local LLM Proxy**: `GET /v1/local-llm/v1/models`, `POST /v1/local-llm/v1/chat/completions`, `GET /v1/local-llm/completions/{id}`.

## Archive Format

Single-book and full backups stream Android `v0.8.405`-compatible
`gzip+base64` JSON (`formatVersion = 1`) via `internal/core/archive` and
`internal/core/backup`. Imports detect compressed envelopes key-order
independently, accept legacy uncompressed JSON as fallback, hydrate sharded chat
history, page large manuscripts via `store.ShouldPageBody`, validate schema
versions (`CurrentProjectSchemaVersion = 1`, `SnapshotSchemaVersion = 20`), and
roll back touched files on failure.

## Testing Strategy

- `internal/core/*` and `internal/engine/*` tests are pure Go with `httptest` servers, isolated temp stores, and `testing/synctest` for deterministic timers/backoff.
- All 17 `internal/app/*view` subpackages include headless `ui.NewTester` tests covering rendering, interactions, and props contracts.
- `internal/app` runs reactive hygiene tests (`Untracked()`, `StaticEffects()`, remake isolation) and end-to-end headless flow tests.
- `task arch` validates layer boundaries and ratchet metrics in ~0.1 s; `task fast` covers changed packages; `task quick` runs the full repository gate (`arch`, `gofumpt`, `go vet`, `mygo vet`, `go build`, `golangci-lint`, `go test -count=1`).
