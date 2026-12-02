# Trama 0.5.0

Released 2026-11-29. This release carries the parity and layout work that accumulated
after 0.4.0 was built but before any tag was cut, so the 0.4.0 notes are folded in here.
The product also takes the name the iOS client adopted in the same update, and the
key-event ledger arrives with it. 0.4.0 itself brought 提炼文风 to the desktop: the
writing desk can read the book, ask the model for a written imitation guide, and file
the passages it selected as imitation samples.

## The graph write-ahead log

Every narrative commit used to rewrite `story_graph.json` whole, so a long book paid for
its entire graph on each plot beat and a crash in the middle of a write could leave half
a file behind. The iOS update added `StoryGraphWAL`; the desktop now has it too.

The frame format is the iOS one: the `FRWL` magic, a four-byte big-endian length, then
one record sealed by the store's payload cipher. A record is either a node to insert or
replace or a new head, encoded in the single-key envelope Swift's enum encoding writes,
so a log from either client replays in the other. `persistStoryGraph` compares the graph
on disk with the graph being saved and appends the difference; `openStoryGraph` and
`Session.LoadStoryGraphLog` replay it.

Three rules came straight out of the Swift file. A frame that fails to read is dropped
when it is the last one and reported as corruption otherwise, because a silent drop in
the middle would lose a commit that newer frames depend on. The log is folded into the
baseline once the frame count would reach forty. A head that names a node the graph does
not hold is ignored, so a half-written log cannot point the graph at nothing.

Two desktop cases needed their own rule. A removed node cannot be expressed as an
addition, so pruning and 重置本书 rewrite the baseline and delete the log; without the
delete the next open would replay the removed beats back in. A store built without a
cipher, which the tests and a debug run do, passes the frame bytes through instead of
sealing them, matching how `writeEncryptedFile` treats a missing key.

## The entity merge round

The iOS sync engine ends with a dedupe pass: after extraction it asks the model which of
this round's new pages are the same person or place as something the archive already
holds. The desktop had neither the prompt nor the pass.

`narrative/entity_dedupe.go` carries both halves. The prompt is the iOS text, listing this
round's pages by index and up to forty archive pages by candidate index, ranked by shared
characters with the new pages so a large archive still fits one request. The parser
refuses an answer that skips a candidate, out-of-range indices, and a page merging into
itself, and it walks merge chains so a page pointing at another new page that points at the
archive lands in one step.

The merge itself is a `PlotNodeDelta`, so it replays and undoes like any other commit. That
needed one new field: `entityPageRemovals`. When a page disappears the reducer drops its
facts, beliefs, thread references, event participations, POV and conflict warnings in the
same pass; the migration arrives as ordinary fact and belief entries on the surviving page,
where the existing slot rule keeps whichever side has the higher authority. A merge that
only lived in `narrative.json` would come back the next time the graph was replayed, which
is why it had to be a node.

## The narrative page as cards

The page was one column split by hairlines, with a sentence of explanation under every
heading. Nine modules in one scroll is a page a writer has to read to navigate, so each
module now sits on its own rounded surface: 写作规则, 从正文续记, 词条与事实, 伏笔,
关键事件, 一致性审校, 分支, 长篇记忆 and 文风与记忆. The selected entry opens as a panel
inside its card, and the module's one-line hint stays only where it teaches something the
controls do not.

Building it turned up a real defect. A card carrying the shared surface transition animated
its own height every time its content grew; for those 160 ms the cards below stayed at the
old offset and overlapped the card's last row, so a click aimed at a button in that row
landed on the next card's heading instead. Three tests caught it by failing to click. The
section cards now use the same material without the transition, which is `cardMaterial` plus
`card`, and the reason is written beside both.

## The consistency audit

