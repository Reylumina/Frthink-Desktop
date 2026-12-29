# Frthink Desktop

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是一款长篇小说创作工作台，基于 Go 1.27 和 [MyGo](https://github.com/egoist/mygo) 原生保留模式 UI（无 WebView），对应 Fr33 开发的 Android 应用 Frthink。Windows 提供安装包和便携版，macOS 和 Linux 也可编译运行。

## 架构概览

```mermaid
flowchart TB
  main["main.go：窗口、菜单、密钥环、PC Core 启动"] --> app["internal/app：主壳、路由、会话和引擎编排（manuscript_find_engine / session_reader_prefix / writer_chat_text）"]
  app --> subviews["internal/app/* 独立视图子包（11 个）：bookinfoview / branchesview / corpusview / libraryview / paletteview / promptsview / readerview / skillsview / translationview / universeview / usagechart"]
  app --> updater["internal/updater：updater + download（竞速更新、MZ 校验）"]
  app --> design["internal/design：6 套主题、排版和封面"]
  app --> kit["internal/kit：原生控件、Status/Progress、Onevra 移植组件、菜单和顶栏"]
  app --> filedialog["internal/filedialog：文件选择器"]
  app --> install["internal/install、internal/installer：原子替换安装、步进向导和卸载"]
  app --> core["internal/core：零 UI 依赖核心层"]
  core --> models["models：数据模型、世界合并、语料提取"]
  core --> prompts["prompts：提示词库和 14 段稳定前缀编排"]
  core --> llm["llm：OpenAI、Responses、Anthropic、Gemini 客户端"]
  core --> store["store：AES-256-GCM 加密存储和分页正文"]
  core --> archive["archive：流式 JSON 存档和声明式设置合并"]
  core --> backup["backup：全量备份编排和事务回滚"]
  core --> pccore["pccore：局域网 / Tailscale 服务、客户端和补丁引擎"]
  core --> diagnostics["diagnostics：异步任务诊断环形缓冲"]
```

发起请求时，程序按固定 14 段顺序组装上下文，经 Token 预算裁剪后发送给模型。流式结果实时渲染到界面，停止编辑 2 秒后防抖保存：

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

Android 端连接 PC Core 后，重型蒸馏任务可交由桌面端执行。两端同时修改正文并发生冲突时，由作者确认保留哪一侧：

```mermaid
sequenceDiagram
  actor 作者
  participant 桌面端 as 桌面端 PC Core
  participant 手机 as Android 端
  作者->>桌面端: 开启服务并生成 32 位设备令牌
  作者->>手机: 填写地址和令牌完成配对
  手机->>桌面端: 提交重型蒸馏任务
  桌面端-->>手机: 推送进度和断线事件
  手机->>桌面端: 回传正文修订
  桌面端->>作者: 冲突时确认保留本机或采用远端
```

## 核心功能

### 1. 创作和阅读

- **书架与平行分支**：支持多书管理、实时搜索、回收站和平行分支。封面按需异步加载并自动缓存。
- **流式续写与多版本对比**：正文流式输出，思考过程单独折叠。支持重新生成、多候选切换、选区改写、撤回回滚和右侧锚点轨跳转。
- **双栏编辑与长文分页**：宽屏下可在码字机旁并排打开正文编辑器，共享草稿和自动保存；分栏预览保留「上一章 / 下一章」。全屏正文页提供原生滚动条、一位小数进度条、侧栏目录跳章、保存状态提示和直达阅读入口。打开正文时优先定位到续写锚点或上次阅读位置，未设置则落在最新章末尾。内联查找替换支持 `Ctrl+F`、`Esc`、大小写切换和命名单步撤销。长文自动分页存储，跳转更早章节时按需展开；标题识别兼容半角和全角空格，续写锚点标在右侧留白处。
- **阅读与双语翻译**：阅读器、正文预览、用户气泡和码字机回复共用同一套字体、字号、行高与段间距，只有阅读器和正文预览保留两字符首行缩进；正文按单换行分段，不再用空行占位。阅读器支持虚拟化段落滚动、单行底部进度条（与编辑页共用全书比例）、侧栏目录（宽窄屏统一高亮与自动滚动）、后台全文检索、`编辑本章`、快捷键（`[`/`]`/`Ctrl+F`/`Esc`）及译文对照，并内置双语翻译工作台。
- **人物卡抽取与语料库**：可从单条回复直接抽取人物卡并合并到已有角色。内置快捷指令和语料收集库，支持按标签检索及从当前书对话中增量提取。
- **主题外观与内存回收**：内置 6 套浅/深色主题，支持跟随系统切换，采用统一自绘标题栏和顶栏。窗口最小化或长时间处于后台时，自动释放可重建缓存并归还空闲内存。

### 2. 世界设定和提示词编排

- **世界工作台**：集中管理当前书设定、人物、世界书词条和事件，可关联跨书「共享宇宙」和公共人物卡库。
- **参考资料**：导入 `.txt` / `.md` 时自动识别 UTF-8、UTF-16 和 GB18030，支持整篇或区间注入。共享资料按文档拆分加密存储，启动仅读取索引，正文按需加载。
- **稳定前缀与规则控制**：低频设定按固定 14 段顺序前置，提高 KV Cache 命中率。单条历史可设为「仅发摘要」或「不发送」，同时提供全局预设、技能、长期规则归纳、Agent 审批和提示词回看。
- **PC Core 与用量诊断**：内置可开关的 HTTP 服务，支持局域网和 Tailscale，采用 32 位以上设备令牌鉴权。配合 Android 端（`v0.8.227` / `v0.8.236`）可完成重型蒸馏、事件重放、正文同步锁和删除墓碑同步。「存储与用量」页展示 KV Cache 命中率和分模型 Token 图表，并支持导出诊断日志。

### 3. 模型服务商

设置页支持配置内置或自定义服务商，创作、翻译和摘要可分别指定模型。同一服务商可管理多套独立 API 凭据。API Key 仅保存在系统凭据库中，导出备份时自动剔除；同时支持连接测试、模型列表拉取和搜索筛选。

| 协议 | 支持能力 |
|---|---|
| OpenAI 兼容接口 | Chat Completions 及常见国内/自建端点，支持思考深度、工具调用降级重试和用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用及 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持自适应思考、缓存断点和国内预设端点 |
| Gemini | 原生 REST 协议，支持显式缓存（带 TTL）、思考档位和用量统计 |

### 4. 数据安全、备份和更新

- **加密存储与增量分页**：书稿、分页正文（超过 2 页自动分页）、封面、删除墓碑和共享资料均采用 AES-256-GCM 加密，原子写入磁盘，未修改的分页跳过重写。密钥缺失或文件损坏时直接报错，不覆盖原数据。
- **兼容 Android 的流式备份**：支持单书 JSON、批量导出、纯文本正文和全量存档。导出统一采用兼容 Android 的 `gzip+base64` JSON 格式；导入同时兼容压缩和明文 JSON，逐本流式写入，失败自动回滚。
- **应用内更新**：启动后静默检查 GitHub Release（可在设置中关闭），支持镜像回退和 `MZ` 文件头校验。下载完成后先写入同目录临时文件，再带重试原子替换，避免文件占用报错；过期临时包自动清理。

## 目录结构

```text
main.go                      窗口、菜单、密钥环和 PC Core 启动
cmd/installer/               Windows 安装程序入口
internal/app/                主壳、路由、会话、内存回收和页面编排（子目录为独立视图子包）
  bookinfoview/              书籍信息弹窗
  branchesview/              平行分支页
  corpusview/                语料收集库
  libraryview/               书架和回收站
  paletteview/               命令面板
  promptsview/               提示词回看
  readerview/                阅读器
  skillsview/                技能工作台
  translationview/           双语翻译工作台
  universeview/              共享宇宙工作台
  usagechart/                用量图表
internal/plaintext/          共享纯文本编辑层（格式拦截、纯文本剪贴板和右键菜单）
internal/core/               无 UI 依赖核心层
  archive/                   流式 JSON 存档和设置合并
  backup/                    全量存档编排和事务回滚
  diagnostics/               异步任务诊断事件记录
  llm/                       多协议 LLM 客户端
  models/                    数据模型、世界合并、语料提取
  pccore/                    PC Core HTTP 服务、客户端和补丁引擎
  prompts/                   提示词库和稳定前缀编排
  store/                     加密存储、分页正文、草稿日志和墓碑
internal/updater/            GitHub Release 竞速更新引擎
internal/design/             主题、调色板、排版令牌和封面
internal/kit/                共享原生控件、图标、样式、菜单和顶栏
internal/filedialog/         内置文件选择器
internal/install/            安装路径、快捷方式、注册表和卸载
internal/installer/          Windows 安装向导界面
internal/version/            版本和产品信息
assets/                      应用图标和静态资源
scripts/                     构建和发布脚本
```

## 构建和测试

环境要求：Go 1.27+、PowerShell 7（`pwsh`，构建 Windows 安装包时需要）。

```sh
go build ./...                                      # 编译应用
go test ./...                                       # 运行测试
pwsh -NoProfile -File scripts/build-installer.ps1   # 构建 Windows 便携版和安装包（dist/windows-amd64/）
```

## 致谢和许可证

界面结构、交互设计和提示词体系源自 Fr33 开发的 Frthink（包名 `com.frthink.app`，原版署名 `Power by Fr33`，[frthink.com](https://frthink.com)），版权归 Fr33 所有。本仓库原创代码和文档采用 [MIT 许可证](LICENSE)，版权归 Reylumina 所有；第三方依赖遵循各自许可证。
