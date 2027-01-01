# Changelog

All notable changes to Frthink Desktop are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html): a patch for a
compatible fix, a minor version for a compatible feature, and a major version
only when the archive JSON format, the JSON field names, or the prompt text
change in a way an older client cannot read.

Release notes live in `dist/RELEASE-<version>.md`, tagged as `v<version>` in Git.

## [0.5.64] 2027-01-02

### Changed

- **代码结构与边界收敛**: Migrated view action callbacks to narrow controller-implemented interfaces across settings, worldbook, writer, roleplay and related views; split core/engine and app complexity hotspots; removed duplicate implementations, forwarding shells and hand-written standard-library substitutes. Strict lint 241 -> 0, `view_func_props` 142 -> 0, `app_invalidates` 1 -> 0.
- **工具链与门禁**: Locked the gate to Go `1.27.5` and MyGo `v1.0.0-beta.20`, added `.golangci.yml`, and brought the gate tools themselves under strict lint. Tests expanded to 54 files / 210 functions across 21 packages with new baseline, regression and golden coverage; normalized `go.sum` to LF.

### Fixed

- **快速蒸馏断点续跑**: Resuming a quick-distillation task with a completed stage-4 checkpoint now returns the cached facts/report directly instead of resetting `Status` to running, rewinding `Stage` or issuing duplicate model requests.

## [0.5.63] 2026-12-31

### Added

- **PC Core WebSocket & Remote Transport**: Added a zero-dependency RFC 6455 `/v1/events` WebSocket endpoint (HTTP replay fallback, `after_seq` replay, live broadcast, ping/pong) and `Client.ReplayEvents`; added SSE streaming for `/v1/local-llm/` with usage snapshots, multi-address LAN/Tailscale/relay pairing with `/v1/launcher/health` probing, remote heavy distillation and conflict resolution, credential-pool failover, and `PollLocalCompletion` recovery for `core-local/*` bubble revision.
- **Heavy Distillation Review & World History**: Upgraded heavy distillation to a three-tab review workspace (characters / events / imitation & conflicts) with editable, selectable patch items and conflict decisions; added automatic world-version snapshots with one-click rollback before world refresh, material extraction, quick distillation apply, and heavy distillation apply.
- **Roleplay & Worldbook Polish**: Added moments reply-to targeting, 1v1 contact detail cards, stage action chips, relationship level editing, mid-transition prediction with `PendingTransition` resume/cancel, Galgame sentence-by-sentence paging, worldbook trigger character/location multi-select, and Android v0.8.405 roleplay object-format export alongside array-format import.
- **Translation, Writing & Favorites**: Added body-to-source sync, coexisting manual/AI translations with inline segment editing, translated-reader search/bookmarks/typography toggles, bubble translation list management, model favorites (`favoriteModelIds`) with a favorites filter, custom body prompt ranges (`[start,end]` or 1–1,000,000 tail), and plot/imitation extraction instruction editors.
- **Distillation & Evidence**: Added quick-distillation over-window head/mid/tail sampling with thinking disabled, heavy multi-product extraction with `maxCharacters`, checkpoint resume, targeted reread, pause/resume/delete controls, union-find world-refresh character merging, and ≥500k-character prefix mode.

### Changed

- Replaced legacy translation metadata rows (`body:mode`, `body:opts`, `body:bookmark`) with `ProjectPayload` fields and automatic migration; added real `TranslationSegment.ChunkHash`; moved the bubble retranslate callback from a global `sync.Map` onto `revisionState`.
- Wired `core-local/` models into provider and writer selectors plus remote enhanced writing; aligned `WorkspaceProtocol` with `distill-edit-v1`.
- Extended `.frthink` and backup round-trip coverage for roleplay, world versions, translation display fields, character/worldbook 405 fields, and skill categories.

### Fixed

- Fixed archive/backup field loss for character cards, worldbook entries, skills, and translation hashes; fixed roleplay unread clearing, group-chat mailbox sync, `REPLAY` double settlement, schedule labels, player positioning, and Android wire compatibility.
- Fixed `llm.Error` wrapping, long-term rule key parsing, NPC `VoiceSamples`, bubble translation provider selection/400-codepoint chunking/persistence, writing-plan share normalization, material extraction interruption progress, and managed translation role-model resolution.

## [0.5.62] 2026-12-29

### Changed

- **Unified Prose Typography**: Added one `bodyTypography()` source for the reader, manuscript editor/preview, user bubbles, assistant replies, and appearance preview. Defaults are now 15 pt body text, 1.7 line height, and 8 DIP paragraph gap; only the reader and manuscript editor/preview keep the two-character first-line indent.
- **Single-Newline Body Storage**: Normalized stored manuscripts to one LF between paragraphs instead of blank-line separators. Paged books written before this format are migrated once on open with UTF-16 offsets remapped for anchors, chapters, bookmarks, reader positions, sync conflicts and append receipts; body paste and Enter input no longer create empty paragraphs.
- **Cleanup**: Removed legacy typography helpers, forwarding wrappers and the accumulated status history section; all UTF-16 length call sites use `models.UTF16Length`.

### Fixed

- **Extra Blank Lines Between Paragraphs**: Paragraph gaps are now owned only by typography, eliminating the extra blank row produced when blank-line separators were combined with paragraph spacing.
- **Markdown Reply Spacing**: Assistant Markdown replies use MyGo `richtext.Theme.BlockSpacing` from the shared typography settings.

## [0.5.61] 2026-12-29

### Changed

- **Manuscript Preview Typography**: Manuscript editor/preview now uses the reader's `ReaderFont`, effective size, line height, paragraph gap, first-line indent, and chapter-heading margins, aligning the editing canvas with the reading surface. Updated `docs/DESIGN.md` and README.
- **Root-Cause Cleanup (Batch 1–3)**: Deleted compatibility wrappers/aliases and `internal/app/pccore_patch.go`; call sites use `pccore.*`, `models.*`, and `backup.*` directly. Merged single/full archive import into `backup.ImportBooks`, added `SchemaVersion` validation, and stopped exporting legacy `manuscript` / `assistantSupplement` duplicates.
- **Core & Session Consolidation**: Unified provider readiness and model fetching, deleted `ensureChatModelsFor` and the global `findRegistry`, and moved clone helpers to `internal/core/models/clone.go`. Unified encrypted reads and legacy plaintext handling on `store.readEncryptedFile`, centralized body paging thresholds, added Session save host interfaces, removed two unnecessary `Invalidate()` calls, and deleted stale `settings_merge*_test.go` files.