`ConsistencyCheckWorkflow` on iOS checks the manuscript tail against the archive on
demand. The desktop now has it as 一致性审校 on the narrative page, and the prompt is the
iOS text byte for byte: `testdata/consistency-system.txt` holds the system prompt taken
from `ConsistencyCheckWorkflow.buildMessages`, `testdata/consistency-user.txt` holds the
four-section user template with Swift's interpolation markers, and a test compares both
against what the client builds. The first port had the words right and the data wrong: it
fed the narrative entity pages and prospective threads, while iOS reads the world book's
enabled character cards, their dynamic snapshot, and its open plot threads. Those are now
the inputs, rendered by `CharacterDynamicSnapshot.RenderedSummary` and
`PlotThread.RenderedLine`, which are the Go forms of the two Swift renderers, quirks
included: a snapshot line repeats the character name because the iOS part does.

The earlier passages come from `RecallHistoricalExcerpts` with the same window, result
count and token budget, and the query terms are the active cards' names and aliases as on
iOS. The answer becomes issues with a category, a severity, the evidence, the contradicting
line and a fix. The request runs off the UI thread under the same generation guard as the
style pass, so a stopped or superseded run cannot install its issues.

## The key-event ledger

The iOS update added `EpisodicEvent`, a structured record of the turns that matter,
sitting between the loose plot beats and the pyramid summary: a title, the storyline it
belongs to, the scene, the participants, the cause, the development, the outcome and
whether it is still open. The desktop had no such model at all.

The port is `internal/core/narrative/episodic.go` plus `episodic_parse.go`. The
workspace keeps the events in a map keyed by id and writes them to `narrative.json` as
`episodicEvents`, under the same field names the iOS Codable keys use, so a graph file
carries them in either client. The extraction accepts an `events` array next to facts,
beliefs and threads and keeps only the events the excerpt can ground: a quote that
matches, the title appearing in the prose, or an id the archive already holds. A guessed
scene is counted as dropped rather than stored, which is the rule the iOS extractor
applies.

Two merges keep the ledger honest. An event that arrives with a weaker authority than
the recorded one may only fill fields that are still empty, so a model pass cannot
rewrite the author's wording. A closed event stays closed unless the author reopens it
or a pass at the same rank reports it resolved again; that rule is pinned by a test
that was deliberately broken once to watch it fail.

The writer prompt gained a block of the events still in motion, capped at four, each
line clipped to one sentence, so a long book cannot push the recent prose out of the
context window.

`关键事件` under 世界 › 剧情线 shows the ledger: a status filter, the open count, the
events grouped by storyline, each row carrying its scene, participants and causal
clauses, with 编辑, 标为已完结 and 删除 beside it. Creating an event opens an inline
editor for the title, storyline, scene, the three causal fields, a 此事已完结 toggle and
a chip per entity the book has, because a desktop window has no sheet to present and an
inline form under the section head keeps the fields on screen.

## The name

Trama is now the product name in the window title, the brand mark, the Start menu
shortcut, the install directory, and both `mygo.json` manifests. The icon changed with
it: the iOS client replaced its AppIcon in the same update, and the desktop ships that
1024 px mark so the taskbar, the shortcut and the setup program carry the same identity.
Its ground is the cream the interface already uses, so the title bar draws it inside a
hairline tile rather than letting the mark dissolve into the bar at 18 DIP; the render in
`internal/app/tmp/preview-library.png` shows the result, and the icon extracted from the
built `dist/Trama.exe` confirms the binary carries it. The module path stays
`frthink`, and the `.frthink` archive, the `frthink.payload-key` secret and
`%AppData%\Frthink` keep their names, so every book written before the rename opens
unchanged.

## The flow

`提炼文风` and `重新提炼` sit under 世界 › 文风与规则, next to the 仿写模板 they
write. A run does two things in the background, on a context that the session
switch cancels:

1. `narrative.SelectExemplarPassages` walks the manuscript in 400-token windows,
   keeps the ones of at least 180 characters with three sentence ends, and picks
   up to five spread evenly across the book. Each slot takes the window whose
   speech ratio is closest to the book's, penalising a window far more
   conversational than the rest.
2. `narrative.DistillMessages` asks for the guide in the same words the iPhone
   sends: the statistics line, the existing template when there is one, and a
   layered sample of the book sized to the input budget minus the system prompt,
   the template and a 256-token answer, never below 512 tokens.

