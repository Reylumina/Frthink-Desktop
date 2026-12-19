# Status against the four workstreams

This page maps each requirement to what is in the tree and to the command or test
that shows it. Initial baseline measurements were recorded on 2026 年 11 月 30 日 on
Windows 11 x64, Go 1.27.3, `CGO_ENABLED=0`, then refreshed on 2026 年 12 月 13 日
with `v0.8.236` parity, readable JSON archives, the seven-level reasoning
ladder, the in-place settings rail, the reply menu close fix, and the iOS
navigation and dialog motion pass.

Tree size: 180 non-test Go files, 34,518 lines including blanks, 128 test
files holding 433 test functions, across 16 packages. Re-measure rather than
reuse those numbers:

```powershell
$src = @(Get-ChildItem -Recurse -Filter *.go -Path internal,cmd -File) + @(Get-Item main.go)
$tst = @(Get-ChildItem -Recurse -Filter *_test.go -Path internal,cmd -File)
($src | Where-Object { $_.Name -notlike '*_test.go' }).Count
(Select-String -Path ($tst.FullName) -Pattern '^func Test' | Measure-Object).Count
```

```
go test ./... -count=1 -cover
  frthink                          18.4%
  frthink/internal/app             66.9%
  frthink/internal/core/archive    84.9%
  frthink/internal/core/diagnostics 80.0%
  frthink/internal/core/llm        58.3%
  frthink/internal/core/models     57.5%
  frthink/internal/core/pccore     42.3%
  frthink/internal/core/prompts    68.9%
  frthink/internal/core/store      75.2%
  frthink/internal/design          77.5%
  frthink/internal/filedialog      65.8%
  frthink/internal/install         68.6%
  frthink/internal/installer       75.3%
  frthink/internal/kit             5.2%
  frthink/cmd/installer            0.0%
  frthink/internal/version         no statements
```

## 1. Behaviour parity with the iOS client

