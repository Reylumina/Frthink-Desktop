# Frthink Desktop

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是基于 Go 和 [MyGo](https://github.com/egoist/mygo) 构建的桌面端长篇小说创作工作台，支持 Windows 安装包分发，也可在 macOS 和 Linux 上编译运行。本项目是 Fr33 开发的 Android 应用 Frthink 的桌面移植版。

## 架构

```mermaid
flowchart TB
  main["main.go：原生窗口、菜单、密钥环、PC Core 启动"] --> app["internal/app：页面、状态、会话和命令"]
  app --> design["internal/design：主题、排版和封面"]
  app --> kit["internal/kit：原生控件和动效"]
  app --> filedialog["internal/filedialog：文件选择器"]
  app --> install["internal/install、internal/installer：安装和卸载"]
  app --> core["internal/core：不依赖 UI 的核心层"]
  core --> models["models：数据模型和设置"]
  core --> prompts["prompts：提示词库和 14 段前缀编排"]
  core --> llm["llm：OpenAI、Responses、Anthropic、Gemini 客户端"]
  core --> store["store：AES-256-GCM 加密存储和分页正文"]
  core --> archive["archive：JSON 存档导入导出"]
  core --> pccore["pccore：局域网和 Tailscale HTTP 服务"]
  core --> diagnostics["diagnostics：任务诊断环形缓冲"]
```

创作请求从输入框进入稳定前缀编排，经过 Token 预算裁剪后交给协议客户端，流式事件回到创作页并触发防抖保存：

```mermaid
flowchart LR
  input["创作指令"] --> context["14 段上下文组装"]
  context --> budget["Token 预算裁剪"]
  budget --> client["协议客户端"]
  client --> stream["流式事件"]
  stream --> writer["创作页渲染"]
  writer --> save["2 秒防抖保存"]
  save --> store["加密分页存储"]
  context --> snapshot["请求快照和提示词回看"]
```

Android 端通过 PC Core 委托重型任务，正文修订发生并发冲突时由作者选择保留哪一侧：

```mermaid
sequenceDiagram
  actor 作者
  participant 桌面端 as 桌面端 PC Core
  participant 手机 as Android v0.8.236
  作者->>桌面端: 开启服务并生成 32 位设备令牌
  作者->>手机: 填写地址和令牌完成配对
  手机->>桌面端: 提交重型蒸馏任务
  桌面端-->>手机: 推送进度和断线事件
  手机->>桌面端: 回传正文修订
  桌面端->>作者: 冲突时确认保留本机或采用远端
```

## 1. 创作和阅读

- **书架和项目分支**：多书项目管理、回收站和书名搜索，支持为同一书稿创建平行分支隔离正文和对话；书架采用按视口裁剪的虚拟滚动列表。
- **流式续写和多版本切换**：支持流式生成正文和独立折叠的思考过程（展开面板位于回复正文下方）；对话回复默认折叠，点击可展开或收起，码字机回复与折叠预览使用 12 至 20 pt 正文字号，用户气泡略小一档以区分主次；右侧锚点轨支持平滑弹簧跳转和悬停预览；同一轮指令可重新生成并切换候选版本，支持选区改写、撤回和回滚。
- **正文分栏和续写锚点**：宽屏下在码字机右侧直接编辑正文，共享草稿、章节样式与自动保存；超长书稿只加载末尾分页，可按需「加载更早」或「显示全部」；续写锚点在正文右侧留白处以赤陶色四角星标出，与锚点行对齐且不遮挡文字。
- **人物卡入库**：可从单条码字机回复调用 `create_character_card` 工具，整理为一张人物卡并入库；可新建或合并到已有角色，非标准字段进入自定义词条。
- **快捷指令和语料收集库**：支持在写作设置中配置可开关的聊天快捷指令，并在输入框上方一键插入；语料收集库支持粘贴文本、按标签检索，以及从当前书对话气泡增量提取语料。
- **阅读和翻译**：阅读器支持目录跳转、全文搜索和书签，并可独立调节阅读字号、行距、段距；翻译工作台支持分段对照和长文分页加载。
- **主题和排版**：内置 6 套浅色和深色桌面主题，支持系统、浅色、深色三合一外观切换，可分别配置「界面字体」和「阅读字体」；创作、阅读、翻译、书架、世界和宇宙共用统一的 44 DIP 顶栏、标题基线和共享控件材质。
- **原生标题栏和安装程序**：应用与安装程序共用 40 DIP 自绘标题栏和最小化、最大化还原、关闭按钮；安装向导采用 720×440 DIP 的紧凑窗口，可创建桌面和开始菜单快捷方式，安装完成后可直接启动应用，启动失败时保留窗口供重试。

## 2. 世界和提示词编排

- **世界工作台**：管理当前书的世界设定、角色、世界书词条和事件，支持挂接跨书「共享宇宙世界书」；人物卡库支持跨书保存、导入和分组。
- **本地参考资料**：支持导入 `.txt` 和 `.md` 资料，自动识别 UTF-8、UTF-16、GB18030 编码，可按整篇或指定起止字符区间注入上下文。
- **共享资料库**：资料只保存一份（索引在 `shared-sources.json`，正文在 `shared-sources/` 按文档独立加密，启动只读索引、编辑和注入时再按需读取），多个书项目按需引用；支持整篇或字符区间注入、书内一键转为共享、随全量存档导出和恢复。
- **稳定前缀编排**：按固定 14 段顺序组装上下文，将变化频率较低的设定和规则前置；历史消息支持单条标记「仅发摘要」或「不发送」，并隐藏历史 AI 回复，在提示词回看面板中展示实际发送内容。
- **分层提示词和规则**：支持全局写作预设、可开关技能、单书写作规则和长期规则归纳；写作 Agent 可绑定 `AgentProfile` 和 `SkillProfile`，支持修改和世界观审批门控。
- **PC Core 局域网和 Tailscale 联动**：内置可开关 HTTP 服务（32 位及以上设备令牌鉴权），支持 Android `v0.8.227` 和 `v0.8.236` 连接，执行重型蒸馏（`/v1/distillation/*`）、事件重放（`/v1/events/replay`）、正文同步和正文锁保护（`/v1/body-sync/*`）以及删除墓碑交换（`/v1/tombstones`）。
- **KV Cache 和任务诊断**：按稳定前缀编排配合多协议缓存统计，在「存储与用量」展示全局 KV Cache 命中率、分模型 Token 图与生成耗时；支持增量草稿日志恢复和 `Frthink-Diagnostics-<时间戳>.json` 导出。

## 3. 模型供应方

在设置页配置服务地址、API Key 和模型。内置的五个初始服务商默认锁定不可删除，可按需新增并删除自定义服务商，支持分别指定创作模型、翻译模型和摘要模型。每个服务商可保存多套专属「API 凭据」，在该服务商内切换使用，不会和其他服务商混用；支持「测试连接」和「获取模型」，连接结果会显示耗时和错误原因。取回模型后，模型输入框可直接下拉选择，也可继续手填；列表过长时在框内滚动。API Key 仅保存在系统凭据库，导出备份时会剔除。

| 供应方 / 协议 | 说明 |
|---|---|
| OpenAI 兼容接口 | 支持 Chat Completions 和常见国内、自定义兼容服务端点，支持思考深度配置和用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用和 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持自动切换国内预设端点、思考过程和缓存命中统计 |
| Gemini | 原生 REST 协议，支持思考配置和用量统计 |

## 4. 数据和存储

- **本地加密存储**：单书工作区（`payload.json`、正文分页、`cover.b64` 封面）、删档墓碑和共享资料库（`shared-sources.json` 索引及 `shared-sources/` 下的独立正文文件）均加密保存；密钥缺失或文件损坏时返回错误，不覆盖原数据。
- **单书导出**：书架的「导出」子菜单提供「书项目 JSON」和正文导出。JSON 文件名形如 `Frthink-书名-YYYYMMDD-HHmm.json`，可读且便于检查。
- **批量导出**：选择文件夹后对每本书执行同样的单书 JSON 导出，重名时自动追加序号。
- **全量存档**：设置、语料库、共享资料、删除墓碑和全部书项目写入 JSON，导出与导入逐本流式处理，不在内存中保留整个书库；导入时按删除时间和资料更新时间合并，避免恢复已删书或旧资料；批量写入失败会回滚已改动的项目与设置。
- **应用内更新**：启动后后台静默检查 GitHub 最新 Release（可在设置关闭），有新版时在侧栏轻提示；点开可查看完整更新日志并选择「立即更新」或「稍后」，更新时直接下载 `FrthinkSetup.exe` 并静默安装、自动启动新版本。发布页只提供安装包与便携版。
- **文本互通**：支持 UTF-8、UTF-16、GB18030 文本导入，以及 `.txt` 正文导出。

## 5. 目录结构

```text
main.go                     窗口、菜单、密钥环和 PC Core 启动
cmd/installer/              Windows 安装程序入口
internal/app/               页面、状态、会话、命令和后台任务
internal/core/
  archive/                  JSON 存档的读写和字段映射
  diagnostics/              任务诊断事件记录
  llm/                      OpenAI、Responses、Anthropic、Gemini 客户端
  models/                   Project、Payload、World、Settings 等数据模型
  pccore/                   局域网和 Tailscale HTTP 服务
  prompts/                  提示词库和稳定前缀编排
  store/                    加密文件、分页正文、草稿日志和墓碑
internal/design/            主题、调色板、排版令牌和封面
internal/kit/               共享原生控件、标题栏、动效和弹层
internal/filedialog/        原生文件选择器
internal/install/           安装位置、快捷方式、注册表和卸载
internal/installer/         安装向导
internal/version/           版本和产品名
assets/                     图标和界面资源
scripts/                    安装包和发布脚本
```

## 6. 构建和安装

### 环境要求

- Go 1.27 及以上
- Task、golangci-lint、gofumpt；lefthook 用于提交前钩子
- 构建安装包需 PowerShell 7（`pwsh`）

### 编译和测试

仓库的检查入口是 `task quick`，它依次执行 gofumpt 格式检查、`go vet`、`go build`、golangci-lint 和全部测试：

```sh
task quick
```

提交前和发布前用 `task check`，额外做 Linux 与 macOS 交叉编译：

```sh
task check
```

单独构建 Windows 可执行文件：

```sh
go build -ldflags "-s -w -H=windowsgui" -o dist/windows-amd64/Frthink.exe .
```

构建 Windows 安装程序，输出 `dist/windows-amd64/FrthinkSetup.exe`：

```powershell
pwsh -NoProfile -File scripts/build-installer.ps1
```

脚本会先构建应用，压缩为 `cmd/installer/payload/app.exe.gz` 后嵌入安装程序；产物只写入 `dist/windows-amd64/`，不会创建 Release 或标签。

## 致谢和许可证

界面结构、交互和提示词体系来自 Fr33 开发的 Frthink（包名 `com.frthink.app`，原版署名 `Power by Fr33`，[frthink.com](https://frthink.com)），版权归 Fr33 所有。本仓库的原创代码和文档采用 [MIT 许可证](LICENSE)，版权归 Reylumina 所有。第三方依赖遵循各自的许可证。