The guide lands in `World.StyleTemplate`. A book that already has one keeps it
unless the author chooses 重新提炼, which fuses on top of it; that is the
difference iOS draws between `distillStyleProfile()` and
`distillStyleProfile(refreshTemplate: true)`, and the summary line says which of
the four outcomes happened.

The passages become 仿写样本 in the book's own corpus library, named
`本书节选 · <title>`. A second run refreshes that library instead of stacking a
second one beside it, and the same entries are mirrored into the preserved style
the writer reads, as `syncWorldChangesIntoNarrativeWorkspace` mirrors them on
iOS.

## The labels

`narrative.ExemplarPromptsMessages` numbers the passages and asks for one
`[场景:…｜节奏:…｜对白:…]` label plus a 25-to-45-character technique per passage.
`narrative.ParseRegister` accepts half-width `|` and `:`, the synonym words a
model reaches for (打斗 for 动作, 独白 for 心理), and an untagged title from an
older library. `narrative.ParseExemplarPrompts` rejects a reply whose line count
does not match the passages: labelling by position would give every sample its
neighbor's technique, so a mismatch keeps the fallback titles instead.

## Three file reads that still ran on the UI thread

Opening a book was the slowest of them. The shelf's click handler read the payload,
the page tail and its metadata, the translation source, the translations, the
narrative document and the story graph before the writer appeared, and a book of a
few hundred thousand characters spends that time decrypting and parsing. The reads
now live in `readProjectSnapshot`, which touches the store and nothing else and runs
on a goroutine; `applyProjectSnapshot` installs the result on the UI thread. The route
to the writer is pushed from the apply, so a book whose `payload.json` is gone now
reports on the shelf instead of opening a writer with no session. `a.openRun` drops a
snapshot whose book was left or replaced, and `CloseProject` bumps it so a load in
flight cannot resurrect a closed book.

A headless test has no window, and that is the same condition that makes `runOnUI`
run inline, so a test takes the read directly: `TestOpeningABookCompletesBeforeItReturns`
holds that contract for the rest of the suite, and it is the one branch the automated
tests cannot cover. The async branch was exercised by launching the built program and
watching it stay up, not by a scripted click.

A full backup was the next one: the button handler read every book before the save
dialog appeared. `readExportProject` is the store half now, and it names the book that
failed. Adding a provider no longer writes the settings file inside the click either:
it schedules the same debounced save every other settings change uses.

The import flow already read a backup on a goroutine, but the write half ran inside
`a.Update`: importing three books encrypted three payloads and every page while the
window waited. `writeArchive` now takes the store and the owner id, touches nothing
else, and runs on the import goroutine; the shelf refresh and the shared-entry merge
happen in the UI half. `TestWriteArchiveReturnsTheSharedEntriesForTheUIThread` holds
the split.

A cover picture was read, size-checked and decoded inside the click handler of the
book dialog. `readCoverImage` is now the blocking half, called from a goroutine, and
only the base64 payload returns to the UI thread. `TestReadCoverImageAcceptsAPicture`
and its rejection cases cover the blocking half; `TestCoverImportLandsOnTheUIThread`
waits for the field.

## A section head every long page shares

剧情线 stacked seven sections separated by hairlines, so nothing said where one
ended and the next began; 从正文续记 put the provider name on the left and two
buttons on the right of the same line, which read as an accident. `sectionHead`
draws a title, one hint and the section's actions on one baseline, and the
narrative page's four editing sections use it: 写作规则, 从正文续记 (with the
provider and the explanation in the hint), 词条与事实 and 伏笔.

## An entity pass that invented 侍卫 and 他

The iOS update replaced the old worldbook dedupe with `NarrativeEntityResolver`, and the
desktop port had neither of them. Its entity pass created a page for every name in the
reply, so 侍卫, 老者 and 他 each became a character whose facts then belonged to several
people at once, pronouns went into the alias list, and a second pass replaced the identity
and summary the archive already held.

`internal/core/narrative/entity_resolver.go` now carries the deterministic half of that
file: the generic-title and pronoun lists, name normalisation, alias sanitising, sentence
splitting and appending, cross-field dedupe and the merge helper. `ParseEntities` uses
them, so a reply adds sentences instead of replacing them, and a title that describes
whoever is in the scene is dropped before a page is built.

