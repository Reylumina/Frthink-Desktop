# Frthink Desktop

<p align="center">
  <img src="assets/icon-1024.png" alt="Frthink Desktop 图标" width="128" height="128">
</p>

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27.3-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是一款长篇小说创作工作台，基于 **Go 1.27.3** 与 **[MyGo](https://github.com/egoist/mygo) v1.0.0-beta.15** 原生保留模式 UI（无 WebView），对齐 Android 版 Frthink **v0.8.405**（包名 com.frthink.app）的数据格式、提示词体系与核心创作工作流。Windows 提供安装包和便携版，macOS 和 Linux 也可编译运行。

## 架构概览

项目采用由 `.golangci.yml`（`depguard`）和 `scripts/frthink/arch.py` 强制约束的 **4 层单向架构**：

```mermaid
%%{init: {"flowchart": {"curve": "linear"}}}%%
flowchart TB
  subgraph Entry ["入口"]
    direction LR
    main(["主程序启动<br/>窗口、菜单、密钥环、PC Core"]):::ink
  end

  subgraph AppLayer ["第三层 应用外壳"]
    direction LR
    app("应用外壳<br/>域控制器、命令面板、响应式状态"):::cobalt
  end

  subgraph ViewLayer ["第四层 纯视图、设计系统"]
    direction TB
    views("十七个纯视图子包<br/>只接收属性，独立可测"):::evergreen
    kit("共享原生控件<br/>菜单、顶栏、样式"):::evergreen
    design("设计系统<br/>六套主题、排版、封面"):::evergreen
  end

  subgraph EngineLayer ["第二层 编排引擎"]
    direction TB
    runtime("运行时<br/>生成管线、断点续跑<br/>流式恢复、角色路由、演绎"):::ochre
    workspace("工作区<br/>开书、保存事务、备份<br/>分页缓存、崩溃转储"):::ochre
  end

  subgraph InfraLayer ["基础设施"]
    direction TB
    support("更新、文件选择、安装卸载<br/>纯文本编辑、文本工具<br/>版本信息、内嵌图标"):::neutral
  end

  subgraph CoreLayer ["第一层 核心领域（十四个零界面包）"]
    direction LR
    coreData("数据、模型<br/>数据模型、加密存储<br/>模型客户端、提示词编译"):::terracotta
    coreOps("存档、协作<br/>存档、备份、PC Core<br/>工作流、后台任务"):::terracotta
    coreAI("写作、蒸馏、演绎<br/>诊断、气泡修订<br/>增强创作、循证蒸馏、自由演绎"):::terracotta
  end

  main --> app
  app --> views
  app --> runtime
  app --> workspace
  app -.-> support
  runtime --> coreData
  runtime --> coreOps
  runtime --> coreAI
  workspace -.-> coreData
  workspace -.-> coreOps

  classDef ink fill:#F0EBE1,stroke:#8C7F6B,stroke-width:1.5px,color:#2A2520;
  classDef cobalt fill:#EDF3FD,stroke:#8DADE6,stroke-width:1.5px,color:#1C3F96;
  classDef evergreen fill:#ECF5EF,stroke:#85BEA0,stroke-width:1.5px,color:#1B5A3B;
  classDef ochre fill:#FAF3E3,stroke:#D6B574,stroke-width:1.5px,color:#77500E;
  classDef terracotta fill:#FBEFE9,stroke:#D6977D,stroke-width:1.5px,color:#8A3416;
  classDef neutral fill:#F3EFE6,stroke:#C4B9A8,stroke-width:1.5px,color:#4A4238;

  style Entry fill:#F9F6F0,stroke:#E5DCCD,stroke-width:1px,color:#4A4238
  style AppLayer fill:#F4F8FE,stroke:#D5E3F8,stroke-width:1px,color:#1C3F96
  style ViewLayer fill:#F3F9F5,stroke:#D3E8DA,stroke-width:1px,color:#1B5A3B
  style EngineLayer fill:#FCF8EE,stroke:#EFE1C4,stroke-width:1px,color:#77500E
  style CoreLayer fill:#FCF4F0,stroke:#F1D9CE,stroke-width:1px,color:#8A3416
  style InfraLayer fill:#F9F6F0,stroke:#E5DCCD,stroke-width:1px,color:#4A4238
  linkStyle default stroke:#B3A895
```

发起创作请求时，程序先注入当前写作计划与上下文，再按 Android v0.8.405 规范解析视角与提示词块顺序，经预算裁剪后发送给模型；流式响应支持断线自动恢复与故障诊断，结果实时渲染到界面并防抖加密落盘：

```mermaid
flowchart TB
  subgraph Row1 ["请求、编排、模型"]
    direction LR
    input(["创作指令"]):::ink --> mode{{"创作模式"}}:::ochre
    mode -->|普通续写| context("加载写作计划并装配上下文"):::cobalt
    context --> compile("编译提示词，解析视角、块顺序"):::neutral
    compile --> model("调用多协议模型客户端"):::terracotta
    model --> stream("处理流式事件，诊断故障"):::terracotta
  end

  subgraph Row2 ["增强、修订、落盘"]
    direction LR
    enhance("增强创作五阶段<br/>检索、提纲、推演、初稿、盲评"):::evergreen --> writer("渲染创作页<br/>多候选切换、提示词回看"):::evergreen --> save("防抖保存并加密落盘"):::ocean
    revision("气泡自修改<br/>分句装箱、引号数字保护<br/>删改不超过六成"):::terracotta --> diff("差异预览、版本守卫"):::terracotta --> writer
    snapshot("保留请求快照<br/>供提示词回看"):::evergreen
  end

  Row1 -->|流式结果| Row2

  classDef ink fill:#F0EBE1,stroke:#8C7F6B,stroke-width:1.5px,color:#2A2520;
  classDef cobalt fill:#EDF3FD,stroke:#8DADE6,stroke-width:1.5px,color:#1C3F96;
  classDef ochre fill:#FAF3E3,stroke:#D6B574,stroke-width:1.5px,color:#77500E;
  classDef neutral fill:#F3EFE6,stroke:#C4B9A8,stroke-width:1.5px,color:#4A4238;
  classDef terracotta fill:#FBEFE9,stroke:#D6977D,stroke-width:1.5px,color:#8A3416;
  classDef evergreen fill:#ECF5EF,stroke:#85BEA0,stroke-width:1.5px,color:#1B5A3B;
  classDef ocean fill:#EAF3F9,stroke:#86BAD2,stroke-width:1.5px,color:#0F536F;

  style Row1 fill:#F4F8FE,stroke:#D5E3F8,stroke-width:1px,color:#1C3F96
  style Row2 fill:#F3F9F5,stroke:#D3E8DA,stroke-width:1px,color:#1B5A3B
  linkStyle default stroke:#8C7F6B,stroke-width:1.4px
```

增强创作在普通生成之外再经过事前检索、场景提纲、初稿、两轮修订与双向盲评；发散模式下会并发推演最多四名出场角色，结果随对话一并归档：

```mermaid
flowchart TB
  subgraph Row1 ["事前、事中"]
    direction LR
    lookup("检索资料并构思场景提纲"):::cobalt --> npc("发散模式可选<br/>并发推演最多四名出场角色"):::ochre
    npc --> draft("生成初稿<br/>满血文风、续写保护"):::ochre
  end

  subgraph Row2 ["事后"]
    direction LR
    revise("两轮修订<br/>事实校对、文风润色"):::evergreen --> vote{"双向盲评择优"}:::ochre
    vote -->|胜出| out(["落稿或存为候选版本"]):::ocean --> fix("气泡自修改<br/>差异预览、版本守卫"):::terracotta
  end

  Row1 -->|初稿、推演简报| Row2

  classDef cobalt fill:#EDF3FD,stroke:#8DADE6,stroke-width:1.5px,color:#1C3F96;
  classDef ochre fill:#FAF3E3,stroke:#D6B574,stroke-width:1.5px,color:#77500E;
  classDef evergreen fill:#ECF5EF,stroke:#85BEA0,stroke-width:1.5px,color:#1B5A3B;
  classDef ocean fill:#EAF3F9,stroke:#86BAD2,stroke-width:1.5px,color:#0F536F;
  classDef terracotta fill:#FBEFE9,stroke:#D6977D,stroke-width:1.5px,color:#8A3416;

  style Row1 fill:#F4F8FE,stroke:#D5E3F8,stroke-width:1px,color:#1C3F96
  style Row2 fill:#F3F9F5,stroke:#D3E8DA,stroke-width:1px,color:#1B5A3B
  linkStyle default stroke:#8C7F6B,stroke-width:1.4px
```

循证蒸馏把逐字引文作为唯一证据来源，快速蒸馏与重型蒸馏共享同一套证据校验与补丁产物：

```mermaid
flowchart LR
  subgraph Row1 ["证据、蒸馏"]
    direction TB
    source[("正文、参考资料")]:::neutral --> evidence("逐字引文校验<br/>长度、唯一性、正文哈希"):::cobalt
    evidence --> quick("快速蒸馏<br/>28 字段断点，最多三次请求"):::ochre
    evidence --> heavy("重型蒸馏<br/>多产物工作区、绑定校验"):::ochre
  end

  subgraph Row2 ["校验、落库"]
    direction TB
    patch("汇总补丁、统计"):::evergreen --> review("证据核验、人工复核"):::evergreen --> world[("写入世界书、人物卡、事件卡")]:::ocean
  end

  Row1 -->|候选补丁| Row2

  classDef neutral fill:#F3EFE6,stroke:#C4B9A8,stroke-width:1.5px,color:#4A4238;
  classDef cobalt fill:#EDF3FD,stroke:#8DADE6,stroke-width:1.5px,color:#1C3F96;
  classDef ochre fill:#FAF3E3,stroke:#D6B574,stroke-width:1.5px,color:#77500E;
  classDef evergreen fill:#ECF5EF,stroke:#85BEA0,stroke-width:1.5px,color:#1B5A3B;
  classDef ocean fill:#EAF3F9,stroke:#86BAD2,stroke-width:1.5px,color:#0F536F;

  style Row1 fill:#F9F6F0,stroke:#E5DCCD,stroke-width:1px,color:#4A4238
  style Row2 fill:#F3F9F5,stroke:#D3E8DA,stroke-width:1px,color:#1B5A3B
  linkStyle default stroke:#8C7F6B,stroke-width:1.4px
```

Android 端连接 PC Core 后，可将重型蒸馏、增强创作、翻译任务与本地模型代理交由桌面端执行。两端同时修改正文并发生冲突时，由作者确认保留哪一侧：

```mermaid
flowchart TB
  subgraph Row1 ["配对、会话"]
    direction LR
    author(["作者"]):::ink --> service("开启 PC Core 服务<br/>生成至少 32 位设备令牌"):::cobalt
    service --> pair("Android 填写地址、令牌<br/>完成配对"):::cobalt
  end

  subgraph Row2 ["任务、同步"]
    direction LR
    submit("Android 提交远程任务<br/>蒸馏、增强创作、翻译或本地模型代理"):::ochre --> push("桌面端推送进度、指标<br/>支持断线重放事件"):::ochre --> sync("Android 回传正文修订"):::evergreen --> conflict{"是否版本冲突？"}:::ochre
    conflict -->|是| ask("作者确认<br/>保留本机或采用远端"):::terracotta
    conflict -->|否| merge("桌面端自动合并并回执"):::evergreen
  end

  Row1 -->|配对完成| Row2

  classDef ink fill:#F0EBE1,stroke:#8C7F6B,stroke-width:1.5px,color:#2A2520;
  classDef cobalt fill:#EDF3FD,stroke:#8DADE6,stroke-width:1.5px,color:#1C3F96;
  classDef ochre fill:#FAF3E3,stroke:#D6B574,stroke-width:1.5px,color:#77500E;
  classDef evergreen fill:#ECF5EF,stroke:#85BEA0,stroke-width:1.5px,color:#1B5A3B;
  classDef terracotta fill:#FBEFE9,stroke:#D6977D,stroke-width:1.5px,color:#8A3416;

  style Row1 fill:#F4F8FE,stroke:#D5E3F8,stroke-width:1px,color:#1C3F96
  style Row2 fill:#F9F6F0,stroke:#E5DCCD,stroke-width:1px,color:#4A4238
  linkStyle default stroke:#8C7F6B,stroke-width:1.4px
```
## 核心功能

### 1. 创作、增强写作、阅读与翻译

- **书架与平行分支**：支持多书管理、实时搜索、回收站与平行分支。封面按需异步加载并自动缓存。
- **7 角色模型分配**：对齐 v0.8.405，支持为「作者模型、结构编辑、文体编辑、世界模型、摘要模型、演绎模型、翻译模型」通过下拉选择器或自定义输入分别指定模型，并按优先级自动回退。
- **流式续写与断线恢复**：正文流式输出，思考过程单独折叠；内置 5 档退避恢复（`1s → 2s → 4s → 8s → 15s`）与故障诊断横幅（支持一键复制报错）。支持重新生成、多候选切换、气泡就地编辑/续写/翻译、消息上下文模式（`正常发送` / `仅发摘要` / `不发送`）、选区改写、撤回回滚和续写锚点定位跳转。
- **写作计划（Writing Plan）**：支持生成、原地修补、单阶段增删与标题/占比编辑，并在发送请求时注入本轮用户提示尾部。
- **气泡自修改（Bubble Self-Revision）**：对单条生成回复注入只读参考上下文执行定向修订，内置跨批 60% 删除上限校验、差异对比弹窗与后台运行状态条。
- **增强创作（Enhanced Writing）**：内置 5 阶段增强创作流水线、创意 NPC 推演与禁用词汇扫描，支持在结果区展开「初稿 vs 修订」对照。
- **双栏编辑、长文分页与阅读翻译**：宽屏下支持码字机与正文编辑器并排协作，共享草稿和自动保存；内联查找替换支持 Ctrl+F、Esc、大小写切换和命名单步撤销。阅读器支持多书签管理、可见翻章与段落步进、续写锚点跳转和虚拟化滚动。翻译工作台采用 400 码点智能断句切分、长词优先术语表（注入系统提示尾部），并提供「译文管理」页签（纯文本导出、手动导入译文及远端托管翻译任务控制）。

### 2. 世界设定、风格库、自由演绎与提示词编排

- **世界工作台、循证蒸馏 v2 与素材归纳**：集中管理当前书设定、人物卡（含别名、对白示例与自定义词条）、人物关系、主线线索、世界书词条（含 405 演绎触发设置）与事件卡；支持跨书「共享宇宙」（含快捷跳转至预设/技能/文风/语料）与公共人物卡库。内置快速循证蒸馏 v2、多产物重型蒸馏（4 种分析预设、人物上限与逐项冲突裁决弹窗）、P32–P34 全书人物去重以及剧情事件/仿写模板独立素材归纳。
- **自由演绎 / 世界模拟（Roleplay）**：完整的 18 动作协议与导演硬结算引擎（组件白名单、关系净和/边界、候选事实、角色离线日程自动调度、剧情弧阶段流转、角色话题回写、时间锁未处理事件确认、跨时段后台 NPC 互动与世界书演绎触发挂载）；原生桌面界面涵盖演出舞台（支持本地场景背景图与差分立绘渲染、5 类内嵌组件、重演与版本切换、分支存档）、手机私聊/群聊/朋友圈、地图移动与演绎配置，并采用 AES-256-GCM 加密存储及 `.frthink` v1/v2 无损互通。
- **结构化全局预设、AI 味审查与禁用词汇**：启动即生效默认合规创作守则与规则迁移，支持结构化全局预设、第 9 分类「AI 味审查规则」以及逗号/换行批量管理的「禁止词汇」。
- **405 提示词编译器与回看**：按 Android `v0.8.405` 14 槽顺序编译提示词块、必注 `task:writing-pov` 叙事视角与 `task:continuation-anchor` 续写锚点，每次请求保留快照供「提示词回看」核对。
- **风格库（Style Library）**：支持 8 维度可断点续跑的文风学习、新建空白文风、搜索过滤、可编辑对比范例，以及 Skill / 文风导入转换。
- **参考资料**：导入 `.txt` / `.md` 时自动识别 UTF-8、UTF-16 和 GB18030，支持整篇或区间注入；共享资料按文档拆分加密存储，按需加载。
- **PC Core（服务端与远端客户端）、任务中心与诊断**：内置可开关的 HTTP 服务端（局域网 / Tailscale，≥32 位令牌鉴权），完整接线 `/v1/distillation/*`（含暂停/恢复/删除与能力绑定）、`/v1/writing/enhanced/*`、`/v1/translations/tasks*`、`/v1/local-llm/*`（断线续跑）、`/v1/body-sync/*` 与 `/v1/tombstones`；同时支持在设置页配置连接远端 PC Core、发现 `core-local/` 本地模型与控制远端托管任务。侧边栏集成可停止/清空的统一后台任务中心（`taskrun`），设置页内置诊断事件列表查看器、诊断导出、崩溃日志（`last_crash.txt`）查看清除以及 KV Cache 命中率图表。

### 3. 模型服务商

设置页支持配置内置或自定义服务商，同一服务商可管理多套独立 API 凭据。API Key 仅保存在系统凭据库中，导出备份时自动剔除；支持连接测试、模型列表拉取和搜索筛选。

| 协议 | 支持能力 |
|---|---|
| OpenAI 兼容接口 | Chat Completions 及常见国内/自建端点，支持思考深度、工具调用降级重试和用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用及 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持自适应思考、缓存断点和国内预设端点 |
| Gemini | 原生 REST 协议，支持显式缓存（带 TTL）、思考档位和用量统计 |

### 4. 数据安全、备份和更新

- **加密存储、分页正文与分片对话**：书稿、分页正文（超过内联页上限自动分页）、分片对话（`ProjectChatRef`，增量尾部写入）、自由演绎存档（`roleplay-archive.raw.json`）、封面、删除墓碑和共享资料均采用 AES-256-GCM 加密与原子写入，未修改分页跳过重写。密钥缺失或文件损坏时直接报错，不覆盖原数据。
- **兼容 Android 的流式备份**：支持 `.frthink` / `.json` 单书与全量存档、批量导出和纯文本正文（`.txt` 自动剥离 Markdown 格式）。导出统一采用兼容 Android `v0.8.405` 的 `gzip+base64` JSON 格式（`formatVersion = 1`），无损保留 7 角色模型、写作计划、术语表、证据事实与自由演绎存档；导入同时兼容压缩与明文 JSON，逐本流式写入，失败自动回滚。
- **应用内更新与主题**：启动后静默检查 GitHub Release（可在设置中关闭），支持镜像回退、MZ 校验与原子替换安装。内置 6 套浅/深色主题并支持跟随系统切换。

## 构建和测试

环境要求：**Go 1.27.3**、**MyGo v1.0.0-beta.15**、Python 3.12+（推荐通过 uv 运行工作流脚本）、Task、golangci-lint v2、gofumpt。

| 命令 | 说明 |
|---|---|
| `task arch` | 架构边界与耦合棘轮检查 |
| `task fast` | 增量检查变更包（日常开发循环） |
| `task quick` | 全量格式、构建、vet、lint 与测试（无缓存） |
| `task check` | 全量门禁 + 交叉编译 Linux/macOS |
| `go test ./... -count=1` | 直接运行全部测试（Windows 环境省略 `-race`） |
| `uv run python -m scripts.frthink installer` | 构建 Windows 便携版和安装包（`dist/windows-amd64/`） |

## 致谢和许可证

界面结构、交互设计和提示词体系源自 Fr33 开发的 Frthink（包名 com.frthink.app，原版署名 Power by Fr33，[frthink.com](https://frthink.com)），版权归 Fr33 所有。本仓库原创代码和文档采用 [MIT 许可证](LICENSE)，版权归 Reylumina 所有；第三方依赖遵循各自许可证。
