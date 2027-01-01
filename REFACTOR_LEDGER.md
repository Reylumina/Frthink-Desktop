# Refactor Ledger

## Current State

- Cycle 1 five-round refactor and follow-ups complete. Cycle 2 Rounds 1-5
  complete. Cycle 3 complete: Round 1 replaced view action callbacks with
  controller-implemented narrow interfaces and fixed `RunQuick` resume; Round 2
  completed a root-cause core/engine refactor, reducing core findings 95 -> 17
  and engine findings 16 -> 0; Round 3 cleared the remaining production
  complexity findings (core 17, app 63, kit/updater/install/filedialog/
  plaintext 13) and removed home-grown standard-library substitutes. Cycle 4
  Round 1 completed the gate-tool self-hosting refactor and reactive UI
  closure: strict lint 8 -> 0, `app_invalidates` 1 -> 0, `view_func_props`
  6 -> 0, and the worktree `go.sum` is LF-normalized (`go mod tidy -diff`
  passes).
- Toolchain: Go `1.27.5` (`CGO_ENABLED=0`, Windows amd64), MyGo
  `v1.0.0-beta.20`; cycle 2 baseline commit `a8d016e`.
- Metrics source of truth: `METRICS_BASELINE.json`. Current gates: configured
  lint 0 issues and strict lint 0 issues, deadcode 0, reachable vulnerabilities
  0, tests 54 files / 210 functions / 21 packages, forwarding candidates 55,
  session methods 80, app invalidations 0, `view_func_props` 0, max file lines
  714.

## Standing Conventions

- Add passing baseline tests on old code before refactoring; never weaken
  assertions. Fix confirmed bugs in separate commits with regression tests.
- Keep one implementation; delete old branches, callers, helpers, and configs in
  the same change. Keep wrappers only for interface, layer, or platform
  boundaries; no argument pass-through shells.
- Enforce the four-layer inward dependency direction through `tools/frthink`
  and `internal/archcheck/arch_budget.json`; put shared dependency rules only
  there, not in `.golangci.yml` `depguard`.
- Keep functions at `gocognit` / `gocyclo` <= 15 unless a ratcheted baseline
  entry is reduced explicitly; move private helpers to a same-package file when
  needed to preserve the file-line ratchet.
- Prefer standard-library `slices`, `maps`, `cmp`, `errors.Join`, `new(expr)`,
  `sync.WaitGroup.Go`, `context.AfterFunc`; return `ErrNotFound` instead of
  `(nil, nil)`, wrap with `%w`, test with `errors.Is` / `errors.As`; encode
  empty collections as `[]` / `{}` rather than `null`.
- Use MyGo `ui.Store` + `ui.ForStore` for collections, `ui.DynamicOn` for
  key-scoped regions, `ui.NewSelector` / writable `ui.NewMemo`, and
  `ui.NewAsync` with `Loading` / `Errored` / `IsPending` for UI-owned reads.
- UI tests: `ui.NewTester` with `Tester.Untracked()`; asynchronous flows use
  `testing/synctest` and the Tester virtual clock, timers use `ui.Context.After`
  (advanced by `tt.Advance`), no `time.Sleep`; pixel tests call
  `ui/golden.ResetTextFonts`.
- Data tests: table-driven nil / empty-slice / empty-map / zero-value / error
  branches; Golden Files lock config, project payload, and PC Core JSON samples.
- Background goroutines are owned by their starter and cancel through
  `context.Context` / `ui.OnCleanup`; UI updates marshal through `App.Update` or
  `writeSignal`.

## Round 1 — Dead Code and Forwarding Shells

- Goal: delete unreachable code and pure pass-through wrappers; preserve
  prompts, JSON, archives, storage, and behavior.
- Baseline: 13 `baseline_test.go` files / 65 test functions added first.
- Deletions: `kit` hold-confirm/split helpers and dead style helpers; archive
  legacy JSON/full-backup helpers; models legacy translation/tool-result
  helpers; roleplay unused action/time helpers; backup `Document`; LLM dead SSE
  summary helpers; pccore unused client methods; runtime/workspace dead
  helpers; view unused helpers. Removed app forwarding shells and migrated
  callers to `workspace.LoadBody`, `distill.VerifyFacts`, `ui.Column`, and
  `kit.PrimaryButtonHeight`.
- Outcome: deadcode 82 -> 12 functions; forwarding candidates 89 -> 72; strict
  lint 309 -> 307; state recorded in `METRICS_BASELINE.json`.

## Round 2 — Duplicate and Parallel Implementations

- Goal: keep one prompt/distillation implementation while preserving prompt
  bytes, glossary order, budgets, checkpoints, and wire formats.
