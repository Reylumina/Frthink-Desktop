# Frthink Desktop 架构审查报告

日期：2026-12-29

范围：`internal/app`、`internal/core`、`internal/app/*view`、`scripts/frthink`

## 结论

主要问题不在 Go、Python 或 MyGo 的写法，而在职责和状态归属没划清：

1. `App` 和 `Session` 都承担了太多职责，还互相调用。
2. `settings` 服务只搬了结构体，写入仍然分散在各处。
3. 视图子包没有页面模型，只靠几十个回调参数驱动。
4. 排版没有统一归属，跨层类型和字符串缩进还在扩散。
5. 保存逻辑分散在每个功能里，没有统一管理。

继续改循环、命名、clamp、`match/case`，只能改表面，代码还会继续变多。

## 证据

### 1. `App` 和 `Session` 互相调用

- `internal/app` 非测试代码 25,785 行、125 个文件；测试代码 16,710 行。
- `*App` 有 658 个方法，`*Session` 有 166 个方法。
- `Session` 有 55 个方法直接接收 `*App`，`App` 有 147 个方法直接接收 `*Session`。
- `App` 嵌入了 21 个状态结构体，另外还有 `settingsService` 和 `settingsSaver`。
- `Session` 嵌入了流式、阅读器、翻译、保存四个状态块。

常见调用：

- `internal/app/session_translation.go:251` `StartTranslation(a *App, ...)`
- `internal/app/session_stream.go:154` `finishStream(a *App, ...)`
- `internal/app/session_reader.go:145` `SyncReader(a *App)`
- `internal/app/body_window.go:48` `FullManuscript(a *App)`
- `internal/app/chat_withdraw.go:13` `rollbackTo(s *Session, ...)`
- `internal/app/chat_selection.go:19` `beginChatSelection(s *Session, ...)`
- `internal/app/chat_rail.go:167` `chatRailActive(s *Session, ...)`

影响：同一段逻辑可以写在 `App`，也可以写在 `Session`，位置没有规律。业务逻辑测试必须拉起整个应用，也很难拆成独立模块。

### 2. `settings` 写入没有统一入口

- `a.settings.*` 在 22 个文件里出现 302 次。
- `a.scheduleSettingsSave()` 在代码里手工调用 72 次。
- `settingsService` 同时保存一份 `settings` 和两个 `ui.Store`：`skillProfiles`、`chatShortcuts`。`snapshot()` 用 store 覆盖切片，`replace()` 又同时写两边，Skills 和 ChatShortcuts 实际有两份状态。
- `SaveSettings`（`internal/app/app_keys.go:128`）还会再执行一次 `a.replace(a.snapshot())`。这说明服务还不是唯一写入口。
- `settings_actions.go` 只是转手调用：先调服务，再手工保存、刷新界面。

影响：新增一个设置项，要同时改结构体、改 store、调保存、通知界面刷新。漏一步，状态就会对不上。

### 3. 视图只靠回调参数驱动

各视图 `Props` 的字段数和回调数：

| 视图 | 字段 | 回调 |
| --- | ---: | ---: |
| `readerview` | 54 | 32 |
| `translationview` | 29 | 10 |
| `corpusview` | 28 | 17 |
| `libraryview` | 24 | 16 |
| `universeview` | 24 | 16 |
| `paletteview` | 7 | 4 |

`App` 每次渲染都重新拼闭包。状态一部分放在 `App` 的子状态里，一部分在视图渲染函数里新建：

- `internal/app/readerview/body.go:15-18` 的 `chapters()` 在渲染函数里创建 `ui.NewSignal("")`。
- `internal/app/readerview/popovers.go:237-239` 在弹层构建时创建字号、行高、段距信号。
- `internal/app/readerview/page.go:149-158` 在 `withDefaults` 中补信号。

影响：到处传闭包，选中状态容易过期，也很难判断哪些界面该刷新。测试时还得挂载整个 `App`。

### 4. 排版没有统一归属

- `readerview.Typography` 定义在视图包。`app/body_typography.go:11` 构造它，`writer_chat_reply.go`、`writer_chat.go`、`manuscript_editor.go`、`settings_appearance.go`、`writer.go`、`reader.go` 都在用。
- `textutil.Indent` 靠给正文前面拼 `\u3000\u3000` 做首行缩进。`readerview/body.go`、`translationview/page.go`、`settings_appearance.go` 都调它。
- `translationview` 不是阅读页，也不是正文预览，却仍然缩进。这违反了“只有阅读页和正文预览保留首行缩进”。
- `translationview.Props` 接收 `ReaderFont`、`ReaderFontSize`、`ReaderLineHeight`，但没有 `ParagraphGap`。它和其它页面用的不是同一组值。
- `bodyTypography()` 又做了一遍默认值和下限判断，和 `models.EffectiveReader*` 重复。