The LLM dedupe pass (`buildDedupeMessages` / `parseDedupeResponse` on iOS) and the
`EpisodicEvent` ledger are not ported yet; both are listed in `PLAN.md` as the next parity
items.

## A withdrawal that left the plot behind

撤回 removed the turns and kept their story beats, so the plot graph still described
scenes whose instructions were gone. iOS prunes them in `pruneStoryNodes(forMessageIDs:)`
and keeps a `StoryRollbackSnapshot` for the undo, which is why its withdrawal toast can
put both halves back.

`StoryGraph.RemoveNodesForMessages` collects the beats that name a removed message, walks
`childrenByParent` so secondary causal edges come along, moves the head to a surviving
ancestor of the earliest dropped beat, clears the checkpoints of everything it removed
and replays the workspace from the new head. `pruneNarrativeForMessages` runs it from
撤回 and 回退到此, and `withdrawnTurns` now carries a copy of the graph so 撤销 restores
both the conversation and the plot.

The first fixture built only two nodes because every `ParentID` pointed at the same loop
variable; `TestWithdrawingPrunesTheBeatsOfTheRemovedTurns` needs three and caught it. With
the prune stubbed out the same test reports three nodes left, so it measures the pruning
rather than the fixture.

## Four keys a writer expects

The window bound the palette, the rail and focus mode and nothing else. It now also binds
Cmd/Ctrl+S to save the open book (with the 已保存 toast), 1 and 2 to the writer and the
reader, and the comma to settings. The page keys go to the shelf when no book is open
rather than pushing a route with nothing behind it.

The palette advertises each key beside its command, spelled 「Cmd/Ctrl + S」 the way the
composer already spells its own, and the shortcut test now fails on any command that
advertises a key no window binding has.

## Two cards that stopped at different heights

宇宙 and 设置 › 技能与预设 both draw an index card beside an editor card, and both put
them in a row aligned to the top. The index card ended where its list ended, so the page
looked like two panels that happened to sit side by side. `AlignItems(ui.Stretch)` on the
row gives both cards the same height in each case, which is how the writer's own two panes
already behave.

## A picker with a band of nothing in it

The dialog capped its list at 300 DIP, so in a 530-DIP window the panes ended a third of
the way up and the name field floated below them with empty surface between. The list
and the preview scroll grow inside the dialog's own height now, and the field with 取消
and 打开 sits at the foot; the `listHeight` arithmetic is gone with it.

The guard is partial and the comment says so: `TestThePickerKeepsItsActionsAtTheWindowFoot`
proves the buttons sit at the foot, which the access tree can measure, while the pane
height only shows in the preview. Two attempts to assert the pane height passed with the
old cap put back, because the tree reports a single scroll box for the whole body, and a
test that passes either way is worse than none.

## The setup program that said 0.1.3

The installer preview showed 「Frthink Desktop 0.1.3」 while the release is 0.4.0. The
product passes `version.Version` into the wizard, so the window was right; the test
fixture hardcoded a number, and every preview since has carried it. The fixture now takes
the shipping version, and `TestTheSetupProgramShowsTheShippingVersion` reads
`cmd/installer/main.go`, fails on a hardcoded version literal, and asserts that the
rendered title carries `version.Version`.

## The translation pane's stray counter

「0/1 段」 sat right after 重译全部, where it read as a leftover token. It says
已完成 0 / 1 段 now. The vertical split also defaults to 32% instead of 40%, because the
segment detail is what the author reads and it was starting a third of the way down the
pane.

## Three left edges on the world page

The 200% render of 世界 showed the title starting 44 pixels left of the section fields
and the tabs 12 more: the masthead was drawn in a band `contentWidth + 48`, while every
section added a 32-DIP horizontal inset inside a `contentWidth` column. The band is now
exactly the content width and the sections inset nothing horizontally, so the title, the
 tabs and the fields share one edge. `TestTheWorldMastheadLinesUpWithItsFields` compares
the two left edges and has to skip the sidebar, which shows the page name too.

