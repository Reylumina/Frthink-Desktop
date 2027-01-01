# Refactor Ledger

## Current State

- Last completed round: **Round 5 — Data-Driven Performance Optimization**
- Follow-up cleanup: **SettleTurn and decodeArchiveV2 — Completed**;
  **applyRelationshipChanges and MatchPortraitVariant — Completed**;
  **MyGo Async Settings Reads — Completed**
- Baseline commit: `c17a035` (`main`, with pre-existing uncommitted working-tree changes preserved untouched)
- Toolchain: Go `1.27.3`, `CGO_ENABLED=0`, Windows amd64
- Metrics source of truth: `METRICS_BASELINE.json`
- Next round: none — the five-round refactor plan is complete.

## Round 1 — Completed

### Goal and Boundaries

Delete unreachable code and pure pass-through wrappers while preserving all
feature, prompt, archive, JSON, and storage behavior. No new features, no
compatibility shims, no boundary redesign, and no performance work.

Whitelisted production packages:

- `internal/core/{archive,models,backup,pccore,llm,roleplay}`
- `internal/engine/{runtime,workspace}`
- `internal/kit`
- `internal/app/{readerview,settingsview,translationview,writerview}`
- `internal/app` for orchestrator-owned cross-package caller migration only

### Baseline Tests Added Before Production Edits

- Added 13 table-driven `baseline_test.go` files with 65 test functions under
  `internal/core/{archive,backup,llm,models,pccore,roleplay}`,
  `internal/engine/{runtime,workspace}`, `internal/kit`, and
  `internal/app/{readerview,settingsview,translationview,writerview}`.
- All baseline tests passed on the pre-deletion code before any production edit.
- Tests cover nil/empty/zero inputs, error paths, and JSON/round-trip behavior
  where applicable.
- Test helpers were refactored after implementation only to satisfy the strict
  complexity gate; inputs and assertions were preserved. No `//nolint` or
  skipped tests were added. Test context usage migrated to `t.Context()`.

### Deleted Dead Code

- `internal/kit`: deleted `hold_confirm.go` and `split.go` entirely; removed
  `clamp01`, `SelectedBg`, `OverlaySurface`, `ApplySurfaceBevel`,
  `ElevateCard`, and `ElevateOverlay`.
- `internal/core/archive`: removed `ExportProjectJSON`, `Parse`,
  `unwrapEnvelope`, `ExportFullJSON`, `ReadFull`, `ParseFull`,
  `parseFullPlain`, and the cascading unused `FullBackup` / `fullPayload`.
- `internal/core/models`: removed `ToolResultMessage`,
  `ModelCatalog.IsDeprecated`, `TranslationPlan`, `TranslationSegments`, their
  private translation-segmentation helpers/constants, and
  `EventCardsFromLegacyTitles`.
- `internal/core/roleplay`: removed `AllActions` and `allActions`,
  `ActionFromEntryCode`, `ActionFromActID`, `CompareClock`, `ApplyMove`, and
  `ApplyTimeAdvance`; retained the `*WithChars` paths.
- `internal/core/backup`: removed `Document`.
- `internal/core/llm`: removed `SSEDecoder.Done`, `streamState.Summary`,
  `StreamSummary`, and `TrimTail`.
- `internal/core/pccore`: removed `DistillClient.Capabilities`,
  `Client.ReplayEvents`, and `Client.GetTranslationTask`.
- `internal/engine/runtime`: removed `ValidateDistillBinding`,
  `VerifyWorldEvidence`, `Stage`, `RunStages`, `RunResumableStages`, and
  `DeleteRevisionCheckpoint`.
- `internal/engine/workspace`: removed `Service.LoadBodyText` and
  `CoalescedWriter.Invalidate`.
- Views: removed `readerview.Ink`, `settingsview.Slider`,
  `settingsview.CompactSwitch`, `translationview.ValidateGlossaryInput`,
  `writerview.Paper`, and `writerview.SendButton`.

### Removed Forwarding Shells and Migrated Callers

- `internal/kit`: removed `(*PopMenu).Separator`; callers on `*kit.PopMenu`
  now call `kit.HairlineRule()` directly. Native `*ui.Menu.Separator()` calls in
  `libraryview` and `sidebarview` were deliberately preserved.
- `internal/app`: removed `backupCorpusNodeFrom`, `stylePopover`,
  `railSelectionPill`, `workbenchActions`, `replaceCoverEntry`,
  `ExportCurrentProject` (duplicate of private `exportCurrentProject`),
  `appendUnique`, `resetReaderPageCache`, and the `clearFilterCache` wrappers
  on world/corpus controllers. All call sites now use the owning lower-level
  function directly.
- Cross-package callers now use `workspace.LoadBody`, `distill.VerifyFacts`,
  `ui.Column()`, and `kit.PrimaryButtonHeight(...)`.

### Wrappers Intentionally Retained

- Workspace store/body/settings facades enforce the `app -> workspace -> store`
  dependency direction.
