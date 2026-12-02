# Polish log · three directions

Rendering: headless Edge, `node design-demos/shoot.mjs`, 1440×900, one profile per shot
(a shared profile let Edge reuse a live singleton and silently keep the previous frame).

## Round 1 — 静纸

1. No sidebar: the draft did not read as the same product as the shipped app. Added the 230 pt rail in the same quiet paper language.
2. One exchange left 500 px of dead paper under the composer. Added a second exchange so the page is judged at working density.
3. Reading page carried no search, bookmark or exit. Added the quiet action row above the chapter title.
4. The first-letter drop cap collided with the chapter title and is a template flourish in Chinese text. Removed.
5. World page had no 从正文提取设定 / 世界核查 / 保存. Added them as a quiet row under the section chips.

## Round 2 — 制图台

1. Composer sat mid-page with a 700 px void below it. `margin-top: auto` pins it to the bottom edge.
2. One exchange only. Added a second exchange.

## Round 3 — 页边

1. No sidebar. Added the typographic rail (no filled blocks, indent and a dash mark the current page).
2. The margin note repeated the user's request verbatim, which duplicated the line above it. Removed that note; the margin now carries 本轮带入 and 改写 only.
3. The user's request in the main column was indistinguishable from model prose. Gave it a vertical rule and a smaller size.
4. Reading and world pages had no actions. Added the toolbar row and the 提取 / 核查 / 保存 row.

## Round 4 — all three, type scale and contrast

The user's verdict on rounds 1 to 3 was "why is the type so small, why does every screen look dirty", and the measurements agreed: labels sat at 11 to 12 px, body text at 13 to 15 px, and the tertiary color (#94836F, #8A929C, #95999C) on warm paper or cool white measured around 2.6:1, well under the 4.5:1 floor.

1. Body text raised to 16.5 px (17 px on the reading pages), secondary to 14 px, and no label anywhere below 13 px. Window chrome, rail items and meta rows all moved up two steps.
2. Tertiary ink darkened to #7C6B57 on paper and #6F777D on white, so small text clears 4.5:1. Muted text moved to #54473A and #414A55.
3. Row and section rules cut to the places that separate data rows. In the drafting-desk draft the sidebar and canvas now share one surface and one divider instead of a gray band beside a white one.
4. Small decorative rows (token counts, timestamps) lost their own lines and sit inline at 13 px with more gap above them.

## Open

All three still show an empty lower band because the sample content is short. Judge the layout, not the fill.
