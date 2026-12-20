# Architecture

Frthink Desktop is a native Go and MyGo desktop writing studio. It reads and
writes the same JSON shapes as the Android `v0.8.236` client (`com.frthink.app`)
and keeps prompt text byte identical to the prompt library it was ported from.

## Layers

```mermaid
flowchart TB
  main["main.go: window, menu, keyring, deferred PC Core start"] --> app["internal/app"]
  app --> design["internal/design"]
  app --> kit["internal/kit"]
  app --> filedialog["internal/filedialog"]
  app --> install["internal/install and internal/installer"]
  app --> core["internal/core"]
  core --> models["models"]
  core --> prompts["prompts"]
  core --> llm["llm"]
  core --> store["store"]
  core --> archive["archive"]
  core --> pccore["pccore"]
  core --> diagnostics["diagnostics"]
```

Dependencies point inward. `internal/core/*` never imports `internal/app` or
MyGo. `internal/app` is the only layer that touches MyGo widgets, dialogs,
menus, and the OS credential store.

## UI state, threading, and motion

`App.View` runs on the UI thread. Widgets bind directly to plain Go structs
owned by `App` and `Session`. Background goroutines (LLM streaming, world
refresh, character ingest, autosave, archive I/O, translation) marshal UI
updates through `App.Update` (`Window.Update`).

- `Session` owns one open book: `Editor` (`*editor.Buffer`), `Payload`, chat
  list, and the active stream. `streamRun` is a generation guard that prevents
  stale callbacks after `Stop` and resend.
- `Session.Sync` runs each frame and schedules a 2 second debounced autosave on
  edits. `Session.applySave` checks `Editor.Version()` and
  `SourceEditor.Version()` before `MarkSaved()`, so keystrokes typed during an
  async write stay dirty.
- Window chrome: `internal/kit/titlebar.go` renders the shared 40 DIP
  app-drawn title bar for both `main.go` and `cmd/installer`. Both windows hide
  the native buttons through MyGo's `HideWindowButtons`; the shared bar draws
  the product mark, title and custom minimize, maximize/restore and close
  controls (`36×28` DIP, `4` DIP gap) outside the Tab order.
- Page transitions: the router swaps entries at once (`TransitionNone`). A
  pushed page slides in from the right and a popped page from the left over
  40 DIP with the critically damped `springPage` (350 ms, no bounce); a
  top-level section switch, as a tab bar, replaces the page in place. The
  Router's own Back/Forward keys are heard on its page element first, and a
  change it makes while building re-keys the page under its new path so the
  slide starts in the same frame. Controls, disclosures and the anchor
  capsule share the spring tokens in `internal/kit/motion.go`, aliased in
  `internal/app/tokens.go`. Dialogs fade in through `kit.Dialog`, which puts
  the entrance on the overlay backdrop: MyGo builds a new overlay subtree in
  one frame, so a transition inside the panel never runs.
- Menus drawn in the window use `ui.MenuBase` with the app's own open flag.
  MyGo closes a menu inside `Popup` for Escape, Tab, an outside press and a
  chosen item, writing the closed state into the flag it was given. Copy that
  flag back into app state only after `Popup` returns. The reply menu in
  `writer_chat_reply.go` follows this rule; syncing before the call reopens the
  menu on the next frame until the trigger is pressed again.

## Persistence

Data lives under `<root>` (`%AppData%\Frthink` on Windows):

```text
<root>/settings.json                          settings and provider records (keys in the OS keyring)
<root>/shared-sources.json                    shared reference index (AES-256-GCM)
<root>/shared-sources/<hash>.bin              shared reference text per document (AES-256-GCM)
<root>/deletion_tombstones.json               project deletion tombstones
<root>/task-diagnostics.json                  diagnostic event ring buffer
<root>/window-state.json                      remembered window position
<root>/projects/<id>/project.json             project metadata
<root>/projects/<id>/cover.b64                cover image payload (AES-256-GCM)
<root>/projects/<id>/payload.json             payload and source documents (AES-256-GCM)
<root>/projects/<id>/body.meta.json           manuscript metadata (AES-256-GCM)
<root>/projects/<id>/body.pages/*.bin         paged manuscript content (AES-256-GCM)
<root>/projects/<id>/body-locks.json          PC Core body sync locks (AES-256-GCM)
<root>/projects/<id>/draft-journal.json       incremental draft journal (AES-256-GCM)
<root>/projects/<id>/source.txt               translation source text (AES-256-GCM)
<root>/projects/<id>/translations.json        translation segments (AES-256-GCM)
```

Writes go through a temporary file, `fsync`, and atomic rename. `LoadPayload`
and `LoadBodyMeta` distinguish "missing" from "unreadable": a wrong key or a
damaged file returns `ErrCorrupted` and is never replaced with empty state.
Large reads and writes use `Cipher.OpenInPlace` and `Cipher.SealInPlace` so the
decrypted or encrypted bytes reuse the caller's buffer instead of allocating a
second full-size copy.
The 32 byte payload key lives in the OS keyring and is mirrored to
`<root>/.payload-key` (mode `0600`) for recovery across keyring outages.
`main.go` initializes `store.Store.Cipher` before starting PC Core, so no
incoming request can read or write plaintext payloads.

