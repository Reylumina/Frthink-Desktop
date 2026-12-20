# Frthink Desktop UI 重绘计划（UI Redesign Plan）

> 状态说明：本文件是 2026 年 12 月 6 日的历史重绘计划，不是当前实现说明。文中的行号、字号、圆角、动效数值、文件清单和控件名称都是当时的历史基线，不代表当前实现；当前实现以 `README.md`、`docs/STATUS.md`、`docs/DESIGN.md`、`docs/ARCHITECTURE.md` 和代码为准。

> 基于 2026 年 12 月 6 日代码全量扫描和 [UI_DESIGN_REFERENCES.md](UI_DESIGN_REFERENCES.md) 工程基线，面向 MyGo (`v0.11.2`) 原生 `ui` 体系制定。**原则：不引入 WebView，不改动兼容线（JSON Wire Tag / Prompt 原文 / `.frthink` / AES-256-GCM 加密），全部交互和业务状态100% 保留。**

---

## 一、现状扫描诊断：必须解决的 5 类结构性问题

| 问题类别 | 现状实证（文件和位置） | 重绘目标 |
| :--- | :--- | :--- |
| **1. Token 和字阶漂移** | `internal/design/tokens.go` 第 64 至 66 行定义 `TypeSubtitleSize=21`、`TypeHeadingSize=17`，与 `docs/DESIGN.md:100` 及 `type_scale_test.go:17`（`12, 13, 14, 16, 20, 28`）不一致；多处硬编码 `Radius(2/3/10/12/16/18/20)`（如 `writer_chat.go:118,250`、`sidebar_nav.go:100,109`、`settings.go:525`）；`branches.go:33` 使用 `theme.Background` 而非 `p.Paper`。 | 严格收口到 6 档字阶（`12, 13, 14, 16, 20, 28`）和 6 档圆角梯（`4, 8, 12, 16, 20, 999`），消除裸字面量。 |
| **2. 控件封装碎片化和裸调** | `ui.TextInput`/`ui.TextArea` 在 10 余处裸调（`world_characters.go`、`universe.go`、`skills.go`、`rewrite.go` 等）；`ui.SearchField` 在 7 处各自内联样式；`confirm.go:28,41`、`app_chrome.go:118` 裸调 `ui.Button`（其中 `banner` 关闭按钮缺 `CursorPointer`）；`internal/filedialog` 无法引用 `internal/app` 而重复造按钮轮子。 | 建立跨包可复用的基础组件层，所有输入、搜索、按钮、弹窗、分割线、按键胶囊（`kbdChip`）100% 走统一封装。 |
| **3. Toast 和错误横幅简陋** | `App.toast`（`app.go:43,284`）为单字符串标量，连续操作会互相覆盖；`banner`（`app_chrome.go:111`）直接读取 `theme.Danger`/`theme.AccentText` 而非 `deskPalette`。 | 升级为基于 `ui.ToastViewportBase` 和 `ui.ToastBase` 的可中断多条堆叠通知（最多 3 条，Sonner 几何标准），横幅统一接入 `deskPalette`。 |
| **4. 壳层/窗口配置遗留** | `main.go:145` 硬编码 `BackgroundColor: "light-dark(#FCFBF8, #121110)"`；`App.sidebarWidth` 仍在 `world.go:225` 被读取（当时宽侧栏已固定为 `240`）；`settings.go:277` 宣传的 `Ctrl+Shift+B` 在 `App.View` 未绑定。 | `main.go` 背景对齐默认主题；清理废弃 `sidebarWidth` 读取；对齐快捷键表与实际绑定。 |
| **5. 测试覆盖缺口** | `internal/filedialog` 仅有纯逻辑单测，缺少 `ui.NewTester` 渲染和交互测试。 | 为新基础组件、堆叠 Toast、`fileDialogView` 补齐 `ui.NewTester` 无头验证。 |

---