### Fixed

- **Manuscript Preview Caret Jank**: Seeded chapter labels and progress state outside the reactive graph so caret movements no longer rebuild the writer page, and cached UTF-16 prefix conversions plus paragraph/line indexes for fast cursor and chapter lookups.
- **Manuscript Chapter Navigation**: Unified chapter navigation on paragraph position with cached paragraph starts and binary search; fixed chapter jumps resolving to the last paragraph by passing a paragraph index where a rune offset was expected, restoring accurate target-paragraph placement and previous/next navigation for whole and paged books.

## [0.5.60] 2026-12-28

### Changed

- **Manuscript & Translation Source on `ui/richtext`**: Replaced the `ui/editor` `Buffer`/`State` path for the manuscript and translation source with a shared `textDocument` over MyGo's virtual-paragraph `ui/richtext` document (`internal/app/text_document.go`). Editing uses rune offsets internally and converts UTF-16 only at storage, anchor, receipt and chapter boundaries. Added `internal/plaintext` as the shared plain-text editing layer that blocks rich formatting and handles plain-text clipboard and context menus, and cached the `richtext.Theme` per window theme for both editors.
- **Live Writer Split**: `writer_split.go` now drives MyGo `ui.Split` with a persistent desired-width signal and publishes each pane's actual laid-out width; dragging the divider lays out the panes live while the editor reflows only visible paragraphs.
- **Removed Legacy Editor Layer**: Deleted `internal/app/buffer_stats.go` and the remaining `ui/editor` theme, state and snapshot plumbing; migrated manuscript find/replace, continuation anchors, paging expansion, rewrite, autosave, archive export, PC Core and translation source to the shared document model. Updated tests and `docs/ARCHITECTURE.md` / `docs/DESIGN.md`.

### Fixed

- **Writer Split Drag Jank**: Dragging the manuscript pane divider no longer triggers a full-book soft-wrap rebuild; only the paragraphs in view re-layout per pointer sample, and the divider stops at the same limits and reset width.

## [0.5.59] 2026-12-24

### Added

- **Unified Status & Visualization Primitives**: Added `internal/kit/status.go` (`StatusTone`, `StatusDot`, `StatusBadge`, `ProgressReadout`) and upgraded `kit.ErrorCallout` with a semantic accent bar; rewrote the Windows setup wizard's running step into a vertical stepper with circular nodes and live spinner, and rewrote the updater card with semantic badges and tabular MB/percentage progress readouts.
- **Onevra MIT Component Ports (`mygo v1.0.0-beta.15`)**: Upgraded `github.com/egoist/mygo` from `v1.0.0-beta.14` to `v1.0.0-beta.15` and ported 5 Onevra MIT components into `internal/kit` rewritten for retained UI, signals, and Studio Desk palettes: `Spinner`, `Collapsible`, `HoldToConfirm`, `SplitPane`, and generic `SegmentedTabs` / `UnderlineTabs` (with headless `ui.NewTester` coverage). Adopted `kit.Spinner`, `kit.ProgressReadout`, and `kit.EmptyState` across `installer`, `corpusview`, `translationview`, and `promptsview`.
- **Manuscript Find/Replace, Progress Bar & Reader Shortcuts**: Added a collapsible inline find/replace bar (`Ctrl+F` / `Esc`, case toggle, single/all replace) in the manuscript page using `mygo/ui/editor` named undo transactions (`Buffer.Transact` / `NameStep` / `Edit` for `"去首行缩进"`, `"替换"`, and `"全部替换"`), a semantic save-status badge, native editor scrollbars, a reactive `manuscriptProgressBar` on the full-book UTF-16 progress scale (`%.1f%%`, with `上一章` / `下一章` buttons kept only in split preview), decoupled `manuscript_position.go` (`ContinuationAnchor` → latest-chapter end, caret-aware EOF chapter resolution, and paged-tail chapter fallback), and direct `进入阅读` jump. Simplified the reader footer to a single-row `ui.ProgressBar` + `%.1f%%` (`Progress float64`, removing the old 48-tick ruler, bottom prev/next buttons, and `ProgressPercent` shim), and added `编辑本章` and `[`/`]`/`Ctrl+F`/layered `Esc` shortcuts.
- **Unified Manuscript & Reader Chapter TOC**: Enabled the sidebar chapter directory on `/manuscript/{id}` alongside `/read/{id}`, refined both wide and narrow TOC layouts (accent bar, tabular counts, no redundant divider, automatic active-chapter scroll-into-view, search box when >6 chapters), and kept active highlight updates signal-local.

### Changed

- **Root-Cause Refactoring & Systemic Decoupling**: Split `internal/updater/updater.go` into `updater.go` + `download.go` and unified concurrent racing onto generic `raceFirst[T]`; split `session_reader.go` into `session_reader.go` + `session_reader_prefix.go` with a flat `lineSpanScanner`; decoupled `manuscript_find_engine.go` (pure stdlib) from `manuscript_find.go` and `writer_chat_text.go` from writer UI files; rewrote `settings_merge.go` with typed map helpers and declarative policy tables; split oversized `universeview`, `libraryview`, and `corpusview` `page.go` files by responsibility (no production file remains over 650 lines).
- **Zero-Value Signals, Readability & Naming Polish**: Migrated all 43 lazy `*Signal()` helpers in `internal/app` to `mygo v1.0.0-beta.15` zero-value `ui.Signal[T]` with equality guards; added 11 semantic style helpers in `internal/kit/desk_styles.go` and removed 116 repetitive inline palette closures; consolidated overly fragmented `manuscript_find*.go` helpers (43 → 27 functions), refined 12 large test suites, resolved the last repo-wide `revive` finding, removed all remaining `·` middle-dot separators across production code, cleaned stale comments, polished naming across `kit`, `updater`, `installer` (`installer_view.go` → `view.go`), `install`, `manuscript`, `reader`, and view subpackages, and synced `docs/ARCHITECTURE.md`.
- **Chapter Matching, Auto-Expand & Always-Visible Sidebar**: Rewrote `internal/core/models/chapters.go` with named regex tokens and shared `forEachLine` to accept half-width/full-width spaces in chapter headings; unified `internal/app/body_window.go` onto `expandBodyTo` + `loadPrefixPages` (preserving selection/caret across `Buffer.Reset` and invalidating prefix caches), removed manual `加载更早`/`显示全部` buttons in favor of automatic expansion on chapter jump via `EditorState.ScrollTo`, and kept all sidebar navigation entries visible even when no book is open (clicking `创作` creates and opens a new book; `阅读`/`世界` prompt `尚未打开书项目`).

