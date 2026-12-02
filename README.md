# Frthink Desktop

[![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)](https://github.com/Reylumina/Frthink-Desktop)
[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是源自 Android 应用 Frthink v0.8.213（由 Fr33 开发，包名 `com.frthink.app`）的非官方桌面端移植版，与原作者无隶属关系；原应用及其提示词的版权均归原作者所有。

本版本基于 Go 与原生 [MyGo](third_party/mygo) 桌面界面库构建，保留原版创作流、提示词体系与 `.frthink` 存档格式，支持 Windows 安装包分发及 macOS / Linux 编译运行。

## 1. 创作与阅读

- **书架与项目分支**：多书项目管理、回收站与书名搜索，支持为同一书稿创建平行分支隔离正文与对话；千本级书架采用按视口裁剪的虚拟滚动列表。
- **流式续写与多版本切换**：支持流式生成正文与折叠思考过程；同一轮指令可重新生成并切换候选版本，支持选区改写、撤回与回滚。
- **快捷指令与语料收集库**：支持在写作设置中配置可开关的聊天快捷指令并在输入框上方一键插入；语料收集库支持粘贴文本、按标签检索及从当前书对话气泡增量提取语料。
- **阅读与翻译**：阅读器支持目录跳转、全文搜索与书签；翻译工作台支持分段对照与长文分页加载。

## 2. 世界与提示词编排

- **世界工作台**：管理当前书的世界设定、角色、世界书词条与事件，支持挂接跨书「共享宇宙世界书」。
- **本地参考资料**：支持导入 `.txt` / `.md` 资料，按整篇或指定起止字符区间（`PromptStartCodePoint` / `PromptEndCodePoint`）注入上下文。
- **稳定前缀编排**：按固定 14 段顺序组装上下文，将变化频率较低的设定与规则前置，历史消息支持单条标记「仅发摘要 / 不发送」及剥离旧 AI 回复，并在提示词回看面板中展示实际发送内容。
- **分层提示词与规则**：支持全局写作预设、可开关技能、单书写作规则与长期规则归纳。

## 3. 模型供应方

在设置页配置服务地址、API Key 与模型，支持分别指定创作模型、翻译模型与辅助模型：

| 供应方 / 协议 | 说明 |
|---|---|
| OpenAI 兼容接口 | 支持常见 OpenAI 兼容服务端点、流式输出与用量统计 |
| Anthropic Messages | 原生 `/v1/messages` 协议，支持思考过程与缓存命中统计 |
| Gemini | 原生 REST 协议，支持思考配置与用量统计 |

## 4. 数据与存储

- **本地加密存储**：单书工作区（`payload.json` 与正文分页）使用 `AES-256-GCM` 加密保存，密钥缺失或文件损坏时返回错误而不覆盖原数据。
- **存档与文本互通**：支持 `.frthink`（`writing-workspace-backup`、`frthink-full-backup` 及兼容全量备份）导入与导出，支持 UTF-8 / UTF-16 / GB18030 文本导入及 `.txt` 导出。

## 5. 构建与安装

### 环境要求

- Go 1.27 及以上
- Windows 10/11（安装包构建需 PowerShell）

### 编译与测试

```sh
gofmt -l internal main.go
go vet ./...
go build -o dist/Frthink.exe .
go test ./... -count=1
```

交叉编译检查：

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

构建 Windows 安装程序（输出 `dist/FrthinkSetup.exe`）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-installer.ps1
```

## 分支说明

- `main`：Frthink 桌面版（对齐 Android `v0.8.213`，当前主力分支）
- `trama`：Trama 实验分支（已归档，保留 `TramaSetup.exe` 历史发布）

## 署名

| 项目 | 内容 |
|---|---|
| 原作 | Fr33 |
| 原应用 | Frthink v0.8.213（Android，`com.frthink.app`） |
| 原版署名 | `Power by Fr33` |

## 许可证

原 Android 应用 Frthink 及原版提示词的版权归原作者 Fr33 所有。