## 二、MyGo 原生组件策略：直接调用 vs Base 重绘 vs 自绘

在 MyGo 即时模式（Immediate Mode）中，不直接写 CSS 伪类，而是通过 `Hovered()` / `Pressed()` / `Focused()` 状态查询和 `Element` 修饰符组合。重绘采用**三层策略**：

| 策略层级 | 适用场景 | 对应 MyGo API | 设计规范 |
| :--- | :--- | :--- | :--- |
| **L1：直接调用原生容器/高阶控件** | 布局、虚拟滚动、分栏、路由、富文本和 Markdown | `ui.Row`, `ui.Column`, `ui.Grid`, `ui.Box`, `ui.Scroll`, `ui.Split`, `ui.List`, `ui.Router`, `ui.Modal`, `ui.PopoverBase`, `ui.PopoverMenus`, `ui/editor.View`, `ui/markdown.View`/`Stream` | 仅做外层容器约束（`MaxWidth`, `Padding`, `Gap`），不重复造虚拟列表或文本编辑器。 |
| **L2：基于 `*Base` 原语重新封装** | 需要统一 Studio Desk 视觉和无障碍行为的交互控件 | `ui.ButtonBase`, `ui.TextInputBase`, `ui.TextAreaBase`, `ui.SearchField`, `ui.SelectBase[T]`, `ui.SliderBase`, `ui.ToastViewportBase`, `ui.ToastBase`, `ui.DialogBase` | 继承 MyGo 原生焦点环、键盘导航、输入法（IME）、ARIA 角色和选区能力；外观完全由 `deskPalette` 和 `motion*` 弹簧驱动。 |
| **L3：基于 `Painter`/`Path`/`Spring` 自绘** | 品牌级微交互和特殊可视化 | `Element.Draw`, `*ui.Painter` (`Fill`, `Stroke`, `Line`, `Clip`, `Transform`), `ui.Spring` / `ui.Animate` | 用于 38×22 阻尼开关、下划线 Tab 指示条、`ChatRail` 锚点胶囊、`ReaderFooter` 48 刻度进度尺、用量柱状图。 |

> 注：MyGo 虽提供 `ui/command.Palette` 和 `ui/chart.Plot`，但现有 `palette.go` 已绑定多书切换/分支/外观命令，`tokenUsageCard` 柱状图轻量且已接入 `deskPalette` 语义色，**保留现有实现并统一其视觉 Token 成本最低、回归风险最小**（后续如需复杂图表再按需引入 `ui/chart`）。

---

## 三、基础组件封装方案

建议将通用基础组件从 `internal/app` 下沉至 **`internal/ui`（或 `internal/kit`）**（仅依赖 `internal/design` 和 `mygo/ui`），使 `internal/app` 和 `internal/filedialog` 共享同一套控件，彻底消灭 `filedialog/chrome.go` 的重复实现。

### 3.1 Token 层修正（`internal/design`）
1. **字阶对齐**：`TypeTitleSize=28`、`TypeSubtitleSize=20`（原 21）、`TypeHeadingSize=16`（原 17）、`TypeBodySize=16`、`TypeUISize=14`、`TypeSmallSize=13`、`TypeCaptionSize=12`。
2. **全量圆角映射**：移除 `Radius(2/3/10/18)`，仅允许使用 `RadiusMark(4)`、`RadiusTight(8)`、`RadiusControl(12)`、`RadiusSheet(16)`、`RadiusWindow(20)`、`RadiusPill(999)`。
3. **色彩约束**：保留 6 套桌面主题家族（`editorial` 默认），严格执行 `Shell -> Rail -> Paper -> Sheet -> Field` 五层明度阶梯；暗色模式卡片零弥散阴影，仅保留 `1 pt` `p.Rule` 和顶部 `p.Rim` 高光。

### 3.2 统一基础组件清单