### Fixed

- **Installer Silent Replace (`Access is denied`) & Updater Reliability**: Replaced direct `os.WriteFile` overwrites in `internal/install/host.go` with sibling temporary file write + `Sync`/`Close` + 10-attempt backoff `os.Rename` (preserving the original executable on failure); changed `WaitForProcessExit` to return `bool` and log timeouts; changed `Backend.Relaunch` to return `error` surfaced in the UI; validated `MZ` PE headers on downloaded setup executables; removed dead default mirrors (`ghfast.top`, `gh-proxy.com`), turned HTTP 403 rate limits into a clear Chinese message, and pruned stale `%TEMP%\FrthinkSetup-*.exe` files older than 1 hour.
- **Secondary Menu & Popover Stability**: Rewrote `kit.MoreMenuButton` around a stable keyed `moreMenuHub` with a single reconciling watcher and ref-counted unmount cleanup (eliminating per-build bidirectional `ui.Watch` reopen/ghost races); updated `closeWriterPopovers()` to also clear `overflowMenuKey`; fixed `kit.StylePopover` to use symmetric 6 DIP top/bottom padding with an inset sheet face so flipped popovers maintain clean separation; added 11 regression tests.
- **Settings Slider Save Scroll Jump**: Removed redundant `a.Invalidate()` calls from the debounced `scheduleSettingsSave()` and `autosaveAPIKey()` timers so background persistence no longer rebuilds the routed settings page or resets `ScrollView` back to the top after dragging sliders; added `Bounds.Y` assertions and `TestProviderSliderSaveKeepsScrollPosition`.

## [0.5.58] 2026-12-23

### Changed

- **Core Engine & Subpackage Modularization**: Extracted pure non-UI engines out of `internal/app` into `internal/updater` (GitHub release/mirror/download engine), `internal/core/backup` (store-level full backup export/import and transactional rollback), `internal/core/archive/settings_merge.go`, `internal/core/pccore/{client,patch}.go`, and `internal/core/models/{world_merge,corpus_extract}.go`; lifted shared icons, reactive desk styles, virtualized select, overflow menus, and workbench top bar into `internal/kit`; carved out 11 standalone zero-cycle UI subpackages (`bookinfoview`, `branchesview`, `corpusview`, `libraryview`, `paletteview`, `promptsview`, `readerview`, `skillsview`, `translationview`, `universeview`, `usagechart`), and split every remaining 1,000+ line production and test file (`readerview`, `reactive_hygiene*_test.go`, `settings_merge*_test.go`, `app*_test.go`) into cohesive modules.
- **Fine-Grained MyGo Reactivity & Session Decomposition**: Decomposed `Session` into 4 embedded domain sub-states (`sessionStreamState`, `sessionReaderState`, `sessionTranslationState`, `sessionSaveState`) and unified three duplicated async coalescing writers onto generic `coalescedWriter[T]`; upgraded writer chat multi-select to `ui.Set[string]`, command palette selection to `ui.NewMemo` + `ui.NewSelector`, and localized `updateRev`, `confirmSpecSig`, `rewriteRev`, `readerBodyRev`/`readerFontRev`, `agentsRev`, `rulesRev`, `corpusRev`, `universeRev`, `sharedSourcesRev`, and `worldRev` with headless `ui.NewTester` reactive hygiene tests.
- **Go 1.27 Modernization & Structural Cleanup**: Adopted `sync.WaitGroup.Go`, `for b.Loop()`, `new(expr)`, `cmp.Or`, `slices.Chunk`, `slices.BinarySearchFunc`, `slices.Clone`/`Delete`/`DeleteFunc`/`IndexFunc`/`ContainsFunc`, `for i := range n`, and `t.Context()`; flattened deep nesting and decomposed high-branch functions across `settings_model.go`, `openai_responses_stream.go`, `think.go`, `session_reader.go`, `session_prompt.go`, `session_save.go`, `shared_sources.go`, `book_info.go`, `kit/select.go`, `filedialog`, `pccore_runtime.go`, `pccore_distill.go`, `world_refresh.go`, `long_term_rules.go`, `writer_chat*.go`, and `world_*.go`.
- **Quality Gate & Documentation Alignment**: Enabled `funlen` (`lines: 150`, `statements: 95`) and `nestif` (`min-complexity: 8`) in `.golangci.yml` (0 issues), added a non-blocking `>650`-line Go file warning in `tools/quick.ps1`, and cleaned up all stale iOS/Swift references across code comments and engineering docs to match the Android `v0.8.236` + Desktop architecture.

### Fixed

- **Settings Slider Horizontal Jitter**: Replaced flex-basis-auto two-column slider rows in `长上下文预算` and `生成参数` with MyGo's native equal-track CSS Grid (`style.Columns(style.Repeat(2, style.Fr(1)))`) so changing readout digit widths no longer shifts slider tracks while dragging.
- **Updater System Proxy & Slow-Mirror Failover**: Added Windows system proxy registry support (`Internet Settings` `ProxyEnable`/`ProxyServer`/`ProxyOverride`) alongside `ProxyFromEnvironment`, prioritized direct GitHub downloads when an active proxy is detected so throttled public mirrors cannot hijack the connection, and added a 64 KiB/s minimum-throughput failover guard when fallback channels remain.
- **LLM Streaming Resilience & Partial Output Retention**: Unified stream error classification (`transient`, `timeout`, `canceled`, `fatal`) and partial output retention (`Text` / `PartialReasoning`, flushing `ThinkSplitter`) across OpenAI Responses, Anthropic, and Gemini; fixed Anthropic and Gemini continuing into `state.finish()` after an embedded stream error; added table-driven resilience tests.
- **Test Determinism & Hygiene**: Fixed tie-timestamp ordering flakiness in `TestArchiveProjectRowDisambiguatesDuplicateTitles`, added missing `t.Cleanup(tt.Close)` calls in provider/archive UI tests, and consolidated repetitive reactive hygiene assertions behind `t.Helper()` utilities.