| Area | What changed | Evidence |
|---|---|---|
| Prompt library | every writer prompt is byte identical to the ported prompt library | `internal/core/prompts/testdata/writer-prompt.golden`, `TestWriterPromptMatchesItsGolden` |
| Writer prompt | the whole message list is pinned | `internal/core/prompts/testdata/writer-prompt.golden`, `TestWriterPromptMatchesItsGolden` |
| Stopping a reply | the partial text stays with the interrupted marker; an empty reply is dropped without an error | `TestStopMarksThePartialReplyInterrupted`, `TestStopDropsAnEmptyReply`, `TestInterruptedMarkerReachesTheDisk`, `TestRegeneratingClearsTheInterruptedMarker` |
| Reasoning window | `recentTwo` keeps the last two assistant turns, including a one-turn conversation | `TestRecentTwoReasoningKeepsTheOnlyAssistantTurn` |
| Streaming save | checkpoint every three seconds while a reply streams | `TestGenerationCheckpointsThePartialReply` |
| Branch request | creative baseline, recent intent and POV blind spots, in the iOS order | `TestStoryChoiceMessagesCarryTheAuthorContext`, `TestStoryChoiceContextCarriesTheBaseline` |
| Translation segmentation | cuts at the first clause boundary at 600 runes, with a 120-rune slack for text without punctuation | `TestOverlongSegmentsBreakOnPunctuation`, `TestTranslationSegmentsMergeAndCap` |
| Body line height | a hard band of 1.4 to 1.6, enforced in the slider and in `Normalize` | `TestReaderLineHeightStaysInTheBodyBand` |
| Android full backup | the archive's own field names (a skill body as `prompt`, a universe body as `content`, a translation ordinal as `index` with its text in `text`, a flat provider block) all import; the provider block fills only what a record is missing | `TestFullBackupImportsEndToEnd` |
| A book with no payload | the open stops with 「payload.json 不存在」 the way iOS raises `payloadUnavailable`, instead of presenting a blank book the next save would overwrite | `TestOpeningABookWithoutItsPayloadReportsAnError`, `TestOpeningABookKeepsWorkingWithItsPayload` |
| Switching books | the reply and the translation of the book being left are cancelled, silently, as iOS cancels its pane tasks on disappear | `TestOpeningAnotherBookStopsThePreviousRun`, `TestStoppingATranslationAnnouncesIt` |
| Client construction | every network path builds through `App.newProviderClient`, so the token accounting is one closure rather than eleven copies | `TestClientsAreBuiltThroughOneFactory`, `TestTheFactoryBuildsAClientForEachProtocol` |
| Autosave debounce | two seconds, proven without sleeping through it: an edit inside the window stays off the disk, the write carries the last edit, and a save asked for mid-write is folded into a follow-up with the newer text | `TestAutosaveWaitsForTheDebounceAndWritesTheLatestText`, `TestASecondSaveWhileWritingCarriesTheNewerText`, `TestAutosaveDebounceWindow` |
| Store boundaries | delete removes every file and tolerates a repeat, `HasPayload` answers for a present, missing, empty and unknown project, `TouchProject` advances the revision on disk, `HasBodyPages` tells a fresh book from a paged one, and another key's payload is rejected rather than opened blank | `internal/core/store/boundaries_test.go` |
| Prompt requests | the dedupe request numbers from zero and only adds the identity block when there are identities, the translation request carries the segment verbatim, and the corpus body decodes as JSON with default rules and quoted fragments intact | `internal/core/prompts/requests_test.go` |
| Archive readers | a missing path, a directory, the 300 MiB guard against a sparse file, a single-book archive refused by the full-restore reader with a message that names the mistake, and malformed JSON | `internal/core/archive/readers_test.go` |
| Export filename | a title of `..`, a reserved device name, a tab, a trailing dot and a 60-rune cut all produce a name a Windows save dialog accepts, while fullwidth punctuation stays because the platform allows it | `TestSafeFileNameAcceptsRealTitles`, `TestSafeFileNameTruncatesWithoutTrailingSpace` |
| Branches page | both drafts are listed with the 当前 marker on the one being viewed, and 打开 switches to the other draft | `TestBranchesPageListsRootAndBranch` |
| Type scale | no literal text size outside 12, 13, 14, 16, 20 and 28, checked by walking the package source | `TestFontSizesStayOnTheTypeScale` |
| Line height | no literal line height anywhere in the package, and `pageTitle` is the single place a page heading is drawn | `TestLineHeightsComeFromTheScale` |
| Cover art | rounded covers derive from the active palette via `CoverStyle` and `CoverHue` (40° min wheel separation), with `Oklab` multi-stop gradients and an upper-left `RadialGradient` sheen; title ink clears 4.5:1 across all six light and dark themes | `internal/design/cover_test.go` |
| Reader dark page | the per-book dark page and its ink are tokens, and the ink measures 12.9:1 on that paper | `TestReaderDarkPageInkStaysReadable` |
| Reader paragraph index | the offset accumulates instead of converting the prefix per line: 3.21 s to 25.7 ms for a paged book of 176,000 runes | `BenchmarkSplitParagraphs`, `BenchmarkReaderRebuildOnAPagedBook`, `TestSplitParagraphsKeepsTheReferenceOffsets` |
| Frame-time window length | the writer header and chapter list read a value cached per text version: 16 ns against 557 µs per frame | `BenchmarkWindowUnits`, `TestWindowUnitsFollowTheEditorVersion` |
| Chapter scan | the heading offset accumulates instead of converting the prefix per heading: 49.5 ms to 1.19 ms for a 400-chapter book, on every save | `BenchmarkScanChapters`, `TestScanChaptersKeepsTheReferenceOffsets` |
| Anchor scan | one forward cursor per scan, a byte map for occupancy and a context window walked from the match: 32.6 ms to 7.7 ms on a dense 60 KB page | `BenchmarkExtractMechanicalAnchors`, `BenchmarkExtractMechanicalAnchorsPerMatch` |
| Style check | the same cursor and context window replace the per-span page conversion: 727 ms to 8.65 ms on an 80 KB narration page | `BenchmarkLintStyle`, `TestLintStyleKeepsItsSpans` |
| Lexical recall scoring | query terms prepared once, and an excerpt folded only when a term carries case: 365 µs to 155 µs for 400 candidates | `BenchmarkBM25ScoreExcerpts` |
| Shelf and writer layout | the writer header sits in a band of the paper's measure, the shelf is rows of whole cards, and one click opens a book | `TestOneClickOpensABookFromTheShelf`, `TestLibraryCardContextMenu`, `TestLibraryContextMenuFromKeyboard` |
| Style distillation | 提炼文风 reads the book, writes the guide into 仿写模板 and files the selected passages as 仿写样本 in the book's own library; a later run fuses instead of replacing unless the author skips the refresh | `TestStyleDistillWritesTheGuideAndTheSamples`, `TestStyleDistillKeepsAnExistingGuideUnlessAskedToFuse`, `TestStyleDistillFusesWhenAskedAgain`, `TestTheStyleTabOffersDistillation` |
| Style samples in the prompt | a distilled sample reaches the model once, in the style block, and is removed from the corpus blocks and the reported sources | `TestADistilledSampleIsSentOnce` |
| Distillation prompts | the statistics line rounds like Swift, a mismatched label reply is rejected whole, and a sample whose register contradicts the request is dropped | `TestFingerprintSummaryRoundsLikeSwift`, `TestParseExemplarPrompts`, `TestStyleExemplarMatchDropsAContradictingRegister` |
| Long-term rules update | the P54/P55 pair goes out as one non-streaming request, the answer lands in `longTermRules` with its message keys, and a second pass over covered turns sends nothing | `TestLongTermRulesUpdateAppliesTheModelAnswer`, `TestRulesPageEditsAndRestores`, `TestRulesSummarySavesForAClosedBook`, `TestPendingUserMessagesSkipsCoveredTurns` |
| Automatic conversation summary | the silent pass fires only when the switch is on and the conversation estimate reaches the configured share of the effective input budget | `TestAutoSummaryWaitsForTheConfiguredShare` |
| Writing behavior toggles | the two new switches appear on the prompt page, the summary threshold appears only while the summary is on, and the sleep-time switch gates the adoption extraction end to end | `TestWritingSettingsShowsSummaryAndRules`, `TestAdoptedProseExtractsOnlyWhenTheSwitchIsOn` |
| Scene boundary | an explicit chapter, act, prologue or typographic break moves the body send range forward; prose without one, a backward break and the disabled switch leave it alone | `TestSceneBoundaryMovesOnlyForwardOnAnExplicitBreak` |
| Scene pruning | a model `scene_transition` folds earlier normal turns into one bridge summary, keeps the adopted turn, and honours both weak signals and the disabled switch | `TestSceneShiftFoldsEarlierTurnsIntoOneBridge`, `TestSceneShiftHonoursTheSettingAndWeakSignals`, `TestAutoPruneFoldsTheOnlyEarlierTurnIntoASummary` |
| Scene transition parsing | the signal reads snake_case and camelCase, folds a subjective insert into the prune decision, and ignores an empty report | `TestParseDeltaReadsSceneTransitionSnakeCase`, `TestParseDeltaReadsSceneTransitionCamelCase`, `TestParseDeltaWithoutSceneTransitionStaysQuiet` |