| 组件名 | 底层 MyGo 原语 | 核心视觉和交互规范 | 替换目标 |
| :--- | :--- | :--- | :--- |
| **`Button` 家族** (`Primary`, `Secondary`, `Quiet`, `Ghost`, `Danger`, `Icon`, `MoreMenu`) | `ui.ButtonBase` | 统一 `CursorPointer`、`motionPress` 和 `Scale(0.97)`；胶囊按钮用 `RadiusPill`（高度 `36/32/28`）；图标按钮 `28×28` (`RadiusTight`) 或 `32×32` (`RadiusControl`)；`Primary` 在失焦窗口仍保持 `p.Accent` 实底。 | 替换 `confirm.go`、`app_chrome.go`、`chat_selection.go`、`filedialog/chrome.go` 的裸 `ui.Button`。 |
| **`TextInput` / `TextArea`** | `ui.TextInputBase` / `ui.TextAreaBase` | 默认态沉入 `p.Field` 和 `1 pt p.Rule` 描边（`RadiusControl` / `40 DIP` 高）；聚焦态抬升为 `p.Sheet` 和 `2 pt p.Accent` 焦点环；内置 `PlaceholderColor(p.InkTertiary)`。 | 统一替换 `settings_controls.go`、`world_sections.go` 及 10 余处裸调用。 |
| **`SearchField`** | `ui.SearchField` | 统一 `34 至 36 DIP` 高、`RadiusControl`、`p.Field` 沉底聚焦抬升、左侧搜索图标和右侧一键清除图标规范。 | 统一替换 7 处散落的内联 `ui.SearchField`。 |
| **`SelectField[T]`** | `ui.SelectBase[T]` | 保留现有触发器和 `RadiusSheet`、`Elevation(2)` 弹出菜单；增加键盘上下键高亮和 `p.Accent` 当前项标记。 | 保留并下沉 `select_field.go`。 |
| **`Switch` & `Checkbox`** | `ui.ButtonBase` (`RoleSwitch`) / `ui.Checkbox` | 自绘 `38×22` 轨道滑块（`motionSwitch` 260ms 弹性位移动画），`LibraryRow` 分离标签点击和开关焦点树。 | 保留 `settings_controls.go` 方案并下沉。 |
| **`Slider` (`NotchSlider` / `PanelSlider`)** | `ui.SliderBase` | 自绘轨道和刻度凹槽，数值标签强制 `FontFeatures("tnum")`。 | 下沉 `settings_controls.go` / `chat_model.go` 实现。 |
| **`UnderlineTab` & `SegmentedPill`** | `ui.ButtonBase` (`RoleTab`) | `UnderlineTab` 底部 `2 pt p.Accent` 指示条；`SegmentedPill` 当时用于思考强度和 3 合 1 外观切换，思考强度在 v0.5.54 起改为滑动条。 | 统一 `world.go`、`reader.go`、`composer.go`。 |
| **`SurfaceCard` & `ModalShell`** | `ui.Column`, `ui.DialogBase` | `SurfaceCard`：`p.Sheet`、`RadiusSheet`、`1 pt p.Rule` 和顶部 `p.Rim`（禁用卡片套卡片）。`ModalShell`：统一 `p.Paper`/`p.Sheet` 背景、`24 DIP` 内边距、标题栏、右上关闭按钮、`springSheet` 入场和 `Esc` 关闭；实现为 `kit.Dialog` 和 `kit.ModalShell`，入场挂在遮罩层顶部元素上。 | 统一 `confirmView`、`bookInfoDialog`、`worldGroupDialog`、`charLibraryDialog`、`fileDialogView`。 |
| **`ToastStack`** | `ui.ToastViewportBase` 和 `ui.ToastBase` | 替换单字符串 `App.toast`：维护队列（最多同时显示 **3 条**，间距 **14 DIP**，宽 **356 DIP**，距右下角 **24 DIP**），`p.Inverse`/`p.OnInverse` 高对比胶囊，支持可中断 `transition` 和手动关闭/撤销动作按钮。 | 替换 `app.go:284` 和 `app_chrome.go:84`。 |
| **`KbdChip` & `HairlineRule` & `StatusPill`** | `ui.Box` / `ui.Row` | `KbdChip`：`RadiusMark(4)`、`p.Field`、`p.Rim` 和 `tnum`；`HairlineRule`：统一 `1 pt p.Rule` 分割线。 | 替换 `palette.go` 内联 keycap 及 6 处内联 1px 分割线。 |

