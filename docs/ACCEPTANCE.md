# Acceptance still owed to the owner

Everything in the tree is checked headlessly: 460 tests, 14 packages, and a render of
every page. Three items cannot be checked from a locked session or without the owner's hand.
This file is the procedure for each, with what good looks like, so each is one pass rather
than a hunt.

## Walking the pages on a real display

Build the release the way `scripts\build-installer.ps1` does, or directly:

```
go build -trimpath -ldflags "-s -w" -o dist\Trama.exe .
```

Regenerate the renders to compare against after any layout change:

```
$env:FRTHINK_PREVIEW=1; go test ./internal/app -run TestDesignPreview; Remove-Item Env:\FRTHINK_PREVIEW
```

The renders in `internal/app/tmp/preview-*.png` are 1x. At 150% and 200% compare structure
rather than pixels: the same rows in the same order, spacing in the same ratios, nothing
clipped, no text rendered twice as large as its box.

Walk these in order, because that is the order a new author meets them: 书架, 新建书项目,
创作, 阅读, 目录 (chapters), 世界, 宇宙, 设置 (连接与模型, 提示词与资料, 存档与备份,
存储与用量, 外观与交互, 关于), 长期规则摘要, 技能, 翻译, 提示词回看, 行文观感, 世界核查,
剧情走向.

Look for these specific things, which are the parts that a headless render cannot show:

| What | Good |
| --- | --- |
| Shelf cards under the pointer | lift 2 DIP, border changes, no neighbour moves |
| Tab through a page | a focus ring appears on every interactive element, in that page's own colors |
| Long book title, long chapter title | one line stays inside its row; the row does not grow |
| Window 900×600, then 1600×1000 | nothing overlaps, the sidebar keeps its width, the manuscript keeps its measure |
| Scale 100% → 150% → 200% | controls keep their DIP size, text stays crisp, nothing is clipped |
| Dragging between two monitors at different scales | the window re-lays out to the new scale without restarting |
| Dark mode (设置 → 外观 → 深色) | every page follows at once; the picker and setup program follow too |
| 右键 on a shelf card, on a chapter, in the manuscript | a rounded shadowed menu, arrow keys and Enter work, Escape closes |
| 设置 → 提示词与资料, then 长期规则摘要 | the summary card shows one switch until `自动总结` is on, the threshold row appears under it, and the rules page swaps prose for the editor in place |
| 创作, a long reply | both roles sit in bubbles capped at 720 pt, the reply is justified at the manuscript's body size, thinking is closed until its disclosure is opened, and each turn ends with a token estimate |
| 创作, 模型与思考 | only providers with a key appear, grouped vertically; the thinking segments, temperature and output sliders line up on one 40 pt label column |
| 翻译 | the source block is fixed above the actions, segments read one under the other in a 760 pt column, and there is no split or selected-row fill |

## Rehearsing the installer

```
powershell -ExecutionPolicy Bypass -File scripts\build-installer.ps1
Get-FileHash dist\FrthinkSetup.exe -Algorithm SHA256
```

`dist\FrthinkSetup.exe` is 30,321,664 bytes with SHA-256
`59fae26a2782dde4ab78b6ce638e481d1ec61d48f6707dafe809bcbc7eaee015` at 0.3.0. A build that
differs means the payload changed, which is expected only when the app changed.

Then run it and check each step in this order:

1. Welcome page names 0.3.0 and the default folder `%LOCALAPPDATA%\Programs\Frthink`; 浏览…
   opens the self-drawn picker, not the Windows dialog.
2. Installing shows a progress bar that moves, and a status line that names the file being
   written rather than standing still.
3. The finish page offers to open the app, and opening it shows 0.3.0 in the title bar.
4. 设置 → 应用 → 已安装的应用 lists Trama, version 0.3.0, publisher Frthink, with
   an icon that is not blank.
5. Uninstall removes the program folder and the Start menu shortcut, and leaves
   `%AppData%\Frthink` untouched, because the library is the author's work.
6. Repeat 1 to 3 at 150% scaling in dark mode; the setup window must inherit both without a
   restart.

## Tagging the release

The project needs its own history first. `C:\Projects` is a different repository whose tag
would name that tree, so `scripts\release-tag.ps1` refuses to tag from there.

```
cd C:\Projects\Frthink-Desktop
git init
git add -A
git commit -m "Trama 0.3.0"
.\scripts\release-tag.ps1            # checks the four version copies, prints the tag
.\scripts\release-tag.ps1 -Apply     # creates the annotated tag
git push origin v0.3.0
```

The script fails when `internal/version/version.go`, either `mygo.json` or `CHANGELOG.md`
disagree on the version, when `dist\RELEASE-<version>.md` is missing, when the tree has
uncommitted changes, or when the tag already exists. A push stays the owner's decision.