- Runtime token-estimation facades keep `app` from importing `internal/core/llm`
  directly.
- `branchesActions.OpenBranch` and view action methods satisfy cross-package
  interfaces.
- `installer.DefaultInstallDir`, `taskrun.Slot.Active`, and `updater.Enabled`
  carry semantic/platform encapsulation rather than pure pass-through.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Packages / internal edges | 48 / 178 | 48 / 178 |
| Configured `golangci-lint` issues | 0 | 0 |
| Strict lint issues (`gocyclo/gocognit >= 15`) | 309 | 307 |
| Unique complexity functions at threshold | 276 | 274 |
| Core max gocognit / core complexity findings | 151 / 127 | 151 / 126 |
| `deadcode` unreachable functions | 82 | 12 |
| Forwarding candidates (`scan_wrappers.go`) | 89 | 72 |
| Test files / test functions | 0 / 0 | 13 / 65 |
| `go build ./...`, `go vet ./...`, `go test -count=1 ./...` | pass (no tests) | pass |
| `go tool frthink arch -v` | pass | pass |

Strict lint breakdown: before `bodyclose=5, errcheck=21, gocognit=267,
gocyclo=9, nilerr=7`; after `bodyclose=5, errcheck=21, gocognit=266,
gocyclo=8, nilerr=7`. Baseline test files contribute 0 strict findings.

### Conventions Adopted

- Add and run baseline tests on the old code before deleting or changing the
  target behavior.
- Keep wrappers only when they enforce an interface, layer boundary, or
  semantic/platform invariant; delete pure argument pass-throughs.
- Use `t.Context()` in tests and keep test helpers under the `gocognit=15` /
  `gocyclo=15` strict gate without `//nolint`.
- When deleting an exported API, migrate every in-repo caller and remove
  cascading private helpers/imports in the same round.

### Deferred / Technical Debt

- Round 2 (resolved in Round 2): 12 remaining unreachable functions in
  `internal/core/distill`
  (`ConfigHash`, `ValidateBinding`, `BuildQuickExtractPrompt`) and
  `internal/core/prompts` (`AgentWritingMessages`, `FromSimple`,
  `WritingPrefixMessages`, `WritingMessages`, `ContinueFragmentMessages`,
  `TranslationMessages`, `TranslationSystemWithGlossary`,
  `PromptAssembly.SourceIDs`, `CharacterBlock`) are parallel/legacy paths and
  were removed in Round 2.
- Round 3: split oversized responsibilities / review package boundaries.
- Round 4: function complexity (highest core function remains `roleplay.SettleTurn`
  at gocognit 151), closure/nil/error cleanup, and handwritten helper cleanup.
- Round 5: pprof/benchmark-driven performance work.
- Pre-existing uncommitted migration from Python `scripts/frthink` to Go
  `cmd/frthink`/`internal/archcheck` remains untouched by Round 1; related
  documentation updates belong to that workstream.

## Round 2 — Completed

### Goal and Boundaries

Consolidate duplicate and parallel prompt and distillation implementations.
Only refactoring: preserve prompt bytes, JSON/wire formats, storage compatibility,
and all user-facing behavior. No boundary redesign, closure/nil cleanup, or
performance work.

### Unique Retained Implementations

- Writing prompts use `prompts.From` -> `prompts.WritingBlocks` ->
  `prompts.FilterBlocks` -> `prompts.WritingPrefixFromBlocks`.
- Translation prompts use `prompts.TranslationWithGlossaryHits` with
  `models.CompileGlossary(...).Match(...)`; this is the same path already used
  by `internal/core/workflow` translation batches.
- Quick Distillation keeps `RunQuick` with private
  `buildQuickExtractMessages` and `BuildQuickSynthesizePrompt`.
- Heavy Distillation keeps `DetectVolumes`, `BuildHeavyPrompt`, and
  `WorkspaceProtocolV1`.
- Verbatim Android prompt-library constants (including P15/P16) remain even
  where their old message-builder helpers were removed.

### Deleted Old / Parallel Implementations

- `internal/core/prompts`: removed `AgentWritingMessages`, `FromSimple`,
  `WritingPrefixMessages`, `WritingMessages`, `ContinueFragmentMessages`,
  `TranslationMessages`, `TranslationSystemWithGlossary`,
  `TranslationWithGlossary`, `PromptAssembly.SourceIDs`, and `CharacterBlock`.
- `internal/core/distill`: removed `ConfigHash`, `ValidateBinding`,
  `BuildQuickExtractPrompt`, and obsolete heavy-workspace definitions
  `HeavyRawRange`, `HeavyRawProduct`, `HeavyMaterialItem`, `HeavyGroup`,
  `HeavyFileMeta`, `HeavyRefCheck`, `HeavyConfig`, `HeavyPipelineVersion`, and
  `ErrCoreUpgradeRequired`.
- `internal/engine/runtime/pccore.go`: migrated `newPCCoreTranslationFunc` to
  the single `TranslationWithGlossaryHits` path. No call sites reference any
  deleted prompt or distillation symbol.
