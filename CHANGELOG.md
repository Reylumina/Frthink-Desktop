# Changelog

All notable changes to Frthink Desktop are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html): a patch for a
compatible fix, a minor version for a compatible feature, and a major version
only when the `.frthink` envelope, the JSON field names or the prompt text
change in a way an older client cannot read.

Release artifacts and their checksums live in `dist/RELEASE-<version>.md`. Tag
a release `v<version>` in Git at the commit that ships it.

The desktop port advances the patch digit for interface and parity revisions,
so a run of UI work reads as 0.5.1, 0.5.2 and so on. The minor digit is reserved
for a change to the shared wire format or prompt set that a same-minor client
cannot read, which keeps the version comparable with the iOS app.

## [0.5.46] - 2026-12-01

### Changed

- The writer is a flat writing conversation rather than a large rounded sheet.
  The transcript and composer share the work plane; the outer radius, rim and
  stacked shadows are gone. Paper material remains with the manuscript and
  reader. A 20 pt workspace title and one running-metadata line replace the
  chapter-head treatment, with `正文` and `对话` naming the two counts.
- Turns now have a deliberate vertical rhythm: 16 pt before an author's prompt,
  a compact right-aligned `Field` bubble without a rim or shadow, then the
  reply's unboxed prose. Plain conversation prose is left aligned instead of
  stretching short Chinese lines with full justification. The fixed composer
  remains behind one hairline, and its send target is 32 pt high.
- Diagnostics stay available without becoming a second transcript. CoT and the
  per-turn token estimate sit on a quiet 28 pt line below each reply; expanded
  reasoning uses 13 pt secondary prose below the answer. Copy, insert,
  regenerate, rollback, context and deletion actions appear on hover or keyboard
  focus. The footer space is reserved, so revealing those actions does not move
  the conversation. Streaming, interruption and context-exclusion states remain
  visible.
- The rail has one book identity. Its transparent switcher owns the shelf,
  recycle bin, creation and book switching; workspace routes show the current
  book's chapters instead of repeating its cover and title in a shelf row.
  Chapter selection from the writer opens the reading position. Other books
  remain in the shelf context outside the workspace. Navigation selection is
  one neutral fill with regular-weight ink, and the footer no longer repeats a
  shelf destination or adds another full-width rule. Save time moves out of the
  switcher; only unsaved and paused-save states remain there.
- The prompt anchor rail keeps its 32 DIP hit areas, smooth two-phase jump and
  scrub behavior, and gains a restrained track so its nodes read as navigation.


## [0.5.45] - 2026-12-01

### Changed

- The author's turn is a right-aligned bubble again. A chat reader locates
  their own instruction by the right edge before reading a word, so a
  left-aligned marginal quotation was a regression in use logic even though it
  read like a page. `userMessageRow` now draws a capped 640 pt bubble on the
  `Field` surface with a 1 pt `Edge` rim and a contact shadow; the reply stays
  unboxed page prose on the left. Role is carried by direction and material,
  not by making both roles the same shape.
- The rail's three zones are explicit. The book switcher is a 44 pt `Sheet`
  tile with a 24 by 32 pt cover and a 1 pt rim; the destination group gains a
  closing hairline; shelf rows mark the active book with a 600 weight title and
  tabular metadata; section labels move to 13 pt weight 600 with 8 pt above
  and 4 pt below; the footer gets 12 pt of air at both ends. `navRow` tightens
  the icon-to-label gap from 16 to 12 pt to match the shelf rows and raises the
  glyph from 16 to 18 pt for balance with a 14 pt label. The 34 pt row height
  and the no-accent-edge selected state stay.
- `docs/DESIGN.md` no longer contradicts the six families or the paper desk.
  The accent paragraph now distinguishes the neutral fallback from the family
  accents; the writing desk section states the sheet geometry, the right-hand
  bubble, the chapter head, the annotation bar and the current transcript
  behavior instead of the old 900 pt measure and two-boxed-roles layout; the
  navigation rail section carries the current dimensions.

## [0.5.44] - 2026-12-01

### Changed

- The writing desk now puts the conversation on a bounded sheet. `writerPaper`
  gives it the desk's paper face, a 1 pt rim and two stacked down shadows; the
  pane drives the sheet width and the sheet drives the text measure, so the
  inspector and the manuscript preview can be dragged without the prose ever
  reaching the sheet's edge.
- The header is a chapter head: a tightened 28 pt title, a 1 pt rule and a
  running head of chapter, length, save state and turn count in tabular figures.
  The title no longer repeats its own metadata.
- An author's instruction is a marginal quotation instead of a chat bubble: a
  2 pt accent rule at the left edge and indented prose at the UI size. Both
  roles now share the sheet's left edge.
- Reply prose reads with the conversation's looser leading (stored reading
  setting plus 0.3, capped at 1.85) and takes the sheet's full measure, so the
  chapter rule ends on the same edge as the running head's rule. A reply that
  opens with a bold-only line sets that line as a chapter head with its own
  rule. Markdown headings gain their own scale and rules from
  `chatMarkdownTheme`.
- The composer is an annotation bar at the foot of the same sheet, separated by
  one hairline rather than a second raised card. `writerSendButton` sets the
  accent explicitly: MyGo's stock primary button is only filled while the
  window is emphasized, so a background window now keeps the one solid accent
  action.
- `chatTranscriptTopInset` is shared by the list's top padding and the anchor
  jump's final alignment, so changing the page's breathing room cannot drift
  the jump away from the exact row top.

## [0.5.43] - 2026-12-01

### Added

- Clicking an anchor node now glides to the turn instead of teleporting.
  `ui.List`'s `TrackScroll` exposes the transcript's offset in DIPs, and
  `ScrollState.ScrollTo(0, y, motionScroll)` glides it with a 240 ms ease-out
  toward a content-weighted estimate. MyGo 0.10.0 has no animated
  `ListState.ScrollTo`, so a second phase calls the row's own
  `ScrollIntoView(ScrollIntoViewOptions{Block: ScrollStart, Animation})`:
  `reveal()` measures the row after it is built and glides the last stretch
  exactly. A final short glide restores the list's `Space3` top padding so the
  turn's first line stays clear of the scroll fade.
- `motionScroll` and `railSettle` join the shared motion tokens; a new headless
  test advances the tester clock and checks that the offset moves over many
  frames and lands exactly where `ListState.ScrollTo(row, Start)` would put it.
- A clean narrow-window real capture at 700 by 480 DIPs, taken by restoring
  those bounds from `window-state.json`. It shows the 64 DIP icon rail and the
  responsive composer without another window framing the grab.

### Changed

- The rail's six interaction fields move into `chatRailState` beside
  `chat_rail.go`; `App` keeps one `rail` field. Holding the pointer and dragging
  still uses the instant `ListState.ScrollTo` because a scrub must follow the
  pointer without lag, while a click uses the glide.
- `messageRow`, `messageBody`, `userMessageRow` and `replyMessageRow` return
  the row's root `ui.Element` so phase 2 can align that exact element.
- `docs/DESIGN.md` records the two-phase jump and the native APIs it uses.

## [0.5.42] - 2026-12-01

### Added

- `scrollFade` applies MyGo's native `MaskLinearGradient` to the transcript,
  the shelf, the three settings bodies and the reading page. Text leaving a
  scroll viewport now dims into the page instead of ending at a hard rectangle;
  the mask is paint-only, so wheel, touchpad and keyboard scrolling are
  unchanged.
- The prompt anchor rail scrubs. MyGo delivers a held pointer's moves to the
  element the press started on, so a pressed node maps the whole band and
  scrolls once per node the drag crosses. A click still jumps to its turn, and
  the drag's last row wins over the release click.
- `design.TooltipDelay` sets MyGo's theme delay to 300 ms. The first anchor
  preview waits that long and MyGo's warm window shows the next one at once as
  the pointer moves between adjacent nodes. The dot's hover colour eases with
  `motionHover`.
- Six tests pin the anchor rail's 32 DIP hit areas, band sizing, preview
  truncation, 300 ms first preview and instant adjacent switch, the shared
  delay token, and the six-step type scale.

### Changed

- Anchor nodes now sit in a 32 DIP wide clickable band. The 14 DIP visual
  gutter still frames the transcript, the dots stay aligned to its edge, and
  the band grows 32 DIP per turn up to 60 percent of the pane height.
- The type scale is six steps (12, 13, 14, 16, 20, 28). The unused 10 pt step
  is gone and the 11 pt micro step joins the 12 pt caption step, so no UI text
  sits below 12 DIP. `TestFontSizesStayOnTheTypeScale` holds the new ladder.
- `docs/DESIGN.md` now states the radius ladder, the six-family palette and the
  six-step type scale the code actually ships, instead of the values the first
  interface pass used.

## [0.5.41] - 2026-12-01

### Changed

- Raised surfaces carry a 1 px rim. `Palette.Edge` sits between `Rule` and
  `RuleStrong`, and cards and popovers draw it above their soft shadow, so a
  panel keeps a crisp outline instead of dissolving into a blur. The shadow
  ladder itself is unchanged.