- Baseline: 3 test files / 22 test functions added first.
- Retained: `prompts.From -> WritingBlocks -> FilterBlocks ->
  WritingPrefixFromBlocks`; `TranslationWithGlossaryHits` with compiled
  glossary matching; `distill.RunQuick` and the existing heavy workspace path.
- Deletions: duplicate prompt builders (`AgentWritingMessages`, `FromSimple`,
  older writing/translation builders, `CharacterBlock`, etc.); duplicate
  distillation helpers and obsolete heavy-workspace types; unused
  `distill -> strconv` and `prompts -> textutil` edges.
- Outcome: deadcode 12 -> 0; strict lint 307 -> 305; internal edges 178 -> 177.

## Round 3 — Responsibilities and Package Boundaries

- Goal: move prompt policy out of the UI shell, narrow runtime workspace-root
  access, and split oversized app/session state owners without changing API,
  copy, or persistence behavior.
- Added `engine/runtime/writing_policy.go` for prompt-policy functions; removed
  duplicated app policy code. Split app/session state into cohesive embedded
  owners and added baseline tests for moved behavior.
- Outcome: layer-boundary checks pass; metrics and later cleanup targets
  recorded in `METRICS_BASELINE.json`.

## Round 4 — Internal Details and Standards

- Goal: reduce complexity hotspots, closures, and handwritten helpers; align
  nil/error conventions without changing exported signatures or wire formats.
- Changes: split `NormalizePlanStages`, `VerifyFacts`, `prompts.From`,
  `BuildDirectorMessages`, `FilterRoleplayWorldbook`, `BuildVerifiedPatch`,
  OpenAI Responses complete path, and `AssembleChatPrompt`; replaced the LLM
  recovery closure with `runRecoverStream`; replaced handwritten dedupe with
  `slices`; normalized style-learning optional arrays to non-nil `[]`; added
  regression tests first for the two reproduced `null`/nil JSON hazards.
- Outcome: strict lint 305 -> 295; unique complexity functions 272 -> 263;
  production `go func` 58 -> 57.

## Round 5 — Data-Driven Performance

- Goal: optimize only measured prompt-assembly hotspots on fixed small/large
  benchmarks; preserve Unicode, ordering, nil/empty slices, and output bytes.
- Changes: `SelectBodyRange` derives the full-vs-tail decision from the
  selected suffix instead of counting the whole manuscript; prompt renderers
  write into pre-sized builders; worldbook collection preallocates only when
  entries exist. An unmeasured window path optimization was rejected in review.
- Outcome: small benchmark -9.6% ns/op / -16.4% B/op; large -37.3% ns/op /
  -12.2% B/op. Strict lint 295 -> 294; unique complexity 263 -> 262.

## Follow-ups — Completed

- **SettleTurn and decodeArchiveV2**: split into stage/decoder helpers with
  baseline tests; `SettleTurn` gocognit 151 -> 1, `decodeArchiveV2` 71 -> 6;
  strict lint 294 -> 292; tests 32/117 -> 34/134.
- **Relationship and portrait cleanup**: split
  `applyRelationshipChanges` (33) and `MatchPortraitVariant` (40) with
  baseline tests; strict lint 292 -> 290; tests 34/134 -> 35/136.
- **Formal complexity gate and roleplay cleanup**: enabled
  `gocognit`/`gocyclo` at 15 with `lint_baseline.json`, added
  `lint-tighten`, cleared 13 roleplay findings; strict lint 290 -> 277;
  tests 35/136 -> 37/152.
- **MyGo async settings reads**: replaced manual storage/rules caches and
  goroutines with `ui.NewAsync` + `Loading`/`Errored`/`IsPending`; added
  `settings_async_baseline_test.go`; strict lint 277 -> 274 (complexity 242).
- **MyGo beta.20 alignment and gate hardening**: upgraded MyGo and `x/net`,
  moved the pure-Go gate to `tools/frthink`, enabled
  `bodyclose`/`exhaustive`/`nilerr`/`unconvert`, wired `Updater.JudgeStart`,
  `SplitElement.Label`, `Tester.Untracked()`, and `golden.ResetTextFonts`;
  tightened ratchets.
- **Go 1.27.5 toolchain and test/doc alignment**: raised the `go.mod` minimum
  to `1.27.5` (clearing the five reachable stdlib findings); async settings
  tests now use `testing/synctest` instead of wall-clock polling; added Golden
  File coverage for config, project payload, and PC Core JSON; refreshed and
  trimmed Markdown docs.
- **Enhanced runner complexity cleanup**: split `NewEnhancedRunnerFromCaller`
  (gocognit 56) into request-mapping, context-composition, and step-conversion
  helpers with a baseline test; complexity ratchet 242 -> 241, core max
  cognitive 56 -> 47 (`(*Store).SaveBodyWindow`), tests 158 -> 159.