- Removed unused imports/edges: `distill -> strconv` and `prompts -> textutil`.

### Baseline Tests Added Before Production Edits

- Added 3 table-driven baseline files with 22 test functions:
  `internal/core/prompts/baseline_test.go`,
  `internal/core/distill/baseline_test.go`, and
  `internal/engine/runtime/pccore_translation_baseline_test.go`.
- Tests cover empty/nil/zero inputs, error paths, prompt bytes/order, glossary
  cap and longest-first ordering, volume detection, quick prompt budgets,
  checkpoint quota, and evidence verification.
- All tests passed on the pre-deletion code and after the refactor; they use
  `t.Context()`, no sleeps, no skips, and no `//nolint`.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Packages / internal edges | 48 / 178 | 48 / 177 |
| Configured `golangci-lint` issues | 0 | 0 |
| Strict lint issues (`gocyclo/gocognit >= 15`) | 307 | 305 |
| Unique complexity functions at threshold | 274 | 272 |
| Core max gocognit / core complexity findings | 151 / 126 | 151 / 124 |
| `deadcode` unreachable functions | 12 | 0 |
| Forwarding candidates (`scan_wrappers.go`) | 72 | 72 |
| Test files / test functions | 13 / 65 | 16 / 87 |
| `go build`, `go vet`, `go test -count=1`, architecture gate | pass | pass |

Strict lint now: `bodyclose=5, errcheck=21, gocognit=265, gocyclo=7, nilerr=7`.
New baseline test files contribute 0 strict findings.

### Deferred / Technical Debt

- Round 3: responsibility and package-boundary cleanup, oversized files and
  high-coupling cross-package structures.
- Round 4: reduce highest remaining complexity (`roleplay.SettleTurn`,
  gocognit 151), closure/nil/error conventions, and handwritten helper cleanup.
- Round 5: pprof/benchmark-driven memory, lock, and allocation optimization.
- Existing uncommitted Python-to-Go tooling migration remains untouched.

## Follow-up — MyGo Async Settings Reads — Completed

### Goal and Boundaries

Replace hand-managed goroutines, sequence counters, and cache flags in the
settings storage and long-term-rules pages with MyGo
`v1.0.0-beta.15` async primitives. Preserve page copy, loading/results
semantics, silent storage-measurement error handling, and project selection
fallback behavior. No package-boundary redesign, new feature, or new
dependency.

Files changed:

- `internal/app/settings_data.go`
- `internal/app/settings_storage.go`
- `internal/app/settings_rules.go`
- `internal/app/settingsview/data.go`
- `internal/app/app_route.go`
- `internal/app/memory_trim.go`
- `internal/app/settings_async_baseline_test.go` (new)

### Changes

- Storage usage now uses component-owned `ui.NewAsync` with
  `ui.Loading`, `ui.IsPending`, and a local `ui.Errored` boundary. The
  refresh action advances a `ui.Signal` source key, so recalculation keeps the
  previous value visible and reports pending until the new scan lands.
- Long-term rules now load closed-book payloads with `ui.NewAsync`,
  `ui.Loading`, `ui.IsPending`, and `ui.Errored`. Open-session rules still read
  the live session directly. The Async key uses the project list captured by
  the page, not a later shelf reorder, so selection and loading cannot disagree.
- Deleted `archiveController.measureStorage` and its storage cache/run fields;
  deleted `rulesController.world`, `storeCache`, `releaseCache`, `settleCache`,
  all manual cache fields, and the two `memory_trim`/`app_route` cache-settle
  call sites. Two production `go func` blocks were removed in the same change.
- Errors from `workspace.Service.MeasureStorage` retain the old ignored-error
  behavior; the local `ui.Errored` fallback keeps the storage card usable if
  an Async fetch itself fails.

### Baseline Tests Added Before Production Edits

- `internal/app/settings_async_baseline_test.go` covers storage size display
  and recalculation, empty project list, stored rules summary, save refresh,
  and empty summary.
- The two baseline test functions passed against the old implementation before
  production edits. `TestRulesAsyncResetFallsBackToFirstProject` was added
  after independent review to pin the page-snapshot fallback rule.
- No existing test assertions were changed; tests use `ui.NewTester`, no
  `time.Sleep`, and no `//nolint`.

### Independent Review

- Independent review found and verified fixes for two selection-boundary
  issues: `reset()` before fallback selection, and a shelf reorder between the
  captured page projects and the live shelf.
- Review confirmed the local storage error boundary and ignored-error
  behavior. Reopening the storage tab intentionally rescans because the Async
  is component-owned; this removes stale cross-tab cache state and cancels
  result delivery on tab disposal.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Configured lint issues | 0 | 0 |