Closed in 0.5.0: style distillation. iOS turns the book into a written 仿写规范 through
`StyleDistiller` and the desktop now runs the same flow, with the same five prompt
texts, and writes `World.StyleTemplate` plus the book's own 仿写样本 library.

## 2. Interface rework, tokens and motion

- `internal/design` holds the palette (`Light`, `Dark`, `For`), the spacing ladder
  (4 to 48), the radius ladder (`RadiusMark` 4 to `RadiusPill` 999), the type scale and
  the elevation ladder. The installer, the file picker and the application read the
  same palette, so a theme change reaches every surface. `internal/design/tokens_test.go` measures the
  WCAG contrast of both themes against floors just under today's values (ink 14:1,
  muted ink 6:1, tertiary 3.2:1, on-accent 5:1), checks that paper, sheet and field stay
  distinguishable, and holds the shadow, spacing and radius ladders in order.
- Motion tokens (`internal/kit/motion.go`): `motionHover` (160 ms, 0 bounce), `motionPress` (200 ms, 0.06), `motionSurface` (220 ms, 0), `motionSwitch` (260 ms, 0.08, position), `motionOverlay` (240 ms enter / 120 ms exit, 0.04), `motionTabSwap` (200 ms, 0), `motionCollapse` (260 ms enter / 160 ms exit, 0), `springSheet` (280 ms, 0.06), `springPage` (350 ms, 0), and `motionScroll` (260 ms, 0). Page navigation slides only the arriving page 40 DIP from the right on a push and from the left on a pop; section switches and the shelf/trash body replace in place or fade with `motionTabSwap`. Dialogs fade in through `kit.Dialog` on the overlay backdrop. MyGo honours the desktop's Reduce Motion preference and sends animated values to their target at once.
  MyGo's `Transition` interpolates the box as well as the paint, so the pages follow a
  convention instead: a hover or a press changes colour, shadow and paint transform and
  never the size, which keeps those two off the layout path.
  `TestHoverAnimatesWithoutResizingTheControl` hovers and presses a control, steps through
  the animation, and checks that the looking changed while the box did not; `TestActiveNavRowKeepsLabelVisible` verifies active sidebar pill layering, and `TestPageMotionsFollowNavigationDirection` holds the push, pop and section directions. `TestRouterBackFromAFreshPageKeepsThePopDirection` and `TestRouterForwardKeyKeepsThePushDirection` cover the Router's own keys, `TestReaderCacheFollowsTheReaderRoute` the cache lifetime, and `TestDialogFadesIn` the dialog entrance on the overlay backdrop.