- **Session and reader capability boundary**: replaced `*App` parameters on
  Session body, streaming, checkpoint and insert paths plus all reader methods
  with `sessionBodyHost`/`sessionNotifyHost`/`sessionSignalHost`/`readerHost`
  interfaces; removed `sessionReader.app`; `app_backrefs` 23 -> 19,
  `session_app_params` 34 -> 15, `app_methods` held at 135. Ratchets tightened.
- **Chat and generation capability boundary**: moved per-book reply/thinking
  disclosure, selection, withdrawn turns and chat/agent revision signals into
  `Session`; moved runtime agent mode and active-agent selection into
  `settingsService`; replaced all remaining `Session` `*App` parameters with
  narrow generation/stream/config/effects ports; moved writer split layout and
  provider usability to their owning controllers. `app_backrefs` 19 -> 18,
  `session_app_params` 15 -> 0, `session_methods` 85 -> 83, `app_methods` held
  at 135. Ratchets tightened.
- **Translation capability boundary**: replaced every `sessionTranslator` `*App`
  parameter with narrow config/effects/save/document ports; moved translation
  tasks under lifecycle state; moved bubble translation orchestration from the
  session translator back to writer UI; replaced the translation page
  controller's concrete `*App` field with a capability host. `app_backrefs`
  18 -> 17, `session_app_params` stayed 0, `session_methods` stayed 83,
  `app_methods` held at 135. Ratchets tightened.
- **App controller host extraction**: removed concrete `*App` fields from all
  fourteen controllers (palette, universe, roleplay, archive/backup, shared
  sources, corpus, updater, skills, shelf, providers, settings, world, writer
  and PC Core) and replaced sibling-controller lookups with explicit narrow
  ports; moved session and lifecycle state behind embedded state structs,
  promoted `settingsDocument` from `settingsService`, moved
  `mergeImportedSettings` into the archive controller, and replaced
  `chatMarkdownTheme` with a shared function; replaced cross-controller
  `fullImportBusy` access with a shared import-state object and narrowed
  signal helpers to `signalPoster`. Follow-up replaced the port `fn*` mirrors
  with shared `appRuntime` state plus reusable capability interfaces; port
  field counts dropped from 38/40/28/22/19/9 to 13/11/11/11/8/4.
  `app_backrefs` 17 -> 0, `app_methods` 135 -> 127, `max_file_lines`
  699 -> 714 (budget 800).
- **Sidebar and navigation ownership**: moved nav rendering and task/context
  composition into `sidebarview`, deleted `internal/app/nav.go`; wired the
  task registry directly into the sidebar (dropping unused return values on
  `RequestCancel`/`ClearFinished` while retaining request-cancel semantics);
  moved trash/shelf/update actions into `shelfController` and
  `updateController`, the appearance cycle button into `appearanceController`,
  chapter filtering into `sessionReader`, and rail/chapter/task state into
  `sidebarController`; moved page/sidebar invalidation and `bumpSignal` to the
  embedded lifecycle state, and made manuscript chapter navigation package
  helpers instead of `App`/`Session` methods. `app_files` 105 -> 104,
  `app_methods` 127 -> 96, `session_methods` held at 83.
- **Reader and manuscript ownership**: extracted `readerController`
  (reading-page entry, props, meta line and dark-page theme) and
  `manuscriptController` (full-screen manuscript page, shared editor,
  find/replace, chapter jump and edit helpers); moved typography and font
  derivation to `settingsService`, layout metrics to `appLifecycleState`,
  `ProviderRuntime` to the lifecycle state, and the writer overflow-menu and
  workbench-heading helpers onto `writerController`; removed the
  `deskViewActions` capability and `writerController.RenderEditor` forwarding
  (the split manuscript sidebar now receives the editor directly from
  `manuscriptController`). `app_methods` 96 -> 65, `app_files` 104,
  `session_methods` held at 83.

## Cycle 2 — Round 1: Baseline Lock and Forwarding-Shell Cleanup

- Goal: make the baseline reproducible from a clean tracked checkout and delete
  only reviewed pass-through shells without changing exported behavior.
- Baseline: 48 packages, 176 internal edges, `app_backrefs=0`,
  `session_app_params=0`, deadcode 0, 241 strict complexity findings, Go
  `1.27.5`, MyGo `v1.0.0-beta.20`; `-race` unavailable on this Windows setup.
