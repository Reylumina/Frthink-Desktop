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
    duration: 240ms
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

Frthink Desktop is a distraction-free, tactile editorial writing studio built natively on MyGo (`ui` package, zero webview). Every surface is designed to feel like matte paper resting on a calm studio desk, keeping long-form reading and writing comfortable over multi-hour sessions.

## Colors

Tokens live in `internal/design/themes.go` as the single source of truth across six light/dark desk families (`cloud`, `editorial` default, `botanical`, `tide`, `paper`, `celadon`), with System/Light/Dark appearance cycling decoupled into a 3-in-1 control:

- **Shell (`#E5DAC8`)**: Studio desk surround painted once on the root container behind the title bar and navigation rail.
- **Paper (`#F5EFE4`)**: Borderless `Radius(16)` folio sheet hosting the active page.
- **Sheet (`#FFFDF9`)**: Raised cards (`moduleCard`, `modulePane`, composer well, active rail item).
- **Field (`#EAE1D2`)**: Recessed input wells and code blocks.
- **Accent (`#BC441C`)**: Warm terracotta reserved strictly for primary actions, active focus indicators, and reading carets.

## Typography

- **Type Scale**: Six DIP steps (`12, 13, 14, 16, 20, 28` pt) enforced by `TestFontSizesStayOnTheTypeScale`. Configurable body/reader font size spans `12 至 20 pt` (`MinBodyFontSize = 12`, `MaxBodyFontSize = 20`).
- **UI vs. Reader Font Separation**: `UIFont` (`界面字体`) governs chrome, headings, menus, and all Writer conversation text (assistant replies, Markdown, collapsed reply previews and user prompt bubbles share `writerBodyFontSize()` and `writerProseLineHeight()`); `ReaderFont` (`阅读字体`) governs only the Reader and Manuscript prose. Chapter headings share `ChapterTitleSize` (20 pt) and `ChapterTitleLine` (1.25) across the manuscript editor, Reader and conversation replies, while each surface keeps its UI or reader font family.
- **Measure & Figures**: Prose columns stay bounded (`bodyMeasure`), while counters, token counts, and timestamps use `FontFeatures("tnum")`.

## Layout

- **Header Consistency**: Writer, Reader, Shelf, World and Universe share the same `44 DIP` (`ControlHeightRow`) workbench header with the `Space6` (`24 DIP`) left edge, 16 pt semibold title, 12 pt quiet meta line and full-width hairline through `workbenchHeading` / `workbenchActions`. Content stays in the centered `contentWidth` (`max 1120 DIP`) band. Settings keeps the larger page title with `Space6` top padding.
- **Compact Toolbars**: Writer (`writerHeader`), Reader (`readerToolbar`), Translation, Shelf, World and Universe use a `44 DIP` (`ControlHeightRow`) single-line bar with the shared `Space6` horizontal inset and trailing capsule actions. They share `workbenchBarRow` / `workbenchTopBar`; Writer integrates its split-pane title and close button into the same header row instead of stacking a second toolbar. World keeps one hairline under its title+tabs header group.
- **Navigation Rail**: Wide (`216 DIP`, fixed-width without `ui.Split` hover seams) or narrow (`64 DIP` icon rail). Chapter TOC renders only on `/read/{id}`.

## Window Chrome & Installer

- **Shared Title Bar (`internal/kit/titlebar.go`)**: The app and the Windows setup program both set `TitleBarHidden` and `HideWindowButtons` and draw `kit.WindowTitleBar` at `WindowTitleBarHeight` (`40 DIP`). The bar sits on `p.Shell`, carries a 20 DIP product mark, a 13 pt semibold title and an optional caption subtitle on the left, and the window controls on the right. Controls are `36×28 DIP` with `4 DIP` gaps and `RadiusTight`; minimize, maximize/restore and close glyphs share a centered `10×10 DIP` optical box with a `1.35 DIP` stroke. Hover uses `p.Hover`, press uses `p.Pressed`, and close hover uses `p.Danger` with `p.OnAccent`. Controls use `MaximizeButton()` for snapping and stay outside the Tab order.
- **Setup Window**: The wizard opens at `720×440 DIP` (minimum `640×440`), with the shared title bar above a `p.Paper` body using `Space5` / `Space8` padding and a single `p.Sheet` decision card. It keeps the same neutral palette as the app, offers install location, Desktop and Start Menu shortcut creation and post-install launch, then reports progress and completion with the shared buttons and `kit.Switch`.

## Elevation & Depth