- A turn's token count and actions appear only while the pointer is on the turn.
  The transcript now reads as prose at rest; hovering a turn reveals its copy,
  regenerate, insert and ⋯ controls. Keyboard focus still reaches them.
- Three tests that clicked a turn's menu now hover the turn first, and the token
  count test asserts the hover state per turn instead of counting every footer
  at once.

## [0.5.40] - 2026-12-01

### Changed

- A wide window keeps the manuscript beside the conversation. Below 1080 pt of
  page width the writer is the conversation alone, as before; above it the pane
  splits, the manuscript takes the right column (460 pt, resizable, closed by
  the inspector when that is open) and shows the tail of the current chapter,
  read-only, with the chapter title and one 打开 action. On iOS the body is a
  button because a phone shows one column at a time; a desktop window that is
  80% empty was the symptom of copying that decision.
- The conversation measure narrows from 900 to 780 pt and the bubble cap from
  720 to 640, so a turn's question and answer sit close enough to read as one
  exchange rather than two ends of the pane.
- The reply's thinking disclosure moved onto the attribution line. A reply with
  reasoning used to take three stacked single-line rows before its first word;
  it now takes two, and the opened reasoning draws under the answer.
- The writer header's actions are one right-aligned cluster. The spacer that
  split 正文/视角 from 资料/更多 made the row read as two toolbars; 改写 appears
  only while text is selected, instead of sitting there disabled.
- A conversation too short to fill the pane starts at the top instead of being
  pinned to the bottom, which left most of the window blank above it.

## [0.5.39] - 2026-12-01

### Changed

- The writing desk's right column is now three pages instead of the plot map
  alone: 剧情, 资料 and 提示词, switched by pill tabs in its header. 资料 carries
  the rows the materials popover showed — body and chapter counts, entity pages,
  plot acts, open threads, source length, the style template, the active writing
  rules, the send range, the continuation anchor and the scene boundary — and
  提示词 lists the last twenty requests with their model and input budget, newest
  first. Both were sheets and a separate page on iOS, where a phone can show one
  thing at a time; a desktop window keeps one of them beside the conversation.
  The column still starts folded and reopens on the page the author left, and the
  tabs carry an `信息栏 ·` accessible prefix so they do not collide with the
  header's own 资料 menu.

## [0.5.38] - 2026-12-01

### Changed

- 暖陶纸感 is the default palette. A settings document that names no family,
  which is every fresh install and every archive written before the six desks
  existed, now resolves to `editorial` instead of `cloud`; the theme row's
  fallback label follows. The resolution moved into `applyDefaultTheme`, so the
  rule is one testable place rather than an inline block in `New()`.
- A new settings document opens in the light rendering rather than following the
  system, so the first launch shows the desk the product is drawn for. An
  existing archive keeps whichever appearance its author already saved.

## [0.5.37] - 2026-12-01

### Added

- Multi-select on the transcript, which the iOS writer has and the desktop
  lacked: a turn's menu opens 多选消息, every turn then shows a check box at its
  leading edge, and the composer gives its place to a selection bar with 全选 /
  取消全选, a live count, 删除 and 完成. Deletion asks once for the whole set,
  removes only the marked turns, records them in `deletedChatMessageIDs`, and
  names the count in the confirmation body. The mode closes on 完成, on send and
  after a deletion; its delete control stays flat while a turn is streaming.

### Fixed

- `RadiusWindow` was 16 while `RadiusSheet` had grown to 18, so the radius
  ladder was out of order and `TestSpacingAndRadiusLadders` failed. The outer
  frame now sits at 24, above every panel.

## [0.5.36] - 2026-12-01

### Changed

- The navigation rail no longer repeats what the page already says. The book
  switcher is one 40 pt row with the cover, the title and the save state,
  instead of a second line carrying a word count the shelf row and the chapter
  list already show; the window crumb names the surface rather than the open
  book; the footer is `书架` and `设置` with no tally line; and the chapter
  header is the list header alone. The rail widens from 216 to 240 pt to match
  `docs/DESIGN.md`.
- The settings rail is 200 pt and each row carries its glyph and the section's
  current state: the active provider, the skill count, the shelf count, the
  theme name and the version. The old 120 pt column could hold only four
  truncated labels.
- The theme picker offers `浅色`, `深色` and the six desks. `跟随系统` and the
  unnamed neutral desk are gone; an archive that named neither resolves to
  云舞净白, and one still set to follow the system reports whichever rendering
  the system handed it until the author picks one.
- Input budget and output ceiling moved from the appearance page to a
  `上下文预算` card on the provider page. They are token limits, not typography,
  and the appearance page now carries only theme and text metrics.

### Added

- Trash retention under `设置 › 存档与备份`: keep trashed books for 7, 14 or 30
  days, or never purge them. The purge runs once at startup, after the library
  loads and before a book can be opened.
- A shortcut card under `设置 › 外观与交互` listing the bindings the window
  actually registers, with the platform modifier named in the hint.

### Removed

- `defaultTemperature` and `defaultMaxTokens` were global model-response fields
  with no reader and no interface; the provider card owns temperature and
  output. `prefillCoT` had neither a reader nor an interface either. All three
  are gone from `AppSettings`; older archives that carry them still decode.

## [0.5.35] - 2026-12-01

### Changed

- A cover without an image no longer carries the title's first character. The
  glyph said nothing about the book and repeated on a shelf, which is why the
  iOS cover picks from a set of book symbols instead. `design.CoverMark` now
  chooses one of four closed-book outlines from the book id, salted so the mark
  does not move together with the tint, and the mark is drawn in `CoverInk` at
  42 percent of the cover width. `firstRune` is gone.
- The sidebar's book row was a light tile holding the same first character. It
  is now the book's own cover at 26 by 34 DIP, so the list and the shelf show
  the same tint and the same mark.
- The appearance preview is four paragraphs instead of eleven, all public
  domain: two from 《西游记》 and one each from 《聊斋志异·王六郎》 and
  《封神演义》. Four are enough to show the line height and the paragraph gap
  without turning a settings page into a reading page. The modern sample
  paragraphs written during testing were removed.

## [0.5.34] - 2026-12-01

### Changed

- 主题 and 主题风格 were two rows that read as two decisions. They are one
  row now: the picker holds the three appearance choices and then the palette
  families, and its trigger names the state as "跟随系统 · 中性". Choosing an
  appearance keeps the family; choosing a family keeps the appearance.
- The body size range follows the iOS appearance and reader pages, 13 to 28
  points instead of 10 to 28, and `models.Normalize` clamps a stored value into
  the same range so a slider and its value cannot disagree. `MinBodyFontSize`
  and `MaxBodyFontSize` hold the range for both call sites.
- 宇宙 was redrawn. With nothing stored the page is one card holding the empty
  state and its one action instead of an empty index beside an empty editor.
  Once an entry exists the two panes stay, but the editor is a form: the
  entry's kind and its enable switch share a header row, 类型 and 标题 are
  label-and-field rows on one left edge, the body fills the rest, and 保存
  with a hover-only 删除 sit at the foot. The index now states its count.

### Fixed

- The settings rail labels no longer wrap. They were given a trailing detail
  line as the iOS list has; the rail is about 150 DIP wide, so 外观与交互 broke
  into three lines before the window could show the detail. The detail was
  backed out and the label is single-line with an ellipsis.

## [0.5.33] - 2026-12-01

### Changed

- The appearance preview gained its contemporary sample. Three paragraphs of
  《龙族·第八章 时间零》 now close the passage, taken from the draft this app's
  码字机 wrote into the sample book, so the preview sets modern genre prose
  beside the classical passages instead of only Ming-dynasty narrative. The
  published novel is not copied; the file states where the passage comes from,
  and the paragraph is one long composed sentence, a short flat opener and a
  dialogue-sized line, which is what makes the body size and the paragraph gap
  visible at a glance. The preview now runs to eleven paragraphs.

## [0.5.32] - 2026-12-01

### Changed

- The event ledger's row actions join the rule the corpus and translation rows
  already follow: 编辑, 标为已完结 and 删除 rest at 38% opacity until the pointer
  enters the row, then come to full strength. The row's own content, its status
  pill, scene, title and the causal lines under it, stays at full contrast, so
  the ledger reads as a list of events rather than a wall of links. The dimming
  is presentation only: the existing ledger tests click those three actions
  while the row is not hovered, which is the 38% path, and they pass.

## [0.5.31] - 2026-12-01

### Changed

- The co-writer dock split in two along the seam it already had:
  `writer_chat.go` keeps the transcript, the composer and the user turns at 223
  lines, and `writer_chat_reply.go` takes how an answer is drawn, its reasoning
  section, its token line and the per-message menu with the variant stepper, at
  250. Both were one 465-line file, close enough to the 500-line ceiling that
  the next feature would have had to split it in a hurry.
- The reasoning levels the composer's segmented control shows moved to
  `composer.go`, next to the only code that reads them, and now take their
  labels from `ThinkingLevel.DisplayName` instead of repeating the four strings.

## [0.5.30] - 2026-12-01

### Changed

