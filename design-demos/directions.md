# Three directions · Trama 创作 / 阅读 / 世界

Project: Frthink Desktop (Trama), Go + MyGo native desktop UI, 1440×900 window.
Scope: the visual direction of the writing, reading and world pages. The sidebar keeps the shape shipped in 0.5.36 and is only adapted.
Shared constraints: existing radius ladder, 暖陶纸感 as the default theme, the 剧情 panel collapsed by default, no scrollbars, and no feature removed.

## Six candidates

| # | Name | Line of thinking | Accent | Structure |
|---|---|---|---|---|
| 1 | 静纸 (quiet paper) | Best-designer: an editorial layout, the author reads the conversation as prose | warm paper #FBF6EE / clay #B4502F | one centered column, 660 pt measure |
| 2 | 制图台 (drafting desk) | Real reference: dense desktop-tool console (Craft / Linear generation) | cool white #F2F3F1 / cobalt #2B4FD6 | left nav, center canvas, collapsed right spine |
| 3 | 页边 (marginalia) | Seconds wheel: annotated-book layout, the request lives in the margin | porcelain #FAF7F2 / vermilion #BE3D1C | text column plus an always-on margin column |
| 4 | Two-lane | Writing and manuscript side by side | — | not built |
| 5 | Card stream | Each reply is a card that can be dragged into the manuscript | — | not built |
| 6 | Chapter axis | The timeline is the chapter list, conversations hang off nodes | — | not built |

## The three full drafts

### 1. 静纸 — design-demos/静纸.html
The writing page sets the conversation as an article: the book title is a 32 pt page head, a user turn is a small right-aligned pill, a model reply is body prose at a 660 pt measure, and the margins are page margins rather than panel padding.
The composer is a sheet that floats off the paper on shadow alone. The reading page uses the same measure and one left edge for chapter title and prose. The world page is a definition list: labels left, content right, hairline rules between rows.

### 2. 制图台 — design-demos/制图台.html
The most conventional desktop-tool structure: shelf navigation left, canvas center, a 44 pt collapsed spine right (this is where 剧情 collapses by default), and a titled action bar on every page.
The writing page gives each turn a speaker and a timestamp, with token count and actions on the reply. Reading puts the chapter list left and a progress spine right. World puts section and entry indexes left and a two-column field grid right.

### 3. 页边 — design-demos/页边.html
Prose owns the main column; a 232 pt margin stays open. On writing the margin shows the setting carried into this turn and the rewrite range; on reading it shows hit sentences and progress; on world it is the section index.
The author's request in the main column is marked with a vertical rule so it does not read as prose. Navigation is typographic: indent and a short dash instead of filled blocks.

## Screenshots

shots/jz-write.png, jz-read.png, jz-world.png
shots/zt-w.png, zt-r.png, zt-o.png
shots/yb-w.png, yb-r.png, yb-o.png

## Pending

The chosen direction goes into direction-approved.md before any Go code changes. No implementation work starts until the user picks one.