---

## 四、各页面布局调整和必保交互清单

### 1. 全局壳层（`app.go`, `app_chrome.go`, `app_route.go`, `sidebar.go`, `palette.go`）
- **布局调整**：
  - `main.go` 窗口初始背景改为动态读取默认主题 `p.Shell`，消除启动瞬间白/黑闪。
  - 统一 `windowBar`（44 DIP）和 `sidebar`（宽屏固定 `216 DIP`，900 宽以下退化为 `64 DIP` 图标栏），保留 `RadiusSheet(16)` `p.Paper` folio sheet 包裹 `mainContent`；清理废弃的 `App.sidebarWidth` 读取。
  - `banner` 接入 `deskPalette` 状态色（`Danger` / `Warning`）和统一 `IconButton` 关闭按钮；`palette`（`⌘K`）复用统一 `SearchField` 和 `KbdChip`。
- **必保交互**：
  - `Cmd/Ctrl` 加 `B`（侧栏）、`Cmd/Ctrl` 加 `Shift` 加 `F`（专注）、`Cmd/Ctrl` 加 `K`（命令面板）、`Cmd/Ctrl` 加 `S`（保存）、`Cmd/Ctrl` 加逗号（设置）、`Cmd/Ctrl` 加 `1`（创作）、`Cmd/Ctrl` 加 `2`（阅读）；全应用 `ui.PopoverMenus` 右键/溢出菜单；离开 `/read/` 自动 `releaseReaderCache()`；侧栏和设置栏的选中态随区块直接切换。

### 2. Shelf / Library（`library.go`, `branches.go`, `book_info.go`）
- **布局调整**：
  - 保持 `contentWidth`（最大 `1120 DIP`）和 `Space6`（`24 DIP`）顶距，确保切换 Tab 标题坐标零抖动。
  - `shelfHeroCard` 收敛为清晰双栏（左封面，右书名/简介/元信息，主次胶囊按钮），去除多余装饰性微间距；`shelfGrid` 卡片统一 `RadiusControl(12)` 封面和底部单行元信息，悬浮操作胶囊不改变卡片尺寸。
  - `branchesPage`（`760 DIP`）修复 `theme.Background` 残留为 `p.Paper`；`bookInfoDialog` 迁移至 `ModalShell`。
- **必保交互**：
  - 项目超过 2 个或有查询词显示搜索过滤；卡片右键/更多菜单（含键盘上下键/`Esc`/`End`/`Enter`）：`继续写`、`阅读`、`分支`、`编辑信息`、二级导出（`.frthink` / `.md`）、`重置本书…`（保留正文二次确认）、`移到回收站`；回收站 `恢复` / `彻底删除`（二次确认）；`CreateBranch` 先 `SaveNow` 再克隆世界书/对话/翻译。

### 3. Writer（`writer*.go`, `composer.go`, `chat_*.go`, `rewrite.go`, `prompt_review.go`）
- **布局调整**：
  - 顶部 `48 DIP` `writerHeader` 保持单行紧凑基线（左书名和 `tnum` 字数/保存态，右 `正文`/`范围`/`改写`/`资料`/`更多` 簇）；宽屏（1080 及以上）保留 `ui.Split` 左对话轨和右只读 `manuscriptPreview`，专注模式全屏 `manuscript`。
  - `chatComposer` 统一使用 `RadiusWindow(20)` 抬升容器和统一 `TextArea` 样式，底部栏左侧 `composerModelPill` 和 `composerStatus`（`tnum` 速率/命中率），右侧 `writerSendButton`；所有内联分割线（`writer.go:140`, `writer_materials.go:45,55`）替换为 `HairlineRule`。
  - `promptReviewPage`（`/prompts/{id}`）左 `280 DIP` 列表和右详情卡片保持不变，消息卡片改用 `SurfaceCard`。