## [0.5.57] 2026-12-23

### Changed

- **MyGo v1.0.0-beta.14 Retained UI Migration**: Upgraded `github.com/egoist/mygo` from `v0.11.x` immediate mode to `v1.0.0-beta.14` retained mode across `internal/design`, `internal/kit`, `internal/filedialog`, `internal/installer`, `cmd/installer`, and `internal/app` while keeping `internal/core/*` completely untouched and archive/wire-compatible.
- **Fine-Grained Reactive Shell & Streaming Isolation**: Split global app invalidation into isolated signal domains (`windowBarRev`, `sidebarRev`, `rev`, `toastRev`, `dialogRev`, modal boolean signals, and `shellLayout`) so toasts, dialogs, and theme switches no longer rebuild main content; decoupled LLM streaming deltas (`EventDelta` / `EventReasoning`) onto a per-session `streamRev` signal so streaming updates only the active reply and live stats pill with zero full-page rebuilds; added `internal/app/reactive_hygiene_test.go` asserting `Untracked()`, `StaticEffects()`, and remake isolation.
- **Native Signal Controls & Style Cleanup**: Replaced legacy pointer-bridge wrappers (`kit.SearchField`, `kit.Dialog`, `kit.ModalShell`) with persistent `*ui.Signal` APIs across all seven search views (command palette, library, chapter sidebar, model picker, reader search, corpus search, and worldbook/character/event index panes), removed the unused `pressed` signal in `kit.WindowTitleBar`, standardized declarative `style` / `s.Of(...)` formatting, and migrated entrypoint fatal logging in `main.go` and `cmd/installer/main.go` to `log/slog`.
- **Quality Gate & Memory Trim**: Added `mygo vet .` (0 warnings) to `tools/quick.ps1` / `task quick` / `task check`, and extended `releaseInactiveMemory` to also clear `worldFiltered` and `chapterFiltered` caches.

### Fixed

- **Search Box Icon Overlap, Duplicate Icon & Live Filtering**: Restored `kit.SearchField` horizontal padding (`Padding(0, 26, 0, 28)`) so MyGo's built-in magnifying glass and clear button no longer overlap placeholder/input text; removed the duplicate search icon in the command palette; wired live reactive filtering across library, sidebar chapter, worldbook, model picker, corpus, and reader search boxes without tearing down the input or interrupting IME composition.
- **Chat Rail & Folded Reply Tests**: Restored `list.RowLabel` on the writer transcript list and switched `chat_rail` scroll syncing to `ui.OnFrame` + `List.ScrollTo`.

## [0.5.56] 2026-12-20

### Added

- **Shared Window Title Bar**: The app and Windows setup program render the same 40 DIP `kit.WindowTitleBar` with custom minimize, maximize/restore, and close controls outside the Tab order; native window buttons are hidden through `HideWindowButtons`.
- **Installer Shortcuts and Launch**: The setup wizard (`720×440` DIP, minimum `640×440`) creates Desktop and Start Menu `.lnk` shortcuts with the install directory as working directory, removes both during uninstall, and starts the installed app synchronously before closing (keeping retry/close actions on failure).
- **Background & Minimized Memory Release**: Window `OnMinimize`, `OnHide`, and idle `OnBlur` (15 s) hooks release reloadable UI/cover/reader caches, run `debug.FreeOSMemory()` off the UI thread, and trim the Windows process working set (`SetProcessWorkingSetSizeEx`).

### Changed

- **Storage, Crypto & Streaming Archives**: Split shared-source text into per-document encrypted `shared-sources/*.bin` files and externalized project covers into encrypted `cover.b64` with automatic legacy migration; consolidated atomic writes on `store.WriteFileAtomic`; switched encrypted writes to a `sync.Pool` pre-headed in-place buffer (`withSealed`) alongside `Cipher.OpenInPlace`; added per-page `PageHashes` to skip rewriting unchanged body pages and auto-paged `>2`-page manuscripts out of `payload.json`; changed `SaveBodyWindow` to return `*BodyMeta` and `LoadBodyRange` to write directly into a pre-sized `strings.Builder`; aligned single-book and full backup exports with Android `v0.8.236` streaming `gzip+base64` JSON (`writing-workspace-backup` / `frthink-full-backup`) while keeping import compatible with both compressed (`chapleap-full-backup`, `frthink-full-backup`, etc.) and uncompressed JSON via key-order-independent streaming unwrap (`base64 → gzip → temp file`), `PlanFullImport` / `EachProject`, and `EachSharedSource`; removed the drifted parallel `applyFullArchive` path and unified streaming `io.Copy` rollback covering `body.pages/` and `shared-sources/*.bin`.
- **Save Pipeline, Retention & Concurrency**: Switched `Session.takeSnapshot` to MyGo's O(1) `editor.Buffer.Snapshot()` and moved string flattening, `ScanChapters`, and `TouchProject` off the UI thread; skipped full payload deep-cloning on synchronous `SaveNow` and skipped untouched body writes; guarded `SaveAsync` against stale overwrites with `atomic.Uint64` `saveSeq`; coalesced streaming deltas, trimmed request snapshots on open, capped PC Core sources (200 entries / 64 MiB), and bounded cover decoding to a 24-entry / 24 MiB LRU; unified six background task state machines onto `bgTask`; replaced PC Core UI-thread callbacks with `atomic.Pointer[coreRuntimeState]` and async server start/stop; made `diagnostics.Recorder` persist asynchronously with monotonic coalescing and zero-alloc `Count()`.
- **LLM Protocols & Prompts**: Applied `nonStreamingTimeout` across all four providers and a 15 s timeout on Gemini explicit cache setup; extracted shared cancellable `sendEvent`/`scanSSE` streaming loops; added TTL expiry and clean invalidation to the Gemini cache registry; fixed OpenAI/Responses retry counts, switched streamed tool arguments to `strings.Builder`, and rewrote `llm.TrimTail` as a zero-alloc backwards UTF-8 scan; built writing prompts once in `session_prompt.go` (fixing Agent mode budget accounting and offloading heavy assembly off the UI thread); added O(N log N) `design.CoverHues`.
- **UI Virtualization & Per-Frame Performance**: Virtualized Translated Reader, Prompt Review, large model dropdowns, and master-detail Corpus rows with MyGo `ui.List`, and Trash with `ui.GridView`; eliminated per-frame `Editor.String()` copies via `buffer_stats.go` (`Snapshot.Chunks` cached by `Version()`); moved external cover decoding (with negative caching and incremental LRU pruning), Reader prefix indexing/debounced search, earlier-page expansion, translation persistence, and rules-world loading off the UI thread; cached view filter/sort slices, themes, and network interface IPs (`ShelfFrameManyBooks` memory reduced 83.2%); decoupled Manuscript editor font and column width (`UIFont` / `BodyFontSize`) from Reader display settings (`ReaderFont` / `ReaderDisplay*`).
- **Updater Speed & Failover**: Replaced serial mirror probing/downloads with parallel racing across direct GitHub and default mirrors (honoring custom mirrors first), added 6 s header timeout and 12 s mid-stream stall failover, and switched progress updates to 100 ms throttling with MB readout.
- **Documentation**: Refreshed and tightened `README.md`, `docs/ARCHITECTURE.md`, `docs/DESIGN.md`, `docs/DEVELOPMENT.md`, `docs/STATUS.md`, and `cmd/installer/payload/README.md` to match current architecture and remove outdated or duplicated statements.

