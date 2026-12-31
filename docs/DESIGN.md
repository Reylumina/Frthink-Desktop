---
name: Frthink Desktop Studio Desk
description: Tactile editorial writing workbench in native MyGo UI.
colors:
  primary: "#29231E"
  secondary: "#665D53"
  tertiary: "#BC441C"
  on-tertiary: "#FFF9F4"
  neutral: "#F5EFE4"
  surface: "#FFFDF9"
  surface-recessed: "#EAE1D2"
  shell: "#E5DAC8"
  rule: "#DDD3C2"
typography:
  display:
    fontFamily: "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
    fontSize: 28px
    fontWeight: 600
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  heading:
    fontFamily: "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
    fontSize: 16px
    fontWeight: 600
    lineHeight: 1.35
  body:
    fontFamily: "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.55
  caption:
    fontFamily: "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.35
rounded:
  sm: 4px
  md: 8px
  lg: 12px
  sheet: 16px
  well: 20px
  pill: 999px
spacing:
  xs: 4px
  sm: 8px
  md: 12px
  lg: 16px
  xl: 24px
  2xl: 32px
motion:
  hover:
    duration: 160ms
    timingFunction: ease-out
  press:
    duration: 200ms
    timingFunction: spring
  surface:
    duration: 220ms
    timingFunction: spring
  overlay:
    duration: 120ms
    timingFunction: spring
  scroll:
    duration: 260ms
    timingFunction: spring
components:
  button-primary:
    backgroundColor: "{colors.tertiary}"
    textColor: "{colors.on-tertiary}"
    rounded: "{rounded.pill}"
    height: 36px
  button-secondary:
    backgroundColor: "{colors.surface-recessed}"
    textColor: "{colors.primary}"
    rounded: "{rounded.pill}"
    height: 36px
  card-sheet:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.primary}"
    rounded: "{rounded.sheet}"
    padding: 16px
---

## Overview

Frthink Desktop is a distraction-free, tactile editorial writing studio built natively on MyGo `v1.0.0-beta.15` (`ui` package, zero webview). Every surface is designed to feel like matte paper resting on a calm studio desk, keeping long-form reading and writing comfortable over multi-hour sessions.

## Colors

Tokens live in `internal/design/themes.go` as the single source of truth across six light/dark desk families (`cloud`, `editorial` default, `botanical`, `tide`, `paper`, `celadon`), with System/Light/Dark appearance cycling decoupled into a 3-in-1 control:

- **Shell (`#E5DAC8`)**: Studio desk surround painted once on the root container behind the title bar and navigation rail.
- **Paper (`#F5EFE4`)**: Borderless `Radius(16)` folio sheet hosting the active page.
- **Sheet (`#FFFDF9`)**: Raised cards (`moduleCard`, `modulePane`, composer well, active rail item).
- **Field (`#EAE1D2`)**: Recessed input wells and code blocks.
- **Accent (`#BC441C`)**: Warm terracotta reserved strictly for primary actions, active focus indicators, and reading carets.

## Typography

- **Type Scale**: Six DIP steps (`12, 13, 14, 16, 20, 28` pt) enforced by `TestFontSizesStayOnTheTypeScale`. Configurable body/reader font size spans `12–20 pt` (`MinBodyFontSize = 12`, `MaxBodyFontSize = 20`).
- **Prose Typography**: One shared `bodyTypography()` source governs the Reader, Manuscript editor/preview, user bubbles, assistant replies, and the appearance preview. It defaults to `15 pt` body size, `1.7` line height, and `8 DIP` paragraph gap; `ReaderFont` and the effective reader display size/line height/gap apply to every prose surface. Only the Reader and the Manuscript editor/preview add the two-character first-line indent. Chapter headings share `ChapterTitleSize` (20 pt) and `ChapterTitleLine` (1.25).
- **Measure & Figures**: Prose columns stay bounded (`bodyMeasure`), while counters, token counts, and timestamps use `FontFeatures("tnum")`.

## Layout