Four tonal layers (`Shell` -> `Field` -> `Paper` -> `Sheet`) establish hierarchy without heavy drop shadows: `Field` sits recessed below `Paper` and `Sheet` in both light and dark modes. Raised surfaces use `kit.ApplySurfaceBevel` (`1 pt` hairline from the family's `Rule` token) and `kit.ElevateCard`: light mode gets a restrained contact + ambient micro-shadow, while dark mode stays flat and separates by tonal steps and hairlines. Popovers, dropdowns, toasts and dialogs use `kit.ElevateOverlay` with the `design.Elevation` ladder. Inputs sit recessed in `p.Field` and lift to `p.Sheet` with an accent border and a soft focus ring through `kit.ApplyFieldSurface`. Only the writer transcript uses `kit.ApplyTopScrollFade` beneath its top header inset; detail scroll panes holding cards omit top fade masks so borders and shadows never clip.

## Shapes

Strict 4 pt radius ladder (`RadiusMark = 4`, `RadiusTight = 8`, `RadiusControl = 12`, `RadiusSheet = 16`, `RadiusWindow = 20`, `RadiusPill = 999`). Primary and secondary buttons use full-pill capsules (`RadiusPill`).

## Motion & Micro-interaction

- Hover and press animate color, shadow, and transform (`Scale(0.96 至 0.98)`) without changing layout bounds (`TestHoverAnimatesWithoutResizingTheControl`).
- Shared spring tokens (`motionHover` 160 ms, `motionPress` 200 ms, `motionSurface` 220 ms, `motionSwitch` 260 ms, `motionOverlay` 240/120 ms, `motionTabSwap` 200 ms, `motionCollapse` 260/160 ms, `springSheet` 280 ms, `springPage` 350 ms, `motionScroll` 260 ms; bounce ≤ 0.08, zero on page/scroll/collapse) drive buttons, the rail anchor capsule (`4×16` active pill), thinking disclosures and popovers. Page navigation uses `springPage`: a pushed page slides in from the right and a popped page from the left over 40 DIP. A top-level section switch, as a tab bar change, replaces the page at once; sidebar and settings selection highlights change with the section rather than gliding across it. Dialogs fade in through `kit.Dialog` over `springSheet`; the shelf and trash body, and the sidebar's shelf and chapters list, swap with `motionTabSwap`.

## Voice & Content Strategy

UI copy is written in concise, direct Simplified Chinese: single-line baseline page headers (`title and quiet inline subtitle`), one clear purpose per hint, no bilingual ALL-CAPS eyebrows or filler prose, and actionable tooltips on icon-only controls.

## Components

- **In-Window Menus (`ui.PopoverMenus`)**: All right-click context menus, dropdowns, and submenus render inside the window using the active theme and `UIFont`. Overflow triggers, including assistant reply and user message menus, share `moreMenuButton`.
- **Continuation Anchor (`continuation_anchor.go`)**: In the manuscript editor a saved continuation anchor is marked by an 18 DIP `Accent` four-point spark in the right page inset, level with its row, so it stays prominent without covering prose glyphs. It paints no row wash, margin bar, or trailing rule, so color stays on the anchor itself. Anchors on pages outside the loaded window draw nothing until that page is loaded.
- **Shared Native Controls (`internal/kit`)**: Buttons and ghost icon buttons, tonal capsules, inputs, text areas, search fields, sliders, `Switch` (`38×22` track in a `28 DIP` target), `Checkbox`, hairline dividers, `kbdChip` keycaps, `statusPill`, `CardMaterial`, `ApplySurfaceBevel`, `ElevateCard`, `ElevateOverlay`, `ApplyFieldSurface`, `ApplyTopScrollFade`, `WindowTitleBar`, `Dialog` and `ModalShell` live in `internal/kit` so `internal/app`, `internal/filedialog` and the setup program share one look, entrance and focus behavior. Side rails share `railSelectionPill`.
- **Tactile Feedback**: Notifications render as a dismissible stack of up to 3 toast pills (`p.Inverse` / `p.OnInverse` in light mode; `p.Sheet` with `kit.ApplySurfaceBevel` and `p.Ink` in dark mode, `356 DIP` max width); the stack keeps a stable container so the first toast enters and the last exits, and an identical message refreshes in place without replaying its entrance. Keyboard shortcuts render as hairline `kbdChip` keycaps; focused text inputs lift from recessed `p.Field` to `p.Sheet` with an accent ring. The writer transcript centers independently of the right-edge `chatRail` overlay so prose and composer stay on one centerline.
- **World (`world.go`, `world_sections.go`, `world_characters.go`, `world_events_entries.go`)**: Five underline tabs (`概览`, `世界书`, `人物卡`, `事件卡`, `模板与规则`) and unified `重型蒸馏` with SHA-256 checkpoint resume.
- **Settings (`settings*.go`)**: Six categories; the rail swaps the body in place through `settingsTabState`, so the rail stays mounted, focus is kept and no route transition runs. `连接与模型` locks the initial five built-in providers (`isLockedProvider`) against deletion while allowing user-added providers to be removed, separated from `全局配置` (`任务模型`, `长上下文预算`, `PC Core 联动`).

## Do's and Don'ts

- **Do**: Keep all sizing in DIPs, preserve JSON wire tags and verbatim prompt bytes, reuse shared controls (`moreMenuButton`, `settingSwitch`, `kit.Switch`, `kit.Checkbox`, `workbenchTopBar`, `statusPillIn`, `kbdChip`), and test new pages with `ui.NewTester`.
- **Don't**: Add bilingual ALL-CAPS eyebrows (`ATELIER · ...`), decorative card gradients, tinted icon-box badges, dark-mode murky card drop shadows, nested `ui.Scroll` containers inside scrollable pages, or redundant dividers between every form row.