- Gate lock: restored the tracked `.golangci.yml` with the standard linters plus
  `bodyclose`, `exhaustive`, `gocognit`/`gocyclo` at 15, `gocritic`,
  `interfacebloat`, `misspell`, `modernize`, `nilerr`, `revive`, and
  `unconvert`; normalized text files to LF in `.gitattributes` so Windows
  checkouts do not break `gofumpt` or byte-level Golden comparisons.
- Baseline test: added `TestBaselineCorpusActions` and ran it against the old
  implementation before moving corpus actions onto their implementations.
- Baseline repair: MyGo beta.20 vet exposed three store writes during view
  rendering. Root cause was `AppSettings.Normalize` defaulting `Agents` only
  when nil (an explicit empty slice stayed empty), plus duplicate legacy
  migration helpers called from `skillsController.workspace`. Normalization now
  enforces the non-empty agent invariant, legacy migration stays at the
  settings construction/replacement boundary, and the view/accessor repair
  writes are deleted. Added `TestAppSettingsNormalizeAgentDefaults` (reproduced
  failing on the old code) and `TestBaselineNewSettingsMigratesLegacyCollections`;
  no CLI or module version binding was added.
- Deletions: removed 17 pure forwarding shells: `kit.PopoverBase`,
  `checkPayloadPresent`, `readerFontFamily`, `shortcutsCard`, the three
  `Session` runtime delegates, and ten `corpusController` exported-to-private
  delegates. All callers now use `ui.PopoverBase`,
  `workspace.CheckPayloadPresent`, `runtime.WithdrawFrom`/`RestoreMessages`/
  `KeepOnlySelectedVariant`, and the corpus implementations directly.
- Docs: replaced nonexistent Taskfile commands with the pure-Go
  `go run ./tools/frthink` gate commands.
- Outcome: forwarding candidates 72 -> 55; `session_methods` 83 -> 80
  (architecture ratchet tightened); tests 38/160 -> 41/163; MyGo vet issues
  3 -> 0; configured lint 0 issues; strict lint 241 (no regression); deadcode
  0; build, vet, architecture and tests pass; reachable vulnerabilities 0.

## Cycle 2 — Round 2: Duplicate and Parallel Implementations

- Goal: keep one implementation for duplicated UI/format helpers and remove
  legacy whole-page invalidation where existing signals already own the state.
- Baseline tests: added responsive page-title ramp cases, SHA-256 standard
  vectors, and UI tests for error-banner show/clear, routed navigation,
  close-project return, and shelf refresh before changing the paths.
- Deletions and replacements:
  - four copies of page-title responsive sizing now use one
    `kit.PageTitleSizeStyle`; title tracking comes from
    `design.TypeTitleTracking`;
  - three SHA-256 string helpers now use `models.SHA256Hex`; workflow/app
    callers use the model helper without adding package edges;
  - the error banner is a persistent `ui.Signal[string]` with a local
    `ui.Dynamic` region instead of bumping `app.rev`; route changes rely on the
    router path signal, and `CloseProject` / `RefreshProjects` rely on existing
    shelf stores, memos and sidebar invalidation.
- Outcome: `app_invalidates` 6 -> 1 (architecture ratchet tightened); duplicate
  page-title helpers 4 -> 1; SHA-256 helpers 3 -> 1; tests 41/163 -> 44/169;
  strict lint 241 (no regression); full gate and cross-builds pass.

## Cycle 2 — Round 3: View Interfaces and Boundary Cleanup

- Goal: narrow view callback surfaces and remove legacy view-only paths that no
  caller constructs.
- Baseline test: added a token-usage card rendering test before changing its
  injected callbacks.
- Changes:
  - replaced seven `settingsview.UsageProps` function fields with one
    `UsageSource` interface (`Snapshot`/`Reset`); the view composes the pure
    `usagechart` package directly while the app adapter owns only the state
    snapshot and reset action;
  - removed the never-constructed `worldview.ConflictProps` /
    `RenderConflictDialog` legacy modal path while keeping `conflictRow` used by
    the active heavy-review workspace and `FilterPatchByConflicts` used by the
    apply path;
  - independent review caught a regression where translation source-save
    failures relied on `Error` implicitly invalidating the page. Both
    `applySource` and `SyncFromBody` now bump the translator revision explicitly;
    `TestSyncFromBodyFailureBumpsTranslationRevision` reproduces the path.
- Outcome: `view_func_props` 154 -> 142 (architecture ratchet tightened);
  strict complexity findings 241 -> 240 (`gocognit` 234 -> 233, `gocyclo` 7);
  `UsageCard` complexity 35 -> 21; tests 44/169 -> 45/171; full gate and
  beta.20 vet pass.

## Cycle 2 — Round 4: Internal Details and Complexity Cleanup