The provider card had the same state-versus-action confusion: 当前AI服务商 and 翻译模型
were plain text sitting between two links, which reads as a disabled button. They are
pills now, labelled 当前 and 翻译, in a helper called `statusPill`.

## A shelf card with no room for its title

The 200% render of the shelf showed every book as 「未命 / 名…」 beside its cover, with the
size line cut to 「144…」. A card is a `ui.ButtonBase`, and a button lays its children out
in a row: the 144-DIP cover plus the card's padding left a few DIP of width for a 168-DIP
card's title column. The card now stacks the cover over the title and the meta line, both
constrained to the cover's width so a long title wraps to two lines instead of pushing
the card wider.

The title no longer turns accent red on hover. It looked like a defect in every render,
and the lift and the darker border already say the card is under the pointer, so the
color change only added noise.

`TestAShelfCardStacksItsTextUnderTheCover` measures the card's height against the cover:
the stacked card is about 78 DIP taller, and the old row layout fails the check.

## Nine links under every reply

The 200% render of the writer showed the cost of the last two turns plainly: every reply
ended in three wrapped lines of links (复制 插入到光标处 追加到末尾 重新生成 回退到此
折叠为摘要 删除气泡), which pushed the reply itself up and made the column read like a
toolbar with text above it. iOS keeps those in a long-press menu, and the desktop
already had one drawn by the framework, so the row now keeps 插入到光标处 and 重新生成
and the rest moved behind ⋯; the user row keeps 撤回 and gained the same menu.

The ⋯ is a `ui.PopoverMenuButton` styled down to the weight of the text actions beside
it. The first attempt used `Element.PopoverMenu` on a text button, which only opens on
right click, so a left click did nothing; the preview caught it because the button drew
as a bordered control.

## A temporary directory that was not empty

`TestWriterRunsNativeReadToolLoop` failed once in a full run with "The directory is not
empty" from `TempDir` cleanup: the test had ended while its two-second autosave was
still pending, and the write landed in the directory being removed. `newTestApp` now
stops the session autosave and the settings debounce when the test ends. Three
consecutive full runs of the package are clean since.

## A request log that only grew

提示词回看 stores the exact messages sent with each request. The desktop capped the log
at thirty records and stopped there; iOS added a second cap after noticing that thirty
large prompts alone made the payload expensive to encrypt on every save, and the comment
in `recordRequestSnapshot` says so. `trimRequestSnapshots` now applies both: at most
thirty records and at most 200k estimated input tokens, always keeping the newest one so
an oversized request can still be opened.

The page also had no way to drop anything. It now offers 删除这条 and 清空记录, the second
behind a confirmation because there is no undo. `TestRequestSnapshotsTrimByCountAndBudget`
failed with the count-only trim put back, reporting 600,000 tokens in 10 records.

## 复制与追加到正文

Two actions the iOS reply menu had and the desktop did not. 复制 writes the reply through
`mygo.Clipboard` with a `transfer.TextData` item; the write sits behind a package variable
because a headless test has no clipboard, so `TestCopyingAReplyWritesTheClipboard` swaps
it and checks the text and the toast, and `TestCopyingReportsAClipboardFailure` checks
that a rejected write reports instead of claiming success.

追加到末尾 appends instead of inserting at the caret, and it adds the paragraph break
iOS adds so the reply cannot run into the last paragraph. It records the same
`BodyAppendReceipt` as an insertion, which is what makes 撤销插入 remove it;
`TestAppendingAReplyGoesToTheEnd` appends and undoes.

Adding those two actions pushed `messageRow` to cyclomatic complexity 32, past the gate.
The row is now the user row, the reply row, its variant picker and two action groups,
which is also easier to read than the single nested closure was.

## 回退、删除版本，与一个标签说错的事

The reply row now carries 回退到此. It finds the instruction that produced the reply,
puts it back in the composer and removes everything from that instruction on, which is
what iOS `performRollback` does, and it reuses the undo row 撤回 already has.

删除当前版本 was also wrong: it was wired to `DeleteMessage`, so asking to drop one
regeneration dropped the message and all of them. `DeleteSelectedVariant` mirrors iOS
`deleteSelectedVariant:` and removes only the variant on screen, taking the bubble with
it when that was the last one. `TestDeletingTheShownVariantKeepsTheOthers` failed when
the old behaviour was put back.