### Fixed

- **Character Card Ingest (`tool_calls` Empty Response)**: `characterIngestRequest` now disables thinking, respects `max(provider.MaxTokens, 4096)` instead of hardcoding `2048`, and enables `FailOnLength`; `OpenAI.CompleteToolCall` automatically retries once with thinking disabled when a reasoning model returns only `reasoning_content` without `tool_calls`, and reports clear truncation/reasoning-only diagnostics.
- **Writer Secondary Popovers & Keychain Stutter**: Negative-cached missing OS credentials in `App.APIKey` (stopping repeated synchronous `CredReadW` calls on every frame when a provider has no key); removed outer hit-box `Scale` shrinking on `GhostIconButton` and `composerModelPill` so repeat clicks reliably close popovers; added `6 DIP` clearance margin in `stylePopover`, stable `c.Key(...)` identities, single-pass sibling popover switching, and snappier `MotionOverlay` (120/70 ms).
- **Lifecycle, Concurrency & UI Bugs**: Fixed per-frame autosave timer starvation, zombie autosave timers on project close/switch, PC Core `Stop()` shutdown race and paged body sync, `updater.go` mirror/setup races and temp installer cleanup, `exportCurrentProject` live manuscript mutation, `SaveSharedSources` error suppression, sidebar chapter highlight, shared-source display when local sources are empty, translation source editor theme sync, chapter cache version validation, and per-book UI state leakage across book switches.
- **Shared Title Bar & Installer Reliability**: Title-bar glyphs draw centered in a 10×10 DIP optical box (1.35 DIP stroke); shortcut folders resolve through Windows Known Folders and launch runs before setup exits.

## [0.5.55] 2026-12-19

### Added

- **Body Split Editor & Paged Manuscript Window**: Wide windows open the real manuscript editor beside the conversation, sharing the draft buffer, chapter styling, selection, and autosave; its title and close action sit in the unified top bar. Large books load only the tail page window, with a banner showing the total character count and actions to load the previous page or the whole manuscript.
- **Continuation Anchor Marker**: A saved continuation anchor is marked in the manuscript editor by an 18 DIP `Accent` four-point spark in the right page inset, level with the anchored row and clear of prose glyphs.
- **Built-in Updater**: Launch performs a silent GitHub Release check through configurable mirrors with direct fallback (can be disabled in Settings); a newer release raises a sidebar notice that opens the full release notes with "立即更新"/"稍后". Updating downloads `FrthinkSetup.exe` directly, installs it silently (`/S`), and relaunches the new version. No separate update manifest or archive is published.
- **Usage & Generation Dashboard**: The storage and usage settings page now renders per-model token charts, cache hit rates, and generation timings with shared palette tokens; agent profiles, skill bindings, and world settings expose their full editable fields.

### Changed

- **Dark Mode & Theme Palette**: Rebuilt all six dark themes on low-saturation charcoal/ink substrates to restore the `Shell < Field < Paper < Sheet` hierarchy with theme-tinted rules, subdued top rim speculars, refined accents, dark-surface `p.Sheet` toasts, and dynamic `light-dark(...)` window startup background synced to the active theme.
- **MyGo Surface & Cover Craft**: Unified raised cards, popovers, dropdowns, reader chapter drawer, model pill, and composer well on `kit.ApplySurfaceBevel` (`Oklab` directional `BorderLinearGradient`); upgraded book covers to rounded rectangles with a bespoke `iconCoverBook`, collision-free `CoverHue` spacing, `Oklab` multi-stop gradients, and an upper-left `RadialGradient` paper sheen; added `kit.ApplyTopScrollFade` to the writer transcript.
- **Writer Alignment & Typography Defaults**: Anchored `chatRail` as an overlay on the right edge so the transcript and widened composer share one exact centerline and left text edge; tightened user bubble padding (`8/12` DIP) with one-step smaller typography than assistant prose, removed the assistant left rule/spark icon, fixed adjacent chevrons on collapsed thinking triggers, and moved the expanded reasoning panel below the reply body; updated default typography to `15 pt / 1.5 / 12 pt` and unified paragraph gap sliders to `0–24` step `2`.
- **Unified Workbench Chrome & Typography**: Writer, Reader, Translation, Shelf, World and Universe share the 44 DIP `workbenchTopBar` / `workbenchHeading`, `Space6` left edge and one title baseline; their toolbars, buttons, and reading/translation/manuscript typography now follow one scale, including shared chapter titles and first-line indent. Shared `kit.Switch`, `kit.Checkbox`, `kit.Slider`, bevel cards and overlay surfaces replace per-page variants.
- **Backup, Archive & Shared Sources**: Full backup import, archive import, settings writes and shared-source edits are transactional: failed writes roll back memory and disk, archive import restores touched files and removes empty project directories, and deletion tombstones merge by newest timestamp.
- **Refactoring**: Consolidated sidebar/settings active selection pills (`railSelectionPill`), theme selection handler (`selectThemeName`), shared `typographySliders`, and removed obsolete six-tint cover constants and helpers; split large files into `design_chrome.go`, `design_surface.go`, `topbar.go`, `updater.go`, `settings_usage_chart.go`, `settings_clone.go`, `agents_settings.go` and `world_sections_settings.go`, and extracted `kit/boolean.go` and `kit/slider.go`; added `ui.NewTester` layout tests for user bubble leading/gap, transcript/composer centerline alignment, workbench headers and the continuation anchor.