- The view code no longer carries a type scale of its own. Every literal
  `FontSize` is gone: 12 became `TypeCaptionSize`, 14 `TypeUISize` and the
  three heading sites in the confirm sheet, the skills empty state and the
  writer header `TypeHeadingSize`. Values are identical, so nothing moves on
  screen, but the scale now has one definition and `TestFontSizesStayOnTheTypeScale`
  checks that definition rather than a mixture of tokens and numbers. The
  remaining numeric literals in `internal/app` are spacing and frame sizes,
  not type.

## [0.5.29] - 2026-12-01

### Changed

- Every control that acts on click now shows the hand cursor. MyGo's
  `ButtonBase` and `Checkbox` keep the arrow, and the app only set the cursor
  on one slider, so rows, icon buttons, the shelf, navigation items and the
  settings switches all read as static text under the pointer. Two helpers,
  `clickableBase` and `checkBox`, wrap the native constructors with
  `Cursor(ui.CursorPointer)`, the select trigger sets it too, and every call
  site now goes through them: 42 button sites and 6 check boxes across 23
  files. Text fields keep the I-beam MyGo gives an editable node, and the
  notch slider already had the hand.

## [0.5.28] - 2026-12-01

### Changed

- Four labels that carry unbounded text now hold to one line and keep the
  controls beside them on the same baseline: the translating page's provider
  and model, the narrative entity's 当前 name, an episodic event's title, and
  the consistency status while a check runs. Each ends in an ellipsis when it
  is cut and shows its full text as a tooltip only in that case, through
  `keepOneLine`, the `SingleLine` and `Truncated` path MyGo documents. The book
  shelf, the sidebar and the library rows already truncated; these four did
  not, so a long model name or entity name pushed the trailing button onto a
  second line.

## [0.5.27] - 2026-12-01

### Changed

- The appearance preview now sets eight paragraphs of quoted prose instead of
  four, so the body size, line height and paragraph gap are judged on real text
  rather than one short opening. The 西游记 passage stays first; 封神演义,
  镜花缘 and two pieces from 聊斋志异 (王六郎, 画壁) follow it. Every paragraph
  is public-domain source text, held in `appearanceSampleProse`
  (`internal/app/sample_prose.go`) with its work and chapter named, and the
  preview renders the slice instead of four hand-placed `ui.Text` calls. The
  passages differ in clause length and carry dialogue and quoted speech, which
  is what the justify and paragraph-gap settings visibly change. Eight
  paragraphs are taller than the card used to be, so the appearance page now
  scrolls to reach the end of the preview; an inner scroll region was tried
  first and dropped because the page's own wheel target swallowed it.

## [0.5.26] - 2026-12-01

### Changed

- A row's secondary controls now rest at 38% opacity and come to full strength
  when the pointer enters the row: the corpus entry's 删除 and a translation
  row's ⋯ menu. They keep their place in the tab order and stay legible, so a
  keyboard user loses nothing while the row stops competing with its own
  content. `quietUntilHover` holds the rule.

## [0.5.25] - 2026-12-01

### Changed

- Every icon now comes from the one `icon()` factory at stroke 1.5: the two text
  glyphs left in the interface are gone. The version switcher draws chevrons
  instead of ‹ and ›, and a row's menu draws the same three dots the message
  footers draw instead of a typed ⋯.
- The three dots are filled circles rather than stroke rings, which is how an
  ellipsis reads in every icon set the product is compared to.
- 触觉暖杏's caramel accent darkens from `#A9631F` to `#9C5A18`, so the white
  label on a primary button measures 5.20:1 instead of exactly 4.50:1.

### Verified

- Contrast measured for all six families in both appearances: body text runs
  12.4:1 to 17.5:1 on its paper, secondary text 5.4:1 to 8.0:1, and every
  primary-button pair is at or above 4.6:1, so all 30 pairs clear WCAG AA.

## [0.5.24] - 2026-12-01

### Changed

- `外观与交互` groups the appearance choice and the palette family as one
  decision: the rule between them is gone, their own gap is 12 pt, and the rule
  before the typography block stays, so spacing alone tells the two groups
  apart.
- Module cards pad 16 pt instead of 20, and the two typography columns sit 24 pt
  apart instead of 32. `TestTheWorldMastheadLinesUpWithItsFields` moves with the
  card padding it asserts.

## [0.5.23] - 2026-12-01

### Added

- Six palette families, chosen in 外观与交互 → 主题风格 and applied live:
  云舞净白 (cool grey with cobalt), 暖陶纸感 (warm paper with terracotta),
  柔雾晨绿 (sage with evergreen), 晴空潮汐 (pale blue with ocean),
  触觉暖杏 (cream with caramel) and 月影青瓷 (deep celadon night desk). Each
  has a light and a dark set, so the existing 跟随系统 / 浅色 / 深色 choice still
  decides the appearance and the family decides the hue.
- `internal/design/themes.go` states each family as fourteen seeds — paper,
  sheet, field, rule, three ink levels, accent triple, status triple and the
  chart trio — and derives every hover, selection, focus and shadow value from
  them, so no family can invent its own state colours. The neutral desk keeps
  the original `Light` and `Dark` tables unchanged.

### Changed

- `themeName` is an optional, additive settings field. An archive written before
  the families existed has none and resolves to the neutral desk.

## [0.5.22] - 2026-12-01

### Fixed

- A dropdown opened from a form showed a black band: MyGo's `Select` paints the
  row under the pointer with the theme accent, and this product's accent is near
  black. `selectField` now builds the trigger from `SelectBase` and draws its own
  popup with the app's quiet rows, a hover fill and a bolder current choice. All
  four selects use it: the settings form, the universe kind, the world entry's
  trigger mode and the narrative fact attribute.

## [0.5.21] - 2026-12-01

### Changed

- A switch that is on takes the enabling green instead of the near-black accent,
  so a settings page no longer shows a column of black chips beside its labels.
- The cache-hit bar in `本轮生成` uses the output colour rather than the accent.

## [0.5.20] - 2026-12-01

### Added

- `用量概览` carries a chart: one stacked column per reply in the open
  conversation, prose in green and thinking in blue, with the totals beneath.
  The archive keeps no billed counts per turn, so the figures come from the
  same estimator the transcript footer uses and the heading says 估算.
- The last request is shown as three tiles (input, output, context against the
  model window), each with its own colour, instead of one split bar.

### Changed

- `Token 用量` is renamed `用量概览`, and the card now draws its chart whenever
  the conversation has replies, not only after a generation in this run.
- Chart colours are new palette roles (`ChartInput`, `ChartOutput`,
  `ChartContext`) so the usage figures are the one place the product leaves
  black and white.

## [0.5.19] - 2026-12-01

### Fixed

- The native scrollbar is hidden on every scrolling surface: all 31 containers,
  including the settings pages, the chapter list and the model list, which kept
  theirs. Wheel, trackpad and keyboard scrolling are unchanged.

### Changed

- Semicolons are gone from UI copy: toasts, status lines and hints now use a
  comma or a full stop. Prompt text sent to the model is untouched.

## [0.5.18] - 2026-12-01

### Changed

- `正文` narrows from 330 to 252 pt and takes the dock's type rhythm: a 13 pt
  title, 11 pt row labels, 12 pt values, and the same hairline between groups.
- The settings page's `AI 服务商` heading takes the 16 pt section size the other
  modules use; it was 13 pt, the only page that differed.
- The rail and the shelf widen the gap between a glyph's column and its label
  from 8 to 12 pt, and `书架` takes the same left inset as the rows, so the
  sidebar's words sit off the window edge.

## [0.5.17] - 2026-12-01

### Fixed

- A caption that sits beside an icon was about 1 pt below the icon's centre,
  which showed as a slack line in `2174 token + ↻ ⧉ ⋯` and in the model pill.
  `TextOpticalRise` records the measured offset and such rows lift the word by
  twice the rise through bottom padding; measured in the running window, the
  digits and the icons now share one centre line within half a pixel.

### Changed

- Every separator takes one colour: the theme border drops from `RuleStrong`
  to `Rule`, `divider` stops drawing at 70% alpha, and the body panel's rules
  use the shared helper, so a field's edge, a card's edge and a rule inside a
  sheet read as the same line.

## [0.5.16] - 2026-11-30

### Changed

- `输入预算` and `单轮输出上限` start at 4096 token instead of 1024, so neither
  slider offers a value the request path cannot use. Their top ends move to
  whole steps of 4096: 204800 for the input budget, 131072 for the output cap.
- The snap marks under every settings slider now sit on the values the slider
  can stop at, drawn where the thumb would rest for them, instead of dividing
  the rail into even eighths that matched no value.

### Fixed

- `更多` drops its own `更多` heading, since the items name themselves, and the
  menu narrows from 176 to 132 pt around its longest label.

## [0.5.7] - 2026-11-30

### Changed

- The dock's sheets share one look: `写作资料`, `模型` and `本轮生成` are all 252 pt
  wide, with a 13 pt semibold title, 11 pt labels and 12 pt values on 24 pt rows;
  `更多` stays a 176 pt menu of 13 pt items.
- `本轮生成` drops the speed-sample strip. The bars showed neither a scale nor a
  comparison, and the rate above them already says the same thing.
- The settings rail narrows from 196 to 148 pt and the gap to the card from 32 to
  24, so `外观与交互` starts further left and gets a wider card.