- Goal: lower the largest pure-core complexity hotspots and remove long-lived
  closure-based control flow without changing persisted formats, prompt bytes,
  or checkpoint semantics.
- Baseline tests added first:
  - `internal/core/store/body_window_baseline_test.go`: 8 tests covering invalid
    parameters/project ids, empty metadata, multi-page reload, prefix
    preservation and chapter merge, obsolete page cleanup, unchanged-page skip,
    legacy unhashed prefix, and corrupted metadata (`ErrCorrupted`);
  - `internal/core/revision/prompt_baseline_test.go` with
    `testdata/prompt_full.golden.txt`: locks byte-identical prompt output,
    default/neighbor/POV branches, and `normalizeRules` dedupe/truncation/count/
    total limits;
  - `internal/core/distill/quick_run_baseline_test.go`: full pipeline, reread
    quota path, quota exhaustion, caller failure, cancellation and resume
    behavior; all tests pass `t.Context()`.
- Changes:
  - split `(*Store).SaveBodyWindow` (cognitive 47) into range/hash/page/meta/
    cleanup helpers in `internal/core/store/body.go`; behavior unchanged
    (legacy prefix keeps no hashes, unchanged pages still skip writes, chapters
    stay stably sorted);
  - split `revision.buildUserPrompt` (cognitive 46) into header/mode/reference/
    rule/sentence/neighbor/output helpers; Golden output stayed byte-identical;
  - extracted the two long-lived closures and the stage steps from `RunQuick`
    (`runQuickExtract`/`Filter`/`Reread`/`Synthesize`, `notifyQuick`,
    `failQuickRun`) into `internal/core/distill/quick_run.go`; `RunQuick`
    dropped from cognitive 44 to 18 and moving helpers to a sibling file kept
    `max_file_lines` at 714.
- Outcome: strict lint 240 -> 238 (`gocognit` 233 -> 231, `gocyclo` 7);
  unique complexity functions 240 -> 238; core complexity findings 97 -> 95;
  core max cognitive 47 (`SaveBodyWindow`) -> 43
  (`MergeWorldRefreshSnapshot`); `lint_baseline.json` re-tightened to 238;
  tests 45/171 -> 48/188 across 20 packages; deadcode 0; full gate,
  cross-builds, govulncheck and beta.20 vet pass.
- Deferred bug (recorded only, not fixed in this round): `RunQuick` resets
  `Checkpoint.Status` to `"running"` before checking whether the input
  checkpoint is already completed; a completed checkpoint with `Filtered == nil`
  also re-runs filtering and rewinds `Stage` to 3. Observed while adding the
  no-call resume baseline test; fix in a dedicated commit with a regression
  test.

## Cycle 2 — Round 5: Data-Driven Evidence Verification Performance

- Goal: optimize only a measured hotspot, preserving every public signature,
  verification field, diagnostic string and checkpoint output.
- Measurement: added `BenchmarkVerifyFacts` in
  `internal/core/distill/evidence_performance_baseline_test.go` (2,000 unique
  manuscript segments with 32 verified facts, `-benchmem -count=3`). Baseline
  median: `6,226,995 ns/op`, `3,455,075 B/op`, `195 allocs/op`. The repeated
  cost was `VerifyFacts` recomputing `utf16Len(body)` and the full-manuscript
  SHA-256 (plus string-to-byte conversion) once per fact.
- Changes:
  - added `fingerprintBody` / `bodyFingerprint` and an internal
    `verifyQuoteWithBody` / `verifyFactsWithBody` path; `VerifyFacts` now
    computes the body length and SHA-256 once per call and reuses them for
    every fact;
  - `VerifyFacts` returns early for an empty fact slice without hashing the
    body; candidate filtering keeps calling `VerifyQuote` so the exported
    single-quote entry stays reachable (deadcode remains 0); exported
    `VerifyQuote` / `VerifyFacts` signatures and results are unchanged.
- Outcome: after `-benchmem -count=3` median `1,951,057 ns/op` (-68.7%),
  `147,744 B/op` (-95.7%), `102 allocs/op` (-47.7%); existing distill baseline
  tests (including `VerifyQuote`/`VerifyFacts` goldens) pass; strict lint 238
  unchanged; tests 49 files / 188 functions; full gate, cross-builds,
  govulncheck, deadcode and beta.20 vet pass.
- Scope note: no UI redraw or goroutine-ownership path had a measured
  regression this round, so none was changed.

## Cycle 3 — Mega Refactor: View Actions, Complexity, and RunQuick Resume

- Goal: converge the remaining structural debt in one coordinated pass:
  eliminate view action callback props, split the largest app complexity
  hotspots, fix the recorded `RunQuick` resume defect, and keep behavior,
  copy, wire formats and tests unchanged.