- Every page was redrawn: shelf, rail footer, writer header, reader, world, settings,
  translation, universe, skills, corpus, narrative, branches, prompt review, story
  choice. Shared components: `libraryRow`, `moduleCard`, `modulePane`, `card`,
  `pageHeader`, `secondaryButton`, `quietButton`, `primaryButton`, `textAction`,
  `stylePopover`, `settingLabel`, `settingTextInput`, `settingSelect`, `notchSlider`,
  the three switch shapes.
- One control height per row: a secondary beside a primary is 36 DIP
  (`TestPageHeaderActionsShareOneHeight`); the desk pages put their modules on one card
  level, and the provider strip shares the module cards' left edge
  (`TestSettingsProviderModulesShareTheStripEdge`). A world area card names its field
  once (`TestWorldAreaCardsNameTheirFieldOnce`), and the corpus add row and entry rows
  keep the same column widths (`TestCorpusEntryColumnsMatchTheAddRow`). A branch row is
  one focusable control (`TestBranchesPageListsRootAndBranch`), and a library row's
  trailing switch is a separate focusable control rather than a child of the row button
  (`TestLibraryRowsExposeTheirTrailingSwitch`). World index rows, translation segments,
  corpus libraries and reader chapters are buttons inside their native lists
  (`TestWorldIndexRowsAreFocusableButtons`).
- The world page owns book content only. `语料收集库` moved to `设置 > 提示词与资料`
  with the writing behavior switches; the corpus library manager keeps the book scope
  for a new library while a book is open and uses the global scope when Settings is
  opened from the shelf (`TestCorpusSectionBuilds`). The request snapshots open as
  `提示词回看` from the writer menu, and the two book checks are their own pages:
  `行文观感` opens from the writer menu and the world style section, `世界核查` from
  the world header (`TestSettingsOwnsCorpusAndDiagnostics`). The streaming switch has
  one implementation in
  the provider generation card, and it shows the combined provider and legacy global
  state (`TestStreamingHasOneSwitch`). The reasoning level sits beside the composer
  input and writes back to the active provider (`TestThinkingLevelSitsInComposer`).