- Settings pages now share one type scale: 16 pt section heading, 13 pt field
  label, 12 pt value, 11 pt caption.

## [0.5.6] - 2026-11-30

### Changed

- The rail and the inspector are both 216 pt, down from 240 and 320, so the
  conversation sits in the middle of the window. The divider no longer runs
  under the header across the whole page: one hairline wraps the conversation
  pane on its top, left and right edges and stops at the bottom, and the
  inspector draws no line of its own.
- `思考过程` is a 10 pt line with no character count and no full-width hit band,
  and the thinking text below it is 10 pt as well; the panel's top padding is
  cut so the disclosure and its text read as one block.
- The type scale gains a 10 pt step, and the paragraph gap now starts at 6.

## [0.5.5] - 2026-11-30

### Changed

- `本轮生成` narrows from 300 to 252 pt. Its four timing rows and three token
  rows sit on a 24 pt baseline with 11 pt labels and 12 pt tabular values, a
  hairline separates the two groups, and the two meters drop to 4 pt with 11 pt
  captions. `进行中` and `含估算` are small colored captions rather than pills.
- `模型` narrows from 380 to 324 pt. The search field is 32 pt tall, model rows
  are 28 pt, the thinking track is 26 pt with 11 pt segments, and the three
  parameter rows keep their sliders on one line with an 11 pt label gutter and
  an 11 pt value column.
- `更多` narrows from 220 to 176 pt, and its items are left-aligned 13 pt rows of
  28 pt under an 11 pt caption instead of centered text.

## [0.5.4] - 2026-11-30

### Changed

- A reply is page text, not a card: the `Sheet` fill, the 1 pt rule and the rounded
  box around 码字机 turns are gone, so the label, the reasoning panel, the body and the
  footer line up on the transcript's own left edge.
- The footer is one 24 pt line. The token count and every action sit on the same
  vertical center, and the trailing menu is a drawn three-dot icon of the same size as
  the icons beside it instead of a text ellipsis with its own chevron.
- `思考过程 · N 字` and the thinking text read one step down: 11 pt for the disclosure
  and 12 pt for the chain, which adds `TypeMicroSize` to the type scale.
- The body size now starts at 14 pt.

## [0.5.3] - 2026-11-30

### Changed

- The four rail destinations move onto the shelf's grid: the glyph takes the same
  26 pt column as a book's cover tile, so `创作`, `阅读`, `世界`, `宇宙` and the book
  titles below them start on one vertical line instead of the icons sitting against
  the window edge. `设置` in the footer follows the same column, and each row's hover
  fill takes the same 12 pt inset as the shelf rows.
- The appearance tab's theme row drops the `跟随系统明暗。` hint. At the narrow
  settings width the hint was clipped to `跟随系统明…`, and the select already names
  the three choices.

## [0.5.2] - 2026-11-30

### Fixed

- The writing desk's composer no longer runs past the bottom edge. The split was
  sized to the whole page rather than to the room under the header, so on short
  windows the send row fell outside it; the split now grows into the remaining
  height and the transcript gives up space instead of the composer.
- The translation pane follows `TranslationPane` more closely: `翻译全部` stays
  enabled when the source changed (the stale line only warns), the progress line
  appears after segmentation, an untranslated segment reads `未翻译`, and the
  extra empty-state hint is gone.
- The theme row keeps its hint on one line at the narrow settings width.

### Changed

- Body size, line height and paragraph gap now start at the iOS values: 17 pt,
  1.3 and 10. The line-height slider offers 1.2 to 2.0 in steps of 0.1, as the
  reader does on iOS, and the old 1.4 to 1.6 band is gone.
- The reader and the manuscript cap their column at 36 characters of the body
  size, the measure the iOS reader uses, instead of a fixed 680 pt.
- Each bubble's actions moved out of the bubble into a footer row under it: the
  token count is the exact integer (`103 token`, no `≈`), and 复制, 插入到光标处,
  重新生成 and the `⋯` menu are 24 pt icon buttons instead of text links, with no
  timestamp. A reply's bubble takes a fixed width, so opening `思考过程` no longer
  changes the card's width, and the disclosure animates through MyGo's
  `CollapsibleBase` progress.
- The provider strip is plain text names, the selected one in ink at weight 600.
  The tinted chips, their model summaries and the underline are gone.

## [0.5.1] - 2026-11-30

### Changed

- The writing desk is one 900 pt measure. Both roles are bubbles capped at 720 pt:
  user turns keep the `Hover` fill, replies take a `Sheet` fill with a 1 pt rule under
  the `码字机` label. Plain prose replies use the manuscript's body size, line height,
  paragraph gap and justification instead of the notes Markdown style; structured
  Markdown still renders through the Markdown view.
- Thinking is a disclosure labelled `思考过程 · N 字`, closed by default, reading one
  size down at the body's line height and paragraph gap. Each bubble ends with an
  estimated `≈ N token` line.
- The model panel is one vertical list grouped by provider, limited to providers that
  are enabled and carry an API key. The provider chips, the manual model row and the
  effort slider with four labels left; `思考` is a four-segment control, and `温度` and
  `输出` are compact sliders with tabular values. `自定义模型 ID` is a disclosure.
- The writer's right column is the plot map only. The `目录` tab and its chapter list
  were removed from 创作; 阅读 keeps the chapter list.
- The settings storage page replaces the token meter row with a card: the lifetime
  figure at 28 pt, an input/output split bar for the current book's last request, its
  legend, and a context meter that turns to the warning color past 90%. `重新计算` is a
  text action instead of a full-width button.
- A paragraph gap of 0 now removes the blank line's height. `Normalize` no longer pulls
  it back to 12, and a settings file written before the field existed still starts at
  12. The appearance slider offers 0 to 24.
- Translation's source and translation panes use the body size, line height and
  justification instead of 14 pt UI type.
- `internal/version`, `mygo.json` and `cmd/installer/mygo.json` move to 0.5.1.

### Added

- `TestPlainProseDetection`, `TestThinkingStartsCollapsed`, `TestChatTurnsCarryTokenCounts`,
  `TestModelPanelListsConfiguredProvidersOnly`, `TestParagraphGapKeepsAnExplicitZero` and
  `TestStoragePageVisualizesTokenUse` pin the new surfaces.

## [Unreleased]

### Added

- `设置 > 提示词与资料` carries the iOS `对话总结` section: `自动总结` and a trigger
  threshold of 80%, 90% or 95%. After each finished reply, `maybeAutoSummarize` estimates
  the conversation against the effective input budget and, once it reaches that share,
  runs the long-term rules update silently. Messages already folded into the log are
  keyed by id and content, so a repeat pass sends only new author turns.
- `高级任务模板 > 长期规则摘要` is a page of the open book. It shows the summary, edits it
  in place, and restores the previous revision; a book that is not open is read from and
  written to its `payload.json` directly, so the summary does not require opening the book.
- `从最近对话归纳规则` in the world's `长期规则` card runs the iOS P54/P55 update: the
  conversation rules system prompt and the long-term rules user message, a non-streaming
  request bounded by the same token budget as the writer, `ApplySummaryUpdate`, and the
  update's message keys. The card reports progress and can stop the run.
- `采纳正文后自动更新世界与伏笔` (`sleepTimeStateSync`) gates the background extraction of
  an accepted passage: it now runs only when the switch is on and the passage has at least
  40 runes, as `NarrativeCommitCoordinator` does.
- `换场时自动收起前场上下文` (`autoSceneContextPruning`) has real behavior on both halves of
  scene detection. An accepted passage that opens with a chapter, act, prologue, typographic
  break or `# ` heading moves the body send range forward. The extraction may also report
  `scene_transition`; when it does, the same range moves and every earlier normal turn is
  folded into one bridge summary, with the adopted turn left intact.
- `autoSceneContextPruning` is a new settings field. Existing `settings.json` files without
  it decode to `true`, so the scene behavior is on after an upgrade.

### Changed

- Settings follows the iOS list: `连接与模型`, `提示词与资料`, `存档与备份`,
  `存储与用量`, `外观与交互` and `关于`. The archive actions moved from every page's
  footer into `存档与备份`, the token meter and the data-directory size into
  `存储与用量`, and the version and attribution into `关于`. The footer now carries only
  `保存设置` and its status.
- The request snapshots and the two book checks left settings. `提示词回看` opens from the
  writer's `更多` menu and the materials panel, `行文观感` from that menu and the world's
  `文风与规则` section, and `世界核查` from the world header on every section. Each is a
  page of the open book rather than a card inside a settings page.
- `留几段笔法` was removed. It sampled the manuscript locally and wrote a preserved style
  without a model; iOS reaches the same field through `提炼文风`, which the desktop keeps.
- The world page is book content only: `语料收集库` and `文风与记忆` moved to a new
  `设置 > 写作与资料` tab, together with the writing behavior switches, the request
  snapshot entry and the cumulative token count. The corpus library manager creates a
  book-scoped library while a book is open, as the world tab did, and a global one when
  Settings is reached without a book.
- `流式输出` has one control again, the switch in the provider's generation module. The
  request gate still reads the provider switch and the legacy global default, and the
  switch shows that combined state, so a global off left by the removed control cannot
  read as on. Turning streaming on clears the stale global value; turning it off affects
  the selected provider only.