- Coordination: pre-change working tree snapshotted outside the repo; three
  parallel subagents worked on disjoint whitelists (`settings/PC Core`,
  `world/worldview`, `writer/roleplay/stylelib`); the orchestrator owned the
  `RunQuick` fix, root configs, gates and final metrics.
- Changes:
  - `settingsview` Props function fields 75 -> 0: new narrow action interfaces
    in `settingsview/actions.go` and `pccore_remote.go`, implemented directly
    by `settingsController`, `archiveController`, `rulesController`,
    `providersController`, `pcCoreController` and `appearanceController`;
    duplicate summary callbacks were merged and no forwarding-adapter structs
    were added;
  - `worldview` Props function fields 67 -> 6; the remaining six are read-only
    data getters (`IndexRow.Selected`, `IndexPane.Items/Item`, detail
    `TitleValue`). New interfaces in `worldview/actions.go` are implemented by
    `worldController` / `heavyDistillState`; `MaterialKind` replaces paired
    extraction callbacks;
  - split app hotspots across `settingsview`, `worldview`, `writerview`,
    `roleplayview`, `stylelibview`, `writer_chat.go` and
    `session_generation.go`: `entryRoleplayTriggerCollapsible` 77 -> 0,
    `renderRevisionResult` 68 -> 4, `pcCoreRemoteSection` 66 -> 0,
    `startRemoteTaskPoll` 58 -> 2, `renderRelationshipEdgesSection` 54 -> 2,
    `startHeavyDistillation` 53 -> 2, `providerConnection` 51 -> 6,
    `importPanel` 50 -> 0, `heavyReviewStyleAndConflicts` 50 -> 0, while
    keeping `max_file_lines` at 714;
  - fixed `RunQuick` completed-checkpoint resume in `quick.go` /
    `quick_run.go` (`prepareQuickCheckpoint`, `quickCompletedResult`): a
    checkpoint at stage 4 with a synthesis hash now returns cached facts/report
    without resetting `Status` to `running`, rewinding `Stage`, re-filtering,
    calling the model or emitting progress callbacks.
- Verification guardrails: all 1,878 unique Chinese string literals in
  `internal/app` are identical to the pre-change snapshot; no existing test
  assertions were weakened and no new test files were added (the regression
  subtest was added to the existing `quick_run_baseline_test.go`); independent
  read-only review of the full diff found no behavioral regressions.
- Outcome: `view_func_props` 142 -> 6 (arch budget tightened); strict lint
  238 -> 195 (`gocognit` 231 -> 188, `gocyclo` 7; lint baseline re-tightened);
  app max cognitive complexity 77 -> 32; core complexity findings 95 and core
  max 43 unchanged; tests 49 files / 188 functions / 20 packages; deadcode 0;
  govulncheck 0; full gate, cross-builds and beta.20 vet pass.

## Cycle 3 — Round 2: Core/Engine Root-Cause Refactor

- Goal: a large localized refactor of the production domain only
  (`internal/core/**` + `internal/engine/**`), starting from root causes rather
  than per-function extraction: find structural patterns (monolithic request
  builders, duplicated retry blocks, closure-captured state machines, mixed
  parse/validate/merge/serialize stages), then refactor them into typed stages.
- Execution: pre-change snapshot kept outside the repo; three parallel
  subagents with disjoint whitelists (`models/workflow/prompts`,
  `llm/pccore`, `revision/archive/backup/enhance/distill/store`); the
  orchestrator refactored `internal/engine/**`, ran all gates and drove the
  independent review.
- Root causes addressed:
  - LLM request builders (Gemini, Anthropic, OpenAI Responses) mixed message
    conversion, tool declarations, thinking/reasoning, cache and streaming
    options into single functions; split into protocol section builders and a
    shared tool-argument decoder while preserving exact JSON payloads.
  - PC Core `doJSON` duplicated retry/wait logic for transport and read errors;
    player/session state machines used closure-captured mutable state. Split
    into single-attempt execution, retry policy, typed output extraction,
    poll-state types and background-job stages.
  - world merge/workflow used closure lookups and inline merge/validate/save
    stages; introduced typed lookups/DSU, stage objects and rule helpers.
  - revision/archive/backup/store/enhance/distill and engine runtime mixed
    parsing, validation, merging and serialization; extracted cohesive state
    helpers per stage, preserving ordering, error texts and rollback semantics.
- Verification guardrails: existing golden/prompt/archive/PC Core/engine tests
  unchanged; 5 small regression test files added only for previously
  untested high-branch pure logic (LLM request payloads, PC Core recovery,
  revision split/pack, enhance validation, prompt classification). Independent
  review found two unused `localPollState` fields, which were removed.
