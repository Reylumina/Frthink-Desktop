# Trama plan

This file records where the port stands, what is decided, and what is left. It was
rewritten on 2026-11-29 after an edit emptied it; the previous wording is not
recoverable, so the durable record of each change is `CHANGELOG.md`, the evidence
table in `docs/STATUS.md`, and the per-release notes in `dist/RELEASE-*.md`. Read
those for history; read this for state and decisions.

## Where it stands

The writing slice works end to end on Windows: shelf, writer, chapter list, reader,
world book, narrative workspace, story graph, translation, corpus, universe and
skill libraries, provider settings, `.frthink` import and export, and a separate
setup program. The wire format matches the iOS client: the same JSON field names in
`internal/core/models`, the same prompt text in `internal/core/prompts`, the same
`.frthink` envelope (`version = 1`, `gzip+base64`, `writing-workspace-backup` and
`frthink-full-backup`), and an AES-256-GCM `payload.json`.

Version 0.5.0 carried 提炼文风 plus the parity and layout work that followed it:
重置本书, 撤回 and 回退到此, 复制 and 追加到末尾, the composer draft, the shelf card, the
world page's alignment and the window shortcuts. Version 0.5.1 is the interface pass:
the writer's 900 pt measure with capped bubbles, collapsed thinking, per-turn token
estimates, the story-only inspector, the grouped model panel, the token card on the
storage page, a real paragraph gap of 0 and the TranslationPane list. `CHANGELOG.md`
carries both entries; `dist/RELEASE-0.5.0.md` keeps the 0.5.0 artifacts.

## Workstream 1: parity with the iOS client

- [x] Project payload, project index, body pages, chapter scan, paragraph offsets,
      body prompt tail, continuation anchors and scene boundaries follow
      `Core/Store/ProjectSession.swift` and `Core/Models`.
- [x] Prompts: the writer, world refresh, material, corpus, translation, character
      ingestion, style reference and distillation prompts are the iOS text.
      `internal/core/prompts/compat_test.go` and the golden test pin them.
- [x] State machines: send, stop, interrupt, branch, undo and redo, translation
      batch, world refresh, narrative sync and style distillation each have their
      guards and their cancellation path.
- [x] `提炼文风` matches `WorldMaterialWorkflow.distillStyleProfile`: an existing
      guide is kept unless the author asks for a fusion, the samples land in the
      book's library, and the preserved style follows.
- [x] Archive import and export, including an Android full-backup import, exist
      with tests that pack the archive using the client's own field names.
- [x] The key-event ledger follows `EpisodicEvent` and `applyEpisodicEvents`: the
      same fields and wire names, the same authority-gated merge, the same grounding
      rule in the extraction, and the events still open reach the writer prompt.
- [x] The story graph persists through a write-ahead log in the iOS frame format, with
      the same forty-frame compaction, the same torn-tail rule and a baseline rewrite for
      changes the log cannot express.
- [x] The entity merge round after 整书同步 follows `NarrativeEntityResolver.buildDedupeMessages`
      and `parseDedupeResponse`, and `ConsistencyCheckWorkflow` is 一致性审校 on the
      narrative page.
- [x] 对话总结, 长期规则摘要 and the two writing-behavior switches follow
      `WorldRulesWorkflow` and `NarrativeCommitCoordinator`: the P54/P55 update with its
      message keys, the threshold-based silent pass after a reply, the sleep-time
      extraction gate on accepted prose, and both halves of 换场检测 (explicit prefix and
      model `scene_transition`) with the bridge summary.
- [ ] The remaining parity work is a module-by-module read against the Swift tree.
      No gap is known in the modules reviewed so far: world refresh, style,
      translation, archive, the narrative graph, the event ledger, the merge round
      and the consistency audit.
- [ ] Not ported on purpose: iOS-only interface idioms, meaning sheets, swipe actions,
      haptics and the phone reading layout; their desktop equivalents are pages, row
      menus, motion tokens and the reader pane.

## Workstream 2: interface, tokens and motion

- [x] One palette lives in `internal/design/tokens.go`; pages never call `ui.Hex`.
      Contrast floors are measured, and `internal/design` is at full coverage.