The conversation can also be cleared from the writer's 更多 menu behind a confirmation.
iOS has the same action without one; the desktop asks because there is no undo for it
and the menu is one click away from the editor.

## The composer draft, and a chat that can be taken back

Two more differences from iOS, both in the writer's notes column. The composer draft
lived in memory only: iOS stores it in `payload.composerDraft` on every change and puts
it back when the pane appears, so a half-typed instruction survives closing the book.
`Session.Sync` now writes it, `NewSession` restores it, and
`TestTheComposerDraftSurvivesClosingTheBook` closes and reopens a book around a draft.

Withdrawal was missing altogether. `Session.WithdrawFrom` removes a turn and
everything after it and returns the stretch with its index, which is what iOS
`withdraw(from:)` does; the app refills the composer with the withdrawn instruction and
keeps the previous draft, and a row above the composer offers the stretch back.
`undoWithdraw` restores the messages at their index, never at the end, because a turn
added after the withdrawal would otherwise land in front of it. Replies with several
regenerations gained 清理历史版本, which keeps the variant on screen.

The UI test for the undo row found a crash that predates this change: a row action
removes messages while `ui.List` still walks the count it read at the start of the
frame, so the row builder and the key and label closures indexed past the end. 删除消息
and 删除气泡 could hit it too. The list now skips an index that no longer exists, and
`TestTheChatOffersTheWithdrawalBack` clicks 撤回 and then 撤销 through the real list.

## A missing action, found by reading the shelf

Comparing the iOS shelf card menu with the desktop one turned up an action the port
never had: 重置. iOS clears a book's archives, plot, rules and chat while keeping the
manuscript, its chapters and the translation work, and it offers the action from the
card menu behind a confirmation that says 「保留正文与章节，清空档案、剧情、规则与对话。」.

`resetBookStateIn` clears the payload fields iOS clears and writes an initial
narrative workspace and story graph. The open book is closed and reopened around it,
which keeps the session and the files in step without a second in-memory reset path
to test. The confirmation reuses the in-window dialog, so the destructive action
uses the app's own buttons and spacing.

## A branch that kept its translation work

`CreateBranch` copied the project and its payload and stopped there. iOS
`AppStore.duplicate` also saves the parent's translation source and its segments with
the `project` field rewritten to the copy, because the segment cache is keyed by
project. A desktop branch therefore opened its translation page empty and exported an
archive without the translation work, which reads as data loss next to a branch that
otherwise looks complete.

The copy now carries both. When the parent is the open book the source comes from the
editor instead of the file, because iOS duplicates the open session and the author
expects an unsaved edit to travel with the branch.

The first version of the test passed with the copy disabled, which is worth
recording: the loop that looks for the branch matched the parent too, since a root
project's `branchRootId` is its own id, and the last match won. Skipping the parent
explicitly made the test fail when the copy was removed and pass when it came back.

## A submenu that has a reason

The app's one drawn menu was flat, and the plan said no menu needed a submenu. It
does now: a book can be exported from its shelf card while another book is open,
which the menu could not do before because export read the session. `exportProject.go`
loads the payload, the body, the translations and the graph from the store by id, and
the card's 导出 submenu offers 书项目存档 and 正文 Markdown. Both tests walk the
submenu by path (`ChooseMenuItem("导出", …)`), so the drawn menu's nesting is
exercised with the app's own content rather than only in the toolkit's tests.

That closed-book archive carried the wrong fields for one release: the call passed
the manuscript where `frarchive.Export` expects the translation source, so the export
left `payload.Manuscript` empty and put the text into `sourceText`. The open-book
path had always filled the payload from the pages first. `readProjectArchive` now
does the same and passes the stored source, and
`TestReadProjectArchivePacksAClosedBook` reads the archive back and fails if the
manuscript lands in the source field. The same test showed a second gap: a book whose
`payload.json` was gone exported as an empty archive, because `LoadPayload` tolerates
a missing file; the export now checks for the payload first and says
"导出书项目失败".