- Outcome: strict lint 195 -> 101 (`gocognit` 188 -> 97, `gocyclo` 7 -> 4;
  lint baseline re-tightened to 101); core findings 95 -> 17 with core max
  cognitive 43 -> 19 (`(*SSEDecoder).Next`); engine findings 16 -> 0 (max 39
  -> 0); app max unchanged at 32; `max_file_lines` 714; tests 49/188 -> 54/209
  across 21 packages; deadcode 0; govulncheck 0; full gate, cross-builds and
  beta.20 vet pass.

## Cycle 3 — Round 3: Remaining Production and Modern Go Foundation

- Goal: clear the remaining production complexity debt (`internal/core`
  16-19 seam items, app root, app views, `internal/kit`, `internal/updater`,
  `internal/install`, `internal/filedialog`, `internal/plaintext`) with a
  root-cause refactor and a hard rule to use language features/stdlib instead
  of hand-written utility code.
- Execution: snapshot outside the repo; three parallel subagents on disjoint
  whitelists (app root controllers; roleplay/world/settings views; remaining
  views + kit/updater/install/filedialog/plaintext); the orchestrator handled
  the remaining core items and the stdlib-substitution audit. Independent
  review verified behavior and flagged 11 new helpers with >3 explicit
  parameters; all were converted to state/options structs and re-reviewed.
- Root causes addressed:
  - app controllers mixed projection/filtering, async task callbacks, quota/
    conflict branches and UI state updates; extracted typed run/outcome/finish
    state and package-level helpers without adding `*App` or `*Session` methods.
  - view functions nested signal creation, pure data projection and child
    component closures; split into projections, view-holder methods and child
    renderers while preserving reactive read order and copy/layout.
  - kit/updater/install/filedialog/plaintext mixed keyboard/state machines,
    stream retry/timing/reporting and dialog layouts; split into explicit
    state machines and stages preserving cancellation, WaitGroup, timer and
    rollback semantics.
  - remaining core 16-19 items were split along existing state seams (SSE,
    LLM request/response, PC Core job/frame/patch, diagnostics persistence).
- Modern Go / stdlib discipline:
  - replaced hand-written helpers with `slices.ContainsFunc`/`IndexFunc`/
    `DeleteFunc`/`Collect`/`Sorted`/`Clone`, `maps.DeleteFunc`,
    `strings.ContainsFunc`/`Lines`, `cmp.Or`, builtin `min`/`max` and
    `new(expr)`; deleted `containsCharacterMemory`, `containsCharacterCustomEntry`,
    `containsControlRune` and `removeString`.
  - all new multi-argument helpers use explicit state/options structs
    (`thinkingSettings`, `geminiUsageReport`, `verifiedMergeOptions`,
    `localCompletionWait`, `wsPayloadSpec`, `collapsibleHeaderView`, `keyInput`,
    plus subagent state structs); no new home-grown min/max/contains/dedupe/
    clone/sort utilities.
- Outcome: strict lint 101 -> 8 (`gocognit` 97 -> 8, `gocyclo` 4 -> 0; lint
  baseline re-tightened to 8). All 8 remaining findings are inside the gate
  tool itself: `internal/archcheck` 4 (`scanProject` 55, `countAppFile` 34,
  `countViewFuncProps` 21, `collectGoFiles` 16) and `tools/frthink` 4
  (`detectChangedScope` 26, `runCheck` 21, `runInstaller` 18,
  `expandDependentPackages` 18). Every production package now has 0 complexity
  findings: core 17 -> 0, app 63 -> 0, kit 5 -> 0, updater 2 -> 0, install 2 ->
  0, filedialog 3 -> 0, plaintext 1 -> 0. Tests unchanged at 54 files / 209
  functions / 21 packages with no new test files; `max_file_lines` 714;
  `app_files` 104; `app_backrefs` 0; `view_func_props` 6; deadcode 0;
  govulncheck 0; full gate, cross-builds and beta.20 vet pass.

## Cycle 4 — Round 1: Gate Self-Hosting and Reactive Closure

- Goal: close the two remaining hard architecture metrics and make the gate
  tool self-hosting. Strict lint 8 -> 0 (all eight findings are in
  `internal/archcheck` and `tools/frthink`), `app_invalidates` 1 -> 0, and
  `view_func_props` 6 -> 0. No feature additions, no visible copy changes, no
  weakened assertions, and no new tests beyond one small regression check if
  needed.
- Baseline (verified before edits): `go run ./tools/frthink check --full`
  passes; `arch -v` reports `app_files=104`, `app_methods=65`,
  `session_methods=80`, `app_invalidates=1`, `app_backrefs=0`,
  `session_app_params=0`, `view_func_props=6`, `max_file_lines=714`; strict
  `golangci-lint run` reports exactly the eight gate-tool `gocognit` items;
  tests are 54 files / 209 Test functions / 3 Benchmarks / 21 packages with
  direct tests.