- `思考档位` moved from the provider generation module to the composer inside `码字机`,
  beside the input. The chosen level is still written to the active provider and saved
  with the settings.
- A page header keeps one control height: a secondary action beside a primary is 36 DIP
  (`secondaryButton`), while a form-row button stays 32 DIP to match the input beside it.
  The world, shelf, branch, prompt-review, skills and translation rows follow this, and the
  translation action row no longer changes height between an idle plan and a running one.
- The settings provider tab is two module cards on the page instead of a card inside a
  card; the provider strip and the modules share one left edge.
- The skills editor's `保存` is a secondary action, so the page footer's `保存设置` is the
  only solid primary on that view.
- World setting cards no longer repeat their heading as the field's visible label; the
  field keeps the heading as its accessible name.
- The corpus section is two module cards, and its add row and entry rows use the same
  column widths, so the placeholders above the first row point at the fields below them.
- Index rows use a 14 pt title over 12 pt metadata (world, skills, universe, prompt index
  and narrative entities), and selected and hovered rows use different fills.
- A library row's trailing switch is its own control beside the row button instead of a
  child of it, so the universe and skill switches appear in the accessibility tree and
  take keyboard focus while the row still selects on a click.
- The rail's workbench footer is the documented full-bleed band again: one hairline at
  its top edge, 56 DIP vertical icon-over-label rows, the neutral `Hover` fill on the
  active destination and the accent on its icon. The horizontal 32 DIP rows had drifted
  from the desk direction and no test held the shape. The 64 DIP rail's icon buttons
  carry the native hover tooltip the design calls for.
- The provider strip's create action is a quiet `添加服务商` menu on the title row instead
  of a select and a button on a row of their own. The provider strip, its two cards, the
  connection probe and the provider helpers moved to `settings_providers.go`, and the
  rail destinations moved to `nav.go`, so `settings.go` and `design.go` each keep one
  responsibility and stay under the file limit.
- Every hand-built index row is a button now (world characters, events, worldbook entries,
  translation segments, corpus libraries and reader chapters), so a click, the keyboard
  and the accessibility tree reach the same row; no page uses `RowClicked` for a
  selection any more.
- A branch row is one control: hover, press, focus and the accessibility tree agree that
  the row opens the draft; `打开` is a hint inside the row rather than a second button.
- Counts, word totals, timestamps, token budgets and translation progress use tabular
  figures.
- The window crumb names `世界` and `提示词回看` instead of falling back to the book title.
- `docs/DESIGN.md` matches the implemented palette, title-bar height, control heights,
  index type, module-card structure and token location.

### Fixed

- The payload key file now outranks the user credential. The credential is per user, not
  per data directory, so a run against a second store root, or a build under another app
  name, could write its own key into the credential and then overwrite the real store's
  key file; existing books then failed to decrypt. `loadCipher` reads the store's key file
  first and writes that key back to the credential when the two differ.

## [0.5.0] - 2026-11-29

What iOS offered and the desktop did not, plus the layout pass that followed from reading
the renders. The notes for everything below, and for 提炼文风 which was built as 0.4.0
but never tagged, are in `dist/RELEASE-0.5.0.md`.

### Added

- 合并重复档案 after 整书同步: for each kind the sync asks the model which of the pages it
  just added names something the archive already holds, then folds them into one page. The
  surviving page keeps both sets of aliases and the appended text, the facts and beliefs of
  the other page move onto it with their authority, and the merge is committed as one node
  per kind so the change replays and undoes like any other. The prompt and the answer shape
  are the iOS ones.
- 一致性审校 on the narrative page: a five-dimension contradiction check of the last 3,000
  characters against the world book's character cards and their dynamic snapshots, its open
  plot threads and recalled earlier passages, each issue carrying its evidence, the
  contradicting line, a severity and a suggested fix. The prompt is the iOS text byte for
  byte, pinned by a golden in `narrative/testdata`.
- 相关事件 on an entity page, listing the key events that entity takes part in.
- 关键事件, the event ledger from the iOS update: a structured record of the key turns
  of a book with its storyline, scene, participants, cause, development, outcome and
  status. The extraction can fill it from the prose, the ledger groups the events by
  storyline and filters them by status, and the writer prompt carries the events still
  in motion. Stored in `narrative.json` as `episodicEvents`.
- The story-graph write-ahead log (`story_graph.wal`). A commit appends the nodes it
  added or changed plus a head record to an encrypted frame log instead of rewriting the
  whole graph, the book is rebuilt from the baseline and that log on open, a torn last
  frame from a crash is dropped and cut off by the next save, and the log is folded into
  the baseline once it would reach forty frames. A change the log cannot express, such as
  a pruned node, rewrites the baseline and clears the log. Frames carry the iOS format:
  the `FRWL` magic, a big-endian length and one sealed record each.
- 重置本书 on the shelf card: the archives, plot, rules and chat are cleared while the
  manuscript, its chapters and the translation work stay, behind a confirmation.
- 撤回 on a user turn, which removes it and everything after it, refills the composer and
  offers an undo row; 回退到此 on a reply does the same from its instruction.
- 复制 and 追加到末尾 on a reply, 清理历史版本 and 删除当前版本, 清空聊天记录, and the
  context-mode actions 不发给模型 and 恢复发送原文, all in the row's ⋯ menu.
- Cmd/Ctrl+S, 1, 2 and , as window shortcuts, shown beside their palette commands.
- The request log behind 提示词回看 can drop one record or the whole log.

### Changed

- The narrative workspace is a column of module cards instead of one long page split by
  rules: 写作规则, 从正文续记, 词条与事实, 伏笔, 关键事件, 一致性审校, 分支, 长篇记忆 and
  文风与记忆 each sit on their own rounded surface, and the selected entry opens as a panel
  inside its card. Section hints were cut to one short line and three were dropped where the
  controls already say what they do. A card that grows on every click no longer animates
  its own height: while it did, the cards below sat at the old offset and a click on the
  last row hit the next card.
- The app icon follows the rename. The iOS client replaced its AppIcon in the same
  update with a cream ground, a white page, blue rounded bars and one red mark; the
  desktop ships the same 1024 px artwork for the taskbar, the Start menu shortcut and the
  setup program, and the title bar draws it inside a hairline tile so the mark reads
  against a cream bar at 18 DIP. A test holds both `mygo.json` manifests to one square
  1024 file.
- The product is now Trama, the name the iOS client took in the same update. The window
  title, the brand mark in the title bar, the Start menu shortcut, the install directory
  and both `mygo.json` manifests follow; the module path stays `frthink`, and the
  `.frthink` archive, the payload key and the on-disk store keep their names so an
  existing book opens unchanged.
- A chat turn keeps two actions inline and the rest behind ⋯, instead of nine links in
  three wrapped lines.
- A shelf card stacks its cover over the title, which the row layout had squeezed to a
  sliver.
- The world page's masthead and its fields share one left edge; states like 当前 and
  翻译 are pills rather than text between links.
- The universe and skills pages give the index and the editor the same height.
- The file picker's panes fill its window and its buttons sit at the foot.

### Fixed

- An entity pass created a page for every unattributed title it saw (侍卫, 老者, 他), stored
  pronouns as aliases, and let a second extraction overwrite the identity and summary the
  archive already held. The deterministic half of iOS `NarrativeEntityResolver` is now in
  `narrative/entity_resolver.go`: generic titles and pronouns are filtered, aliases are
  normalised and deduplicated, text fields append sentence by sentence, cross-field copies
  are removed, and a merge helper folds two records into one.
- Withdrawing a turn left the plot beats it had produced in the story graph. `StoryGraph`
  now drops the beats a removed message introduced together with everything that
  descends from them, moves the head back to a surviving ancestor and replays the
  workspace from it; the undo puts the old graph back. iOS does the same through
  `pruneStoryNodes`.
- A book exported from the shelf wrote its manuscript into the translation-source field
  and shipped no body.
- A branch lost the parent's translation source and segments.
- The composer draft was never stored, so a half-typed instruction died with the book.
- Opening a book, importing an archive, exporting a full backup, exporting a book and
  reading a cover all ran their file work on the UI thread.
- A row action that removed messages while the chat list was still building indexed past
  the end of the list.
- The installer preview and its test fixture carried the literal version 0.1.3.

## [0.4.0] - 2026-11-29

This build was superseded by 0.5.0 before any tag was cut. Its notes are folded into
the 0.5.0 entry and into `dist/RELEASE-0.5.0.md`; the section stays only to explain the
gap in tag numbers.

## [0.3.0] - 2026-11-30

The work since the 0.2.0 artifacts: a stopped reply keeps its interrupted state,
the branch request carries the author context, the first send no longer stalls the
window, and the tree is split and tested to match.

### Changed

- The three items that need the owner had no written procedure. `docs/ACCEPTANCE.md` now
  walks the pages with a table of what good looks like at 100%, 150% and 200%, rehearses
  the installer step by step, and gives the tag commands. `scripts/release-tag.ps1` checks
  that the four places the version is written agree, that the release notes exist, that the
  Git history belongs to this project and that the tree is clean, then tags; without
  `-Apply` it only prints what it would do.
