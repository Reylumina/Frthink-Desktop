# Frthink Desktop

Frthink Desktop 是基于 Go 与原生 [MyGo](third_party/mygo) 图形库构建的桌面端写作工作台，**无 WebView、无前端打包器、无 JS 桥接**，原生支持 Windows 10/11（Per-Monitor DPI v2），并可交叉编译至 macOS 与 Linux。

- **`main` 分支（Frthink，当前主力）**：对齐 Android APK（`v0.8.213`）与 iOS 端的多书项目管理、写作台、阅读器、翻译工作台、世界观与角色/世界书/事件管理、语料收集库、本地参考资料挂载，以及 `.frthink` 全量/单书存档互通。
- **`trama` 分支（Trama，归档分支）**：基于长篇叙事图谱引擎（`internal/core/narrative`）的实验分支，包含实体页、主线/支线剧情图、文风量化指纹与 Markdown 模板、BM25 检索等。

## 核心特性

- **原生界面与高性能渲染**：
  - 侧边栏目录与阅读器采用 `ui.List` 虚拟列表，千章长篇仅布局可见行；
  - `ui.Theme` 与 `markdown.Theme` 按状态缓存，避免每帧重复重建；
  - 书籍封面缓存采用 SHA-256 键控并限制 24 条上限，避免 Base64 大图常驻撑爆内存；
  - Windows 端调用原生系统文件选择框（`GetOpenFileNameW` / `GetSaveFileNameW`，支持 COM STA 与异常回退）。
- **本地加密存储**：
  - 正文、聊天记录、设定与配置均采用 `AES-256-GCM` 加密落盘（`payload.json` 与分页正文文件），密钥缺失或文件损坏时严格返回 `ErrCorrupted`，不会覆盖丢数据。
- **跨端 `.frthink` 存档互通**：
  - 支持 `writing-workspace-backup`、`frthink-full-backup`、`chapleap-full-backup` 及任意 `*-full-backup` / `*-backup`（gzip+base64 信封）；
  - 对齐 Android `v0.8.213` 全量结构：`StoredSettings` 24 个必填字段、`CorpusLibrary` / `CorpusOrigin`、`LocalSourceDocuments`，以及悬空 `enabledUniverseEntryIds` 自动过滤。
- **AI 写作与语料工具**：
  - 支持 OpenAI-compatible、Anthropic、Gemini 流式/非流式接口；
  - 14 段稳定提示词前缀排序（KV Prompt Cache 友好）、单条消息「仅发摘要/不发送」与历史 AI 回复剥离；
  - 语料收集库支持粘贴文本与当前书未处理对话气泡增量提取（`processedKeys` / `deletedTextKeys` 去重）及关键词搜索。

## 构建与验证

```sh
gofmt -l internal main.go
go vet ./...
go build -o dist/Frthink.exe .
go test ./... -count=1
```

Windows 安装包打包（需 PowerShell）：

```powershell
pwsh -File scripts/build-installer.ps1
```

跨平台交叉编译验证：

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

## 分支与发布产物

- `main`：**Frthink**（安装包 `FrthinkSetup.exe` / 便携版 `Frthink.exe`）
- `trama`：**Trama**（安装包 `TramaSetup.exe` / 便携版 `Trama.exe`）
