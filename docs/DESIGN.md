# Interface design

This document replaces the card-heavy workbench pass. Rounded panels on every
surface, brass as a second accent and explanatory captions are no longer the
visual language. The product now uses one paper plane, one ink hierarchy and
one accent drawn from the selected desk.

The direction is the **Margin desk** on long-form surfaces: a flat contents rail,
a paper manuscript and a marginal notes column. Desk pages outside the writer
group their modules into cards on the page plane, and a card never contains
another card. The MyGo window shell and the 40 pt app-drawn title bar stay;
nested panels and decorative shadows go.

Article rules apply throughout: no boxes inside boxes, no explanatory subtitles,
90:10 neutral-to-accent, one accent, a 4 pt grid, 1.5 times the usual whitespace
and one sans family. The app icon supplies the shell identity; the writing plane
supplies the atmosphere.

## Reference bar

- [Impeccable](https://impeccable.style/): hierarchy, restraint, anti-slop
  rules and the command vocabulary used to critique a screen.
- [UI Moments](https://github.com/guanmo-ai/ui-moments): 884 live controls and
  motion studies, especially their press feedback, switches and sheets.
- [Frontend Rules That Get AI to Build Clean Interfaces](https://zacharyzhang.com/blog/ai-frontend-design-rules):
  the five modules used as the construction standard.
- [Mobbin](https://mobbin.com/), [Awwwards](https://www.awwwards.com/),
  [Dribbble](https://dribbble.com/), [landing.love](https://landing.love/):
  oversized type, wide margins, near-monochrome surfaces and one signal colour.
- The supplied native utility captures: flat sidebar, grouped rows, large
  typographic titles and dense but quiet metadata.

Across these references the quality comes from the same five things: a clear
information skeleton, one material shell, tactile feedback, typographic
contrast and disciplined color. The taste sits in spacing, alignment and
state changes, not in extra decoration.

We borrow those principles and the interaction discipline. We do not copy
assets, palettes or page structures.

## Direction

Three layers must be visible in every main window:

1. the window material, which belongs to the operating system;
2. the navigation rail and top chrome, which sit on that material;
3. the work surface, a solid, softly lit plane that contains the writing or the
   library.

The writing surface stays solid. Glass belongs to the shell and to surfaces
that temporarily float over content. A manuscript or reader page with moving
wallpaper directly behind the glyphs fails the direction.

The interface should feel assembled from a few large, precise objects. It should
not look like a collection of fields, rules and labels. Depth comes from one
clear surface level and one floating level, not from stacking every section in
its own card.

## Window and shell

The app draws its own chrome:

- a 40 pt title bar across the full window, with the product icon, the current
  page or book and native window controls;
- a flat navigation rail below the title bar, 240 pt at rest and draggable
  between 200 and 360 pt, separated from the work area by one 1 pt rule;
- a work area that fills the window edge to edge, with no outer card;
- a structure column on the writing page, 320 pt at rest and draggable between
  260 and 420 pt. Below 900 pt of page width it is hidden and the conversation
  keeps the whole pane.

The native menu bar is removed. On Windows, `TitleBarHiddenInset` keeps the
native window buttons over the app and a menu button in the top bar opens the
same commands. On macOS, the traffic lights sit in the left 72 pt. Linux falls
back to a normal decorated window and an opaque rail. The title bar is a drag
region except for its controls and search field.

The window uses `VibrancyGlass` for its regular material. macOS 26 draws the
system glass; Windows 11 maps it to Acrylic, and Linux has no window material.
When `c.Vibrancy()` is false, the rail uses `RailOpaque` and the same layout.
The in-page material comes from `plugins/glass`, which is a separate shader path
and still works when the window backend has no material.

Glass is a shell material. It appears in the window, at a scroll edge and in a
surface that temporarily floats over content, such as the command palette or a
sheet. The manuscript, the conversation, the composer, ordinary cards, rows and
fields stay solid. The glass plugin reads what is painted under a pane, so
the paint order is deliberate: content first, glass bar or pane last, with
`PassThrough` where the pointer must reach the content below.

`main.go` opens at 1440 by 900 DIPs, but clamps to the display work area before
the first frame. Display work areas are already in DIPs, so they are never
divided by `ScaleFactor` again; doing that would shrink the window twice on a
125% or 150% monitor. A small window keeps the 12 to 16 pt type scale and switches
to the responsive layout instead of zooming the whole interface down. A 200%
display with a 630 by 420 DIP work area must still show a complete window, not a
1440 pt canvas cropped at the screen edge.

The first launch centers the fitted window on the display under the pointer;
if that point cannot be mapped to a display, the primary display is used. The
window's `StateKey` stores normal bounds in `window-state.json` beside the
books. Later launches restore those bounds when enough of the window is still
visible on a connected display. A deleted monitor therefore falls back to a
fitted window instead of restoring an unreachable position.

## Material and color

The neutral fallback desk is the shadcn neutral scale Quiet.md uses: near-white
paper on a light gray shell, and a neutral near-black desk at night. Six
families in `internal/design/themes.go` (云舞净白, 暖陶纸感, 柔雾晨绿,
晴空潮汐, 触觉暖杏 and 月影青瓷) override its seeds; each states fourteen
colors and derives hover, pressed and shadow values from them, so one family
cannot drift three shades off another. The table below is the fallback desk.
Text never sits directly on a saturated fill except on a primary button. A page
asks for `Paper`, `Rule` or `InkMuted` and every theme follows.

| Token | Role | Light | Dark |
|---|---|---|---|
| `Shell` | window material behind rail and chrome | `#F5F5F5` | `#181818` |
| `Rail` | navigation column | `#F5F5F5` | `#181818` |
| `Paper` | work surface: the writing desk, tool pages | `#FAFAFA` | `#1C1C1C` |
| `Sheet` | the document and raised groups: manuscript, reader, composer, cards | `#FFFFFF` | `#262626` |
| `Field` | input and stepper well | `#F5F5F5` | `#262626` |
| `Hover` | pointer state of any row | `#F0F0F0` | `#262626` |
| `Pressed` | pressed state | `#E8E8E8` | `#303030` |
| `Selected` | chosen row that keeps its fill | `#EDEDED` | `#2A2A2A` |
| `Rule` | hairline | `#E5E5E5` | `#2E2E2E` |
| `RuleStrong` | chrome-to-page division | `#D4D4D4` | `#3D3D3D` |
| `Ink` | primary text | `#0A0A0A` | `#FAFAFA` |
| `InkMuted` | secondary text | `#737373` | `#A1A1A1` |
| `InkTertiary` | timestamps, placeholders | `#8C8C8C` | `#737373` |
| `Accent` | the one signal color | `#171717` | `#E5E5E5` |
| `AccentHover` | hovered accent | `#262626` | `#F5F5F5` |
| `AccentPressed` | pressed accent | `#0A0A0A` | `#D4D4D4` |
| `OnAccent` | text on accent | `#FAFAFA` | `#171717` |
| `Danger` | destructive | `#D00009` | `#FF6467` |
| `Warning` | needs attention | `#A16207` | `#E0A458` |
| `Success` | went well | `#0F7A3D` | `#6FC29B` |
| `ShadowFaint` | resting sheet | ink 4% | black 24% |
| `ShadowControl` | a small control off its track | black 14% | black 30% |
| `ShadowRaised` | hovered card, sticky header | ink 7% | black 36% |
| `ShadowOverlay` | popover, toast, modal | ink 16% | black 50% |
| `Scrim` | modal backdrop | ink 36% | black 52% |

Measured contrast holds at 19.0:1 for `Ink` on `Paper` and 4.5:1 for `InkMuted`
on `Paper` in the light theme; the dark theme measures 16.3:1 and 6.6:1. In
the neutral fallback desk the accent is near-black in the light theme and
near-white in the dark one; each of the six families states its own accent
instead, from cobalt through terracotta, evergreen, ocean, caramel and celadon.
It appears on the primary action, focus rings, switches, slider fill and the
icon of the active rail row. It does not fill navigation
rows or selected rows: a selected row is `Selected` with a neutral label.

Book covers use six flat, desaturated tints: oxide, pine, slate, plum, ochre and
warm ink, each a two-stop plane. A cover is a 3:4 plane with a 5% spine in the
second tint, one large character derived from the title, and a 12 pt caption at
66% ivory. Covers carry the only saturated colour in the interface; there are no
decorative gradients outside them.

## Glass stack

MyGo has two glass paths:

- `mygo.VibrancyGlass` is the window material. It samples what is behind the
  window: the desktop and other apps. Windows 11 maps it to Acrylic; Linux has
  no window material.
- `plugins/glass` draws Liquid Glass inside the window. It samples what the
  window itself painted, works on macOS, Windows and Linux, and provides
  `glass.Glass`, `glass.Group`, `glass.ScrollEdge` and `glass.Blur`.

The window material carries the shell. The plugin is for transient surfaces
that overlap content. The work surface and the reading plane stay solid.

| Layer | Material | Notes |
|---|---|---|
| Window | `VibrancyGlass` | Regular frosted glass; `VibrancyGlassClear` only for media-led surfaces |
| Rail | `Rail` at 82% over the window material | 1 pt neutral rule; the neutral tint keeps text readable on Acrylic |
| Top bar | `Canvas` at 62% over the window material | 40 pt app-drawn bar, native window controls kept, 1 pt bottom rule |
| Writing desk | Flat `Paper` | The conversation and the structure column share it; no card at page level |
| Settings and shelf cards | `Surface`, 1 pt `Border`, low shadow | One raised material, not a stack of whites |
| Field | `Field`, 1 pt `Border`, radius 10 | A control is a well, one step off its card |
| Conversation | Flat `Paper` | The transcript and the composer share one measure |
| Manuscript and reader | Flat `Sheet` | A white page edge to edge; the caret uses `Accent` |
| Composer | Flat `Paper`, 1 pt top `Rule` | The fixed input and deterministic controls share the conversation plane |
| Primary button | Solid `Accent` | `OnAccent` text; no tinted glass button in the main flow |
| Sheet | `glass.Glass{Clarity: 0.18}` | Temporary overlays only; body text stays on solid surfaces behind it |
| Toast | Solid `Inverse` | Small, readable, with a normal shadow |

Glass is visible in the window shell and in a temporary sheet. That is enough
to read as material. Ordinary cards, rows, fields, inputs and primary buttons
stay solid, so the interface keeps a clear hierarchy and the glass does not
become a texture applied to every object.

Use `glass.Group` only for a small floating cluster of two to four icon buttons
that must read as one object, such as reader navigation. Do not merge a whole
toolbar into glass. Glass panes are expensive when content under them changes,
so do not place one over a streaming transcript or a per-frame animation.

## Type

The app uses the platform UI family and nothing else:

```
system-ui, Segoe UI Variable Text, Segoe UI, Microsoft YaHei UI, PingFang SC, Noto Sans SC
```

No bundled display face, no serif and no second family for the manuscript.
MyGo resolves the stack through the operating system. `system-ui` follows the
host's interface face; the following families make the CJK fallback explicit
instead of leaving it to a random installed font. The theme font is the only
font token.

Manuscript and reader hierarchy comes from size, weight, measure and line
height, not from a change of family. Chapter headings are the same family at a
larger weight. Token counts and ids use tabular figures; they do not switch to
a monospace face unless they are literal code. Both long-form surfaces justify
every wrapped line but the last to their measure, widening the room after Han
characters and punctuation; headings, table-of-contents rows and the last line
of a paragraph stay left-aligned.

| Role | Size / line height / weight |
|---|---|
| Page title | 24–28 / 1.2 / 600 |
| Section and reader title | 20–22 / 1.25 / 600 |
| Card title | 16 / 1.4 / 600 |
| Navigation | 14 / 1.45 / 400 |
| Index row title | 14 / 1.45 / 600 |
| UI body | 14 / 1.45 / 400 |
| Small metadata | 13 / 1.45 / 400 |
| Caption, timestamp | 12 / 1.4 / 400 |
| Manuscript | 16 / 1.5 / 400 |
| Reader | 16 / 1.5 / 400 |
| Assistant prose | stored body size / reading setting + 0.3, capped at 1.85 / 400 |

Six steps cover the whole product: 12, 13, 14, 16, 20 and 28 pt. Every step
is a constant in `internal/app/tokens.go`, re-exported from
`internal/design/tokens.go`. Running text stays
between 1.4 and 1.6 line height; only display sizes above 20 pt tighten below
1.4, so a title does not drift apart. The reader's spacing control is a
preference inside that band: it offers 1.4 to 1.6 in 0.05 steps, and a stored
value outside the band is pulled to the nearer end when settings load
(`MinReaderLineHeight`, `MaxReaderLineHeight`, `DefaultReaderLineHeight` in
`models`), so no saved document can put running text outside it.

Chinese text keeps zero tracking. No uppercase eyebrow labels, no letterspaced
section captions and no 8 or 9 pt text. Large numbers use tabular figures.
Weights stop at 600 for CJK headings and 400 for body and labels; 650, 550 and
other fractional weights are not used, because the fallback faces would
synthesize them. The page title uses the Fluent Title size of 28 pt on wide
windows, and the reader chapter uses 22 pt. A hard step at one width would land
on a common Windows laptop width: 1920 by 1080 at 150% is 1280 DIPs, where one
pixel of drag would move the title by four points. Between 1200 and 1440 DIPs
the page title therefore moves linearly from 24 to 28 pt and the chapter title
from 20 to 22 pt, rounded to half a point. Below 1200 DIPs both stop at the
compact size; above 1440 they stop at the wide size. The arithmetic stays in
DIPs, so the monitor scale is never applied twice.

## Shape, spacing and depth

The spacing scale is 4, 8, 12, 16, 20, 24, 32, 40, 48. Components sit on the
scale rather than on hand-tuned offsets; a value between two steps snaps to the
nearer one, and a tie snaps upward (6 becomes 8, 10 becomes 8 where 12 would
loosen a label pair, 14 becomes 16, 18 becomes 16, 30 becomes 32, 38 becomes 40).
Values of 1 to 3 are the one exception: they are hairlines and optical nudges
between two text baselines, not rhythm, and coarsening them to 4 visibly weighs
the row down. `TestSpacingLiteralsStayOnTheGrid` walks the package source and
fails when a literal padding or gap of 4 or more is not a multiple of 4, so the
rule holds without relying on review.

| Radius | Use |
|---|---|
| 6 (`RadiusMark`) | inline marks, cover corners, 18 pt icons |
| 10 (`RadiusTight`) | chips, inline badges, 28 pt controls, rail rows |
| 12 (`RadiusControl`) | buttons, fields, list rows, the composer well |
| 18 (`RadiusSheet`) | cards, panels, popovers, dialogs |
| 24 (`RadiusWindow`) | the app-drawn outer frame |

Depth is a three-step ladder rather than a free choice: `ShadowFaint` for a
resting sheet, `ShadowRaised` for a hovered card or a sticky header, and
`ShadowOverlay` for a popover, toast or modal, with `Scrim` behind a modal.
The page stays flat `Paper`. A card is `Sheet` with a 1 pt `Rule` and the
resting shadow. Library cards lift 2 pt on hover; static cards do not.

There are two surface levels inside a page: the page `Canvas` and the raised
`Surface`. Fields are a third, darker `Field` well. Do not nest more than two
raised surfaces, and do not put a card inside a card.

- the page canvas, which is the window material or a flat `Canvas` fill;
- one work surface or a grid of content objects on that canvas.

A card never contains another card. Tabs, fields and rows inside a surface are
separated by spacing and a 1 pt `Border` divider, not by a second rounded box.

## Window chrome

The window uses `TitleBarHiddenInset` with a 40 pt app-drawn bar over MyGo's Windows
default. The left side holds the 18 pt Frthink app icon, the word "Frthink" at
12 pt weight 700, and a 12 pt muted crumb: `书架`, `设置`, `宇宙`, `阅读`,
`世界`, or the open book title.
The right side is reserved for the native window controls by reading
`c.TitleBar()`; the bar itself is one drag region and has no border.

The app icon comes from the iOS asset catalog (`assets/icon-1024.png`, embedded
at build time). The same PNG is passed to `win.SetIcon`, so the taskbar and the
window chrome carry the real mark rather than a letter tile.

There is no title-bar search field in this build. Shelf search returns when a
search index is wired; the bar does not show a control that cannot act.

## Navigation rail

The rail is 240 DIP wide and starts below the title bar; its right edge is a
split handle, so the author can drag it between 200 and 360 DIP. It contains:

- one 44 DIP transparent book switcher with a 24 by 32 DIP cover, the title and
  chevron. Only an unsaved or paused-save state joins the title; a successful
  save timestamp already lives in the writer's running metadata. Hover uses
  `Hover`, with no tile, rim or shadow;
- the book destinations, 创作 / 阅读 / 世界 / 宇宙, as 34 DIP rows separated from
  the other zones by whitespace rather than a pair of hairlines;
- the current book's chapter contents on workspace routes, or other books on
  shelf and shared-library routes. The active book never appears a second time
  in the shelf context;
- a quiet footer holding `设置` only. The switcher menu owns `打开书架`, `回收站`,
  `新建书项目` and switching to another book, so the footer does not repeat the
  shelf or add another full-width rule.

The destination rows are 34 DIP high with 8 DIP horizontal padding and radius
12: an 18 DIP icon in a 26 DIP column followed by a 14 DIP label, with a 12 DIP
gap. Idle rows have no background. Hover uses `Hover`. The selected row uses one
`Selected` fill with regular-weight `Ink` for both label and icon; it has no rim,
accent icon or 600-weight label. Shelf rows are 40 DIP with a 26 by 34 DIP cover
and tabular metadata. Section labels are 13 DIP weight 600 in `InkMuted`.

Chapter rows are 34 DIP high, with the active chapter using `Selected` and a
tertiary word count at the right. Choosing a chapter from the writer opens that
position in the reader; on the reading and world routes it keeps the existing
selection behavior. A failed save remains visible in the switcher.

Below 900 DIP the rail becomes a 64 DIP icon rail. Hover labels appear as
floating tags; the chapter list moves into a slide-over sheet opened from the
book title.

## Work surfaces

### Shelf

The shelf is a library dashboard, not a table with a title.

The header is 80 pt high and contains the `书架` page title (28 pt on wide
windows), a `回收站` button and a quiet `导入书项目存档` action. `新建书项目`
lives at the top of the rail, not in the page header.

The latest book is not boxed. It sits on the paper as one block: a 96 by 128 pt
cover, a 20 pt title, a 13 pt edit line and synopsis, then the `继续写` primary
action with `分支` and `编辑信息` as text actions. Boxing it would put a card
inside the page and repeat what the cover and the title already say. The block
keeps the book's context menu.

The three metrics above it (`书项目`, `总字数`, `最近更新`) are a 3-column grid on
a 32 pt gap: a 12 pt tertiary label over a 22 pt tabular value, aligned on the
same baseline. They collapse to two columns below 900 pt.

Below the latest book, the library is a responsive grid of book cards with no
section label; the cards follow the block directly. Cards fill their columns:
two columns for two or fewer books, three once there are three or more, with a
16 pt gap. A card has a 64 by 86 pt cover, a 16 pt title, a 12 pt metadata line
and a quiet branch and delete action. Cards use `Sheet`, radius 14, 16 pt
padding and no nested sections. Hover changes the border and lifts the card
2 pt; the keyboard focus ring is a 2 pt accent outline with a 2 pt offset.

An empty shelf shows a 220 pt cover construction made from three stacked planes,
a 20 pt `还没有书项目` line and a 13 pt explanation. `新建书项目` is in the rail
and `导入书项目存档` is in the page header, so the empty state adds no third
entry point.

### Writing desk

The writing desk is a quiet conversation on a flat `Paper` work plane, not a
sheet or a card inside the window. `writerPaper` owns only the centered bounds
and plane color: there is no page-level radius, rim or shadow. `writerPaperWidth`
derives those bounds from the pane, and `chatMeasureFor` derives the 780 DIP maximum reading measure after the anchor gutter and margins. Dragging the inspector
or manuscript preview therefore cannot push prose past its measure. Paper
material belongs to the manuscript and reader; conversation quality comes from
measure, alignment, type and turn spacing.

The header is a compact workspace head on the same plane: a 20 pt title at
weight 600, quiet ghost controls and one running-metadata line. `正文` and `对话`
name the manuscript and turn counts explicitly, and save state appears once in
that line. `正文` opens the manuscript page; `范围`, `视角`, `改写`, `资料` and
`更多` keep their existing actions, with `改写` appearing only for a selection.
The header has no chapter rule of its own.

A short conversation starts at the top; an overflowing conversation keeps its
end anchored while a reply streams. A turn starts with 16 pt before the author's
right-aligned prompt. Its bubble is capped at 640 DIP and uses only the `Field`
fill, a 12 DIP control radius and 12 by 16 DIP padding. There is no rim or shadow.
The reply follows as unboxed prose across the full measure. Within a turn the
diagnostic line supplies the small gap; the next prompt's top inset opens the
larger gap between turns. User prose uses 14 pt / 1.45 and reply prose uses the
stored body size and reading setting plus 0.3 of leading, capped at 1.85. Plain
text in both roles is left aligned: forcing short Chinese lines to the measure
created uneven character spacing. Structured replies keep the Markdown renderer;
a leading bold-only line may still become a 20 pt chapter head with a rule.

The answer leads its own diagnostics. A 28 pt line below the reply carries the
CoT disclosure and the per-turn token estimate in 12 pt tertiary tabular figures.
Reasoning opens below the answer as 13 pt secondary prose, closed by default.
Copy, insert, regenerate, variant, rollback, context and deletion controls remain
on that turn and appear on hover or keyboard focus. The line's space is reserved
at rest, so revealing controls cannot reflow the prose. Author turns expose the
same token and hover/focus behavior on a right-aligned 24 pt line. Interruption,
summary-only, excluded-context and streaming state are not hidden.

The composer is fixed below the transcript on the same plane and measure, behind
one hairline rather than inside a card: a 52 to 56 DIP transparent text area,
then a row with `剧情走向`, the model pill, generation status and `发送`. The send
target is 32 DIP high and remains the page's one solid accent action. The model
pill names provider, model and thinking level in one control. Its panel is one
vertical list grouped by provider, and only enabled providers with a key appear;
the current model carries `当前`. Below it are `思考`, `温度`, `输出` and the
`自定义模型 ID` disclosure. `Cmd/Ctrl+Enter` sends.

The status capsule appears only after a turn. It reads `缓存 85% · 52 tok/s` and
opens a panel with the model, speed, first-token delay, duration, input and
output tokens, the cache bar, the context bar and the speed samples. The numbers
come from the provider's usage report when there is one and are marked as
estimates otherwise.

The structure column is 320 DIP wide and holds the plot map only: the node count,
a way into `剧情线`, and the tree with branch prefixes. The chapter list belongs
to the navigation rail and the reader. `Cmd/Ctrl+Shift+B` hides the column.
`剧情走向` opens inside the conversation with a title, direction and tension tag
per choice.

The manuscript page is full screen: `返回码字机`, the book title and chapter/save
metadata, then the editor at the 680 DIP measure with the same body size, line
height and paragraph gap as the reader. Chapter headings remain editable through
`editor.LineStyle`. Focus mode replaces the conversation with the manuscript in
the page area and hides the structure column. `Escape` returns.

### Reader

The reader uses the rail as its contents and one flat reading page, the same
white `Sheet` as the manuscript. The text plane is 680 pt wide, with 30 pt top
padding and no card. Chapter titles use the sans
family at 22 pt. Body text uses the saved body size, a 1.5 line height, a
680 pt measure and no first-line indent, matching the writing desk. Every
wrapped line but the last is justified across the measure; the chapter list and
last lines stay left-aligned. Paragraphs are separated by the configured
paragraph gap, not blank lines.

The top bar is one layout for every width: the `阅读 / 翻译` tab pair, a 240 pt
search field (growing on narrow windows), the match counter with `上一处` and
`下一处`, the bookmark actions and `返回创作`, wrapping onto a second line when
the window cannot hold them. Two hand-built variants for wide and narrow used to
repeat every action and drift apart. Translation keeps the same tab pair and
opens the 42/58 source/translation workspace below it. A 3 pt progress rail
sits at the right edge of the reading surface. Bookmarks are small accent ticks
in the left margin; hovering one shows the saved date in a floating tag.

The chapter list is a sheet with a hairline, 13 pt rows and a `Hover` fill on
the current chapter with a 600 weight label; it carries no accent, because the
accent belongs to the tab underline and the search match.

### World, narrative, universe and skills

These are data-dense desk pages. Top-level pages start with the page title
(24–28 pt); a workspace that owns a split view uses 20–22 pt. Each has a small
metadata or node count and one quiet action. There is no marketing subtitle.

The world book's six sections are a tab row under the title, not a dropdown:
each is one click away and the structure stays visible. The active tab carries a
2 pt accent underline with an `Ink` label; idle tabs are `InkMuted` at 12–13 pt
and hover to `Hover`. The row wraps instead of scrolling when the window cannot
hold it. Each module of a desk page is a `moduleCard`: a 16 pt heading, at most
one short hint, and a body on a 16 pt rhythm, all on one `Sheet` face with a
1 pt `Rule` and the resting shadow. Fields inside the card are `Field` wells at
radius 10; the card, not the field, carries the module's name, so a form does not
print the same words twice. Two modules never nest: a page has one card level,
and rows inside a card are separated by spacing or a single hairline.

The index column is 270 pt wide and uses the same `moduleCard` material. Rows
are 44 pt high, radius 8, with a 14 pt title and a 12 pt metadata line. The
selected row uses `Selected` with a neutral label; hover uses `Hover`, so the
two states stay distinguishable.

The editor column is a stack of module cards with 20 pt between cards. There is
no page-level save footer: each group owns its action, so a long page does not
hide one global button below the fold.

`宇宙` keeps the index and editor model. `全局预设与技能` is a secondary page of
`设置 > 提示词与资料`, not a separate destination. A list-row switch uses the same 38 by 22
face as the settings switch, so the component does not change shape between
pages. `剧情线` is a section of `世界`, beside the story setting, characters,
events, worldbook and style sections. The corpus libraries are not book
sections: they read global settings, so they live under `设置 > 提示词与资料`.
The request snapshots and the two book checks are not settings either:
`提示词回看` opens from the writer menu, and `行文观感` and `世界核查` open from
the writer and world pages that own the book.

### Settings and translation

Settings follows the iOS information architecture: six categories in the same
order, `连接与模型`, `提示词与资料`, `存档与备份`, `存储与用量`, `外观与交互`
and `关于`. A wide window draws them as a 200 pt rail beside the category body;
each row carries a 17 pt glyph, the label and the section's current state at the
trailing edge (the active provider, the skill count, the shelf count, the theme
name, the version), and the active row sits on `Selected`. A narrow window draws
them as a wrapped row of category pills, because six labels do not fit one
segmented track. The `保存设置` button and its status line sit in the footer, and
nothing else does: archives, storage and the version each have their own
category.
The model category uses a
horizontal provider strip across the content width. Each provider tab shows the
provider name and model at 13/12 pt; the active tab has a 2 pt accent underline
and a 600 weight name, with no tinted field. The add control is a quiet
`添加服务商` text action with a menu on the strip's title row, so a service
configured once does not keep a select and a button on screen. The provider's
two modules, connection and generation, are `moduleCard`s on the page plane:
they share the strip's left edge, and no wrapper card sits around them. The
generation module's `流式输出` switch is the only streaming control: the request
gate still reads the provider switch and the legacy global default, and the
switch shows that combined state so a stale global off cannot read as on.
Provider actions are quiet text actions on the title row.
The prompt category holds the two secondary pages, the writing behavior
switches, the conversation summary and the reasoning policy.
`写作行为` is five rows under one heading, in this order: the corpus library,
`默认流式输出`, `采纳正文后自动更新世界与伏笔`, `换场时自动收起前场上下文` and
`历史思维链回灌`; the last row carries a 148 pt select, and the others are
switches so the card reads as one list of decisions. `对话总结` is its own card:
`自动总结` alone when off, and the same switch plus a `触发阈值` row with a
120 pt select when on, because a threshold has no meaning while the summary is
off. `高级任务模板` is a drill-in row to `长期规则摘要`, whose page keeps one
module card: the book picker, the summary prose, `编辑摘要` and `恢复上一版`, with
the last update time on the trailing edge. Editing swaps the prose for a 240 pt
text area and a `保存摘要` / `取消` row, so the page never shows both states.
The prompt category's skills page uses the shared 286 pt index
and editor surfaces with a `新建技能` action at the top right; the editor's own
`保存` is a secondary control, because the page footer already owns the one
primary action. The archive category holds the per-book archive and the full
backup; the storage category reports the settings directory and the book count,
then a token card that leads with the lifetime figure at 28 pt over a `累计消耗
token` caption, with `清零累计用量` on the trailing edge. Under it, when a book is
open and has answered once, a 8 pt split bar shows input against output, two
legend rows name both figures, and a context meter places the last request
against the model's budget, turning to `Warning` past 90%. The about category
carries the version, the original author credit and the port notice. The
appearance section holds the theme, the shared body size, line height, paragraph
gap and the reader's dark-page switch; a paragraph gap of 0 is a real choice and
removes the blank line's height; these values apply to both the writing desk and
the reader.

Translation is the second tab of the reader and follows `TranslationPane`: a
fixed source block, the actions, then one scrolling segment list, all in a 760
pt column centered in the pane. The top bar keeps the `阅读 / 翻译` tabs, the
provider label and `返回创作`. The source block is a 14 pt heading row with
`导入文件` on the trailing edge over a 160 pt editor on `Sheet` with a 1 pt
rule; its text uses the body size and line height. The action row is `翻译全部`,
`分段`, `重译全部` or `停止`, with `进度 n/m 段` and the stale and error notices
beneath it. A segment row carries `第 n 段`, `已缓存`, a `⋯` menu with
`重译这一段` and `复制译文`, the source at the body size and justification, a
hairline, then the translation at 13 pt muted. There is no master-detail split
and no selected-row fill; the phone does not have them either.

## Controls

| Control | Spec |
|---|---|
| Primary button | 36 pt high, 16 pt horizontal padding, radius 10, `Accent` fill, `OnAccent` text, 14 pt / 600, 0.98 press scale |
| Secondary button | 36 pt high beside a primary or in a page header, 32 pt inside a form row where it matches a 32 pt input; 12 pt horizontal padding, radius 10, transparent, 1 pt `Border`, 12–13 pt, 0.98 press scale |
| Ghost button | 30 pt high, transparent, hover `SurfaceHover`, 12 pt |
| Icon button | 28 by 28 pt, radius 8, 16 pt icon, label required |
| Destructive | Ghost at rest, `Danger` text; hover changes text only |
| Text action | 28 pt high, 12 pt, `TextMuted`, accent text on hover; no underline or fill |
| Search | 36 pt high, radius 10, `Field`, 1 pt `Border`, 16 pt icon |
| Text field | 40 pt control, radius 10, `Field`, 1 pt `Border`; hover `Text.Alpha(0.28)`, focus `Accent` |
| Text area | radius 10, 12 pt padding, 1.5 line height |
| Select | 40 pt control, radius 10, `Field`, 1 pt `Border`, 14 pt text, chevron at the right |
| Segmented control | 32 pt high, 2 pt inset, radius 10, selected `Surface` chip with accent text |
| Switch | 38 by 22 pt track, 14 pt knob, 16 pt travel, 160 ms transition; off is an outlined well, on is `Accent` |
| Slider | 2 pt rail, 2 pt accent fill, 14 pt thumb with a 10 pt paper center, eight 2 pt ticks, snap-to-step |
| Panel slider | 4 pt track, 1 pt accent fill, 14 pt thumb with a 10 pt paper center, no ticks, snap-to-step |
| Provider tab | 46 pt high, 2 pt accent underline when active, no tinted fill |
| Card | radius 14, 1 pt `Border`, resting shadow; 24 pt padding |
| Tag | 24 pt high, radius pill, 12 pt text, neutral fill and hairline |
| Tooltip | 12 pt, `Inverse`, radius 8, 6 pt padding, 120 ms fade |
| Toast | 44 pt high, radius 10, `Inverse`, shadow, 8 pt from bottom |
| Dialog | 460 pt wide, radius 16, 24 pt padding, `Surface`, backdrop 32% black |
| Scrollbar | 8 pt, `Text` at 18% opacity, visible on hover only |

Switches, sliders and segmented controls need press feedback. The switch knob
moves with the track in 160 ms; the on track keeps its accent. A slider thumb
is 14 pt and does not grow a glow ring. A segmented selection uses a paper chip
with a 1 pt border rather than a filled accent block.

UI Moments maps to native controls as follows: `notchSlider` draws a 2 pt rail
over `SliderBase` with eight ticks and a 14 pt ring, `inkSwitchFace` carries the
38 by 22 switch, `primaryButton` uses the 10 pt radius and 0.98 press scale, the
library card uses the 14 pt surface and a 2 pt hover lift, and the provider
strip carries the 2 pt active underline. No HTML or JavaScript is embedded in
the native UI.

## Motion and interaction

Motion explains state. It never decorates a static page. Six tokens in
`internal/app/tokens.go` cover the product; a page picks one instead of
inventing a duration.

| Token | Used for | Timing |
|---|---|---|
| `motionHover` | a colour or rule change under the pointer | 120 ms, cubic ease-out, colours |
| `motionPress` | press and release of a control | 90 ms, ease-out, colours and shadows |
| `motionSurface` | a surface that changes shape or fill | 160 ms, ease-in-out, colours, shadows, position, size |
| `motionSwitch` | switch knob and track | 120 ms, ease-out, colours, shadows, position |
| `motionOverlay` | toast, popover, inline sheet | 150 ms, ease-out, from 6 pt below and 0.98 scale |
| `springPanel` / `springSheet` | a panel or a modal that may be interrupted | spring, 320 ms at 0.06 bounce / 380 ms at 0.12 bounce |

The two springs are written the way SwiftUI and Motion describe one, so the
numbers can be compared with the references: duration is the settle time and
bounce is the overshoot as a fraction. A second interaction mid-flight keeps
the element's velocity instead of restarting from zero.

Easing conventions: anything the pointer starts eases out, so it answers at
once and settles; anything that appears on its own eases in and out. Hover and
press animate only compositing properties (colour, shadow, transform, opacity),
so they stay off the layout path and run on the compositor at full frame rate.
MyGo's `Transition` interpolates the box as well as the paint, so that sentence
is a convention the pages follow and `TestHoverAnimatesWithoutResizingTheControl`
checks, rather than something the framework guarantees.
The manuscript never animates its layout or text. Scroll stays native.

Interactive elements use a hand cursor only where MyGo supports it. Every
clickable object has a hover state, a pressed state and a visible focus ring.
Static cards do not lift; clickable shelf cards lift 2 pt and change their
border, which is the one exception.

Keyboard behavior:

- `Cmd/Ctrl+K` opens the command palette.
- `Cmd/Ctrl+B` toggles the rail.
- `Cmd/Ctrl+Shift+B` toggles the structure column.
- `Cmd/Ctrl+Shift+F` toggles focus mode.
- `Cmd/Ctrl+S` saves the open book; the toast says 已保存.
- `Cmd/Ctrl+1` goes to the writer and `Cmd/Ctrl+2` to the reader; without an open
  book both go to the shelf.
- `Cmd/Ctrl+,` opens settings.
- `Cmd/Ctrl+Enter` sends from the composer.
- `Cmd/Ctrl+F` focuses the page search.
- `Escape` closes the top sheet, then the palette, then the overlay panel.
- Arrow keys move through the rail, lists and segmented controls.

The command palette is a 560 by 420 pt acrylic sheet, radius 14, with a 44 pt
search field and 36 pt command rows. It lists recent books, chapters and actions.
It is the only surface that can show a large translucent panel over the app.

Loading uses a skeleton with `SurfaceSunken` blocks. It does not use a full-page
spinner. Destructive actions use a native confirmation dialog with a clear
object name, not an inline undo-only pattern.

## Responsive behavior

| Width | Shell |
|---|---|
| 1440 and above | 240 pt rail, conversation, 320 pt structure column |
| 1141 to 1439 | 240 pt rail, conversation, structure column from 260 to 420 pt |
| 900 to 1140 | 240 pt rail, conversation only; the structure column is hidden |
| below 900 | 64 pt icon rail, conversation only |

The structure column needs 900 pt of page width beside a 480 pt conversation,
which is why it disappears before the rail does. `Cmd/Ctrl+Shift+B` and the
header's `信息栏` action bring it back on wide windows.

At 200% display scaling, the window clamps to the work area and keeps the same
information hierarchy. It must not crop the inspector or start off screen.
Below 900 pt the breadcrumb drops to the book title alone. Below 720 pt the
title bar keeps the product mark, the page title and the window controls.

The shelf grid moves from three columns to two at 1180 and one at 760. The
manuscript measure drops to the available width minus 48 pt, with a 260 pt
minimum. Settings and editor pages keep a 520 pt minimum content width.

## Accessibility

Text and icons keep at least 4.5:1 contrast on both palettes; large display text
may use 3:1. Status never depends on colour alone: a dot carries a label, and a
selected row carries an inverted fill rather than a colour tint alone.

Every icon button has an accessibility label. Focus rings are 2 pt `Accent` with
a 2 pt offset and remain visible on glass and on solid surfaces. Hit targets are
at least 32 by 32 pt, with 40 pt for primary navigation. Reduced motion removes
transforms and keeps 80 ms opacity changes.

When material is unavailable, the opaque rail and the same contrast values
apply. A high-contrast system setting replaces translucency with `RailOpaque`
and removes the shadow.

## Rules and bans

- No 2 px radii, no beige paper canvas, no accent hairline dividing every page.
- No page that is only a title, a rule and a column of text fields.
- No card inside a card; one content surface plus one floating surface.
- No icon tile above every heading; tiles belong to navigation and identity.
- No full-page solid accent background; accent fills are for primary actions,
  links and focus only. Navigation selection is neutral ink.
- No decorative gradients. Book covers are flat colour with a spine.
- No pure black or pure white surfaces; use the warm and smoked neutrals.
- No explanatory subtitle under a page title. Hierarchy comes from size,
  alignment, spacing and contrast. Empty-state sentences are allowed; marketing
  taglines are not.
- No boxes inside boxes. A page has one work surface or a grid of content
  objects; rows and fields are separated by spacing or a single hairline.
- No 8 or 9 pt UI text and no letterspaced all-caps labels.
- No custom fonts, no serif and no bundled display face; the platform UI family
  is the only family.
- No glass behind manuscript or reader text, no glass cards, no glass inputs
  and no glass primary buttons. Glass belongs to the window shell, the scroll
  edge, the command palette and a temporary sheet.
- No hover lift on static content.
- No native menu bar on Windows or macOS; commands live in the top bar and the
  command palette.
- No more than one primary button in a view. On the shelf, `继续写` is primary
  and `新建书项目` is secondary.
- No placeholder copy in previews or tests. Use real Chinese book titles,
  chapter names and prose from the fixtures.

## Implementation map

`internal/design/tokens.go` owns the palette, the spacing and radius ladders,
the control heights, the type scale, the elevation ladder and the font family.
It has no dependency on the application package, so the installer and the app
draw from one source. `internal/app/tokens.go` re-exports those values under the
names the pages use, and adds the motion tokens.
`applyDesign` installs the palette into the MyGo theme.
`internal/app/design.go` owns the shared controls: `pageTitle`, `pageHeader`,
`moduleCard`, `modulePane`, `cardMaterial`, `secondaryButton`, `quietButton`,
`primaryButton`, `textAction`, `libraryRow`, `statusPill` and the icon set.
`secondaryButton` is the 36 pt outlined action that shares a header row with a
primary; `quietButton` is the 32 pt form-row variant. The `card`, `cardRow`,
`fieldColor` and `railColor` helpers are the only place where the
raised/sunken material is described.
`internal/app/scroll_fade.go` owns `scrollFade`, the native
`MaskLinearGradient` applied to the transcript, shelf, settings and reader
scroll containers, so text fades at both edges instead of ending at a hard
rectangle. `internal/app/chat_rail.go` owns the prompt anchor rail: one 32 DIP
node per author instruction, a 300 ms preview from the shared theme token, and
held-pointer scrubbing across the nodes. The 14 DIP visual gutter still frames
the transcript; only the clickable band is wider. A click glides to the turn in
two phases: `TrackScroll` on the transcript's `ui.List` lets
`ScrollState.ScrollTo(0, y, motionScroll)` glide the DIP offset toward a
content-weighted estimate, then the row's own
`ScrollIntoView(ScrollIntoViewOptions{Block: ScrollStart, Animation})` measures
the built row and glides the last stretch exactly. MyGo 0.10.0's
`ListState.ScrollTo(row, align)` has no animation and is kept for scrubbing,
where the pointer must not lag. A final short glide gives the row back the
list's `Space3` top padding, keeping its first line out of the scroll fade.

`internal/app/nav.go` owns the rail destinations: the glyph each label takes, the
routes that count as active and the two geometries, the 56 DIP vertical row on the
wide rail and the icon button on the 64 DIP rail.
`internal/app/settings_providers.go` owns the provider strip, the connection and
generation cards, the connection probe and the provider helpers, so `settings.go`
keeps the page frame, the category list, the writing and appearance forms and the
footer. `internal/app/settings_writing.go` owns the prompt category: the writing
behavior switches, the corpus manager and the skills page.
`internal/app/settings_data.go` owns the archive, storage and about categories.
`internal/app/review_pages.go` owns `行文观感` and `世界核查`; their report bodies
live in `narrative_selfcheck.go` and are also reachable from the writer and world
pages.
`internal/app/app.go` owns the 40 pt chrome, the 240 / 64 pt rail, the window
material check and the responsive breakpoints. The rail uses `railBackground`:
`Rail` at 82% over the window material, or solid `Rail` without vibrancy.

`internal/app/library.go` becomes the shelf dashboard with a hero, a metric row
and a book grid. `writer.go` builds the conversation and its composer,
`writer_chat.go` the transcript, `composer.go` the model pill and its panel,
`inspector.go` the structure column and `manuscript_page.go` the full-screen
manuscript. `reader.go` becomes the reading surface with the progress rail. `world.go`, `narrative.go`, `universe.go`, `skills.go`, `settings.go` and
`translation.go` adopt the index and editor surfaces, metric rows and sticky
footers.

`main.go` sets `TitleBarHiddenInset` and leaves `TitleBarHeight` at MyGo's
Windows default of 32 pt reserved band, with `VibrancyGlass`, the embedded
Frthink icon and the work-area clamp. No font assets are shipped; the theme uses
the platform UI family.

## Acceptance

- At 1440 by 900 the shelf shows the title, hero, metric row and at least
  three book cards without scrolling the page header.
- At 1180 the inspector is an overlay and nothing is clipped.
- At 200% scaling and a 630 by 420 DIP work area the window fits and the narrow
  layout is usable.
- Three layers are visible in a screenshot: material, rail, work surface.
- The manuscript and reader stay solid; glass appears in the shell, the scroll
  edge, the command palette and a temporary sheet, not on ordinary cards or
  fields.
- Every interactive control shows hover, press and focus states.
- No screen contains a card inside a card, an icon tile above a heading or more
  than one primary button.
- The light and dark previews both look intentional; neither is a recolour of
  the other.