| Strict lint issues | 277 | 274 |
| Strict gocognit / gocyclo | 238 / 7 | 235 / 7 |
| Unique complexity functions at threshold | 245 | 242 |
| Core complexity findings | 98 | 98 |
| `deadcode` unreachable functions | 0 | 0 |
| Packages / internal edges | 48 / 176 | 48 / 176 |
| Production `go func` occurrences | 57 | 55 |
| Production `ui.NewAsync` | 0 | 2 |
| Production `ui.Loading` | 0 | 2 |
| Production `ui.Errored` | 1 | 3 |
| Production `ui.IsPending` | 0 | 2 |
| Test files / test functions | 37 / 152 | 38 / 155 |
| `go build`, `go vet`, `go test -count=1`, `frthink check`, `arch`, strict lint, `deadcode` | pass | pass |

`lint_baseline.json` was tightened by removing the three now sub-threshold
functions (`settingsPage`, old `world`, and `StorageSection`). Core complexity
is unchanged.

### Conventions Adopted

- Prefer MyGo `ui.NewAsync` for UI-owned one-shot file/network reads; let
  `Loading`, `IsPending`, and `Errored` own loading/error boundaries instead of
  controller-side `busy`/`run`/`cacheFailed` flags.
- Async sources must read only captured/component-stable inputs; pass a
  snapshot slice or explicit signal key when render logic and fetch logic need
  to agree on selection.
- Delete old manual async state and its lifecycle hooks in the same change that
  introduces the MyGo Async owner; do not keep a parallel fallback path.

### Deferred / Technical Debt

- Storage `MeasureStorage` has no context-aware walk, so a tab switch cannot
  interrupt an already-running directory walk. Reopening the tab starts a
  fresh scan because the Async is component-owned; a future cache/service API
  can add cross-tab reuse if profiling shows it matters.
- Cover decoding and provider model/connection fetches still use imperative
  goroutines in `internal/app`; migrate them in a later MyGo async wave after
  measuring UI responsiveness and cancellation behavior.

## Follow-up — Formal Complexity Gate and Roleplay Package Cleanup — Completed

### Goal and Boundaries

Make `gocognit`/`gocyclo` part of the official lint gate without breaking on
existing debt, then clear the remaining complexity hotspots package by package,
starting with `internal/core/roleplay`.

### Changes

- `.golangci.yml`: enable `gocognit` and `gocyclo` at `min-complexity: 15`.
- `cmd/frthink/lint_gate.go` + `lint_gate_test.go`: run `golangci-lint` through
  `go tool frthink check`, compare complexity findings against
  `lint_baseline.json`, fail on new or increased findings, accept improvements,
  and refuse to baseline non-complexity findings.
- `cmd/frthink`: added `lint-tighten` command; `Taskfile.yml` got
  `lint-tighten`; `go tool frthink check` and `task quick/check` enforce the
  baseline.
- `internal/core/roleplay`: cleared all 13 remaining complexity findings by
  extracting cohesive private helpers in `actions.go`, `codec.go`,
  `codec_v1.go`, `engine.go`, `prompts.go`, and `simulation.go`; removed the
  nested `findMatchingOpenBrace` quote-escape loop and duplicate inline loops.
- Added `internal/core/roleplay/roleplay_cleanup_baseline_test.go` before the
  production splits (table-driven behavior tests for world flex decoding,
  v1/v2 archive codecs, normalization/clone isolation, arc conditions,
  character schedules, world bootstrap, map merge, NPC/transition prompts, NPC
  reply parsing, and brace matching).

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Strict lint issues | 292 | 277 |
| Strict gocognit / gocyclo | 251 / 7 | 238 / 7 |
| Complexity functions at 15 | 258 | 245 |
| Core complexity findings | 111 | 98 |
| Official complexity baseline | none | 245 (238 gocognit + 7 gocyclo) |
| Test files / test functions | 35 / 136 | 37 / 152 |
| `internal/core/roleplay` raw lint | 13 complexity | 0 issues |
| Dead code (both modes) | 0 | 0 |
| Packages / internal edges | 48 / 176 | 48 / 176 |
| `max_file_lines` | 699 | 699 |

### Verification

- `go build ./...` and binary build pass; `go vet ./...` passes.
- `go test -count=1 ./...` passes.
- `go tool frthink check` (arch, gofumpt, build, mygo vet, golangci-lint
  baseline gate, tests) passes.
- `go tool frthink check -full` passes including Linux amd64 and Darwin arm64
  cross builds.
- `go tool frthink lint-tighten` lowered the complexity baseline from 258 to
  245 functions (`gocognit=238`, `gocyclo=7`).

### Deferred

- Remaining strict lint is 277 issues: 245 complexity (238 gocognit + 7
  gocyclo), 21 errcheck, 6 nilerr, 5 bodyclose. Next package batches:
  `internal/app` controllers/renderers, `internal/core/pccore`,
  `internal/core/store`, `internal/core/revision`, `internal/core/llm`.

## Round 5 — Completed

### Goal and Boundaries

Use fixed benchmarks and CPU/allocation profiles to identify and optimize only
measured hotspots, with no speculative optimizations. Preserve all exported
APIs, prompt bytes/order, Unicode rune semantics, error behavior, and
concurrency behavior. Performance changes are limited to prompt assembly.

### Baseline Measurements and Profile Findings

