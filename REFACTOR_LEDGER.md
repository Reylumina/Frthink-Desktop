# Refactor Ledger

## Current State

- Five-round refactor and follow-ups complete: SettleTurn/codec cleanup,
  relationship/portrait cleanup, MyGo async settings reads, MyGo
  `v1.0.0-beta.20` alignment, Go `1.27.5` toolchain/test/docs alignment.
- Toolchain: Go `1.27.5` (`CGO_ENABLED=0`, Windows amd64), MyGo
  `v1.0.0-beta.20`; baseline commit `c17a035`, latest follow-up base `5f6737e`.
- Metrics source of truth: `METRICS_BASELINE.json`. Current gates: configured
  lint 0 issues (241 budgeted complexity findings), deadcode 0, reachable
  vulnerabilities 0, tests 38 files / 160 functions / 18 packages.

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

## Deferred / Technical Debt

- Complexity ratchet remains at 241 findings (`gocognit=234`, `gocyclo=7`);
  reduce in focused batches rather than hiding them.
- Fourteen `internal/app/*view` packages are pure Props-driven but lack
  dedicated `ui.NewTester` suites (`readerview` has helper tests only).
- App lifecycle debt remains: 0 app back-references but 83 session methods;
  `Session`, translation core paths and all controllers no longer take `*App`.
- `-race` is unverified on this Windows setup (`CGO_ENABLED=0`, no C compiler).
- Live device/release QA remains pending: real Android PC Core pairing,
  cross-platform visual/installer checks, and real-provider streaming.
