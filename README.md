# Frthink Desktop

<p align="center">
  <img src="assets/icon-1024.png" alt="Frthink Desktop 图标" width="128" height="128">
</p>

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27.3-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是一款长篇小说创作工作台，基于 **Go 1.27.3** 与 **[MyGo](https://github.com/egoist/mygo) `v1.0.0-beta.15`** 原生保留模式 UI（无 WebView），对齐 Android 版 Frthink **`v0.8.405`**（包名 `com.frthink.app`）的数据格式、提示词体系与核心创作工作流。Windows 提供安装包和便携版，macOS 和 Linux 也可编译运行。

## 架构概览

项目采用由 `.golangci.yml`（`depguard`）和 `scripts/frthink/arch.py` 强制约束的 **4 层单向架构**：

```mermaid
%%{init: {"flowchart": {"curve": "linear"}}}%%
flowchart TB
  subgraph Entry ["入口"]
    direction LR
    main(["主程序启动<br/>窗口、菜单、密钥环与 PC Core"])
  end

  subgraph AppLayer ["第三层 应用外壳"]
    direction LR
    app["应用外壳<br/>域控制器、命令面板与响应式状态"]
  end

  subgraph ViewLayer ["第四层 纯视图与设计"]
    direction TB
    views["十六个纯视图子包<br/>只接收属性，独立可测"]
    kit["共享原生控件<br/>菜单、顶栏与样式"]
    design["设计系统<br/>六套主题、排版与封面"]
  end

  subgraph EngineLayer ["第二层 编排引擎"]
    direction TB
    runtime["运行时<br/>生成管线、断点续跑<br/>流式恢复与角色路由"]
    workspace["工作区<br/>开书与保存事务、备份<br/>分页缓存与崩溃转储"]
  end

  subgraph InfraLayer ["基础设施"]
    direction TB
    support["更新、文件选择、安装与卸载<br/>纯文本编辑、文本工具<br/>版本信息与内嵌图标"]
  end

  subgraph CoreLayer ["第一层 核心领域（十三个零界面包）"]
    direction LR
    coreData["数据与模型<br/>数据模型、加密存储<br/>模型客户端、提示词编译"]
    coreOps["存档与协作<br/>存档、备份、PC Core<br/>工作流与后台任务"]
    coreAI["写作与蒸馏<br/>诊断、气泡修订<br/>增强创作与循证蒸馏"]
  end

  main ==> app
  app --> views
  app ==> runtime
  app ==> workspace
  app -.-> support
  runtime ==> coreData
  runtime ==> coreOps
  runtime ==> coreAI
  workspace -.-> coreData
  workspace -.-> coreOps

  classDef entry fill:#EFE9DE,stroke:#8C7F6B,stroke-width:1.5px,color:#29231E;
  classDef appN fill:#EEF2FC,stroke:#94AEE8,stroke-width:1.5px,color:#1B3F9E;
  classDef viewN fill:#EDF5EF,stroke:#8FC0A5,stroke-width:1.5px,color:#1D5A3C;
  classDef engN fill:#FAF3E4,stroke:#D9B87A,stroke-width:1.5px,color:#7A5010;
  classDef coreN fill:#FAEEE8,stroke:#D99A82,stroke-width:1.5px,color:#8C3315;
  classDef supN fill:#F4EFE6,stroke:#C9BDA9,stroke-width:1.5px,color:#4B4237;

  class main entry;
  class app appN;
  class views,kit,design viewN;
  class runtime,workspace engN;
  class coreData,coreOps,coreAI coreN;
  class support supN;

  style Entry fill:#F8F5EE,stroke:#E1D8C9,stroke-width:1px,color:#4B4237
  style AppLayer fill:#F2F6FD,stroke:#CFDDF5,stroke-width:1px,color:#1B3F9E
  style ViewLayer fill:#F2F8F4,stroke:#CFE5D7,stroke-width:1px,color:#1D5A3C
  style EngineLayer fill:#FBF6EC,stroke:#EDDFC4,stroke-width:1px,color:#7A5010
  style CoreLayer fill:#FCF3EF,stroke:#F0D7CB,stroke-width:1px,color:#8C3315
  style InfraLayer fill:#F8F5EE,stroke:#E1D8C9,stroke-width:1px,color:#4B4237
  linkStyle default stroke:#B9AE9C
```

发起创作请求时，程序先注入当前写作计划与上下文，再按 Android `v0.8.405` 规范解析视角与提示词块顺序，经预算裁剪后发送给模型；流式响应支持断线自动恢复与故障诊断，结果实时渲染到界面并防抖加密落盘：

```mermaid
%%{init: {"flowchart": {"curve": "linear"}}}%%
flowchart TB
  subgraph Request ["请求与提示词"]
    direction LR
    input(["创作指令"]) ==> mode{"创作模式"}
    mode ==>|普通续写| context["装配写作计划与上下文"]
    context ==> compiler["提示词编译器<br/>解析视角与块顺序"]
  end

  subgraph Branch ["增强与修订"]
    direction LR
    enhance["增强创作五阶段<br/>检索、提纲、角色推演、初稿与盲评"]
    revision["气泡自修改<br/>分句装箱，删改不超过六成"]
    diff["差异预览与版本守卫"]
    revision --> diff
  end

  subgraph Orchestrate ["编排与模型"]
    direction LR
    budget["裁剪上下文<br/>注入术语表与摘要"] ==> runtime["角色路由<br/>流式恢复与故障诊断"]
    runtime ==> client["多协议模型客户端<br/>OpenAI、Responses、Anthropic、Gemini"]
    client ==> stream["流式事件<br/>场景草稿标记与故障诊断"]
  end

  subgraph Result ["结果与落盘"]
    direction LR
    writer["创作页渲染"] ==> save["防抖事务保存"] ==> store[("加密分页正文<br/>分片对话存储")]
    snapshot["请求快照与提示词回看"]
  end

  mode -.->|增强创作| enhance
  mode -.->|定向修订| revision
  compiler ==> budget
  stream ==> writer
  enhance --> writer
  diff -.-> writer
  compiler -.-> snapshot

  classDef startN fill:#EFE9DE,stroke:#8C7F6B,stroke-width:1.5px,color:#29231E;
  classDef gateN fill:#FAF3E4,stroke:#D9B87A,stroke-width:1.5px,color:#7A5010;
  classDef reqN fill:#EEF2FC,stroke:#94AEE8,stroke-width:1.5px,color:#1B3F9E;
  classDef orchN fill:#F6F1E8,stroke:#C9BDA9,stroke-width:1.5px,color:#4B4237;
  classDef modelN fill:#FAEEE8,stroke:#D99A82,stroke-width:1.5px,color:#8C3315;
  classDef resN fill:#EDF5EF,stroke:#8FC0A5,stroke-width:1.5px,color:#1D5A3C;
  classDef storeN fill:#ECF4F9,stroke:#8FBDD3,stroke-width:1.5px,color:#10526F;
  classDef fixN fill:#FAEEE8,stroke:#D99A82,stroke-width:1.5px,color:#8C3315;

  class input startN;
  class mode gateN;
  class context,compiler reqN;
  class budget,runtime orchN;
  class client,stream modelN;
  class writer,enhance,save,snapshot resN;
  class store storeN;
  class revision,diff fixN;

  style Request fill:#F2F6FD,stroke:#CFDDF5,stroke-width:1px,color:#1B3F9E
  style Branch fill:#FCF3EF,stroke:#F0D7CB,stroke-width:1px,color:#8C3315
  style Orchestrate fill:#FBF6EC,stroke:#EDDFC4,stroke-width:1px,color:#7A5010
  style Result fill:#F2F8F4,stroke:#CFE5D7,stroke-width:1px,color:#1D5A3C
  linkStyle default stroke:#B9AE9C
```

增强创作在普通生成之外再经过事前检索、场景提纲、初稿、两轮修订与双向盲评；发散模式下会并发推演最多四名出场角色，结果随对话一并归档：

```mermaid
%%{init: {"flowchart": {"curve": "linear"}}}%%
flowchart LR
  subgraph Before ["事前"]
    direction TB
    lookup["检索资料与原文"]
    plan["构思场景提纲"]
  end

  subgraph During ["事中"]
    direction TB
    branch{"是否发散模式"}
    npc["最多四名出场角色<br/>并发独立推演"]
    draft["生成初稿"]
  end

  subgraph After ["事后"]
    direction TB
    fact["事实校对"]
    polish["文风修订<br/>禁用词预扫描"]
    vote{"双向盲评"}
    out(["落稿或存为候选版本"])
  end

  subgraph Fix ["气泡自修改"]
    direction TB
    revision["分句装箱<br/>保护引号与数字<br/>删改不超过六成"]
    diff["差异预览与版本守卫"]
  end

  lookup ==> plan ==> branch
  branch ==>|是| npc ==> draft
  branch -.->|否| draft
  draft ==> fact ==> polish ==> vote
  vote ==>|胜出| out
  out ==> revision ==> diff

  classDef beforeN fill:#EEF2FC,stroke:#94AEE8,stroke-width:1.5px,color:#1B3F9E;
  classDef duringN fill:#FAF3E4,stroke:#D9B87A,stroke-width:1.5px,color:#7A5010;
  classDef afterN fill:#EDF5EF,stroke:#8FC0A5,stroke-width:1.5px,color:#1D5A3C;
  classDef fixN fill:#FAEEE8,stroke:#D99A82,stroke-width:1.5px,color:#8C3315;
  classDef gateN fill:#FAF3E4,stroke:#D9B87A,stroke-width:1.5px,color:#7A5010;
  classDef endN fill:#ECF4F9,stroke:#8FBDD3,stroke-width:1.5px,color:#10526F;

  class lookup,plan beforeN;
  class branch,npc,draft duringN;
  class fact,polish,vote afterN;
  class out endN;
  class revision,diff fixN;
  class branch,vote gateN;

  style Before fill:#F2F6FD,stroke:#CFDDF5,stroke-width:1px,color:#1B3F9E
  style During fill:#FBF6EC,stroke:#EDDFC4,stroke-width:1px,color:#7A5010
  style After fill:#F2F8F4,stroke:#CFE5D7,stroke-width:1px,color:#1D5A3C
  style Fix fill:#FCF3EF,stroke:#F0D7CB,stroke-width:1px,color:#8C3315
  linkStyle default stroke:#B9AE9C
```

循证蒸馏把逐字引文作为唯一证据来源，快速蒸馏与重型蒸馏共享同一套证据校验与补丁产物：

```mermaid
%%{init: {"flowchart": {"curve": "linear"}}}%%
flowchart LR
  source[("正文与参考资料")] ==> evidence["逐字引文校验<br/>不超过 80 字、唯一匹配、正文哈希"]
  evidence ==> quick["快速蒸馏<br/>28 个字段的断点，最多三次请求"]
  evidence ==> heavy["重型蒸馏<br/>多产物工作区与绑定校验"]
  quick --> patch["已校验补丁与统计"]
  heavy --> patch
  patch ==> review["证据核验与人工复核"]
  review ==> world[("世界书、人物卡与事件卡")]
  review -.->|退回重蒸| evidence

  classDef srcN fill:#F4EFE6,stroke:#C9BDA9,stroke-width:1.5px,color:#4B4237;
  classDef evN fill:#EEF2FC,stroke:#94AEE8,stroke-width:1.5px,color:#1B3F9E;
  classDef runN fill:#FAF3E4,stroke:#D9B87A,stroke-width:1.5px,color:#7A5010;
  classDef outN fill:#EDF5EF,stroke:#8FC0A5,stroke-width:1.5px,color:#1D5A3C;
  classDef dbN fill:#ECF4F9,stroke:#8FBDD3,stroke-width:1.5px,color:#10526F;

  class source srcN;
  class evidence evN;
  class quick,heavy runN;
  class patch,review outN;
  class world dbN;
  linkStyle default stroke:#B9AE9C
  linkStyle 7 stroke:#BC441C,stroke-width:1.6px
```

Android 端连接 PC Core 后，可将重型蒸馏、增强创作、翻译任务与本地模型代理交由桌面端执行。两端同时修改正文并发生冲突时，由作者确认保留哪一侧：

```mermaid
%%{init: {"theme": "base", "themeVariables": {"primaryColor": "#F6F1E8", "primaryTextColor": "#29231E", "primaryBorderColor": "#C9BDA9", "lineColor": "#8C7F6B", "actorBkg": "#F6F1E8", "actorBorder": "#8C7F6B", "actorTextColor": "#29231E", "actorLineColor": "#C9BDA9", "signalColor": "#5C5349", "signalTextColor": "#29231E", "labelBoxBkgColor": "#EEF2FC", "labelBoxBorderColor": "#94AEE8", "labelTextColor": "#1B3F9E", "noteBkgColor": "#FAF3E4", "noteBorderColor": "#D9B87A", "noteTextColor": "#7A5010", "activationBkgColor": "#FAEEE8", "activationBorderColor": "#D99A82", "sequenceNumberColor": "#FFFDF9"}}}%%
sequenceDiagram
  autonumber
  actor Author as 作者
  participant Desktop as 桌面端 PC Core
  participant Phone as Android 端（v0.8.405）
  Author->>Desktop: 开启服务并生成至少 32 位设备令牌
  Author->>Phone: 填写地址与令牌完成配对
  rect rgb(238, 242, 252)
    Note over Phone,Desktop: 远程任务
    Phone->>Desktop: 提交蒸馏、增强创作、翻译或本地模型代理
    Desktop-->>Phone: 推送进度、指标与断线重放事件
  end
  rect rgb(250, 243, 228)
    Note over Phone,Desktop: 正文同步
    Phone->>Desktop: 回传正文修订
    alt 版本冲突
      Desktop->>Author: 确认保留本机或采用远端
    else 无冲突
      Desktop-->>Phone: 静默合并
    end
  end
```
## 核心功能

### 1. 创作、增强写作与阅读

- **书架与平行分支**：支持多书管理、实时搜索、回收站与平行分支。封面按需异步加载并自动缓存。
- **7 角色模型分配**：对齐 `v0.8.405`，支持为「作者模型、结构编辑、文体编辑、世界模型、摘要模型、演绎模型、翻译模型」分别指定模型并按预设优先级自动回退。
- **流式续写与断线恢复**：正文流式输出，思考过程单独折叠；内置连接中断自动退避恢复与故障诊断状态展示。支持重新生成、多候选切换、选区改写、撤回回滚和右侧锚点轨跳转。
- **写作计划（Writing Plan）**：支持生成、修订与审阅结构化写作计划，并自动注入提示词上下文。
- **气泡自修改（Bubble Self-Revision）**：对单条生成回复执行带硬校验的定向修订与差异对比确认，支持断点续跑。
- **增强创作（Enhanced Writing）**：内置 5 阶段增强创作流水线与创意 NPC 推理，提升复杂情节推进与人物一致性。
- **双栏编辑、长文分页与阅读翻译**：宽屏下支持码字机与正文编辑器并排协作，共享草稿和自动保存；内联查找替换支持 `Ctrl+F`、`Esc`、大小写切换和命名单步撤销。阅读器与正文编辑页共享排版参数（仅阅读器与正文预览保留两字符首行缩进），支持虚拟化段落滚动、后台全文检索和快捷键（`[`/`]`/`Ctrl+F`/`Esc`）。翻译工作台对齐 `v0.8.405` 分块策略，并支持术语表（Translation Glossary）。

### 2. 世界设定、风格库与提示词编排

- **世界工作台与循证蒸馏 v2**：集中管理当前书设定、人物、世界书词条与事件，支持跨书「共享宇宙」与公共人物卡库。内置 Evidence-First Distillation v2（循证蒸馏 v2）与断点续跑引擎，可从长篇正文中增量提取证据并生成补丁。
- **结构化全局预设与 AI 味审查规则**：基于 `ui.ForStore` 管理结构化全局预设与第 9 分类「AI 味审查规则」，支持启停、排序和作用域控制。
- **405 提示词编译器与回看**：按 Android `v0.8.405` 规则编译提示词块与 `task:writing-pov` 视角边界，每次请求保留快照供「提示词回看」核对。
- **风格库（Style Library）**：支持 8 维度可断点续跑的文风学习，以及 Skill 与 Style 导入转换和可视化管理（`stylelibview`）。
- **参考资料**：导入 `.txt` / `.md` 时自动识别 UTF-8、UTF-16 和 GB18030，支持整篇或区间注入；共享资料按文档拆分加密存储，按需加载。
- **PC Core、任务中心与诊断**：内置可开关的 HTTP 服务（局域网 / Tailscale，≥32 位令牌鉴权），提供 `/v1/health`、`/v1/launcher/health`、`/v1/events*`、`/v1/distillation/*`、`/v1/body-sync/*`、`/v1/tombstones`、`/v1/writing/enhanced/*`、`/v1/translations/tasks*` 与 `/v1/local-llm/*` 端点。侧边栏集成统一后台任务中心（`taskrun`），运行时提供崩溃转储（crash dump）、诊断事件日志导出和「存储与用量」KV Cache 命中率图表。

### 3. 模型服务商

设置页支持配置内置或自定义服务商，同一服务商可管理多套独立 API 凭据。API Key 仅保存在系统凭据库中，导出备份时自动剔除；支持连接测试、模型列表拉取和搜索筛选。

| 协议 | 支持能力 |
|---|---|
| OpenAI 兼容接口 | Chat Completions 及常见国内/自建端点，支持思考深度、工具调用降级重试和用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用及 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持自适应思考、缓存断点和国内预设端点 |
| Gemini | 原生 REST 协议，支持显式缓存（带 TTL）、思考档位和用量统计 |

### 4. 数据安全、备份和更新

- **加密存储、分页正文与分片对话**：书稿、分页正文（超过内联页上限自动分页）、分片对话（`ProjectChatRef`，增量尾部写入）、封面、删除墓碑和共享资料均采用 AES-256-GCM 加密与原子写入，未修改分页跳过重写。密钥缺失或文件损坏时直接报错，不覆盖原数据。
- **兼容 Android 的流式备份**：支持单书 JSON、批量导出、纯文本正文和全量存档。导出统一采用兼容 Android `v0.8.405` 的 `gzip+base64` JSON 格式（`formatVersion = 1`）；导入同时兼容压缩与明文 JSON，逐本流式写入，失败自动回滚。
- **应用内更新与主题**：启动后静默检查 GitHub Release（可在设置中关闭），支持镜像回退、`MZ` 校验与原子替换安装。内置 6 套浅/深色主题并支持跟随系统切换。

## 目录结构

```text
main.go                      窗口、菜单、密钥环和 PC Core 启动
assets/                      内嵌产品图标（icon-1024.png）
cmd/installer/               Windows 安装程序入口
docs/                        架构、设计、开发与状态文档
internal/core/               Layer 1：零 UI 依赖核心领域层（13 个包）
  archive/                   流式 JSON 存档和声明式设置合并
  backup/                    全量存档编排和事务回滚
  diagnostics/               异步任务诊断环形缓冲
  distill/                   循证蒸馏 v2（Evidence-First Distillation）
  enhance/                   增强创作 5 阶段流水线与 NPC 推理
  llm/                       多协议 LLM 客户端、故障分类与流式恢复
  models/                    数据模型、7 角色路由、术语表、写作计划与风格库模型
  pccore/                    PC Core HTTP 服务、客户端与补丁引擎
  prompts/                   提示词库、405 编译器与 POV 解析
  revision/                  气泡自修改提示、分块与硬校验
  store/                     加密存储、分页正文、分片对话、草稿日志与墓碑
  taskrun/                   统一后台任务注册表与槽位控制
  workflow/                  世界刷新、长期规则、文风学习、导入转换等无 UI 工作流
internal/engine/             Layer 2：零 UI 编排引擎层
  runtime/                   生成管线、流式恢复、提示词装配、角色路由与任务运行时
  workspace/                 书籍打开/保存事务、备份、分页缓存、封面与崩溃转储
internal/app/                Layer 3：薄 App 壳、域控制器与 MyGo 响应式图
  bookinfoview/              Layer 4：16 个纯 Props 驱动的独立视图子包
  branchesview/
  corpusview/
  libraryview/
  paletteview/
  promptsview/
  readerview/
  settingsview/
  sidebarview/
  skillsview/
  stylelibview/
  translationview/
  universeview/
  usagechart/
  worldview/
  writerview/
  testdata/                  视图测试样例数据
internal/design/             主题、调色板、排版令牌与封面
internal/kit/                共享原生控件、图标、样式、菜单和顶栏
internal/plaintext/          共享纯文本编辑层
internal/textutil/           文本处理辅助
internal/filedialog/         内置文件选择器
internal/install/            安装路径、快捷方式、注册表和卸载
internal/installer/          Windows 安装向导界面
internal/updater/            GitHub Release 竞速更新引擎
internal/version/            版本和产品信息
scripts/frthink/             Python 工作流工具
  arch.py / arch_budget.json 4 层架构边界与耦合棘轮守卫
  checks.py                  格式、构建、vet、lint 与测试门禁
  installer.py / release.py  安装包构建与 GitHub Release 发布
  tests/                     工作流脚本自身的单元测试
```

## 构建和测试

环境要求：**Go 1.27.3**、**MyGo `v1.0.0-beta.15`**、Python 3.12+（推荐通过 `uv` 运行工作流脚本）、`Task`、`golangci-lint` v2、`gofumpt`。

```sh
task arch                                       # 架构边界与耦合棘轮检查
task fast                                       # 增量检查变更包（日常开发循环）
task quick                                      # 全量格式、构建、vet、lint 与测试（无缓存）
task check                                      # 全量门禁 + 交叉编译 Linux/macOS
go test ./... -count=1                          # 直接运行全部测试（Windows 环境省略 -race）
uv run python -m scripts.frthink installer      # 构建 Windows 便携版和安装包（dist/windows-amd64/）
```

## 致谢和许可证

界面结构、交互设计和提示词体系源自 Fr33 开发的 Frthink（包名 `com.frthink.app`，原版署名 `Power by Fr33`，[frthink.com](https://frthink.com)），版权归 Fr33 所有。本仓库原创代码和文档采用 [MIT 许可证](LICENSE)，版权归 Reylumina 所有；第三方依赖遵循各自许可证。