Added two fixed-input benchmarks for `runtime.AssembleChatPrompt`:

- Small: baseline prompt input.
- Large: 1500-repeat Chinese body, 40 history messages, and 20 worldbook
  entries, budget 8192.

Benchmark medians before optimization (`-benchtime=500ms -count=3`):

| Case | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Small | 11,707 | 14,569 | 87 |
| Large | 132,930 | 79,166 | 183 |

`r5-cpu-before.prof` showed `SelectBodyRange` at 46.5% cumulative CPU and full
manuscript `utf8.RuneCountInString` at 31.7%; `llm.Estimate` was 16.2%.
`r5-mem-before.prof` showed redundant prompt copies in
`PromptBlock.Rendered`, `WritingPrefixFromBlocks`, and `SystemPrompt`, plus
growth allocations in worldbook collection and block partitioning.

### Measured Optimizations

- `internal/engine/runtime/prompt_assembly.go`: `SelectBodyRange` no longer
  counts every rune before selecting a tail. It derives full-vs-tail from the
  returned `textutil.TailRunes` suffix, preserving Unicode and invalid-input
  behavior.
- `internal/core/prompts/composer.go`: `SystemPrompt` renders directly into a
  pre-sized builder; `WritingPrefixFromBlocks` uses the same renderer while
  skipping user-side blocks and collects only ordered user blocks; worldbook
  collection preallocates only when entries exist and still returns `nil` when
  no entries pass filters.
- Private rendering/partition helpers were extracted to keep all changed and
  adjacent functions under the complexity gate.
- Independent review correctly rejected an initial `promptNeedsFullBody`
  optimization because the fixed benchmarks did not exercise a `Window`; that
  unmeasured code path was removed and left unchanged.

### Behavior Baselines Added

- `internal/engine/runtime/performance_behavior_baseline_test.go`: Unicode tail
  boundaries for Chinese and emoji where byte length exceeds rune count.
- `internal/core/prompts/performance_behavior_baseline_test.go`: exact
  `SystemPrompt` headings/separators/empty blocks and `From` returning `nil`
  when no worldbook entries pass filters.
- Existing `SelectBodyRange`, `SystemPrompt`, and `WritingPrefixFromBlocks`
  assertions were not modified.

### Benchmarks After

Final medians (`-benchtime=500ms -count=3`):

| Case | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Small | 10,581 (-9.6%) | 12,186 (-16.4%) | 77 (-11.5%) |
| Large | 83,372 (-37.3%) | 69,484 (-12.2%) | 166 (-9.3%) |

Final profiles confirm `SelectBodyRange` is no longer a top hotspot. Remaining
CPU is dominated by rune decoding, `llm.Estimate`, and `TailRunes`; remaining
allocations are largely required rendered prompt/body content.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Packages / internal edges | 48 / 176 | 48 / 176 |
| Configured `golangci-lint` issues | 0 | 0 |
| Strict lint issues | 295 | 294 |
| Unique complexity functions at threshold | 263 | 262 |
| Core max gocognit / core complexity findings | 151 / 116 | 151 / 115 |
| `deadcode` unreachable functions (both modes) | 0 | 0 |
| Forwarding candidates (`scan_wrappers.go`) | 72 | 72 |
| Production `go func(` closures | 57 | 57 |
| Test files / test functions / passing packages | 29 / 114 / 17 | 32 / 117 / 17 |
| Benchmarks in repository | 0 | 2 |
| `max_file_lines` / app imports | 699 / 5 / 34 | 699 / 5 / 34 |
| `go build`, `go vet`, `go test -count=1`, architecture gate | pass | pass |

Strict lint is `bodyclose=5, errcheck=21, gocognit=255, gocyclo=7, nilerr=6`;
new test/benchmark files contribute 0 strict findings. No test files or
existing assertions were altered by the performance work.

### Conventions Adopted

- Profile and benchmark fixed workloads before optimizing; only measured
  function paths are eligible for performance changes.
- Preserve Unicode, nil/empty slice, order, and output-byte semantics when
  replacing scans or string assembly.
- Remove any micro-optimization that cannot be tied to measured coverage.
- Clean test binaries left by `-cpuprofile` before generating diffs.

### Deferred / Technical Debt

- `llm.Estimate` and `textutil.TailRunes` remain the main CPU sites in the
  measured prompt-assembly workload; further work needs production-shaped
  benchmarks before changing their rune loops.
- The paged-window `promptNeedsFullBody` path is unmeasured by the current
  benchmarks and was intentionally left unchanged.
- Existing strict lint baseline remains 294, including `roleplay.SettleTurn`
  at gocognit 151 and broader function/interface cleanup outside the five-round
  scope.
- App/Session lifecycle back-references remain the larger follow-up program
  described in `docs/REFACTORING.md`.
- Pre-existing uncommitted Python-to-Go tooling migration remains untouched.

## Follow-up — SettleTurn and decodeArchiveV2 Cleanup — Completed

### Goal and Boundaries