- The motion section claimed that every animation touches only transform, opacity and
  colour, which MyGo's `Transition` does not guarantee: it interpolates the box too. The
  documents now say what is true, that a hover or press changing colour, shadow and paint
  transform while never changing size is a convention the pages follow, and
  `TestHoverAnimatesWithoutResizingTheControl` hovers and presses a control, steps through
  the animation and checks that the looking changed while the box did not.
- Per-monitor DPI was a manifest entry and a claim. `TestScalingDoesNotChangeTheLayout`
  renders the writer at 100%, 200% and 300% and checks that the send action keeps its DIP
  position and height while the image is exactly twice as wide at 2x, and
  `TestNoPageAppliesASecondZoom` fails if a page ever calls `SetZoom` on top of the display
  scale.
- Live appearance sync was a claim with no evidence. `TestThePickerFollowsALiveThemeSwitch`
  and `TestTheSetupProgramFollowsALiveThemeSwitch` render the picker and the setup window,
  switch the appearance under the running window, and count pixels of each palette's paper:
  the light surface disappears and the dark one fills in, without reopening anything.
- Long author text was only tested on the book title. The shelf synopsis now has to hold
  two lines and a chapter heading in the writer sidebar has to occupy the same row height
  as a short one instead of wrapping, both measured through the renderer
  (`TestLongAuthorTextStaysInsideItsRow`). Writing it turned up two facts worth keeping: a
  chapter heading is a chapter only when its caption stays inside the scanner's 48-rune
  window, and a universe entry's title is an editable field, which shows what was typed
  rather than clipping it.
- Ten line heights were still literals in pages. Eight had a scale value already (1.2 is
  `TypeTitleLine`, 1.5 and 1.55 are `TypeBodyLine`, 1 is the new `TypeFigureLine` for a
  single large figure), and the dense control label got `TypeCompactLine`. Pages keep
  their heading code in one place now: `pageTitle` draws the size, weight and leading that
  four pages had typed out. `TestLineHeightsComeFromTheScale` fails on any literal.
- Three colours were still written by hand in pages: the reader's dark page and its ink,
  and the switch knob's shadow. The first two are now `design.ReaderDarkPaper` and
  `ReaderDarkInk`, measured at 12.9:1 against each other. The knob's shadow exposed a gap
  in the ladder: `ShadowFaint` is 6% and nothing sat between it and a raised sheet, so the
  palette gained `ShadowControl` at the 16% the knob already used, which keeps the light
  theme pixel-identical and strengthens the knob in the dark one.
- Cover art spelled its tints and inks as raw hex and RGBA inside the library page. They
  are now `design.CoverGradient`, `CoverInk`, `CoverInkMuted` and `CoverEdge`, and
  measuring the caption against every tint found two stops where the title sat under
  4.5:1 (#61786B at 4.12 and #8C7248 at 3.94); both lighter stops are darkened to clear
  it, which the renders show on the covers those books take. The render oracle was
  re-captured for that change.
- Fifteen text sizes sat off the type scale (10, 11, 15, 18, 22) on the sidebar, the
  library metrics, the settings page and four narrative panels. They now name scale
  values, so those labels grew by one or two points, and
  `TestFontSizesStayOnTheTypeScale` walks the package source and fails on any literal
  outside 12, 13, 14, 16, 20 and 28. The render oracle was re-captured on purpose
  because the change is meant to move those labels.
- The branches page was the most deeply nested file in the tree at ten levels. Its row
  is now `branchRow`, so the page reads as a header and a list, and
  `TestBranchesPageListsRootAndBranch` grew from checking two strings to checking both
  drafts, the 当前 marker and that 打开 switches to the other draft. The render moved only
  in the timestamp line the row prints, which is the one thing on that page that changes
  between two runs.
- The suggested export filename was sanitised for the eight characters Windows rejects
  and nothing else, so a title of `..`, of `CON`, or one with a tab survived into the name
  a save dialog is handed. `safeFileName` now drops control characters, trims leading and
  trailing dots and spaces, falls back to 未命名书项目 for a title that is only dots, and
  suffixes the reserved device names; `TestSafeFileNameAcceptsRealTitles` and
  `TestSafeFileNameTruncatesWithoutTrailingSpace` hold it.
- A single-book `.frthink` opened through 全量恢复 reported "缺少 settings", which reads
  as a damaged file. The format is now checked first and the message names the mistake:
  「这不是全量备份：单本书的存档请在书架用「导入」打开」. A full envelope that really has no
  settings says so in its own words.
- `ReadFile` and `ReadFull` had no tests inside their own package. They now cover a
  missing path, a directory, the 300 MiB size guard (checked against a sparse file so the
  test does not allocate it), a project envelope refused by the full-restore reader, and
  the four ways an envelope fails to parse. Archive coverage went from 78.5% to 84.3%.
- The prompt builders that assemble a request from author data had no direct tests.
  `requests_test.go` now pins the dedupe request's zero-based numbering and its
  existing-identity block, the translation request carrying the segment verbatim (the
  cache key is derived from that text), the corpus body decoding as JSON with the
  default rules filled in and quoted fragments intact, and the two body-range helpers
  staying distinct. Prompts coverage went from 59.6% to 65.8%.
- The store had six exported functions with no direct tests, including the three the
  open path depends on. `boundaries_test.go` now covers deleting a book (every file, and
  deleting again), `HasPayload` across present, missing, empty and unknown, the revision
  and timestamp advance of `TouchProject`, `HasBodyPages` before and after a save,
  `DefaultRoot` being absolute and named, and a payload sealed with another key being
  reported rather than decoded into a blank book. Store coverage went from 69.8% to
  76.4%, and `Store.BackupPath`, which nothing called, is gone.
- The autosave debounce can now be exercised: the two seconds live in an
  `autosaveDelay` variable, so `TestAutosaveWaitsForTheDebounceAndWritesTheLatestText`
  proves an edit inside the window stays off the disk and that the write carries the
  last edit, `TestASecondSaveWhileWritingCarriesTheNewerText` proves a save asked for
  mid-write is folded into a follow-up with the newer text, and
  `TestAutosaveDebounceMatchesIOS` pins the default at the two seconds iOS uses.
- The palette, the elevation ladder and the spacing and radius ladders were the only
  package with no tests. `internal/design` now measures the WCAG contrast of both
  themes against floors just under today's values (ink 14:1, muted ink 6:1, tertiary
  3.2:1, on-accent 5:1), checks that paper, sheet and field stay distinguishable, that
  the shadow ladder grows with its level, and that the ladders stay on the 4 DIP grid
  and in order. Coverage went from 0% to 100%.
- Spacing literals inside `Padding`, `Gap` and `Spacer` now name the tokens instead of
  repeating their values (28 call sites). The grid check itself was half blind: it read
  the source as one string, so a chained call written as `\t\tGap(10)` on its own line
  was never checked, and it skipped a call as soon as any argument was a token. It now
  joins chained calls and checks each argument, which found three off-grid values that
  had survived; they are snapped to 8 (`library.go` padding, `palette.go` row padding,
  `writer.go` header gap).
- Lexical recall lowercased every candidate excerpt and every cleaned term on each
  send. The terms are now prepared once and an excerpt is only folded when a term
  actually carries case, which Chinese query terms never do: 365 µs to 155 µs for a
  400-candidate scoring pass (`BenchmarkBM25ScoreExcerpts`).
- The style check repeated the page conversion per flagged span and turned the context
  window's unit offsets back into byte offsets by walking the page twice, which made an
  80 KB narration page take 727 ms. It now shares the anchor scan's forward cursor and
  context window: 8.65 ms (`BenchmarkLintStyle`), with the unused helpers it left behind
  deleted.
- The chapter scan runs on every save and converted the whole text prefix at each
  heading, so a 400-chapter book spent 49.5 ms per save on it. The heading offset now
  accumulates: 1.19 ms (`BenchmarkScanChapters`), with
  `TestScanChaptersKeepsTheReferenceOffsets` comparing against the old calculation.
- The anchor scan converted the whole page per match, scanned every earlier anchor for
  overlaps and turned the context window's unit offsets back into byte offsets by
  walking the page twice per anchor. It now uses one forward conversion cursor per
  scan, a byte map for occupancy and a context window walked from the match: 32.6 ms to
  7.7 ms on a dense 60 KB page (`BenchmarkExtractMechanicalAnchors` against
  `BenchmarkExtractMechanicalAnchorsPerMatch`, which keeps the old order of work).
- The three remaining local `utf16Length` copies in `app`, `narrative` and `store` now
  delegate to `models.UTF16Length`.
- The writer header, the chapter list and the continuation anchor read the window
  length on every frame. They now read a value cached per text version instead of
  counting the UTF-16 units of the whole window each time: 16 ns against 557 µs for a
  176k-rune book (`BenchmarkWindowUnits`). The app-local `utf16Length` also stopped
  allocating two slices per call and now delegates to `models.UTF16Length`.