- [x] Spacing is the 4-DIP grid for values of 4 and above; 1 to 3 are hairlines.
      1 to 3-DIP insets are deliberate. `TestSpacingLiteralsStayOnTheGrid` walks the
      sources.
- [x] The type scale is 12, 13, 14, 16, 20 and 28, with the line heights named in
      tokens. `TestFontSizesStayOnTheTypeScale` and `TestLineHeightsComeFromTheScale`
      hold them.
- [x] Body line height stays inside 1.4 to 1.6, in the slider and in `Normalize`.
- [x] Motion: hover 120 ms, press 90 ms, surface 160 ms, and two springs. A hover or
      a press changes colour, shadow and paint transform and never the size;
      `TestHoverAnimatesWithoutResizingTheControl` checks both.
- [x] The shelf is a grid of cover cards with one summary line. The writer is a
      conversation with a fixed composer and a separate manuscript page; the rail
      carries the four workbench destinations above the context list, and the
      structure column carries the plot tree only. The chapter list lives in 阅读.
      Reshaped on 2026-11-30 after the 0.5.0 layout read as a reading app.
- [x] The palette is the shadcn neutral scale Quiet.md uses: `#FAFAFA` paper on a
      `#F5F5F5` shell in light, `#1C1C1C` on `#181818` in dark, with a near-black
      accent in light and a near-white accent in dark. Radii are 4/8/10/14/16.
- [x] The composer holds the model, `剧情走向`, the generation status and the send
      control. The model panel is a grouped list of providers with a key, then the
      thinking segments and the temperature and output sliders. The status capsule
      reads TPS, first-token delay, cache and context from the provider's usage
      report when it sends one.
- [ ] `dist/Trama.exe` was rebuilt on 2026-11-30, but `Trama-0.5.1.exe` and
      `TramaSetup.exe` still carry the previous build. Rebuilding the release
      artifacts changes the digests, so that is a release step, not a build side
      effect.
- [ ] Typography and spacing are reviewed on the remaining pages at 150% and 200%
      display scale, as `docs/ACCEPTANCE.md` describes.

## Workstream 3: the Windows secondary UI

- [x] Context menus are drawn, keyboard-navigable and themed. The shelf card's
  menu carries a 导出 submenu with 书项目存档 and 正文 Markdown, so a book can be
  taken away without opening it (`TestTheShelfMenuExportsABookItDoesNotOpen`).
- [x] The file picker in `internal/filedialog` replaces the system dialog, with path
      entry, places, preview and confirm-before-choose. It follows a live appearance
      switch (`TestThePickerFollowsALiveThemeSwitch`).
- [x] The setup program in `internal/installer` is a separate MyGo app: welcome,
      location with the shared picker, progress with a phase list, finish with an
      optional launch, and a failure page with retry. It follows the appearance too.
- [x] Per-monitor DPI v2 in the manifest; sizes in DIP, and no second zoom
      (`TestNoPageAppliesASecondZoom`). `TestScalingDoesNotChangeTheLayout` renders
      the writer at 100%, 200% and 300%.
- [ ] The installer rehearsal against a real installation, and the pixel review on a
      real display, are owed to the owner. `docs/ACCEPTANCE.md` is the procedure.

## Workstream 4: code governance and versions

- [x] No production file exceeds 500 lines. `TestSourceFilesStayUnderFiveHundredLines`
      walks the tree and fails on one that does.
- [x] `golangci-lint` runs with no production exclusions: errcheck, errorlint,
      gocritic, gocyclo(30), dupl(150), prealloc, misspell, unconvert, unparam,
      whitespace, ineffassign, staticcheck. The only excluded code is
      `third_party`, the palette data table's `dupl`, and the store's deferred
      closes.
- [x] Comments explain intent; history lives in `CHANGELOG.md` and the commits.
- [x] SemVer with `internal/version` as the only place the number is written,
      mirrored by both `mygo.json` files and checked by a test;
      `scripts/release-tag.ps1` verifies the four copies and refuses to tag from a
      foreign Git tree.