- The desktop rail uses 34 DIP horizontal workbench rows (`TestRailWorkbenchRowGeometry`)
  and a quiet bottom footer row pairing Settings with the 3-in-1 appearance cycle toggle.
- The provider strip's create action is a menu off the title row, and the chosen kind
  lands on its own fields (`TestProviderAddKindSelectsTheNewService`).
- Spacing is on a 4 DIP grid, enforced by `TestSpacingLiteralsStayOnTheGrid`.
- Truncation is explicit where user text enters a fixed row:
  `TestLongTitlesStayInsideTheirRow` measures the shelf card (two lines) and the
  writing desk header (one line), and `TestLongAuthorTextStaysInsideItsRow` adds the
  synopsis (two lines) and a reader chapter heading, which has to take the same row
  height as a short one rather than wrapping.
- Type sizes are limited to the scale (12, 13, 14, 16, 20, 28) by
  `TestFontSizesStayOnTheTypeScale`, and no page may write a literal line height
  (`TestLineHeightsComeFromTheScale`).
- The 0.5.1 surfaces are pinned by their own tests: the writer's plain-prose
  detection and body renderer, the closed thinking disclosure, per-turn token lines,
  the grouped model panel limited to enabled providers with a key, an explicit paragraph
  gap of zero, the token card on the storage page, and translation as one segment list.
  See `TestPlainProseDetection`, `TestThinkingStartsCollapsed`,
  `TestChatTurnsCarryTokenCounts`, `TestModelPanelListsConfiguredProvidersOnly`,
  `TestParagraphGapKeepsAnExplicitZero`, `TestStoragePageVisualizesTokenUse` and the
  existing translation tests.
- Renders: headless tests capture frames with `ui.Tester.Image()`; there is no checked-in preview harness, so pixel acceptance still needs a real display.

## 3. Windows secondary surfaces drawn by the app