## A click that did nothing, and a status read too early

The rebuilt card first asked `RowClicked`, which only reports inside a list, so a
single click on a shelf book did nothing at all. The card is a button now and
`TestOneClickOpensABookFromTheShelf` clicks its center and expects the writer.

提炼文风 writes its status on the run's goroutine and the window reads it on the UI
thread. Two tests read the flag before the status was visible and failed one run in
three. `App.styleDistillBusy` is an `atomic.Bool` stored last in the closure that
finishes a run, so a reader that sees the run finished also sees the guide and the
toast it produced; five repeated runs of the style tests now pass.

## The desktop pass, measured on the machine

The shelf and the writer were still shaped like a phone: a header row stretched
across the whole window, cards floating in a metric band, and a sidebar nav of
56-DIP rows with the icon above the label. The owner pointed at a live capture,
so the changes are shown on the machine, not only in renders.

- The writer header moved inside the manuscript pane and is drawn in a band of
the paper's measure plus 96 DIP. Its title now starts on the same x as the first
line of prose and its actions end at the text's right edge, instead of sitting at
the two edges of a maximized window. `writerBandWidth` holds that number.
- The shelf is a grid of whole cards: cover, title on two lines, word count and
date. Rows of cards replace the column-count grid, because a grid spreads its
leftover space across the columns and the gaps then differ from row to row.
`TestOneClickOpensABookFromTheShelf` covers the single click, which did nothing
before: a card asked `RowClicked`, and a row click only reports inside a list.
- The three-column metric band is gone; the count, the total and the last change
are one line under the page title. The synopsis left the shelf card for the
book-info dialog, so every card is the same height.
- The rail's destinations are single-line rows, 32 DIP tall, with their icons
beside the labels. The new-book action is a filled 32-DIP button rather than a
full-width text row that read like a text field.
- In the rail, a book's line under its title is now the word count and the branch
count, which both fit at 210 DIP; the timestamp stays on the shelf card.
- The reader toolbar moved into the reading measure, so its tabs and actions line up
  with the prose. Settings cap their column at 760 DIP, because two 448-DIP fields
  asked the eye to travel further than the value it was reading. The world masthead,
  its tabs and its panes moved into the content band together, and the detail pane
  now measures from that band rather than from the window.
- The translation workspace compares the source with its translation side by side,
  and its caveat moved under the actions it warns about.

## A sample that was sent twice

The distilled samples live in two places at once: the book's corpus library and
the preserved style the writer reads. The prompt builder rendered both, so the
same passage went to the model inside the corpus block and again inside the
style reference block. iOS removes the injected entries from the assembly
(`WriterPromptBuilder` lines 167 to 169) and the desktop now does the same:
`narrative.BuildPreservedStyleExemplarSection` reports which entries the style
block used, and the assembly drops those from its corpus entries before the
blocks are rendered, so `lastSourceIDs` matches what was actually sent.
`TestADistilledSampleIsSentOnce` counts the passage in the rendered prompt; with
the filter removed it reports two.

## Selection rules the desktop was missing

`styleExemplarMatchScore` now follows `StyleDistiller.exemplarMatchScore`:
a sample whose 场景 contradicts the scene the instruction asks for is dropped
rather than down-ranked, a request such as 少写对话 drops samples that carry
conversation it is trying to avoid, and a matching register earns 0.8 instead of
a keyword guess. `StyleFingerprint.SummaryLine` rounds half away from zero, as
Swift's `rounded()` does, so a ratio on a half percent reads the same on both
clients.

## Files over the line, and the guard for them

`style_distiller.go` grew to 597 lines while this feature was landing, and two
files that predate it were already past the limit. They are split along whole
declarations, and `TestSourceFilesStayUnderFiveHundredLines` now walks the
repository and fails on any production file above 500 lines:

| File | Before | After |
| --- | --- | --- |
| `narrative/style_distiller.go` | 597 | 484, plus `style_match.go` 111 |
| `narrative/graph.go` | 632 | 444, plus `graph_queries.go` 192 |
| `narrative/models.go` | 528 | 273, plus `models_state.go` 273 |
| `prompts/library.go` | 537 | 346, plus `library_text.go` 192 |