### Fixed

- **User Bubble Spacing**: Fixed the accidental `-1` subtraction on `writerProseLineHeight()` (multiplier) and added `splitUserBubbleParagraphs` so single-newline instructions carry paragraph spacing.
- **Windows File Sharing & Concurrency**: Added `readFileRetry` across `internal/core/store` to eliminate transient Windows sharing violations during concurrent atomic saves, and converted `Session.draftJournalSeq` to `atomic.Uint64`.
- **Startup & Shared Sources**: The keyring cipher is installed before `app.New`, so encrypted settings and shared sources load instead of appearing empty and being overwritten by the next save.
- **Paged Body Undo Safety**: Loading earlier pages resets the buffer structurally instead of pushing an undoable edit, and saves validate body-window invariants so Ctrl+Z cannot drop earlier pages.
- **World, Rewrite & Reader Logic**: `[NO_ADDITIONS]` sentinels are scoped to their own world field; rewrite rejects selections whose manuscript version changed; reader progress counts UTF-16 units; missing `payload.json` returns an error instead of a blank project; loopback providers no longer require an API key.
- **Updater & Settings**: 404 update manifests mean "没有发布新版本" rather than a network failure, mirrors fall back in order, and settings, corpus, and shared-source saves roll back on write failure.

## [0.5.54] 2026-12-13

### Added

- **Reasoning Ladder**: Thinking strength covers `off`, `minimal`, `low`, `medium`, `high`, `xhigh` and `max`. Each provider offers the efforts it documents: OpenAI `minimal` through `high`, DeepSeek `low` through `max`, Anthropic through `max`, Gemini 4 `low` through `xhigh`, OpenRouter the values its `/models` metadata publishes.
- **OpenRouter Capability Discovery**: The client reads `reasoning.supported_efforts`, `default_effort`, `default_enabled`, `mandatory` and `supports_max_tokens` from `/models` once per provider and clamps the slider to the selected model's levels.
- **Thinking Slider**: The segmented control is replaced by a discrete slider with one tick per supported level and the effort name at the right.
- **Archive Test**: A full-backup test exports and re-imports `minimal`, `medium` and `xhigh`, pinning the `thinkingLevel` wire values the Android reader receives.

### Changed

- **OpenRouter Parameters**: Reasoning on sends `reasoning.effort`; off sends `reasoning.enabled: false`, the documented unified field, instead of the bare `reasoning_effort` alias.
- **Vendor Fields**: DeepSeek keeps `thinking.type` plus `reasoning_effort`; Zhipu, Kimi and Moonshot switch with `thinking.type`; Qwen with `enable_thinking`; Gemini sends the documented `thinkingLevel`.
- **Provider Safety**: A level carried over from another provider clamps to the nearest accepted one; a 4xx that rejects the effort or forbids disabling reasoning retries once without the field.
- **Toolchain**: `Taskfile.yml`, `tools/quick.ps1`, `.golangci.yml` and `lefthook.yml` add `task quick`, `task check` and the pre-commit hook. Lint runs the default set plus `revive`, `misspell`, `modernize` and `gocritic`'s diagnostic tag; the findings are fixed across the tree.
- **Settings Split**: Appearance and typography settings moved to `settings_display.go`, keeping every production file under 500 measured lines.
- **Docs**: The historical UI redesign plan marks its thinking-strength control as superseded, and the installer payload README describes the gzip payload the build writes.

### Fixed

- **Storage, Archive & PC Core**: Added `unwrapEnvelope` for Android `v0.8.236` backup envelopes alongside plain JSON, preserved missing backup fields and remapped translation/branch/active IDs on import, serialized tombstone updates, fixed `SaveBodyWindow` atomicity and `CopyBody` stale page cleanup, preserved full remote text on body-sync conflicts, and hardened PC Core locks, payload size limits, idempotency, and shutdown.
- **Models, LLM & Prompts**: Fixed `ClampThinkingLevel` for mandatory-thinking models, mapped all `ThinkingLevel` values in Responses API, expanded `rejectsReasoning` to `thinking`/`enable_thinking`, added `Anthropic.CompleteTurn` thinking retry, checked stream read/cancel errors, bounded `geminiCacheRegistry`, aligned `PromptBlock.Key` with `SourceIDs()`, and made `prompts.Render` single-pass.
- **App Lifecycle, Concurrency & UI**: Prevented `loadCipher` from overwriting an unreadable keyring, started PC Core after `SetWindow`, fixed `filedialog` relative subpaths, deep-copied `takeSnapshot()`, serialized `writeSave`/`SaveDraftJournal`, stopped timers and background tasks cleanly on close/switch, aborted paged conflict overwrite on `LoadBody` error, called `ensureCredentialProfiles()` on `addProviderKind`, fixed single-level thinking row rendering, keyed archive project selector by ID, removed delete-confirmation index races, and added `scheduleSettingsSave()` to missing controls.

## [0.5.53] 2026-12-12

### Added

- **Deletion Tombstone Propagation**: Full backups now carry `projectDeletionTombstones`; import merges them by newest `markedAt`, removes local books whose delete is newer than the last edit, keeps locally edited books and clears their stale tombstone, and skips tombstoned books from the archive. PC Core exposes `GET/POST /v1/tombstones` for paired clients.
- **Agent Task Timeline**: `AgentTaskUi` now carries an id, an event sequence and an ordered, capped `AgentTaskEvent` list. Generation start, phase changes and terminal states append events; the writer strip expands into a step timeline.
- **PC Core Distillation Backend**: Selecting the local PC Core backend now creates a source and job over HTTP, polls progress and fetches the verified patch. A stopped server or a failed job falls back to the in-process online path; stopping the poll cancels the server job through `POST /v1/distillation/jobs/{id}/cancel`.
- **Shared Source Creation**: The world page offers 新建共享资料, which creates and links a shared source without leaving the book.

### Fixed