| Surface | Implementation | Evidence |
|---|---|---|
| Window resize | at 900 the shelf shows fewer cards per row than at 1700, no card leaves the page and no two overlap | `TestTheShelfReflowsWithTheWindow` |
| Motion tokens | a page neither writes a duration nor transitions with an animation of its own | `TestMotionComesFromTheTokens` |
| Keyboard focus | Tab reaches the shelf's controls and paints a ring where the focus is | `TestTabDrawsAFocusRingOnTheShelf` |
| Archive import | the read and the write halves both run off the UI thread; the shelf and the shared entries merge on it | `TestWriteArchiveReturnsTheSharedEntriesForTheUIThread`, `TestFullBackupImportsEndToEnd` |
| Opening a book | the store reads run on a goroutine, the route waits for the session, a newer open drops an older one | `TestReadProjectSnapshotCarriesTheWholeBook`, `TestTheRouteWaitsForTheSession`, `TestOpeningABookCompletesBeforeItReturns` |
| Full backup export | each book is read on a goroutine, the failure names the book, and the payload carries the body from disk | `TestReadExportProjectFillsTheBodyAndNamesFailures` |
| Shelf export | a closed book packs the body into the payload and the stored source into the source field; the reads run off the UI thread | `TestReadProjectArchivePacksAClosedBook`, `TestReadProjectArchiveReportsAMissingPayload` |
| Branch copy | a branch inherits the translation source and its segments re-keyed onto the copy, from the open session when the parent is open | `TestABranchInheritsItsTranslationWork`, `TestABranchTakesTheUnsavedSourceOfTheOpenBook` |
| Reset a book | the shelf card's 重置本书… clears archives, plot, rules and chat and keeps the text, the chapters and the translations; the open book is reopened | `TestResetBookStateKeepsTheTextAndClearsTheState`, `TestTheShelfCardResetsThroughAConfirmation` |
| Composer draft | the draft is stored in the payload and restored on open | `TestTheComposerDraftSurvivesClosingTheBook`, `TestSendingClearsTheStoredDraft` |
| Withdraw and variants | 撤回 removes a turn and everything after it, refills the composer and offers the stretch back; 清理历史版本 keeps the shown variant | `TestWithdrawingAUserMessageRefillsTheComposer`, `TestTheChatOffersTheWithdrawalBack`, `TestKeepingOnlyTheShownVariant` |
| Rollback and clear | 回退到此 puts the instruction back in the composer and cuts the rest; 删除当前版本 keeps the other variants; 清空聊天记录 asks first and keeps the book | `TestRollingBackPutsTheInstructionBack`, `TestDeletingTheShownVariantKeepsTheOthers`, `TestTheMoreMenuClearsTheConversationThroughAConfirmation` |
| Copy and append | 复制 writes the clipboard and reports a rejected write; 追加到末尾 appends with the paragraph break and the undo receipt | `TestCopyingAReplyWritesTheClipboard`, `TestCopyingReportsAClipboardFailure`, `TestAppendingAReplyGoesToTheEnd` |
| Chat row density | a turn keeps two actions inline and the rest behind ⋯, and the menu performs them | `TestCopyingAReplyWritesTheClipboard` (through the row menu), `TestTheChatOffersTheWithdrawalBack` |
| Shelf card | the cover sits over the title and the meta line, so the title has the card's width instead of a sliver beside it | `TestAShelfCardStacksItsTextUnderTheCover`, `TestTheShelfReflowsWithTheWindow` |
| World page alignment | the masthead title and the section fields start on one left edge | `TestTheWorldMastheadLinesUpWithItsFields` |
| Setup version | the wizard renders `version.Version`, and the setup command carries no version literal | `TestTheSetupProgramShowsTheShippingVersion` |
| Picker layout | the name field and the buttons sit at the window's foot, and the panes fill the height (previews) | `TestThePickerKeepsItsActionsAtTheWindowFoot` |
| Shortcuts | `Cmd/Ctrl S`, `1`, `2` and the comma key reach their pages from the window, and the page keys fall back to the shelf with no book open | `TestTheWindowShortcutsReachTheirPages`, `TestThePageShortcutsFallBackToTheShelf`, `TestPaletteShortcutsMatchTheWindowBindings` |
| Narrative pruning | withdrawing a turn drops the beats it produced and their descendants, moves the head back, and the undo restores both | `TestWithdrawingPrunesTheBeatsOfTheRemovedTurns`, `TestPruningKeepsUnrelatedBeats` |
| Entity resolver | generic titles and pronouns never become pages or aliases, extraction appends by sentence, and identity/summary/voice do not copy each other | `TestGenericTitlesDoNotBecomeEntityPages`, `TestExtractionAppendsInsteadOfReplacing`, `TestCrossFieldTextDoesNotCopyOtherFields` |
| Key-event ledger | the extraction keeps only grounded events, a weaker pass cannot rewrite or close one, the author can, and the ledger survives a save | `TestTheExtractionKeepsOnlyGroundedEvents`, `TestAWeakerPassOnlyFillsTheEmptyFields`, `TestAClosedEventOnlyReopensFromTheAuthor`, `TestCreatingAnEventThroughTheEditorSavesIt`, `TestTheLedgerRowActionClosesAndFiltersAnEvent` |
| Graph write-ahead log | a commit appends instead of rewriting, a torn tail is dropped, a broken middle frame is reported, the log folds into the baseline at forty frames, and a pruned node forces a baseline rewrite | `TestACommitAppendsToTheLog`, `TestATornTailIsDropped`, `TestABrokenMiddleFrameIsReported`, `TestTheLogCompactsAtTheThreshold`, `TestAPrunedGraphRewritesTheBaseline` |
| Entity merge round | the prompt carries both sides, the answer must cover every candidate, chains resolve to the archive, and a merge moves facts and beliefs then survives a replay | `TestTheDedupePromptNamesBothSides`, `TestTheDedupeReplyMustCoverEveryCandidate`, `TestTheDedupeAnswerBecomesMerges`, `TestAMergeFoldsTheLoserIntoItsPage`, `TestTheDedupePassCommitsAMergeNode` |
| Consistency audit | the prompt matches the iOS text byte for byte, an empty answer is a clean pass, a malformed one is an error, and a superseded run cannot install its issues | `TestTheConsistencyPromptMatchesTheIOSText`, `TestTheConsistencyPromptCarriesItsSections`, `TestTheConsistencyAnswerBecomesIssues`, `TestAMalformedAuditAnswerIsAnError`, `TestAStoppedAuditIsDropped` |
| Request log | the log trims by count and by the 200,000 Token budget, keeping the newest; one snapshot or the whole log can be dropped | `TestRequestSnapshotsTrimByCountAndBudget`, `TestAnOversizedSnapshotSurvivesAlone`, `TestPromptReviewDeletesSnapshot` |
| Cover import | the size guard, read and decode run on a goroutine and only the payload returns | `TestReadCoverImageAcceptsAPicture`, `TestReadCoverImageRejectsWhatItCannotUse`, `TestCoverImportLandsOnTheUIThread` |
| Context menus | `ui.PopoverMenu`, drawn by MyGo: rounded, overlay shadow, arrow keys, End, type-ahead and submenus; the shelf card's 导出 submenu exports a book without opening it | `TestLibraryContextMenu`, `TestLibraryContextMenuFromKeyboard`, `TestTheShelfMenuExportsABookItDoesNotOpen` |
| Danger items | 移到回收站 and 永久删除 carry the danger colour | `libraryContextMenu` in `library.go` |
| Command palette | arrows with wrap-around, Enter runs the highlighted row, shortcuts shown only for real bindings | `TestCommandPaletteKeyboardRunsTheHighlightedCommand`, `TestCommandPaletteKeepsTheSelectionInsideTheResults`, `TestPaletteShortcutsMatchTheWindowBindings` |
| Open/save picker | `internal/filedialog`: breadcrumb, known folders through the Windows Known Folder API, preview column with an 8 KB text limit (`previewBytes = 8 << 10`) and image decoding, overwrite confirmation | eight package tests plus `TestInstallStopsAtTheFailingPhase` for the installer's use |
| Setup program | `cmd/installer`, a separate MyGo program with a three-step wizard, progress checklist and result step | `internal/installer` at 75.3% coverage; `scripts/build-installer.ps1` |
| Theme and DPI | one palette for app, picker and setup; `PerMonitorV2` manifest; sizes in DIP with no second zoom | the build reports file version 0.5.55 and the manifest |
| Live appearance sync | switching the appearance under a running window replaces the picker's and the setup program's surface without reopening | `TestThePickerFollowsALiveThemeSwitch`, `TestTheSetupProgramFollowsALiveThemeSwitch` |
| Per-monitor DPI | the writer's send action keeps its DIP position and height at 100%, 200% and 300% while the image doubles, and no page applies a second zoom | `TestScalingDoesNotChangeTheLayout`, `TestNoPageAppliesASecondZoom` |
| Hover and press | the control's box stays the size the layout gave it through the animation while its pixels change | `TestHoverAnimatesWithoutResizingTheControl` |
| Release scripts | installer packaging and release tag helpers live in `scripts/` | `scripts/build-installer.ps1`, `scripts/release-tag.ps1` |