## A release script that runs where it is documented

`scripts/build-installer.ps1` ended in `Get-FileHash`, which a nested PowerShell
without the management module cannot resolve, so the documented command failed
after building both binaries. The digest is now computed with .NET and matches
`certutil -hashfile`.

## Tree, tests and documents

151 non-test Go files, 28,711 lines excluding blanks (30,746 with), 89 test files
holding 319 tests and 18 benchmarks. Coverage: app 63.6%, narrative 74.6%,
archive 84.3%, store 76.4%, prompts 65.8%, filedialog 71.0%, installer 83.8%,
install 66.7%, llm 57.1%, models 51.8%, design 100%, main 19.8%.

`CHANGELOG.md` carries the 0.4.0 entry, `docs/STATUS.md` adds the style rows to
the evidence table, `PLAN.md` records the distillation as done and the installer
digest for this build.

- The desktop pass ends with three guards that hold the shape it reached: the shelf
  reflows with the window (`TestTheShelfReflowsWithTheWindow`), Tab reaches every
  control and paints a ring (`TestTabDrawsAFocusRingOnTheShelf`), and no page writes
  a duration or transitions with an animation of its own
  (`TestMotionComesFromTheTokens`, which flags a bare or composite transition that
  does not name one of the shared animations).

## Artifacts

| File | Bytes | SHA-256 |
| --- | --- | --- |
| `dist/TramaSetup.exe` | 29,532,672 | `f4540d6f0305cd4ce7a35da1ed7bca0c9d00c810821b4264e19971e4c6428b92` |
| `dist/Trama-0.5.0.exe` | 18,072,064 | `2e48af58f0c5d5cad18d7efa9c537a31aee67c90b0460a66e9ab03afe7c570d9` |
| `dist/Trama.exe` | 18,072,064 | `2e48af58f0c5d5cad18d7efa9c537a31aee67c90b0460a66e9ab03afe7c570d9` |

Both report file version 0.4.0. The application binary carries the new strings,
checked by reading them out of the packaged executable: `提炼文风`, `重新提炼`,
`本书节选 · `, `节奏与对白基线` and `语域标签`.

## Verification

```
gofmt -l internal main.go cmd     → no output
go vet ./...                      → 0
go test ./... -count=1 -cover     → 14 packages ok (app 63.6%, narrative 74.6%)
golangci-lint run                 → 0 issues
GOOS=linux GOARCH=amd64 go build  → 0
GOOS=darwin GOARCH=arm64 go build → 0
```

New tests this release: `TestStyleDistillWritesTheGuideAndTheSamples`,
`TestStyleDistillKeepsAnExistingGuideUnlessAskedToFuse`,
`TestStyleDistillFusesWhenAskedAgain`, `TestStyleDistillRefusesAnEmptyManuscript`,
`TestStyleDistillReportsAFailedGuide`, `TestTheStyleTabOffersDistillation`,
`TestExemplarPassagesSpreadAcrossTheBook`,
`TestExemplarPassagesAvoidADialogueHeavyWindow`,
`TestOverviewSampleSpreadsAcrossTheBook`,
`TestOverviewSampleKeepsTheTextWhenItFits`,
`TestStyleChunksCoverTheManuscriptWithoutGaps`,
`TestDistillMessagesAskForTheImitationGuide`,
`TestDistillMessagesPlaceTheStatisticsAndTheExistingTemplate`,
`TestDistillSampleFitsTheSmallerBudget`,
`TestExemplarPromptsNumberThePassages`, `TestParseRegister`,
`TestParseExemplarPrompts`, `TestFingerprintSummaryRoundsLikeSwift`,
`TestStyleExemplarMatchDropsAContradictingRegister`,
`TestSourceFilesStayUnderFiveHundredLines`.

## Known limitations

The two model calls are covered against a local HTTP server, not against a
provider; the passage selection is checked on generated books, not on a real
manuscript. A pixel review on a real display and the installer rehearsal are
still owed, and `docs/ACCEPTANCE.md` is the procedure for both.