- **Unified Workbench Header**: Writer, Reader, Translation, Shelf, World, Roleplay, and Universe share a `44 DIP` (`ControlHeightRow`) single-line header (`kit.WorkbenchTopBar`) with `Space6` (`24 DIP`) horizontal inset, 16 pt semibold title, 12 pt quiet meta line, trailing actions, and one full-width hairline. Writer's right preview pane owns a matching `44 DIP` header with the chapter title and collapse action; World keeps one hairline under its title+tabs header; Settings (including nested `/materials/*` views such as Style Library) keeps a larger page title with `Space6` top padding. Content stays centered in `contentWidth` (`max 1120 DIP`).
- **Navigation Rail (`internal/app/sidebarview`)**: Wide (`216 DIP`, fixed-width without `ui.Split` hover seams) or narrow (`64 DIP` icon rail), hosting book destinations (`创作`, `阅读`, `世界`, `演绎`, `宇宙`), the unified cancellable/clearable background task center popover (`tasksRev`/`tasksOpen`, mounted once outside `ui.Dynamic`), and chapter TOC on `/read/{id}` and `/manuscript/{id}`.
- **Writer Split Resize (`internal/app/writerview`)**: The right manuscript pane and conversation pane use MyGo `ui.Split`. Dragging the divider resizes the panes live on every pointer sample; the manuscript uses `ui/richtext` virtual paragraphs, so only visible paragraphs reflow and a long loaded book does not rewrap as a whole. Keyboard arrows and double-click reset (`460 DIP`) move the divider immediately.

## Window Chrome & Installer

- **Shared Title Bar (`internal/kit/titlebar.go`)**: Both the app and the Windows setup program set `TitleBarHidden` and `HideWindowButtons` and render `kit.WindowTitleBar` at `40 DIP` on `p.Shell` (20 DIP mark, 13 pt semibold title, optional caption subtitle, and `36×28 DIP` window controls with `4 DIP` gaps, `10×10 DIP` `1.35 DIP`-stroke glyphs, `MaximizeButton()` snapping, outside the Tab order).
- **Setup Window**: Opens at `720×440 DIP` (minimum `640×440`) on `p.Paper` with a single `p.Sheet` card using the shared controls and neutral palette.

## Elevation, Depth & Shapes

Four tonal layers (`Shell` → `Field` → `Paper` → `Sheet`) establish hierarchy without heavy shadows. Raised surfaces use `kit.ApplySurfaceBevel` (`1 pt` `Rule` hairline) and `kit.ElevateCard` (subtle micro-shadow in light mode, flat tonal steps in dark mode); popovers, dropdowns, toasts, and dialogs use `kit.ElevateOverlay`. Inputs lift from `p.Field` to `p.Sheet` on focus through `kit.ApplyFieldSurface`. Only the writer transcript uses `kit.ApplyTopScrollFade` beneath its header inset.

Corner radii follow a strict 4 pt ladder (`RadiusMark = 4`, `RadiusTight = 8`, `RadiusControl = 12`, `RadiusSheet = 16`, `RadiusWindow = 20`, `RadiusPill = 999`), with full-pill capsules for primary and secondary buttons.

## Motion & Micro-interaction

- Hover and press animate color, shadow, and transform without changing layout bounds (`TestHoverAnimatesWithoutResizingTheControl`). Popover triggers (`GhostIconButton`, `composerModelPill`) avoid shrinking their outer hit box on press so repeat clicks close reliably, and `stylePopover` keeps a `6 DIP` clearance margin from its anchor.
- Shared spring tokens (`internal/kit/motion.go`, aliased in `internal/app/tokens.go`): `motionHover` 160 ms, `motionPress` 200 ms, `motionSurface` 220 ms, `motionSwitch` 260 ms, `motionOverlay` 120/70 ms (zero bounce), `motionTabSwap` 200 ms, `motionCollapse` 260/160 ms, `springSheet` 280 ms, `springPage` 350 ms (40 DIP push/pop slide; top-level section switches swap in place), `motionScroll` 260 ms.

## Reactive Hygiene