- **Reply Menu Close**: The 回复操作 menu now closes on a second trigger, a chosen item, Escape and an outside press. MyGo closes the menu inside `Popup`; the app copies the closed state back only after it returns.
- **Settings Rail**: The six sections switch in place under `/settings`, keeping the rail mounted, focus retained and deep links working. The active pill is `IgnoreInput(true)`, so it no longer swallows clicks during its 280 ms match animation.
- **File Picker**: A double click on a file reports an accepted path instead of only writing the display name.
- **Character Ingest**: Writes ask for world approval, completed turns from a closed session are dropped, cards merge by name or alias, omitted fields stay unchanged and custom entries merge by title.
- **Shared Sources**: Edits advance `ImportedAt`, a timestamp tie keeps the local copy, and export naming stops on any `os.Stat` error instead of looping.
- **Universe Header Overflow**: The three capsule actions on 宇宙资料 collapse into one 新建资料 menu, so the index header fits the 286 DIP pane and a narrow window without running past the card edge.
- **Page Navigation**: A pushed page slides in from the right, a popped page from the left, 40 DIP over a 350 ms critically damped spring; a top-level section switch replaces the page at once. Only the arriving page animates, so no two layouts are ever drawn on top of each other and nothing flashes. The Router's own Back/Forward keys and mouse buttons keep the same directions: the Router's page element hears the key first, and a change it makes while building is re-keyed and slides in the same frame. Settings sections switch in place with the same policy.
- **Dialog Entrance**: Dialogs used to appear at once because MyGo builds a new overlay subtree in one frame and never runs a transition declared inside its panel. `kit.Dialog` now applies the `springSheet` fade to the backdrop of every dialog, and all seven modal hosts (palette, file picker, confirm, book info, shared source, character group, character library) plus the setup program's picker use it.
- **Toast Stack**: The stack keeps a stable container so its first toast enters and its last exits, and an identical message refreshes in place instead of replaying its entrance.
- **Book Switch**: Opening the first book from the shelf pushes the writer; opening another while one is open switches in place instead of sliding as a deeper page. The palette's prompt review and shared skills entries now push like their in-page entry points.
- **Scroll Masks**: Removed the edge gradient mask from every scroll container. It faded the first row even at rest, cutting card titles on the skills, settings and world pages; scrolling content now clips at the container edge. The now-identity `scrollFade` wrapper and its stale comments are gone.
- **Archives**: Full backup export is restored; project and full archives export readable JSON by default and keep the `.frthink` envelope for iOS and Android; import accepts both.
- **Anthropic Protocol**: Requests use API version `2026-10-21`, adaptive thinking with `display: summarized`, `output_config.effort` and no `temperature`; a rejected thinking shape retries once without it.
- **Network and Usage**: Streaming requests no longer carry a 15 minute total timeout, timeouts are distinct from cancellation, non-streaming replies are read with a 32 MiB cap and a checked read error, tool calls report usage, GPT-5 and GPT-6 series use `max_completion_tokens`, DeepSeek streams usage, Gemini schemas drop unsupported fields and cache failures, and a length-truncated reply raises a toast.

### Changed

- **Motion Ledger**: The installer wizard now reuses `kit.MotionPress` / `kit.MotionHover` / `kit.MotionSurface` instead of carrying a second set of springs; the chat rail capsule is the named `railAnchorMotion`; the shelf and trash body, the sidebar content swap and every tab use `motionTabSwap`; the unused `springRoute` token is gone. The reader cache is released on `springPage`'s settle time through one guarded method, replacing the nested duplicate branches in `mainContent`. The release script builds the MyGo CLI from the module graph instead of a removed `third_party/mygo` path.
- **Shared Control Surface**: Agent and skill fields use `kit.TextInput` / `kit.TextArea`, the model search uses `kit.SearchField`, and the file picker uses `kit.CompactTextInput`; the picker's local button wrappers were removed. The unused `App.sidebarWidth` field is gone and the rail uses one width constant.
- **Structure**: `settings_providers.go` is split into UI and actions; the settings page into state, chrome and appearance; the writing page into behavior and corpus; the file dialog into state and view; the installer into state and view; the PC Core server into `server.go`, `server_jobs.go` and `server_sync.go`; the distillation patch builder into `pccore_patch.go`. Every production file is now under 500 lines. Text imports share a size guarded reader, JSON replies share one fence and balanced-object scanner, and distillation merging reuses the world helpers.
- **Dead Control**: The desktop appearance page no longer shows 界面动画帧率; MyGo has no global frame-rate cap, and the backup fields remain for cross-client parity.
- **Docs**: `README.md`, `docs/ARCHITECTURE.md`, `docs/DEVELOPMENT.md`, `docs/DESIGN.md`, `docs/STATUS.md`, `PLAN.md` and the Artideck quickstart were refreshed; the motion table, palette examples, rail width and the stale `TestDesignPreview` reference were corrected. A final pass removed stale claims and prose connectors from every local Markdown file.

## [0.5.52] 2026-12-06

### Added

- **Shared UI Kit (`internal/kit`) & Stacked Toasts**: Extracted shared native MyGo controls (`Button`, `TextInput`, `CompactTextInput`, `TextArea`, `SearchField`, `HairlineRule`, `KbdChip`, `StatusPill`, `CardMaterial`, `ModalShell`) reused across `internal/app` and `internal/filedialog`; upgraded `App.Toast` to a 3-item dismissible stack with `ui.NewTester` coverage (`TestToastStackingAndDismiss`, `TestPaletteSubmit`, `TestWorldEventsAndEntries`, `TestNarrowSkillsAndRules`, `TestManuscriptCrumb`, `TestWorldDialogsAndBuildPage`).
- **UI Research & Redesign Docs**: Added `docs/UI_DESIGN_REFERENCES.md` and `docs/UI_REDESIGN_PLAN.md`.

### Changed

- **Type Scale & Surface Consistency**: Aligned `TypeSubtitleSize` (`20`) and `TypeHeadingSize` (`16`) with `type_scale_test.go`, replaced hardcoded radii/dividers/raw inputs across Shelf, Writer, Reader, World, Universe, Skills, Settings, and FileDialog with `internal/kit`, matched `main.go` startup background to the default `editorial` theme, and removed stale `Ctrl+Shift+B` shortcut documentation.

### Fixed