- **必保交互**：
  - `Ctrl` 加 `Enter` 发送；模型选择 Popover 搜索/分组、思考强度控件（v0.5.54 起为七档滑动条）、温度/输出滑块；用户气泡使用 `8/12` 内边距与小一档字号，助手回复无左竖线、默认折叠、点击/流式展开，`reasoningTrigger`/`reasoningPanel` 独立折叠并位于正文下方；底部悬停操作（`插入到光标处`、`重新生成`、`复制`、`回复操作` 菜单含 `追加到末尾`、`回退到此`、`清理历史版本`、`多选消息`、`删除`）及 `variantPicker` 版本切换；`chatRail`（两轮及以上显示，300ms 悬停预览、两阶段平滑跳转、拖拽 scrub）；`withdrawMessage` / `rollbackTo` 放回输入框并显示 `撤销` 条；`beginRewrite` 选区改写（`更简洁`/`更有画面感`/`只修病句`）校对原文后替换；`requestAgentApproval("body", ...)` 审批和 `LastBodyAppendUndo`/`Redo`。

### 4. Reader / Manuscript / Translation（`reader.go`, `manuscript_page.go`, `translation.go`）
- **布局调整**：
  - `readerToolbar`（`48 DIP`）左 `原文`/`译文` `UnderlineTab` 和书名，右窄屏目录/搜索/显示设置/更多/`翻译`/`返回创作`；正文区严格居中限宽 `bodyMeasure`，底部 `readerFooter` 保留 48 刻度进度尺、`tnum` 百分比和翻章按钮。
  - `manuscriptPage` 保持白纸聚焦态和 `22 pt` 章节标题；`translationPage` 宽屏左 `380 DIP`（原文和控制卡）和右虚拟段落卡片流，统一使用 `SurfaceCard` 和 `StatusPill`。
- **必保交互**：
  - 阅读显示 Popover 独立调节 `ReaderFont`、`ReaderDisplayFontSize`/`LineHeight`/`ParagraphGap` 和 `护眼深色纸张`；全文搜索（上限 200 匹配、高亮跳转）；书签记录/跳转/清除；导出正文；`SyncReader` 前缀页和实时尾页拼接、UTF-16 偏移保持；翻译页多编码导入 (`DecodeTextFile`)、变更 `stale` 提示、并发分段翻译和哈希缓存。

### 5. World（`world*.go`, `long_term_rules.go`, `pccore_distill.go`）
- **布局调整**：
  - 统一 5 个 `UnderlineTab`（`概览`, `世界书`, `人物卡`, `事件卡`, `模板与规则`）和 `contentWidth`；将 `worldAreaField` 和裸 `TextInput`/`SearchField` 全部切换至统一输入封装，确保所有表单行间距（`Space3`/`Space4`）一致且无冗余分割线。
  - 人物卡/事件卡/世界书宽屏左索引（`270 DIP`）和右详情滚动表单，杜绝“卡片内再嵌大卡片”。
- **必保交互**：
  - 刷新期间内容区 `Disabled(true)`，顶栏 `停止`；增量刷新（分块、重叠和取消）；`重型蒸馏`（SHA-256 `OnlineDistillationCheckpoint` 续传、冲突二次确认和 `requestAgentApproval("world", ...)`）；`长期规则` 归纳；`本地参考资料`（`.txt`/`.md` 编码识别，整篇或字符起止截取）；`人物卡库` 跨书存取和分组弹窗。