- **Collection & Row Updates**: Drive dynamic collections (providers, projects, global presets, AI flavor rules) with `ui.Store` + `ui.ForStore` + `ui.Reconcile`.
- **Scoped Regions & Selection**: Gate breakpoint or key-scoped remounts with `ui.DynamicOn`, track tab/row selection with `ui.NewSelector`, and derive or bridge two-way state with writable `ui.NewMemo`.
- **Modals & Overlays**: Use built-in `ui.DialogFor` / `ui.AlertDialog` and persistent `*ui.Signal[bool]` values with `ui.PopoverBase` so opening or closing overlays never rebuilds the surrounding page.
- **Signals Over `Invalidate()`**: Keep text input and slider callbacks strictly signal-driven (never call `Invalidate()` inside `OnChange` or drag callbacks); marshal background goroutines onto the UI thread via `App.Update` / `writeSignal`.

## Voice & Content Strategy

UI copy is concise, direct Simplified Chinese: single-line baseline page headers, one purpose per hint, no bilingual ALL-CAPS eyebrows or filler prose, and actionable tooltips on icon-only controls.

## Components

- **In-Window Menus & Popovers (`ui.PopoverMenus`, `ui.PopoverBase`)**: Context menus, dropdowns, and writer/reader popovers render inside the window using the active theme and `UIFont`. Writer popover triggers carry stable `c.Key(...)` identities and close sibling popovers in one pass.
- **Virtualized Collections**: Shelf, trash grid (`ui.GridView`), Reader and translated Reader (`ui.List`), Prompt Review, Corpus entries, and large model dropdowns virtualize rows so steady frames scale with visible items rather than collection size; Style Library renders via `ui.ForStore` with reactive search filtering.
- **Continuation Anchor (`internal/engine/workspace/continuation_anchor.go`)**: Marked by an 18 DIP `Accent` four-point spark in the right editor inset, level with its row, with no row wash or margin bar; anchors outside the loaded page window stay hidden until loaded.
- **Shared Native Controls (`internal/kit`)**: Buttons, ghost icon buttons, tonal capsules, inputs, text areas, search fields, sliders, `Switch`, `Checkbox`, hairlines, `kbdChip`, `statusPill`, `Spinner`, `Collapsible`, `HoldToConfirm`, `SplitPane`, `SegmentedTabs`/`UnderlineTabs`, surface bevel/elevation helpers, `WindowTitleBar`, `Dialog`, `ModalShell`, and `railSelectionPill`.
- **Tactile Feedback**: Dismissible stack of up to 3 toast pills (`356 DIP` max width) in a stable container; `chatRail` anchors on the right edge independently of the centered transcript/composer column.
- **Core Workbenches (17 Props-driven view subpackages)**: `writerview` (streaming, bubble edit/continue/translate, `ContextMode`, Enhanced Writing 5-stage UI + draft/revision diff, Writing Plan stage editor, Bubble Self-Revision diff dialog & background pill), `readerview` (multi-bookmarks, chapter/paragraph step, continuation anchor jump), `translationview` (400-cp chunking, glossary, management tab with `.txt` export, manual import, and remote managed tasks), `libraryview`, `worldview` (Evidence-First Distillation v2 UI, 4 heavy presets, per-conflict resolver modal, character/relationship/thread & worldbook roleplay trigger editors), `roleplayview` (scene backgrounds & variant portraits, performance stage & 5 components, phone/group chat/moments, map/move, cast/arc/event config), `stylelibview` (8-dim style learning, blank creation, search, editable examples & import conversion), `universeview` (shared worldbooks/sources + shortcuts), `skillsview` (structured presets, AI flavor rules, forbidden words, Skill category & import), `corpusview`, `promptsview` (405 Prompt Review compiler UI), `settingsview` (7-role model dropdowns, PC Core server & remote client pairing, diagnostics event viewer, crash report viewer), `sidebarview` (cancellable/clearable task center popover), `branchesview`, `bookinfoview`, `paletteview`, and `usagechart`.

## Do's and Don'ts

- **Do**: Keep all sizing in DIPs, preserve JSON wire tags and verbatim prompt bytes, reuse shared `internal/kit` controls and MyGo native virtualized widgets (`ui.List`, `ui.GridView`, `ui/richtext` `Document`/`Text`), keep `internal/app/*view` subpackages pure Props-driven, and test new pages with `ui.NewTester`.
- **Don't**: Add bilingual ALL-CAPS eyebrows, decorative card gradients, tinted icon-box badges, dark-mode murky shadows, nested `ui.Scroll` containers inside scrollable pages, or redundant dividers between every form row.
