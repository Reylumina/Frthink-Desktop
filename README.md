# Frthink Desktop

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是基于 Go 1.27 和 [MyGo](https://github.com/egoist/mygo)（保留模式原生 UI，无 WebView）构建的桌面端长篇小说创作工作台，提供 Windows 安装包与便携版分发，也可在 macOS 和 Linux 上编译运行。本项目是 Fr33 开发的 Android 应用 Frthink 的桌面移植版。

## 架构

```mermaid
flowchart TB
  main["main.go：原生窗口、菜单、密钥环、PC Core 启动"] --> app["internal/app：主壳、路由、会话及独立 UI 子包"]
  app --> subviews["internal/app/{usagechart,promptsview,translationview,skillsview,paletteview}"]
  app --> updater["internal/updater：GitHub Release 竞速更新引擎"]
  app --> design["internal/design：主题、排版和封面"]
  app --> kit["internal/kit：原生控件、图标、样式、菜单与顶栏"]
  app --> filedialog["internal/filedialog：文件选择器"]
  app --> install["internal/install、internal/installer：安装和卸载"]
  app --> core["internal/core：不依赖 UI 的核心层"]
  core --> models["models：数据模型、设置、世界合并与语料提取"]
  core --> prompts["prompts：提示词库和 14 段前缀编排"]
  core --> llm["llm：OpenAI、Responses、Anthropic、Gemini 客户端"]
  core --> store["store：AES-256-GCM 加密存储和分页正文"]
  core --> archive["archive：流式 JSON 存档与设置合并"]
  core --> backup["backup：全量存档落盘与事务回滚"]
  core --> pccore["pccore：局域网/Tailscale HTTP 服务、客户端与补丁引擎"]
  core --> diagnostics["diagnostics：异步落盘任务诊断环形缓冲"]
```

创作请求从输入框进入稳定前缀编排，经 Token 预算裁剪后交给协议客户端，流式事件回到创作页并触发防抖保存：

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

- **书架与项目分支**：支持多书管理、搜索、回收站（虚拟化网格）和平行分支；外部封面按需异步解码并带负缓存与有界位图 LRU。
- **流式续写与多版本切换**：流式生成正文与独立折叠思考过程（展开面板位于正文下方），支持重新生成、多候选切换、选区改写、撤回回滚和右侧锚点轨跳转；回复正文与折叠预览使用 12–20 pt 全局正文字号，用户气泡略小一档。
- **正文分栏与续写锚点**：宽屏下在码字机右侧内嵌正文编辑器，共享草稿、选区改写与自动保存；超长书稿只加载末尾分页，按需异步「加载更早」或「显示全部」；续写锚点在右侧留白处以赤陶色四角星标出，不遮挡文字。
- **正文与阅读格式分离**：正文编辑器跟随全局「界面字体」与「正文字号」，不再受阅读页「阅读字体 / 阅读字号 / 行距 / 段距」干扰；阅读器支持虚拟化段落列表、目录跳转、后台防抖全文搜索和译文对照。
- **人物卡入库**：可从单条回复调用 `create_character_card` 工具抽取人物卡（自动关闭思考并沿用服务商输出上限），新建或合并到已有角色，未知字段记入自定义词条。
- **快捷指令与语料收集库**：支持可开关的聊天快捷指令；语料库采用虚拟化列表与按需编辑，支持粘贴、按标签检索及从当前书对话增量提取。
- **外观、标题栏与后台内存回收**：内置 6 套浅/深主题与三合一外观切换，共用 44 DIP 工作台顶栏与 40 DIP 自绘标题栏（安装向导 720×440 DIP 共用同一套标题栏与材质）；窗口最小化、隐藏或长时间处于后台时自动释放可重建缓存并向系统归还空闲内存。

## 2. 世界与提示词编排

- **世界工作台**：管理当前书设定、角色、世界书词条与事件，支持挂接跨书「共享宇宙世界书」和跨书人物卡库。
- **本地与共享参考资料**：导入 `.txt`/`.md` 自动识别 UTF-8、UTF-16、GB18030，支持整篇或字符区间注入；共享资料按文档拆分为 `shared-sources.json` 索引与 `shared-sources/*.bin` 加密正文，启动仅读索引，编辑、注入和备份时按需加载。
- **稳定前缀与分层规则**：按固定 14 段顺序前置低频设定以利 KV Cache 复用，支持单条历史标记「仅发摘要」或「不发送」、全局预设、技能、长期规则归纳、Agent 审批门控及提示词回看。
- **PC Core 与任务诊断**：内置可开关 HTTP 服务（32 位及以上设备令牌，支持 `lan` / `tailscale`），对接 Android `v0.8.227` / `v0.8.236` 执行重型蒸馏（`/v1/distillation/*`）、事件重放、正文同步锁和删除墓碑交换；「存储与用量」展示 KV Cache 命中率、分模型 Token 图、生成耗时与 `Frthink-Diagnostics-<时间戳>.json` 诊断导出。

## 3. 模型供应方

在设置页配置服务地址、API Key 和模型。内置五个服务商默认锁定，可自由增删自定义服务商，并分别指定创作、翻译和摘要模型；每个服务商可管理多套专属「API 凭据」。API Key 仅存入系统凭据库，导出备份时自动剔除；支持测试连接、拉取模型与虚拟化下拉搜索。

| 供应方 / 协议 | 说明 |
|---|---|
| OpenAI 兼容接口 | Chat Completions 及常见国内/自定义端点，支持思考深度、工具调用降级重试与用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用和 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持国内预设端点、自适应思考与缓存断点统计 |
| Gemini | 原生 REST 协议，支持显式缓存（带 TTL）、思考档位和用量统计 |

## 4. 数据、备份与更新

- **加密存储与分页正文**：单书工作区（`payload.json`、超过 2 页自动分页的 `body.pages/*.bin`、`cover.b64`）、删除墓碑与共享资料库均使用 AES-256-GCM 加密，写入走原子替换并跳过未改动分页；密钥缺失或文件损坏时返回错误，不覆盖原数据。
- **导出与流式全量存档**：支持单书 JSON（`Frthink-书名-YYYYMMDD-HHmm.json`）、批量单书 JSON、`.txt` 正文以及流式全量 JSON 存档；导出统一采用与 Android 端一致的 `gzip+base64` 压缩 JSON 格式（`frthink-full-backup` / `writing-workspace-backup`），导入同时兼容压缩与未压缩 JSON，逐本流式读写并按时间戳合并删除墓碑与资料，失败自动原子回滚。
- **应用内更新**：启动后后台静默检查 GitHub 最新 Release（可在设置关闭），支持镜像回退，确认后下载 `FrthinkSetup.exe` 静默覆盖安装并自动重启。发布页仅提供 `FrthinkSetup.exe` 与便携版 `Frthink.exe`。

## 5. 目录结构

```text
main.go                     窗口、菜单、密钥环和 PC Core 启动
cmd/installer/              Windows 安装程序入口
internal/app/               页面、状态、会话、内存回收和后台任务
internal/core/
  archive/                  流式 JSON 存档读写
  diagnostics/              异步落盘任务诊断事件记录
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

## 6. 构建和测试

环境要求：Go 1.27+、Task、golangci-lint 2.x、gofumpt、PowerShell 7（`pwsh`）；lefthook 用于提交前钩子。

```sh
task quick                                          # gofumpt, go vet, go build, golangci-lint, go test
task check                                          # quick + Linux/macOS 交叉编译
pwsh -NoProfile -File scripts/build-installer.ps1   # 构建 dist/windows-amd64/Frthink.exe 与 FrthinkSetup.exe
```

## 致谢和许可证

界面结构、交互和提示词体系来自 Fr33 开发的 Frthink（包名 `com.frthink.app`，原版署名 `Power by Fr33`，[frthink.com](https://frthink.com)），版权归 Fr33 所有。本仓库的原创代码和文档采用 [MIT 许可证](LICENSE)，版权归 Reylumina 所有。第三方依赖遵循各自的许可证。
