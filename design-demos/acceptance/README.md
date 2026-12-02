# 0.5.42–0.5.43 acceptance captures

All files except `08-*` are real window grabs of `Trama.exe` built with
`tmp/mygo.exe build -platform windows/amd64 -skip-installer` (per-monitor DPI
v2 manifest, 2520x1680 display at 200% scaling). They were taken through the
desktop automation driver's `get_window_state` (PrintWindow) or a native
`CopyFromScreen` crop. `08-*` is the project's own headless `ui.NewTester`
preview render and is labelled as such. Files `10-*` onward are from 0.5.43.

| File | State | What it shows |
|---|---|---|
| `01-writer-warm.png` | Standard window, 暖陶纸感 (default warm desk) | Transcript, composer, anchor rail; the first line fades into the page at the scroll edge. |
| `02-1x1-fade-and-hairline.png` | 1:1 physical-pixel crop | Faded top line, sharp glyphs and a 1 px rail rule at 200% DPI. |
| `03-settings-dark-celadon.png` | 深色 · 月影青瓷, settings | Deep sea indigo desk, soft white text, teal accent, v0.5.42 in the 关于 row, no save error. |
| `04-writer-dark-celadon.png` | 深色 · 月影青瓷, writer | Teal active anchor node, low-glare prose, dark composer, top fade. |
| `05-writer-sage.png` | 浅色 · 柔雾晨绿 (natural desk) | Ivory canvas, evergreen accent, charcoal text. |
| `06-shelf-near-empty.png` | Shelf with one book | Empty-ish library state, compact rail, one cover card. |
| `07-hover-state.png` | Hover over the primary action | Solid accent on 发送; the anchor rail keeps its low-contrast nodes. |
| `08-writer-narrow-headless.png` | Narrow viewport, headless render | 64 DIP icon rail and responsive composer (not a real window grab). |
| `10-shelf-narrow-700x480.png` | Real 700x480 DIP window, shelf | Clean narrow grab: 64 DIP icon rail, one cover card, no framing window. |
| `11-writer-narrow-700x480.png` | Real 700x480 DIP window, writer | Narrow transcript, anchor dots at the right edge, responsive composer. |
| `12-writer-standard-0543-before.png` | Standard window before a rail click | Long 龙族 chapter tail; accent anchor node at the bottom of the rail. |
| `13-writer-standard-0543-after-rail-click.png` | Same window after clicking the top anchor node | The smooth jump landed on the first turn: early messages are shown and the accent node moved to the top of the rail. |
| `14-settings-version-0543.png` | Settings, 0.5.43 | v0.5.43 in the 关于 row and a successful 已保存 status with no error banner. |

The 0.5.41 baseline is `tmp/real-writer.png` and `tmp/real-9780.png`. No iOS
original screenshot exists in `C:\Projects\Frthink`; the comparison uses the
SwiftUI source, `docs/IOS-PARITY.md` and these desktop captures.

All temporary capture scripts, backup copies and scratch PNGs were removed
after this set was written. The app's `settings.json` theme was restored to
`"theme": "system"` and `window-state.json` to its original bounds after the
captures.