- [ ] The `v0.5.1` tag is the owner's step: the project needs its own Git history
      first, because `C:\Projects` is a different repository.

## Interface polish pass (0.5.42)

A visual, interaction and code-quality pass. It changes no JSON field, prompt
byte, archive key or business rule, so the wire format stays aligned with the
iOS client.

- [x] `scrollFade` wraps the transcript, the shelf, the three settings bodies
      and the reader in MyGo's native `MaskLinearGradient`. The 0.5.41 real
      window baseline ended the transcript's top line and the settings' bottom
      card at a hard rectangle; a 1:1 screen crop of the 0.5.42 window shows
      the faded first line and a crisp 1 px rail rule.
- [x] The prompt anchor rail has 32 DIP hit areas, held-pointer scrubbing
      across nodes, and a 300 ms first preview that switches at once between
      adjacent nodes. Six headless `ui.NewTester` tests pin the geometry, the
      truncated previews, the clock-advanced delay and the shared theme token.
- [x] The type scale is six steps from 12 pt; `TestFontSizesStayOnTheTypeScale`
      now rejects 10 and 11 pt literals. `docs/DESIGN.md` states the radius
      ladder, six-family palette and type scale the code actually ships.
- [x] `gofmt -l internal main.go cmd`, `go vet ./...`, `go build ./...`,
      `go test ./... -count=1`, `golangci-lint run` (0 issues) and the Linux
      amd64 / macOS arm64 cross-builds pass. `tmp/mygo.exe build` produced
      `dist/windows-amd64/Trama.exe` at 0.5.42 with the per-monitor DPI
      manifest. Real window captures cover the warm editorial and sage desks,
      the dark celadon desk, the shelf and the hover state.
- [x] The temporary capture scripts, backup copies and scratch PNGs are
      removed; a curated set of captures stays in `design-demos/acceptance/`.

## Smooth anchor jumps and the narrow-window capture (0.5.43)

- [x] A rail click glides to the exact turn. `ui.List.TrackScroll` exposes the
      offset in DIPs; `ScrollState.ScrollTo(0, y, motionScroll)` glides toward a
      content-weighted estimate, then the row's
      `ScrollIntoView(ScrollIntoViewOptions{Block: ScrollStart, Animation})`
      measures the built row and glides the last stretch exactly. A final short
      glide restores the list's `Space3` top padding. The headless
      `TestAnchorRailClickGlidesToExactTurn` advances the tester clock, checks
      that the offset moves over many frames, and asserts the landing offset
      equals `ListState.ScrollTo(row, Start)`.
- [x] The rail's six interaction fields move into `chatRailState` beside
      `chat_rail.go`, so `App` stays under the 500-line gate. Scrubbing keeps
      the instant `ListState.ScrollTo` because a held pointer must not lag.
- [x] A narrow-window real capture at 700 by 480 DIPs, taken by writing those
      bounds into `window-state.json` before launch. It shows the 64 DIP icon
      rail without another window framing the grab.