- The reader paragraph index is no longer quadratic: `SplitParagraphs` converted the
  whole text prefix to UTF-16 once per line, so a 176k-rune book took 5.18 s to index
  and the reader froze for seconds after every change. The offset now accumulates and
  `UTF16Length` counts code units in place instead of allocating two slices of the
  manuscript. Same measurement: 5.18 s to 0.91 ms for the index, 1.62 ms to 0.39 ms
  for one conversion, and a paged 176k-rune book rebuilds in 25.7 ms instead of 3.21 s
  (`BenchmarkSplitParagraphs`, `BenchmarkUTF16Length`,
  `BenchmarkReaderRebuildOnAPagedBook`). `TestSplitParagraphsKeepsTheReferenceOffsets`
  checks the new offsets against the old calculation on surrogate pairs, CRLF, blank
  lines and leading spaces.
- Every network path now builds its client through `App.newProviderClient`, so the
  token accounting lives in one place instead of eleven copies of the same closure.
  `TestClientsAreBuiltThroughOneFactory` fails when a new path builds its own client.
- Opening another book now cancels the reply and the translation of the book being
  left, the way iOS cancels its pane tasks on disappear. Both used to keep pulling
  from the network while every delta was dropped by the session guards.
- A book whose directory has lost `payload.json` now refuses to open with
  「打开书项目失败：payload.json 不存在」, matching the iOS `payloadUnavailable` error,
  instead of appearing as an empty book that the next save would write over.
- An archive written by the Android client now imports end to end, which the new
  test packs from that client's own field names. It found a real defect: the flat
  provider block was ignored whenever the archive also carried a provider array, so
  the imported provider had no base URL and no model. The aliases now fill only what
  a provider record is missing.
- Importing a manuscript (up to 12 MB), importing a translation source (up to
  50 MiB), exporting a book archive and exporting a full backup no longer run their
  file work on the UI thread. Each reads or writes on its own goroutine and reports
  back through the UI thread.
- Every literal padding and gap of 4 DIP or more now sits on the 4 DIP grid: 43
  calls were snapped, the largest row moved by 2 DIP, and 1 to 3 DIP values stay as
  hairlines and optical nudges. A source-walking test fails when a literal of 4 or
  more is not a multiple of 4.
- The writer prompt is now pinned by a golden test over a book with every slot
  filled, so a refactor cannot quietly reorder, drop or duplicate a block. Reviewing
  the golden confirmed the imitation template is sent once and that the system
  message carries only the instructions, while the rules summary, the body and the
  template travel as their own user messages.
- The full backup was split into the archive envelope and the field-name migrations
  an older archive needs (`backup_merge.go`), from 539 to 213 lines. Every file in
  `internal/app` is now under 500 lines.
- The narrative page was split into the page itself and the entity editor
  (`narrative_entity_editor.go`), from 528 to 365 lines. Naming that file
  `narrative_entities.go` first overwrote an existing file of the same name that
  holds the 补人物与设定 flow; the package stopped compiling and the original was
  restored from the copy taken earlier, with no change to it.
- The writing desk was split into the manuscript side and the notes column every
  reply appears in (`writer_chat.go`), from 541 to 372 lines, with the same
  line-by-line and render checks as the other splits.
- The settings page was split into the page itself and the control kit every tab
  shares (`settings_controls.go`), from 629 to 433 lines. The same line-by-line and
  render checks apply: every original line survives, and the 52 previews stay inside
  their noise boxes.
- `app/world_refresh.go` was split into the refresh run and the card merge it feeds
  (`world_merge.go`), which takes the file from 602 to 440 lines without changing
  behaviour: a line-by-line comparison showed every original line still present, and
  the 52 preview renders are unchanged.
- The truncation strategy is now pinned by a test that renders a 120-character book
  title and measures where it is shown: the shelf card keeps it to two lines and the
  writing desk header to one, so a future change cannot drop the cap and let a long
  title push the rows below it out of the window.
- The model list and the connection probe are now covered against a real HTTP
  server for both wire formats, together with the retry classification that decides
  whether a rejected field is worth a second request. `internal/core/llm` coverage
  rose from 54.7% to 57.1%.
- `CodePointTail` no longer slices at a negative index: a limit below one returns an
  empty string. No caller reached that state, because each one clamps the tail length
  first, but the function trusted its input. Five new tests cover the tail window
  cutting whole characters, the JSON escaping of values embedded in prompt
  instructions, block headings, body-range labels and the request's source list;
  `internal/core/prompts` coverage rose from 43.2% to 55.5%.
- Four comments told the history of a refactor instead of the intent, so they now
  state the design the code holds. `internal/core/models` gained seven tests for the
  code that reads archives and settings written by the iOS and Android clients:
  segment rows in both shapes, summary source keys, the fraction-free timestamp,
  payload normalisation and interrupted-generation recovery. Package coverage rose
  from 30.7% to 50.6%.
- The command palette works from the keyboard: Up and Down move the highlight with
  wrap-around, Enter runs it, and each row shows a shortcut only when the window
  really binds that key. The shelf's two destructive menu items now render as
  danger rows.
- 剧情走向 now carries the author's context: the creative baseline from settings
  (preset, enabled skills, flavor rules, shared worlds, always-on lore, imitation
  template), the last two exchanges and the point of view's blind spots, in the same
  order and wording the iOS client uses. Before this a branch could contradict the
  author's rules or leak what the viewpoint character cannot know.
- Stopping a reply now marks it interrupted, as the iOS client does, instead of
  letting it look like a finished answer. The partial text stays, an empty reply is
  dropped without an error line, the marker is written to the project, and
  regenerating clears it.
- The first send after opening a book no longer stalls the window: the anchor
  index, which scans the whole manuscript with the entity regexps, is now built in
  the background when the book opens. Measured on a 480k-character book, the first
  send went from about 280 ms to 41.7 ms, close to the 36 ms every later send
  takes. An index a send built itself is never replaced by the warmed one.
- `BenchmarkRequestMessages` records the cost of pressing send, and
  `BenchmarkFirstSendAfterOpen` records it on a freshly opened book.
- The `recentTwo` reasoning policy now keeps the last two assistant turns the
  way iOS does, including a conversation with only one turn, where the desktop
  used to drop the reasoning the iOS client still sends.
- A reply that is still streaming is now written to disk every three seconds,
  as the iOS client does. The autosave is driven by edits to the manuscript, and a
  streaming reply edits no buffer, so before this a crash mid-answer lost the
  whole reply.

## [0.2.0] - 2026-11-29

### Added

- A setup program of its own (`cmd/installer`) with a three-step wizard drawn by
  MyGo: install location and shortcut choice, a progress bar with a four-phase
  checklist, and a result step with retry or launch. It installs per user into
  `%LOCALAPPDATA%\Programs\Frthink`, writes the uninstall entry and an
  `uninstall.cmd`, and needs no elevation.
- `internal/install` keeps that work behind a `Host` interface so it runs off the
  UI thread, reports through a channel of progress and honours context
  cancellation. `scripts/build-installer.ps1` produces `dist/FrthinkSetup.exe`.
- `internal/design` holds the token vocabulary, so the application and the setup
  program draw from one palette and one spacing scale.
- `.golangci.yml` and a CI `lint` job gate the tree at zero findings.

### Changed

- The design tokens moved to `internal/design`; `internal/app/tokens.go`
  re-exports them and keeps the app-specific motion tokens, and
  `design.ApplyTheme` replaces the hand-written theme assignment.
- `applyDesign` and the shared components (card, quiet button, text action,
  icon button, divider, page header, navigation row) read tokens instead of
  writing raw colors, radii, shadows and durations.
- The palette is re-tuned on the same warm paper direction: three ink levels,
  hairline rules at 14% and 26% ink, and a four-step shadow ladder, so depth
  comes from one surface step plus a shadow rather than from stacked fills.
- The toast, the story-choice panel and the confirmation sheet use the shared
  overlay, panel and sheet motion tokens.
- The shelf's latest book is no longer a card: the cover, title, edit line and
  one primary action sit on the paper, the duplicate word count and the
  `其他书项目` eyebrow are gone, and the grid follows the block directly.
- The rail's workbench rows moved into a full-bleed footer band with one top
  hairline, and the `工作台` eyebrow was removed.
- The writer header groups its six actions into reading, editing and next step
  with 1 pt rules; the assistant's role label dropped the accent.
- Every numeric corner radius is a token (`RadiusMark`, `RadiusTight`,
  `RadiusControl`, `RadiusSheet`, `RadiusWindow`, `RadiusPill`).
- The world book's seven sections are a tab row instead of a dropdown, its two
  hand-built headers merged into one, and its setting and style sections lost
  their surrounding card in favour of hairline-separated fields on the paper.
- The reader's two toolbars merged into one wrapping row, and its chapter list
  moved onto a sheet with a neutral selected row.
- The file picker moved to `internal/filedialog`, shared by the application and
  the setup program: it gained a preview column (images, the first twelve lines
  of a text file, an explanation for anything it cannot show) and a directory
  mode, and the installer's location row now opens it with `浏览…`.
- The five writer popovers share one floating-surface helper, so they carry the
  overlay shadow and motion instead of five hand-styled sheets.