## 4. Code governance and versioning

```
task quick                        all checks passed
task check                        cross builds pass
```

- `golangci-lint` runs the default linters plus `revive`, `misspell`,
  `modernize` and `gocritic`'s diagnostic tag from `.golangci.yml` and reports
  zero issues; the only exclusions are `revive`'s exported and
  unused-parameter rules in test files.
- No production file exceeds 500 lines by the measurement above; the largest is
  `internal/app/design.go` at 479. The 616-line provider page, the 1,036-line PC
  Core server, the settings page, the file dialog, the writing settings page and
  the installer were split by seam into state, view, appearance, corpus and
  action files; `settings_display.go` now holds the appearance and typography
  settings apart from `AppSettings`.
- Comments explain intent; notes that narrated a refactor were removed.
- SemVer: 0.5.55, with `internal/version`, both `mygo.json` files and the artifacts in
  step. `CHANGELOG.md` keeps a section per release and `dist/RELEASE-0.5.55.md`
  records the release notes.

## Checks that need a device or a live provider

These are manual acceptance checks, not unfinished code work: the archive JSON
half of item 3 is covered by `TestFullBackupCarriesTheNewThinkingLevels`.

1. Pixel-level acceptance at 100%, 150% and 200% scaling on a real display (no checked-in preview harness; capture frames with `ui.Tester.Image()` or inspect the running app), including a drag of the thinking slider through every stop.
2. Rehearsal of `dist\FrthinkSetup.exe` against a real installation: install, launch, verify DPI scaling & dark mode inheritance, and uninstall leaving `%AppData%\Frthink` untouched.
3. Live round-trip pairing with Android `v0.8.236` over LAN/Tailscale, an iOS archive round-trip, and an Android full-backup import carrying the new `thinkingLevel` values.
4. One live call per changed provider path: OpenRouter with a mandatory-reasoning model, a DeepSeek `max` effort, a Gemini 4 `xhigh` effort, Anthropic adaptive thinking with `output_config.effort`, Gemini schema sanitizing and cache fallback, DeepSeek streaming usage, and OpenAI reasoning models with `max_completion_tokens`.