Clean the two highest remaining complexity hotspots requested after the
five-round review: `roleplay.SettleTurn` (gocognit 151) and
`roleplay.decodeArchiveV2` (gocognit 71). Preserve all exported signatures,
validation order, rejection text, mutation/ID order, cloning, fallback
precedence, error values/messages, and wire/storage behavior.

### Changes

- `internal/core/roleplay/settlement.go`: `SettleTurn` is now a phase
  orchestrator over private `turnSettlement`, with the original 1..12 stage
  order preserved. Helpers live in new `settlement_turn_steps.go`.
- `internal/core/roleplay/codec.go`: `decodeArchiveV2` now composes private
  state/session/turn/variant decoders in new `codec_archive_v2.go`, preserving
  `BeforeWorld`/`AfterWorld` precedence, state-ID resolution, `CloneWorld`
  isolation, fallbacks, and `ErrCorruptedArchive` wrapping.
- Added behavior baseline tests before production edits:
  `settlement_turn_baseline_test.go` (16 test functions) and
  `codec_archive_v2_baseline_test.go` (1 table-driven function, 17 cases).
- Independent review approved after removing the trivial
  `resolveEventsAndPlan` pass-through helper.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| `SettleTurn` gocognit | 151 | 1 |
| `decodeArchiveV2` gocognit | 71 | 6 |
| Strict lint issues | 294 | 292 |
| Unique complexity functions at threshold | 262 | 260 |
| Core complexity findings | 115 | 113 |
| Test files / test functions | 32 / 117 | 34 / 134 |
| Dead code (both modes) | 0 | 0 |
| Packages / internal edges | 48 / 176 | 48 / 176 |
| `max_file_lines` | 699 | 699 |

All new helpers and tests are below gocognit/gocyclo 15; test-file strict
findings remain 0. `go build`, `go vet`, `go test -count=1 ./...`, configured
lint, configured strict lint (historical 292 findings), and architecture gate
pass.

### Trade-off / Deferred

- Production LOC increased by 141 lines in the settlement pair and 84 lines in
  the codec pair due to explicit helper boundaries; no one-call pass-through
  wrapper remains in the new settlement helper set.
- Remaining strict baseline is 292 issues; next hotspots include
  `roleplay.ApplyRelationshipChanges`/`MatchPortraitVariant` (same file), UI
  renderers, and `internal/core/pccore`.

## Follow-up — applyRelationshipChanges and MatchPortraitVariant Cleanup — Completed

### Goal and Boundaries

Clean the two remaining high-complexity helpers in
`internal/core/roleplay/settlement.go`: `applyRelationshipChanges`
(gocognit 33) and `MatchPortraitVariant` (gocognit 40). Preserve exported
signatures, trim/validation order, signed net-sum/Reason/first-seen order
semantics, edge creation, summary text, portrait precedence
(explicit > mood > statusTags > text), error text, and nil/slice behavior.

### Changes

- `applyRelationshipChanges` now composes private
  `relationshipDimensionsByID` (MaxStep/Min/Max defaults),
  `mergeRelationshipChanges` (trim, endpoint/dimension validation, signed
  net-sum merging, first non-empty Reason, first-seen order), and
  `applyMergedRelationshipChanges` (max-step/bounds checks, edge creation,
  summaries, applied output).
- `MatchPortraitVariant` now composes explicit matching, normalized term
  matching (label/id/trigger precedence), and text fallback helpers; the
  nested `matchTerm` closure was removed.
- Added `settlement_helpers_baseline_test.go` (2 table-driven test functions)
  and verified it on the old implementation before refactoring: empty changes
  preserve an existing graph, zero net delta still applied without summary,
  merge/order/reason precedence, default limits, negative max-step,
  out-of-range rejection, invalid endpoints/unknown dimension; portrait empty
  variants, explicit id/label/unknown, mood/tag/trigger/id matches, priority,
  and text fallback.
- Independent review approved with no blocking findings; the low-severity test
  coverage suggestion (existing edges on empty changes, zero net delta) was
  applied to the new baseline test file only.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| `applyRelationshipChanges` gocognit | 33 | below 15 |
| `MatchPortraitVariant` gocognit | 40 | below 15 |
| Strict lint issues | 292 | 290 |
| Strict gocognit findings | 253 | 251 |
| Unique complexity functions at threshold | 260 | 258 |
| Core complexity findings | 113 | 111 |
| Dead code (both modes) | 0 | 0 |
| Packages / internal edges | 48 / 176 | 48 / 176 |
| Test files / test functions | 34 / 134 | 35 / 136 |
| `max_file_lines` | 699 | 699 |

All new helpers are below gocognit/gocyclo 15 and test-file strict findings
remain 0. `go build`, `go vet`, `go test -count=1 ./...`, configured lint,
strict lint (290), `deadcode`, and architecture gate pass.

### Trade-off / Deferred

- Production LOC in `settlement.go` increased 280 -> 315 (+35) due to explicit
  helper boundaries; no one-call pass-through helper remains.