### 6. Universe（`universe.go`）
- **布局调整**：
  - 保持宽屏左 `286 DIP` 分组索引和右编辑器双栏结构，替换内部裸 `TextInput`/`TextArea` 及内联分割线（`universe.go:189`）为统一组件。
- **必保交互**：
  - 开关上下文自适应（有打开书切换 `本书启用`，无书切换 `全局启用`）；保存剔除空标题；删除二次确认并清理全局和本书引用。

### 7. Settings（`settings*.go`, `skills.go`, `agents.go`, `pccore_runtime.go`）
- **布局调整**：
  - 保持宽屏左 `224 DIP` `settingsRail`、右内容区和底部 `settingsFooter`；窄屏切换为顶部 `UnderlineTab`。
  - 6 大主分类（`连接与模型`, `提示词与资料`, `存档与备份`, `存储与用量`, `外观与交互`, `关于`）及 5 个资料子路由结构不变；补全 `shortcutsCard` 中与实际一致的快捷键说明；`tokenUsageCard`（`settings_usage.go:234`）等微圆角替换为 `RadiusMark(4)`。
- **必保交互**：
  - 初始 5 个内置服务商锁定 (`isLockedProvider`)；`swapProtocolBaseURL` 协议/端点智能联动；`StreamByDefault` 同步全部 provider；API Key 防抖写 keyring；PC Core 非 loopback 32 位及以上令牌校验和 Tailscale 接口校验；语料提取和标签编辑；外观 3 合 1 切换、6 套主题色卡和独立 `UIFont`/`ReaderFont`。

### 8. FileDialog（`internal/filedialog/dialog.go`, `chrome.go`）
- **布局调整**：
  - 复用下沉后的统一 `Button`、`TextInput`、`ModalShell` 和 `deskPalette`，消除 `filedialog/chrome.go` 中的私有重复控件；保持自适应三栏布局（常用目录 `140 DIP`、文件列表，640 宽以下自动隐藏的 `240 DIP` 预览栏）。
- **必保交互**：
  - Windows 优先异步调用原生 `GetOpenFileNameW`/`GetSaveFileNameW`，仅失败或非 Windows 时回退窗口内 `fileDialogView`；保存自动补全扩展名和覆盖二次确认；双击文件确认；新建文件夹和重命名校验；记忆 `lastFileDir`。

---

## 五、分阶段实施和验证门禁

1. **Phase 1：Token 纠偏和基础组件下沉**
   - 修正 `internal/design/tokens.go` 字阶（`20`/`16`），下沉统一基础组件（`Button` 家族、`TextInput`/`TextArea`/`SearchField`、`ModalShell`、`ToastStack`、`KbdChip`、`HairlineRule`）。
   - 验证：`go test ./internal/design/... ./internal/app -run "TestFontSizes|TestTypeScale"`，以及新增 `ToastStack` 多条堆叠/自动消失 `ui.NewTester` 测试。
2. **Phase 2：全局壳层和核心创作区（Chrome、Shelf、Writer、Reader）**
   - 清理 `main.go` 启动背景、`app_chrome.go` 横幅和 `ToastStack` 接入、Writer/Reader/Shelf 内裸控件和硬编码圆角替换。
   - 验证：`go test ./internal/app/...` 全量通过，重点核验 `TestHoverAnimatesWithoutResizingTheControl`、`TestActiveNavRowKeepsLabelVisibleAbovePill`、`chat_rail_test.go`、`writer_test.go`。
3. **Phase 3：设定和管理区（World、Universe、Settings、FileDialog）**
   - 替换 World / Universe / Settings 裸输入和分割线；迁移 `internal/filedialog` 复用统一组件；补齐 `fileDialogView` 的 `ui.NewTester` 测试。
   - 最终全量门禁：
     ```sh
     gofmt -l internal main.go
     go vet ./...
     go build ./...
     go test ./... -count=1
     GOOS=linux GOARCH=amd64 go build ./...
     GOOS=darwin GOARCH=arm64 go build ./...
     ```