- Autosave runs off the UI thread: the buffer and payload are captured on the
  main thread, the encryption and the disk writes run in a goroutine, and the
  result comes back through `App.Update`. One write runs at a time and an edit
  that arrives during it schedules the next. The translation source, the
  narrative workspace and the story graph ride the same snapshot.
- The prompt library was compared literal for literal against the iOS one: 25
  Swift multi-line strings against 43 Go raw strings. Every prompt the desktop
  sends is byte identical, including the leading newline on the two material
  appendix prompts. The five that differ are the style-distillation prompts, which
  the desktop does not implement at all; the gap is recorded in `PLAN.md`.
- Translation segmentation now cuts an over-long unit at the first clause
  boundary, the way the iOS segmenter does, instead of chopping it at exactly 600
  runes. The segment text feeds the cache hash, so identical cuts are what let a
  project translated on one client reuse its translations on the other. Text with
  no punctuation or spaces is still cut, 120 runes past the cap, rather than
  becoming one enormous request.
- The reader's line spacing control now offers 1.4 to 1.6 in 0.05 steps, and a
  settings document that stores anything outside that band is pulled to the
  nearer end on load, so running text cannot leave the body band even through a
  saved preference.
- Editing the translation source no longer starts a second autosave timer that
  wrote the file synchronously on the UI thread: the manuscript autosave already
  writes the same source, so one timer now covers both and the write stays in the
  background.
- The provider connection probe was written three times, once per protocol; it is
  now one helper.
- Corpus edits no longer write the settings document on the UI thread for every
  keystroke: the write waits 400 ms, collapses repeated edits, and runs on a
  goroutine. Closing the window and pressing save still write synchronously.
- `store.SaveSettingsJSON` was added so an already encoded settings document can
  be handed to the background writer.
- `BenchmarkOpenProject` records that opening a book with 400 messages and a
  20,000 line body costs 23 ms, which is why that path stays synchronous.
- The Anthropic and Gemini transports were split by responsibility, each into a
  client file, its protocol types, its stream reader and its non-streaming
  replies. `prompts/composer.go` split into the assembly, the block types, the
  message builders and the world refresh prompt; `models/settings.go` into the
  provider settings, the settings document and the model catalog.
- `app/session.go` (771 lines) and `app/session_generation.go` (603) were split
  along their responsibilities: save, streaming, reader navigation, editing and
  the prompt assembly now live in files of 38 to 307 lines each.
- `core/llm/openai.go` was split into four files: the client and streaming entry,
  the SSE stream reader, the non-streaming replies, and the compatibility helpers
  that decide when a rejected field can be dropped and retried.
- `core/archive/archive.go` was one 783 line file holding the envelope, the
  Android mirror and the importers; it is now `archive.go` for the envelope and
  public API plus `android_export.go`, `android_import.go`,
  `universe_archive.go` and `translation_archive.go`. `app.go` went from 783 to
  375, with `app_chrome.go`, `app_projects.go` and `app_keys.go` taking the
  window chrome, the project lifecycle and the provider keys.
- Six tests were added for the OpenAI client's non-streaming path: a turn with
  prose and calls, a truncated reply, a 4xx that rejects the tool fields and the
  retry without them, an empty choice, a model list with duplicates, and the
  cancellation mapping in `normalizeError`.
- Every complexity exclusion is gone. `SeedLegacyWorld` became a
  `legacySeeder`; `buildBM25SentenceWindows` split into offsets, sentence spans,
  long-span splitting and window assembly; `IncrementalBM25Index.Recall` into
  page ordering, limit resolution, candidates, scoring and selection;
  `StartTranslation` into guards, client, targets, batch and finish;
  `mergeBackupSettings` into one migration per Android difference plus the key
  merge; `requestMessagesWithBudget` into body selection, history folding, the
  narrative context block and its insertion point.
- `BuildQueryConeBlock` was split from 43: `onStageEntityPages` decides who is
  present, and one renderer per block builds the on-stage list, the off-stage
  list, the ready threads, the causal ancestors, the current beat, the closed
  plotlines and the recent scene cards.
- `SelectStyleReferences` was split from 42 into sample filtering, ranking
  against the instruction and the text, and budget filling.
- `ApplyReFold` was split from 46 into deduplication of repeated tool results,
  boundary advance against the horizon, note pruning, draft retention and the
  per-step folding pass.
- Version is 0.2.0. `internal/version`, `mygo.json` and
  `cmd/installer/mygo.json` agree, and `CHANGELOG.md` opens at
  `[0.2.0] - 2026-11-29`.
- `CleanupDelta` was split from 47 to under the threshold: a `cleanupPlan`
  carries the lineage depth and the collected corrections, with one method per
  finding kind and a stable `assemble` that keeps the on-disk order fixed.
- `ParseDelta` was split once more, from 47 to under the threshold: a
  `deltaParser` now carries the node, excerpt and known entities, with one
  method per event list (`parseNewEntities`, `parseFacts`, `parseBeliefs`,
  `parseThreads`, `parseSceneCard`), so the grounding rules read one at a time.
- The setup program was rebuilt for 0.2.0: 30,293,504 bytes, SHA-256
  `52757625a5338fd77d3fef7076eaaa1e0fab3d90e70d4dc2f2ae38fc5a40f4c4`. The
  portable executable is `dist/FrthinkDesktop-0.2.0.exe`, 18,768,896 bytes. Both
  are recorded in `dist/RELEASE-0.2.0.md`.
- The narrative workspace lost the card that wrapped its eight sections, so
  the sections align with the page title and are separated by hairlines; its
  entity row moved to `libraryRow`.
- The prompt review page merged its two headers into `pageHeader`, moved the
  request row to `libraryRow` with the token budget on the detail line, and
  inset its list pane to match the title.
- The branches page marks the current branch with the neutral `Selected` fill
  instead of an accent-tinted border, and its 当前 badge sits next to the title
  at the caption size rather than 11 DIP against the far edge.
- The story choice panel dropped its direction text from a 1.75 line height to
  the small type line, and 直接续写 is a bordered button so a card shows one
  primary and one secondary action.
- The universe, skill and fixed-skill index rows were three copies of the same
  hand-built row, each marked selected with a 2 pt accent edge. They now call
  one `libraryRow`, which marks selection with the neutral `Selected` fill, so
  the accent in a library view stays with the primary action.
- The corpus page lost its floating 启用 checkbox, moved to the library row it
  belongs to; its unnamed 筛选 box is now a labelled 筛选规则 field; and the
  button that commits a new entry reads 添加 instead of 保存.
- The three provider streams were split out of their `runStream` functions into
  a `streamReader` per provider that owns the think splitter, the tool-call
  fragments, the usage counters and the finish reason, with the request moved to
  an `openStream` helper. `OpenAI.consumeStream` (68), `Anthropic.runStream`
  (52) and `Gemini.runStream` (38) are all under the complexity threshold, and
  their entries are gone from the lint exclusions.
- The translation workspace's selected segment dropped its 2 pt accent edge for
  the neutral fill, and the page's spacing and type sizes come from the tokens.
- The settings page's wide and narrow layouts collapsed into one skeleton, so
  the header, the tabs and the footer cannot drift apart and every gap comes
  from the token grid.
- The application's name and version come from `internal/version`, and a test
  fails when either `mygo.json` disagrees with it, so a release cannot ship a
  window, an executable resource and an uninstall entry naming different
  versions.

### Fixed

- The character, event and worldbook lists no longer draw the 2 pt accent edge on
the selected row; they use the neutral `Hover` fill like every other list.

### Fixed

- `RebuildAnchorIndex` took a `pageSize` it never used; the parameter is gone
  and callers keep splitting pages themselves.
- A dead budget initializer in `llm.MakeBudget` and an unused excerpt slice in
  the lexical prefetch path.
- Sixteen unchecked error returns and eleven error comparisons that would have
  failed on a wrapped error now use `errors.Is` / `errors.As`.

## [0.1.3]

### Added

- Halo and press compression on primary actions; the release notes are in
  `dist/RELEASE-0.1.3.md`.

## [0.1.2]

### Changed

- In-window open and save picker with known folders, breadcrumb navigation,
  extension filtering and a second click to confirm overwriting.
- In-window delete confirmation, content-height two-column pages, an aligned
  world header, and clearer translation empty and disabled states.

## [0.1.1]

### Changed

- Shorter custom title bar, baseline-aligned shelf metrics, a single-row
  provider strip with its own group header, a compact writer header, and
  in-window context menus on shelf books.

## [0.1.0]

### Added

- First Windows 10/11 x64 build: native MyGo window, encrypted local projects,
  manuscript editor with autosave, streaming chat, world book, `.frthink`
  import and export, and a portable executable plus NSIS installer.

### Spacing recovery after the failed token migration

A scripted migration of literal spacing values to design tokens blanked 64
`Padding` and `Gap` arguments instead of converting them, because the replacement
callback ran without the caller's variables. The values were recovered from the
renders captured before the change, using `tmp/_tools/renderscan` and
`tmp/fit-page.ps1`: every preview again matches the baseline in row and column
bands, and the differences that remain are text and fill noise. Six values on the
shelf card and the skills editor were chosen by review because their renders could
not discriminate between candidates. The binaries below were rebuilt from the
recovered source.