## Credential profiles

`AppSettings.Credentials` holds named `ApiCredentialProfile` records, and each
provider points at one through `CredentialID`. Secrets never sit in
`settings.json`: they live in the OS keyring under an account keyed by the
credential id. `ensureCredentialProfiles` repairs missing or duplicate ids
after a settings load or an archive import, and migrates a legacy provider key
into the first credential it creates. Backups strip `credentials`,
`credentialSecrets`, `activeCredentialId`, and `activeCredentialID`; the
import keeps this machine's credential list and reattaches providers by id.

## Prompt assembly and token budget

`prompts.From` assembles context from the project `WorldBook`, manuscript,
project supplement, local reference documents, shared source documents, and
global settings in a fixed slot order (`WritingBlocks`):

```text
project supplement, global preset, skills, global review rules,
universe entries, imitation template, plot outline, corpus,
local source documents, worldbook entries, character cards,
conversation summary, authoritative body
```

Chat history follows the prefix and forms the final slot, which is why the
pipeline is described as 14 segments in the UI copy.

`WritingMessages` puts stable system category blocks into the system prefix for
KV cache reuse, trims active history against `llm.MakeBudget` (counting both
content and `ReasoningContent` tokens, always keeping at least the latest user
turn), and appends the current instruction. Each request stores an exact
`RequestSnapshot` (messages and budget) for the prompt review page.

Shared sources are copied into the request by id. `sharedDocumentsFor` returns
only the documents a book cites and marks each copy enabled, so linking is the
switch and the request never depends on a second per-book flag.

## LLM protocols

All clients implement `llm.Client`: `Stream`, `Complete`, `CompleteToolCall`,
`ListModels`, and `TestConnection`.

- **OpenAI Chat Completions**: `/chat/completions`, SSE `choices[].delta`,
  optional `stream_options.include_usage`, reasoning dialects for DeepSeek,
  Command Code, OpenDesign, OpenRouter, and standard compatible endpoints.
- **OpenAI Responses**: `/v1/responses`, SSE `response.output_text.delta`,
  `response.reasoning_summary_text.delta`, function tool calls, and automatic
  4xx parameter fallback.
- **Anthropic Messages**: `/v1/messages`, API version `2026-10-21`, adaptive
  thinking with `display: summarized` and `output_config.effort`, no
  `temperature`, SSE `content_block_delta`, `thinking_delta`, `partial_json`,
  and prompt cache breakpoints. A 400 naming the thinking shape retries once
  without it.
- **Gemini**: `{base}/v1beta/models/{model}:streamGenerateContent?alt=sse`,
  `x-goog-api-key`, `parts[].text`, and `parts[].thought`.

Loopback base URLs are allowed without an API key, and empty auth headers are
omitted. `ResolveUsage` prefers provider reported usage, including prompt cache
hit and miss tokens aggregated into `GlobalPromptCacheHitTokens`,
`GlobalPromptCacheMissTokens`, and `GlobalCacheMetricsRequests`, and falls back
to the local code point estimator.

## Archive format

A single book backup is readable JSON:

```json
{
  "formatVersion": 1,
  "createdAt": 1760000000000,
  "projects": [
    {
      "projectId": "...",
      "title": "...",
      "snapshot": { "manuscript": "...", "messages": [], "characterCards": [] },
      "translations": [],
      "universeEntries": []
    }
  ]
}
```

A full backup adds `settings`, `activeProjectId`, `corpusLibrary`,
`projectDeletionTombstones`, and `sharedSources`. The desktop writes readable
JSON, the same document the phone clients write. Single-book backups are
written by `ExportProjectJSON` and parsed by `Parse` or `ReadFile`; full
backups are written by `WriteFullJSON` and, on the app import path, indexed by
`PlanFullImport` and decoded one book at a time through
`FullBackupPlan.EachProject`, so a large library is not held in memory as one
decoded archive. `ExportFullJSON`, `ReadFull` and `ParseFull` remain for
in-memory callers and `.frthink` envelope archives, whose payload has to be
decompressed as one unit.

Export names follow `Frthink-<title>-YYYYMMDD-HHmm.json`. The batch export runs
the single book export once per project into a chosen folder and appends a
number when two books share a title. The full backup is one file with the
settings, corpus, shared sources, tombstones, and every book.

On import, local appearance and PC Core bindings are preserved, flat provider
fields only fill missing slots, empty archive arrays do not wipe non-empty
local `skills`, `agents`, `skillProfiles`, or `chatShortcuts`, and a deletion
tombstone newer than a local edit removes the book while a locally edited book
keeps its text and clears the stale tombstone.

## Shelf, branches, corpus, and shared universe

- `visibleProjects` filters on `Project.TrashedAt`; `purgeExpiredTrash`
  removes expired books and writes deletion tombstones.