- **Navigation, Popovers & Form Drafts**: Fixed async `OpenProject` overwriting `/read/{id}` routes (`openProjectTo`), cleared `chatSelection` and `rewriteOpen`/`rewriteRun` when switching books or losing selection, added `/manuscript/` to `windowCrumb`, added `a.Invalidate()` on async cover decode, keyed virtualized `shelfGrid` cards and `palette` rows, added `.AutoFocus()` on command palette search, fixed `universeRow` status text parity, fixed `filedialog` image preview truncation past 8 KiB, added `Rim` to fallback `Light()`/`Dark()` palettes, preserved live typing drafts for corpus tags (`tagDrafts`) and local source ranges (`rangeDrafts`), keyed `rulesProjectRow` by project ID, and fixed narrow-mode scrolling and index heights in `skillsWorkspace` / `worldIndexPane`.
- **Installer, MyGo & Layout Polish**: Upgraded `github.com/egoist/mygo` to `v0.11.2-0.20261204000232-e577a4d76f94`; replaced `reg.exe` subprocesses with in-process Win32 `advapi32` registry APIs and added `InstallLocation` memory; added async native Windows folder browsing (`SHBrowseForFolderW`), `StatusRunning` frame invalidation, and clean `win.Close()` / `mygo.App.Quit()` exit; enlarged installer window to `720×560`; narrowed wide sidebar to `216 DIP` with balanced `16 DIP` outer padding; matched manuscript width to Reader and added `去首行缩进` action; compacted `readerMorePanel` and `replyMenuButton`; moved `重型蒸馏` to World Overview; kept build outputs in `dist/windows-amd64/`.

## [0.5.51] 2026-12-06

### Fixed & Changed

- **Android `v0.8.236` PC Core Parity & Concurrency Fixes**: Aligned `/v1/distillation/*` and `/v1/body-sync/*` wire formats (`OnlineDistillationCheckpoint`, `BodyConflictBranch`, deletion tombstones), fixed `Stop()`/`Send()` `streamRun` generation race, `failStream` `AgentTask.Status`, `trimHistoryToBudget`, `applySave` version guards, and deferred PC Core start until `st.Cipher` is ready.
- **Studio-Desk Motion & Hygiene**: Replaced `route_motion.go` with native `ui.Router` `TransitionMatch` with the critically damped `springRoute`, fixed active sidebar highlight pill `ZIndex`, and removed version/device phrasing from symbol and test names.

## [0.5.50] 2026-12-06

### Added & Changed

- **Multi-Protocol AI Providers**: Locked the 5 built-in providers against deletion while allowing custom providers to be removed; enabled OpenAI Responses (`/responses`) and Anthropic Messages (`/anthropic/v1/messages`) across DeepSeek, Command Code, and OpenDesign with unified HTTP request construction.
- **Fluid Spring Motion & Navigation**: Tuned app-wide spring motion (`260 to 460 ms`), unified `goBack` navigation across all pages, clamped body/reader font bounds to `12 to 20 pt`, unified Writer typography, and upgraded installer payload compression to gzip level 9.

## [0.5.49] 2026-12-06

### Added & Changed

- **Font Separation & Reader Controls**: Separated `UIFont` (`界面字体`) from `ReaderFont` (`阅读字体`) and added independent Reader display controls (`ReaderDisplayFontSize`, `ReaderDisplayLineHeight`, `ReaderDisplayParagraphGap`).
- **Studio-Desk Shell & Six Themes**: Unified `shellBackground`, redesigned 6 light/dark theme families (`editorial` default with System/Light/Dark 3-in-1 cycling), redrew 28 SVG icons at `1.4 pt`, and added World Markdown preview/edit toggle.
- **Memory & Conversation Summary**: Replaced whole-text `[]rune` allocations in `CodePointTail` and UTF-16 helpers with zero-alloc slicing, gated `IncrementalDraftJournal` by editor version, added `对话总结` (80%/90%/95% auto-summary), `长期规则摘要`, and `autoSceneContextPruning`.

## [0.5.48] 2026-12-03

- Added cross-book `CharacterLibrary` management, 14-segment prompt integration inspector, 4-choice Reader font picker (`系统默认`, `霞鹜文楷`, `宋体`, `黑体`), simplified Reader/Translation toolbars, and hid transient Windows console windows in the installer.

## [0.5.47] 2026-12-03

- Added PC Core HTTP server (`internal/core/pccore`) for LAN/Tailscale heavy distillation and body sync, `AgentProfile` / `SkillProfile` management with approval gates, `internal/core/diagnostics` ring-buffered event export, `IncrementalDraftJournal` recovery, and KV Cache hit-rate telemetry.

## [0.5.46] 2026-12-01

- Redesigned Writer into a flat writing conversation with compact 20 pt header, `Field` user bubbles, unboxed left-aligned assistant prose, reserved hover/focus action footer, and streamlined token diagnostics.

## [0.5.1] to [0.5.45] 2026-11-30 to 2026-12-01

- **Writer, Reader & World Polish**: Built `chatRail` anchor jumping, multi-select & withdraw/rollback, inline selection rewrite, prompt review (`/prompts/{id}`), translation workspace (`/translate/{id}`), corpus library & AI extraction, chat shortcuts, and local reference documents (`.txt`/`.md` with encoding detection and range slicing).
- **Theming & Native Controls**: Built the in-window `ui.Modal` file picker (`internal/filedialog`) with Win32 native dialog priority, `SelectField[T]`, `Confirm` modal, `PopoverMenus`, and fluid title sizing.

## [0.4.0] to [0.5.0] 2026-11-29 to 2026-11-30

- Established the Studio Desk design system (`internal/design`), single-row shelf/writer/reader layout, 64 DIP narrow icon rail, `12 to 28 pt` type scale, and `ui.NewTester` headless UI regression suite.

## [0.1.0] to [0.3.0] 2026-11-29 to 2026-11-30

- Initial Go and MyGo desktop port: AES-256-GCM encrypted `payload.json` & paged manuscript storage (`internal/core/store`), `.frthink` archive import/export (`internal/core/archive`), verbatim 14-slot prompt library (`internal/core/prompts`), OpenAI/Anthropic/Gemini LLM clients (`internal/core/llm`), Shelf, Writer, Reader, World, Universe, Settings, and Windows per-user setup wizard (`cmd/installer`).