## 5. Client Parity (iOS & Android v0.8.236)

Desktop writes readable JSON archives (the same document the phone clients
write) along with `AES-256-GCM` encrypted `payload.json` with a
paged body and verbatim prompts (`internal/core/prompts`). Platform adaptations:

- **Sidebar & Navigation**: Chapter directory appears in the sidebar only on `/read/{id}`; Writer keeps the rail clean; narrow windows collapse to a 64 DIP icon rail.
- **Reader Display**: Independent `readerDisplayPopover` controls Reader font (`ReaderFont`), size, line height, paragraph gap, and dark paper; Settings > 外观与交互 configures global `界面字体` (`UIFont`), `阅读字体` (`ReaderFont`), 6 theme families, and System/Light/Dark 3-in-1 appearance cycling.
- **Desktop Direct Actions**: Message cards expose insert, regenerate, summary, and delete directly on hover/focus instead of requiring mobile multi-select first; `Cmd/Ctrl Z` and insert undo replace shake-to-undo.
- **Android v0.8.236 Core Parity (verified against `Frthink.apk`)**:
  - Room tables (`projects`, `project_manuscripts`, `project_snapshots`, `project_source_documents`, `translation_segments`, `project_deletion_tombstones`, `source_blobs`, `source_blob_links`) map 1:1 to Desktop's encrypted store, paged body, `LocalSourceDocument`, translation store, `deletion_tombstones.json`, and PC Core source store.
  - PC Core HTTP endpoints (`/v1/health`, `/v1/launcher/health`, `/v1/events`, `/v1/events/replay`, `/v1/distillation/capabilities`, `/v1/distillation/sources`, `/v1/distillation/jobs`, `/v1/distillation/conflicts/`, `/v1/body-sync/*`) are all implemented with bearer-token auth and tombstone checks.
  - Runtime features: `AgentProfile`/`SkillProfile` with model override, `AgentTaskUi` live banner, `IncrementalDraftJournal`, `GlobalPromptCacheHitTokens`/`MissTokens`/`GlobalCacheMetricsRequests`, and backup token sanitization.
  - Intentionally Android-only (not ported to Desktop): `LlmTransferService` foreground service, WebView Markdown editor bundle, bundled 25.58 MB TTF, and `HeavyDistillationBackend` toggle (Desktop runs distillation directly against the active LLM).