- Shared conventions: keep the existing four-layer dependency direction and
  the ratchet in `internal/archcheck/arch_budget.json`; use MyGo's
  `ui.Signal` / `ui.Memo` / `ui.Selector` and standard-library helpers
  instead of callback props or handwritten utilities; do not change
  `go.mod`, `go.sum`, or `tools/frthink` from outside the gate whitelist; do
  not add `*App` methods or widen `Session`; do not weaken existing tests.
- Whitelists (disjoint):
  - Gate tools: `internal/archcheck/**`, `tools/frthink/**` (orchestrator
    owns `lint_baseline.json` tightening).
  - Views/support: `internal/kit/topbar.go`,
    `internal/app/{libraryview,readerview,roleplayview,universeview,promptsview,sidebarview,worldview,writerview,settingsview}/**`.
  - App root: `internal/app/*.go` (not subdirectories), including one
    existing baseline test file if a regression check is needed.
  - Orchestrator: `go.sum`, `lint_baseline.json`,
    `internal/archcheck/arch_budget.json`, `METRICS_BASELINE.json`,
    `REFACTOR_LEDGER.md`, and `docs/**`.
- Cross-package skeleton:
  - `appLifecycleState` gains `uiFont ui.Signal[string]`;
    `(*appLifecycleState).uiFontSignal()` returns `&s.uiFont`.
  - `UIFont` props in the affected view packages become
    `*ui.Signal[string]`; `kit.WorkbenchHeading*` and
    `writerview.ReplyChapterHeader` accept `ui.StringValue` generically.
  - `worldview.ModuleHead.TitleValue` and the three entity detail props
    become `*ui.Memo[string]`; `IndexRowProps` carries
    `Selected *ui.Selector[int]` plus `Index int` instead of a function.
  - `FontChanged` no longer calls whole-page `Invalidate`; UI-font changes
    flow through `uiFont`, reader-font changes bump the active session's
    reader font/body signals and the settings preview.
- Acceptance: strict lint 0, `app_invalidates=0`, `view_func_props=0`,
  `app_backrefs=0`, `session_app_params=0`, `max_file_lines=714`,
  `app_methods<=65`, `go run ./tools/frthink check --full` passes, and the
  existing 54 files / 209 tests remain green plus one focused regression test.
- Implementation: split the eight gate-tool hotspots into typed scan/check/
  installer stages with unchanged rules and metrics; replaced UI-font string
  plumbing with a shared `uiFont` signal and generic `style.StringValue`
  helpers; replaced `Invalidate()` with localized reader/preview signals;
  replaced world detail title callbacks with `ui.Memo[string]` and the entity
  index callbacks with a `ui.Memo[[]worldview.IndexEntry]` feeding
  `ui.Selector[int]`.
- Outcome: strict lint 8 -> 0 (`gocognit` 8 -> 0, `gocyclo` 0); gate-tool
  complexity 8 -> 0; `app_invalidates` 1 -> 0; `view_func_props` 6 -> 0;
  `app_backrefs` 0, `session_app_params` 0, `app_files` 104, `app_methods` 65,
  `session_methods` 80, `max_file_lines` 714; `lint_baseline.json` and
  `arch_budget.json` tightened to the new ceilings; tests 54 files / 210
  functions / 21 packages (one focused regression test in an existing file);
  `go.sum` normalized to LF and `go mod tidy -diff` passes; full gate,
  cross-builds and beta.20 vet pass.

## Deferred / Technical Debt

- Strict lint is at `0` (`gocognit=0`, `gocyclo=0`); any new complexity finding
  now fails the gate.
- `runtime/pprof` `goroutineleak` profile checks for app background tasks and
  window close are still not wired into the integration suite; core pipeline
  benchmark work this round did not cover lifecycle leaks.
- Fourteen `internal/app/*view` packages are pure Props-driven but lack
  dedicated `ui.NewTester` suites (`readerview` has helper tests only).
- App lifecycle debt remains: 0 app back-references but 80 session methods;
  `Session`, translation core paths and all controllers no longer take `*App`.
- `-race` is unverified on this Windows setup (`CGO_ENABLED=0`, no C compiler).
- The PATH `mygo` CLI remains beta.15 on this machine; the repository
  intentionally does not bind a CLI version. The beta.20 module CLI was also
  checked and reports 0 vet issues.
- Live device/release QA remains pending: real Android PC Core pairing,
  cross-platform visual/installer checks, and real-provider streaming.