- [x] `gofmt -l`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`,
      `golangci-lint run` and both cross-builds pass; the release exe is
      rebuilt at 0.5.43 with the DPI manifest.

One limit remains: no iOS original screenshot exists in
`C:\Projects\Frthink`, so the double-image comparison uses the SwiftUI source,
`docs/IOS-PARITY.md` and the real desktop captures. The headless
`preview-*-narrow.png` renders and the scaling tests cover the responsive
layout across widths that a single window grab cannot show.

## Writer paper, typography and chat roles (0.5.44-0.5.45)

The writer is the first page of the four-page beautification pass; 阅读, 世界
and 宇宙 follow after the owner reviews these captures. The work changes layout
and presentation only: prompt strings, JSON tags, archive keys and business
rules stay byte-for-byte as the iOS client ships them.

- [x] `internal/app/writer_paper.go` owns the sheet geometry. `writerPaperWidth`
      derives from the pane rather than from a fixed measure, so the inspector
      can be dragged without the prose reaching the paper's edge;
      `chatMeasureFor` derives back from the sheet. The earlier 781 pt sheet
      overflowed a 739 pt pane and shrank the anchor rail below its 32 DIP hit
      area, which `TestAnchorRailNodesHaveFullHitAreas` caught.
- [x] The header reads as a chapter head: a 28 pt title with -0.4 DIP tracking,
      one 1 pt rule, and a running head in tabular figures. The composer is an
      annotation bar behind one rule instead of a second raised card. Reply
      prose uses the stored size, `ReaderLineHeight + 0.3` capped at 1.85, and
      justified paragraphs; a leading bold-only line becomes a chapter head with
      its own rule. `chatTranscriptTopInset` is shared by the list padding and
      the final anchor glide, so a rail click lands on the exact row.
- [x] The owner corrected the chat role direction in 0.5.45. The author's turn
      is again a right-aligned bubble on `Field` with a 1 pt rim and a contact
      shadow, capped at 640 pt; the reply stays unboxed page prose at the full
      measure. The 0.5.44 marginal quotation put both roles on the left edge and
      broke the cue a chat reader uses to find their own turn.
- [x] The navigation rail is split into three zones. The 44 pt book switcher is
      a `Sheet` tile with a 24 by 32 pt cover and a 1 pt rim, the four
      destinations are 34 pt rows between two hairlines, and the shelf has 40 pt
      rows with a 600 weight active title and tabular metadata. Active rows carry
      a neutral rim instead of an accent edge; 18 pt icons sit in a left-aligned
      26 pt column. Section labels are 13 pt weight 600 in `InkMuted`.
- [x] `docs/DESIGN.md` describes the geometry the code ships, including the six
      family accents, the sheet measure derivation and the three rail zones.
- [x] `gofmt -l internal main.go cmd` is empty; `go vet ./...`,
      `go build ./...`, `go test ./... -count=1` (13 packages),
      `golangci-lint run` (0 issues) and the Linux amd64 / macOS arm64
      cross-builds pass. The spacing, type-scale, line-height and motion guards
      remain green.
- [x] Real window grabs of the 0.5.45 release exe cover the warm desk with the
      right-aligned bubbles, a long chapter at the paper measure, the 2x sidebar
      crop and the dark celadon desk. They live in `design-demos/review/`, and
      `settings.json` is restored to `"theme": "system"` after the dark capture.

The remaining three pages are untouched; the owner has not yet approved the
writer direction, so the pass stops here for review.

## Quiet writing conversation (0.5.46)

This round replaces the writer's large rounded sheet and nested card treatment
with a flat, turn-based writing conversation. The author prompt stays on the
right, the reply stays readable prose, and every thinking, token, copy, rollback
and generation control remains available without dominating the text. The rail
keeps one book-switching expression rather than repeating the shelf identity.
No model, prompt, archive, persistence or generation-state contract changes.

- [x] Record the 0.5.45 real-window baseline and rebuild the writer skeleton:
      flat `Paper` transcript, one vertical rhythm per prompt/reply pair,
      restrained running metadata, disclosures and hover/focus actions, and a
      single quiet composer boundary. Keep the anchor rail and narrow layout.
- [x] Remove the rail's duplicated book-switcher/shelf presentation while
      retaining book navigation, save state and every destination.
- [x] Extend headless `ui.NewTester` coverage for the revised turn hierarchy,
      accessible CoT/token diagnostics and unchanged interactions; keep the
      spacing, type, line-height, motion and 500-line guards intact.
- [x] Bump only Patch to 0.5.46 in `internal/version`, both `mygo.json` files,
      `CHANGELOG.md`, this plan and `docs/DESIGN.md`.
- [ ] Verify with `gofmt -l internal main.go cmd`, `go vet ./...`,
      `go build ./...`, `go test ./... -count=1`, `golangci-lint run`, and
      Linux amd64 / macOS arm64 cross-builds. Long commands write logs.
- [ ] Rebuild the release executable with the per-monitor DPI v2 manifest and
      run its copy from a Medium-integrity temporary directory. Capture and
      visually inspect the warm writer with right-aligned prompts, a long reply
      with expanded CoT/diagnostics, the rail, dark theme and a narrow window in
      `design-demos/review/`; update its README.
- [ ] Exercise anchor navigation, composer send, streaming state and hover
      actions in the real window where possible. Restore the owner's original
      theme and remove temporary scripts and caches. Mark every check that
      cannot be exercised as unverified; do not claim an iOS visual comparison.

## Decisions that must not drift

- The store's `.payload-key` outranks the OS credential. The credential is per user and
  shared by every data directory, so a run against a second root must not re-key the real
  store. `loadCipher` reads the file first and syncs the credential to it.
- Settings has the six iOS categories. Archive, storage and about are pages, not footer
  actions; the request snapshots and the two book checks belong to the open book, not to
  settings.
- `SaveNow` stays synchronous; roughly forty tests depend on files existing when it
  returns. Only autosave is deferred, with `autosaveDelay` (2 s) as a variable.
- The autosave debounce is pinned by `TestAutosaveDebounceMatchesIOS`; changing the
  number is a behaviour change, not a refactor.
- Settings writes are debounced 400 ms and written off the UI thread with a write
  lock; `SaveAll` flushes.
- Translation writes one segment at a time, synchronously, because iOS
  `TranslationPane.apply` saves inside its batch loop.
- A book without `payload.json` refuses to open instead of presenting a blank book
  the next save would overwrite.
- An open reads the store on a goroutine and installs the session on the UI thread;
  the route to the writer is pushed from the install, not before it. A headless test
  has no window, so it takes the read inline and the suite stays synchronous; that
  branch is the only one the tests cannot exercise.
- Switching books stops the previous reply and translation, because the guards
  discard their deltas while the network keeps billing.
- Every provider client is built in `App.newProviderClient`; the connection probe
  builds its own because it reports reachability, not usage.
- No archive carries a credential in either direction, so none is imported.
- A distilled sample is sent once: it is removed from the corpus blocks after the
  style block takes it, as `WriterPromptBuilder` does.
- Theme tokens are the only place colours live; a hex literal in a page is a defect.

## Rules that came from accidents

- A line-arithmetic split with a fallback index once deleted eleven functions from
  `openai.go`. Splits now happen on declaration boundaries, with a dry run, a
  planned replacement count, and a line-multiset check afterwards.
- A new file named `narrative_entities.go` once overwrote the 补人物与设定 flow.
  List the directory before writing a file.
- On 2026-11-29 this file was emptied by a scripted rewrite whose input had failed
  to load, and the write ran anyway. Any scripted file rewrite must check that its
  input is non-empty and that the write is longer than a floor before it writes,
  and must use absolute paths: a relative `.NET` call failed while `Set-Content`
  still ran in the project directory.
- The same shape repeated the same day on `narrative_events.go`: a PowerShell
  replace whose read used a relative path failed, `Set-Content -Value $null` ran,
  and the file became zero bytes. The replacement was rewritten from the version in
  context. A read-then-write edit is a scripted rewrite: under PowerShell it needs an
  absolute path and a guard on the read result, or it uses the edit tool instead.
- `C:\Projects` carries a Low mandatory integrity label. A process launched from an
  executable inside it runs at Low integrity and cannot write `%AppData%`, so
  `dist\Trama.exe` fails every save there while the same bytes copied to a Medium
  folder work. Run the build copy from a normal folder, or raise the label with
  `icacls C:\Projects /setintegritylevel Medium` before treating a save error as an
  app bug.

## Next

1. The owner: unlock the session for the pixel review and the installer rehearsal
   in `docs/ACCEPTANCE.md`. Both are blocked on it, and both are the only checks that
   need a real screen. Run `dist/Trama.exe` for the review; the setup program and the
   numbered release exe are one palette behind until the release is rebuilt.
2. The owner: `git init` in `C:\Projects\Frthink-Desktop`, commit, then
   `.\scripts\release-tag.ps1 -Apply` and push `v0.5.0`. The script's four version
   checks and the release note exist; it refuses only because the Git history here
   belongs to `C:\Projects`.
3. Parity with the iOS update is complete: `EpisodicEvent`, `StoryGraphWAL`, the
   deterministic and model halves of `NarrativeEntityResolver`, and
   `ConsistencyCheckWorkflow` are ported. What is left is verification on a real screen,
   which needs the session unlocked.