- Remaining strict baseline is 290 issues; next hotspots include other
  `roleplay` codec/prompt functions, UI renderers, and `internal/core/pccore`.

## Round 4 — Completed

### Goal and Boundaries

Clean up internal code details after the Round 3 boundaries stabilized:
reduce measured high-complexity functions, remove a closure with four captured
values, replace a handwritten dedupe helper with the standard library, and fix
reproduced nil-slice/error-convention hazards. No exported signatures, prompt
text, error values, wire/storage formats, concurrency semantics, or performance
optimizations changed.

### Complexity and Readability Changes

- `internal/core/models/writing_plan.go`: split `NormalizePlanStages` (49) into
  stage defaulting, field normalization, and share-rebalancing helpers.
- `internal/core/distill/evidence.go`: split `VerifyFacts` (44) into per-fact
  verification, knower checks, conflict/dependency resolution, and summary
  helpers while preserving diagnostic wording and order.
- `internal/core/prompts/composer.go`: split `From` (44) into skill, corpus,
  worldbook, and summary-hash helpers.
- `internal/core/roleplay/prompts.go`: split `BuildDirectorMessages` (51);
  private prompt-section helpers live in same-package
  `director_prompt_helpers.go` so the original file stays under the 700-line
  ratchet.
- `internal/core/roleplay/simulation.go`: split `FilterRoleplayWorldbook` (42)
  into character-set, mount, and trigger helpers.
- `internal/core/pccore/patch.go`: split `BuildVerifiedPatch` (57) into a
  builder and chunk/merge/stat helpers.
- `internal/core/llm/openai_responses_complete.go`: split `performComplete`
  (49) into request retry, decode, content/tool-call extraction, finish-reason,
  and usage-reporting helpers.
- `internal/engine/runtime/prompt_assembly.go`: split `AssembleChatPrompt` (43)
  into source, style-skill, history, prefix, and finish helpers.

### Closure, Nil, and Standard-Library Cleanup

- `internal/core/llm/stream_recovery.go`: replaced the `go func()` closure in
  `RecoverStream` with explicit `runRecoverStream`, preserving context,
  backoff, retry, error delivery, and channel-close behavior. The closure also
  dropped below the complexity threshold (`21 -> <15`).
- `internal/core/llm/client.go`: replaced handwritten map filtering/dedupe in
  `dedupeSortedStrings` with `slices.Clone/DeleteFunc/Sort/Compact`, preserving
  input immutability, ordering, empties, and non-nil empty output.
- `internal/core/workflow/style_learning.go`: optional missing string arrays
  now return non-nil empty slices, so style checkpoint JSON uses `[]` instead
  of `null`; `SanitizeStyleCheckpoint` was restructured to remove the
  `nilerr` finding without changing rollback behavior.
- Added baseline tests for every target before production edits. The two
  style-learning nil JSON regressions were run first against the old code and
  reproduced the old `null`/nil behavior before the fix.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Packages / internal edges | 48 / 176 | 48 / 176 |
| Configured `golangci-lint` issues | 0 | 0 |
| Strict lint issues | 305 | 295 |
| Unique complexity functions at threshold | 272 | 263 |
| Core max gocognit / core complexity findings | 151 / 124 | 151 / 116 |
| `deadcode` unreachable functions (both modes) | 0 | 0 |
| Forwarding candidates (`scan_wrappers.go`) | 72 | 72 |
| Production `go func(` closures | 58 | 57 |
| Test files / test functions / passing packages | 20 / 97 / 16 | 29 / 114 / 17 |
| `max_file_lines` / app imports | 699 / 5 / 34 | 699 / 5 / 34 |
| `go build`, `go vet`, `go test -count=1`, architecture gate | pass | pass |

Strict lint breakdown changed from `bodyclose=5, errcheck=21, gocognit=265,
gocyclo=7, nilerr=7` to `bodyclose=5, errcheck=21, gocognit=256, gocyclo=7,
nilerr=6`. New test files contribute 0 strict findings.

### Conventions Adopted

- Split high-complexity functions into cohesive private helpers only when each
  helper carries real logic; keep every new helper below `gocognit/gocyclo=15`.
- Keep test functions below the same complexity gate by moving repeated setup
  and assertions into focused test helpers without changing assertions.
- Move private helpers to a same-package file when needed to preserve the
  file-line ratchet; do not add packages or exported APIs.
- Prefer standard-library slice/map operations over handwritten equivalents.
- For nil/JSON hazards, reproduce the old behavior in a test before changing
  the output convention.

### Deferred / Technical Debt

- Round 5: pprof/benchmark-driven memory, lock, and allocation optimization.
- Highest remaining core function remains `roleplay.SettleTurn` at gocognit 151;
  broader function-complexity work continues to be tracked for later cleanup.
- Remaining strict lint baseline is 295 issues, including 256 gocognit,
  21 errcheck, 7 gocyclo, 6 nilerr, and 5 bodyclose findings.
- App/Session lifecycle back-references (23 backrefs, 34 session `*App`
  parameters, 85 session methods) remain outside this round's scope.