- `CreateBranch` flushes the active session first (`SaveNow`), then clones the
  world book, chat history, translation source, and re-keyed translation
  segments into a new project sharing `BranchRootID` with an empty manuscript.
- `UniverseEntries` (`preset`, `worldbook`, `skill`) and `CorpusLibraries` live
  in `AppSettings`. Universe entries require both the global `Enabled` flag and
  a per-book `EnabledUniverseEntryIDs` entry. Corpus libraries honor global or
  per-book `ProjectID` scope.
- Shared references live once in the library: `shared-sources.json` stores the
  small index (metadata, rune count and preview), while each document's text
  sits in its own encrypted file under `shared-sources/`. Startup loads only
  the index; editing, prompt injection and backup load one document on demand.
  `ProjectPayload` keeps only `SharedSourceIDs`; promoting a local document
  moves the text into the shared library and replaces the local copy with a
  reference. Legacy inline `shared-sources.json` libraries migrate on first
  read.
- Project covers are externalized from `project.json` into `cover.b64` on
  save; legacy inline covers migrate when the shelf loads. The shelf decodes
  the cover on demand into a bounded bitmap LRU instead of retaining base64
  payloads for every book.

## Character ingest

The reply menu can call `create_character_card` through
`CompleteToolCall`. `characterCardFromToolCall` decodes the snake case
arguments into a `CharacterCard`, and `mergeCharacterCard` updates an existing
card with the same name in place so its id, memories, dynamic snapshot, and
group survive. Unknown fields become custom entries. `stopCharacterIngest`
bumps `characterIngestRun` so a late reply cannot land after the author stops
the extraction.

## World refresh, long term rules, and heavy distillation

- **World refresh** (`internal/app/world_refresh.go`): chunks the manuscript
  with `llm.MakeBudget` and the resolved `SummaryModel` (falling back to the
  active provider model), tracks incremental progress through
  `AnalysisSourceHash` and `RefreshedUpTo`, and merges extracted characters,
  `StyleNotes`, and `PlotOutline` into the live `WorldBook` without clobbering
  concurrent edits. The merge is gated by `requestAgentApproval("world", ...)`
  when approval is on.
- **Long term rules** (`internal/app/long_term_rules.go`): manual and threshold
  triggered `maybeAutoSummarize` send `ConversationRulesSystem` and
  `LongTermRulesUserMessage` and record evaluated turn keys (including
  `NO_ADDITIONS` responses), so covered turns are never resent.
- **PC Core** (`internal/core/pccore`, `internal/app/pccore_distill.go`): an
  optional HTTP server with a token of at least 32 characters for `lan` and
  `tailscale` modes. Tailscale mode refuses to start when no Tailscale
  interface exists. It exposes `/v1/health`, `/v1/launcher/health`, `/v1/events`,
  `/v1/events/replay`, `/v1/distillation/{capabilities,sources,jobs,conflicts/}`,
  `/v1/body-sync/{session,locks,operations}`, and `/v1/tombstones`. Body sync
  enforces lock ranges, tombstone checks (`Deleted: true` or
  `409 project_deleted`), and non destructive conflict merging.

## Manuscript paging, reader, and translation

- **Manuscript paging** (`internal/core/store/body.go`): splits manuscripts
  into encrypted pages of at most 32,000 UTF-16 units under `body.pages/`, with
  `body.meta.json` storing character counts, chapter headings, and page
  offsets. Opening a large book loads only the trailing two page window
  (`Session.BodyWindow`); full body operations join prefix pages with the live
  editor tail.
- **Reader** (`internal/app/reader.go`): `models.ScanChapters` and
  `models.SplitParagraphs` build a virtualized `ui.List` indexed by UTF-16
  offset, sharing the index across table of contents jumps and full text
  search. A paged book indexes earlier pages as paragraph offsets and page
  spans with a small page-text LRU; only the live editor window's paragraphs
  stay materialized, and leaving the reader releases the index and page cache.
- **Translation** (`internal/core/models/translation.go`,
  `internal/app/translation.go`): `TranslationPlan` splits text on blank lines
  and terminal punctuation, merges segments below 40 runes, and caps at 600
  runes. `DecodeTextFile` handles UTF-8, UTF-8 BOM, UTF-16 LE and BE, and
  GB18030. Source text and segments are stored in `source.txt` and
  `translations.json`.

## Testing strategy

- `internal/core/*` tests are pure Go, with `httptest` SSE servers for LLM
  clients and PC Core endpoints, and temporary directories with fixed AES keys
  for the store.
- `internal/app` tests build real MyGo view trees and pixel buffers through
  `ui.NewTester` to verify layout, contrast, focus, motion, and user flows
  headlessly.
- `task quick` runs gofumpt, `go vet`, the build, `golangci-lint` and the test
  suite; `task check` adds the Linux and macOS cross builds. `.golangci.yml`
  enables Go's default linters plus `revive`, `misspell`, `modernize` and
  `gocritic`'s diagnostic tag, and checks gofmt and goimports; the tree is kept
  at zero findings so a new warning is visible.