影响：统一排版只是把常量放到一处。各页面还是自己拼样式，以后改行高、段距或缩进，很容易对不上。

### 5. 保存逻辑分散

- `settingsSaver` 自己管防抖、串行写入、写锁和错误上报。
- `Session` 的 `sessionSaveState` 自己管 `saveTimer`、版本号、`writeMu`、`saveSeq`、草稿日志和最后保存时间。
- 翻译有 `translationWriter`、`translationDirty`、版本号和保存合并。
- `coalescedWriter[T]` 虽然复用了，但每个功能仍然自己决定何时入队、何时写出、何时报错。
- 还有 API Key 防抖（`app_keys.go:118`）、阅读器缓存延迟（`app_route.go:119`）、内存回收（`memory_trim.go:80`）等独立计时器。
- `SaveNow` 散落在 `app.go:551`、`body_controls.go:259`、`archive.go:28`、`world_refresh.go:209` 等多处。

影响：保存顺序、失败回滚、退出时写出和错误提示，全靠每个调用点自己保证，很难统一。

### 6. Python 工作流只是按命令分了文件

- `scripts/frthink` 分为 `checks.py`（179 行）、`installer.py`（153 行）、`release.py`（109 行）、`cli.py`（37 行）、`project.py`（33 行）、`process.py`（38 行）。
- `checks.py` 多处用 `match` 匹配布尔值或列表，例如 `match full: case False/True`、`match list(names): case []`、`match list_only: case True`。这只是用了语法，不是业务建模。
- `checks.run` 同时负责选择步骤、执行、超限警告和格式化输出。

影响：如果 `Step`、`Result`、`Run`、`Artifact` 这些模型没有清楚职责，分文件只是把脚本换个地方放。Python 特性不能代替架构设计。

## 主要原因

1. 状态没有明确归属：`App` 和 `Session` 承担太多职责，`settings` 有两份状态。
2. 依赖不是单向的：`Session` 和 `App` 互相调用，视图和 `App` 互相依赖，`readerview.Typography` 被上层引用。
3. 没有页面模型：视图靠回调驱动，临时状态在渲染函数里创建。
4. 排版和保存没有独立模块：样式和保存逻辑按页面、按功能复制。
5. 测试绑定完整 `App`，反过来又让拆分更困难。

## 目标结构

- `App` 只负责装配：窗口、路由、主题、生命周期和服务初始化。它不保存业务状态，也不直接改 `a.settings.*`。
- 各业务模块自己保存状态和约束条件，依赖只能单向：界面 → 业务模块 → `core/store`。业务模块不能反过来调用 `App`。
- 视图接收稳定的页面模型或控制器，页面挂载时创建一次。不再用几十个闭包拼参数，也不在渲染函数里创建长期信号。
- 用一个 `prose` 排版模块统一阅读页、正文预览、聊天气泡、翻译和设置预览的字体、字号、行高、段距和缩进。缩进交给布局或统一规则，不再修改正文文本。
- 用一个保存管理器统一文档版本、防抖、串行写入、退出写出和错误处理，替换各功能自己的计时器和版本号。
- Python 工作流按业务模型拆分：`Step`、`Result`、`Run`、`Artifact` 各自负责自己的行为，流程、执行和输出分开。

## 建议顺序（下次会话）

1. 先记录基线：跑一遍 `task quick` 和 Python 测试。当前工作树有 140 多个文件未提交，Python 包也还没重新验证。
2. 第一步：拆 `Session` 的保存、阅读器索引、翻译、流式四块，去掉 55 个 `*App` 参数和 147 个 `*Session` 参数的互相调用。
3. 第二步：统一排版模块，删掉 `readerview.Typography` 的跨层引用，修正 `translationview` 缩进，把缩进改成布局规则。
4. 第三步：让 `settings` 成为唯一入口，删掉 Skills/ChatShortcuts 的两份状态和 72 处手工保存。
5. 第四步：视图改用页面模型或控制器，先从 `readerview` 开始。
6. 第五步：统一保存管理器。
7. 最后处理 Python 工作流的模型和流程边界。

## 约束和风险

- 禁止运行 `go test -race`。并发只能靠现有测试和代码审查验证。
- 必须保留 Android `v0.8.236` 的 JSON 字段和 prompt 原文兼容。
- `0.5.60` / `0.5.61` 的正文迁移和 `ParagraphFormat` 在下一个版本发布前不能删除。
- 大量测试依赖完整 `App`，拆模块时要保留 `ui.NewTester` 覆盖。
- 模块缓存里有 MyGo `v1.0.0-beta.17`，`go.mod` 用的是 `v1.0.0-beta.15`。升级前先确认 API 变化。

## 不要做的事

- 不要再用批量替换循环、缩短命名、清理 clamp 当成架构改造。
- 不要增加转发壳、兼容层或新的 `App` 方法包装。
- 不要用 `match` 匹配布尔值，只为显得用了语言特性。