- Existing uncommitted Python-to-Go tooling migration remains untouched.

## Round 3 — Completed

### Goal and Boundaries

Move prompt-policy decisions out of the UI shell, narrow workspace-root access
inside runtime, and decompose oversized app/session state structs into cohesive
embedded state owners. Preserve prompt bytes, wire/storage formats, error
behavior, UI copy, and promoted field access. No controller lifecycle redesign,
closure/nil cleanup, or performance work.

Before the round snapshot, removed the test-only `models.MatchGlossary` helper
and migrated its baseline test to `models.CompileGlossary(entries).Match(...)`;
this cleared the last unreachable function reported by `deadcode ./...`
without `-test` while preserving assertions.

### Responsibility and Boundary Changes

- Added `internal/engine/runtime/writing_policy.go` as the runtime-owned
  prompt-policy boundary: `WritingInstructionReset`,
  `WritingInstructionsCustomized`, `ResetWritingInstructions`,
  `WritingPOVNote`, and `RevisionCharacterVoices`.
- `internal/app/settings_writing.go` and `writer_chat_reply.go` now call the
  runtime policy functions. Removed the duplicated customization predicate,
  reset assignments, active-character voice mapping, and POV composition, plus
  the app production import of `internal/core/prompts`.
- `StyleCheckpointStore` and `RevisionCheckpointStore` now read
  `workspace.Service.Root()` instead of accessing `Store().Root`; nil and
  uninitialized workspaces keep returning `nil`.
- Retained `workspace.Service.Store()` as the narrow raw-store bridge required
  by PC Core server construction and tests, and clarified that contract in its
  doc comment. `pccore.go` remains unchanged.
- Decomposed direct state fields while preserving every promoted field name:
  `App` embeds `appControllers` and `appLifecycleState`; `sessionStreamState`
  embeds buffer, estimate, generation, and cache state; `sessionReader` embeds
  prefix, search, anchor, cache, and display state. `NewSession` still
  initializes `tokenCache` to an empty map.

### Baseline Tests Added Before Caller Migration

- Added 4 table-driven baseline files with 10 test functions:
  `internal/app/session_baseline_test.go`,
  `internal/app/settings_prompt_baseline_test.go`,
  `internal/engine/runtime/checkpoint_store_baseline_test.go`, and
  `internal/engine/runtime/writing_policy_baseline_test.go`.
- Coverage includes zero/empty/nil inputs, prompt overview rendering, checkpoint
  roots/key safety/corrupt data, instruction defaults and reset isolation, POV
  branch parity, disabled characters/groups, voice trimming, and ordering.
- All tests passed before migrating production callers; no existing assertions
  changed. New tests add 0 strict findings, no skips, sleeps, or `nolint`.

### Metrics

| Metric | Before | After |
| --- | ---: | ---: |
| Packages / internal edges | 48 / 177 | 48 / 176 |
| Configured `golangci-lint` issues | 0 | 0 |
| Strict lint issues (`gocyclo/gocognit >= 15`) | 305 | 305 |
| Unique complexity functions at threshold | 272 | 272 |
| Core max gocognit / core complexity findings | 151 / 124 | 151 / 124 |
| `deadcode` unreachable functions (both modes) | 0 | 0 |
| Forwarding candidates (`scan_wrappers.go`) | 72 | 72 |
| Test files / test functions | 16 / 87 | 20 / 97 |
| `App` / `sessionReader` / `sessionStreamState` direct fields | 56 / 52 / 34 | 33 / 10 / 17 |
| `app` business-core / internal imports | 6 / 35 | 5 / 34 |
| `go build`, `go vet`, `go test -count=1`, architecture gate | pass | pass |

Strict lint breakdown remains `bodyclose=5, errcheck=21, gocognit=265,
gocyclo=7, nilerr=7`. Architecture gate reports 16 passing test packages,
`app_methods=135`, `session_methods=85`, `session_app_params=34`,
`app_backrefs=23`, and `max_file_lines=699`.

### Conventions Adopted

- Put cross-package prompt-policy decisions in the engine runtime boundary;
  keep app/UI code focused on state, rendering, and user actions.
- Use the nil-safe `workspace.Root()` accessor for storage-root needs; reserve
  `workspace.Store()` for the PC Core construction/test bridge.
- Reduce oversized state structs through cohesive embedded state owners rather
  than renaming promoted fields or rewriting call sites.
- Add and pass baseline tests for a new cross-package boundary before migrating
  its callers.

### Deferred / Technical Debt

- Round 4: closure/nil/error cleanup, standard-library replacements, and
  complexity reduction; highest core function remains `roleplay.SettleTurn`
  at gocognit 151.
- The broader App/Session lifecycle program remains out of scope for Round 3:
  23 app back-references, 34 session `*App` parameters, and 85 session methods
  remain for later boundary work.
- Round 5: pprof and benchmark-driven memory, lock, and allocation optimization.
- Existing uncommitted Python-to-Go tooling migration remains untouched.
