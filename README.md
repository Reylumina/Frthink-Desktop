# Frthink Desktop

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是一款基于 Go 1.27 与 [MyGo](https://github.com/egoist/mygo) 原生保留模式 UI（无 WebView）构建的长篇小说创作工作台，提供 Windows 安装包与便携版，同时支持在 macOS 和 Linux 上编译运行。本项目是 Fr33 开发的 Android 应用 Frthink 的桌面端实现。

## 架构概览

```mermaid
flowchart TB
  main["main.go：窗口、菜单、密钥环与 PC Core 启动"] --> app["internal/app：主壳、路由与会话协调"]
  app --> subviews["internal/app/{usagechart,promptsview,translationview,skillsview,paletteview}"]
  app --> updater["internal/updater：GitHub Release 竞速更新引擎"]
  app --> design["internal/design：主题、排版与封面"]
  app --> kit["internal/kit：原生控件、图标、样式、菜单与顶栏"]
  app --> filedialog["internal/filedialog：文件选择器"]
  app --> install["internal/install、internal/installer：安装与卸载"]
  app --> core["internal/core：零 UI 依赖核心层"]
  core --> models["models：数据模型、世界合并与语料提取"]
  core --> prompts["prompts：提示词库与 14 段稳定前缀编排"]
  core --> llm["llm：OpenAI、Responses、Anthropic、Gemini 客户端"]
  core --> store["store：AES-256-GCM 加密存储与分页正文"]
  core --> archive["archive：流式 JSON 存档与设置合并"]
  core --> backup["backup：全量备份编排与事务回滚"]
  core --> pccore["pccore：局域网 / Tailscale 服务、客户端与补丁引擎"]
  core --> diagnostics["diagnostics：异步任务诊断环形缓冲"]
```

创作请求按固定 14 段前缀组装上下文，经 Token 预算裁剪后发往模型端，流式结果实时回写界面并触发防抖落盘：

```mermaid
flowchart LR
  input["创作指令"] --> context["14 段上下文组装"]
  context --> budget["Token 预算裁剪"]
  budget --> client["协议客户端"]
  client --> stream["流式事件"]
  stream --> writer["创作页渲染"]
  writer --> save["2 秒防抖保存"]
  save --> store["加密分页存储"]
  context --> snapshot["请求快照与提示词回看"]
```

Android 端可通过 PC Core 将重型蒸馏任务委托给桌面端处理，正文发生并发冲突时由作者决定保留哪一侧：

```mermaid
sequenceDiagram
  actor 作者
  participant 桌面端 as 桌面端 PC Core
  participant 手机 as Android 端
  作者->>桌面端: 开启服务并生成 32 位设备令牌
  作者->>手机: 填写地址和令牌完成配对
  手机->>桌面端: 提交重型蒸馏任务
  桌面端-->>手机: 推送进度与断线事件
  手机->>桌面端: 回传正文修订
  桌面端->>作者: 冲突时确认保留本机或采用远端
```

## 核心功能

### 1. 创作与阅读

- **书架与平行分支**：支持多书管理、实时搜索、回收站和平行分支；封面按需异步加载并自动缓存。
- **流式续写与多版本对比**：支持流式生成正文与独立折叠思考过程，提供重新生成、多候选切换、选区改写、撤回回滚和右侧锚点轨跳转。
- **双栏编辑与超长书稿分页**：宽屏下可在码字机旁并排打开正文编辑器，共享草稿与自动保存；超长书稿默认加载末尾分页并支持按需向前展开，续写锚点以右侧留白标记呈现。
- **独立阅读与双语翻译**：正文编辑与阅读排版各自独立配置；阅读器支持虚拟化段落滚动、目录跳转、后台全文检索和译文对照，并内置双语翻译工作台。
- **人物卡抽取与语料库**：支持从单条回复直接抽取人物卡并合并到已有角色；内置快捷指令与语料收集库，支持按标签检索及从当前书对话增量提取。
- **主题外观与内存回收**：内置 6 套浅/深主题与跟随系统切换，采用统一自绘标题栏与工作台顶栏；窗口最小化或长时间后台驻留时自动释放可重建缓存并归还空闲内存。

### 2. 世界设定与提示词编排

- **世界工作台**：集中管理当前书设定、人物、世界书词条与事件，支持关联跨书「共享宇宙」和公共人物卡库。
- **参考资料管理**：导入 `.txt` / `.md` 时自动识别 UTF-8、UTF-16 与 GB18030，支持整篇或区间注入；共享资料按文档拆分加密存储，启动仅读索引、使用时按需加载。
- **稳定前缀与规则控制**：按固定 14 段顺序前置低频设定以提升 KV Cache 命中率；支持单条历史「仅发摘要 / 不发送」、全局预设、技能、长期规则归纳、Agent 审批门控和提示词回看。
- **PC Core 与用量诊断**：内置可开关 HTTP 服务（32 位以上设备令牌，支持局域网与 Tailscale），与 Android 端（`v0.8.227` / `v0.8.236`）协作完成重型蒸馏、事件重放、正文同步锁和删除墓碑同步；「存储与用量」页展示 KV Cache 命中率、分模型 Token 图表与诊断日志导出。

### 3. 模型服务商

在设置页可配置内置或自定义服务商，分别指定创作、翻译与摘要模型，并支持为同一服务商管理多套独立 API 凭据。API Key 仅保存在系统凭据库中，导出备份时自动剔除；支持连接测试、模型列表拉取和搜索筛选。

| 协议 | 支持能力 |
|---|---|
| OpenAI 兼容接口 | Chat Completions 及常见国内/自建端点，支持思考深度、工具调用降级重试与用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用及 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持自适应思考、缓存断点与国内预设端点 |
| Gemini | 原生 REST 协议，支持显式缓存（带 TTL）、思考档位与用量统计 |

### 4. 数据安全、备份与更新

- **加密存储与增量分页**：书稿数据、分页正文（超过 2 页自动分页）、封面、删除墓碑和共享资料均采用 AES-256-GCM 加密，原子写盘并跳过未修改分页；密钥缺失或文件损坏时直接报错，绝不静默覆盖原数据。
- **兼容 Android 的流式备份**：支持单书 JSON、批量导出、纯文本正文及全量存档；导出统一采用与 Android 端一致的 `gzip+base64` 压缩 JSON 格式，导入同时兼容压缩与明文 JSON，逐本流式写入并在失败时自动回滚。
- **应用内更新**：启动后静默检查 GitHub Release（可在设置关闭），支持多镜像并发回退，确认后下载 `FrthinkSetup.exe` 静默更新并重启。

## 目录结构

```text
main.go                      窗口、菜单、密钥环与 PC Core 启动
cmd/installer/               Windows 安装程序入口
internal/app/                主壳、路由、会话、内存回收与页面编排
  paletteview/               命令面板独立 UI 子包
  promptsview/               提示词回看独立 UI 子包
  skillsview/                技能工作台独立 UI 子包
  translationview/           双语翻译工作台独立 UI 子包
  usagechart/                用量图表独立 UI 子包
internal/core/               无 UI 依赖核心层
  archive/                   流式 JSON 存档与设置合并
  backup/                    全量存档编排与事务回滚
  diagnostics/               异步任务诊断事件记录
  llm/                       多协议 LLM 客户端
  models/                    数据模型、世界合并与语料提取
  pccore/                    PC Core HTTP 服务、客户端与补丁引擎
  prompts/                   提示词库与稳定前缀编排
  store/                     加密存储、分页正文、草稿日志与墓碑
internal/updater/            GitHub Release 竞速更新引擎
internal/design/             主题、调色板、排版令牌与封面
internal/kit/                共享原生控件、图标、样式、菜单与顶栏
internal/filedialog/         内置文件选择器
internal/install/            安装路径、快捷方式、注册表与卸载
internal/installer/          Windows 安装向导界面
internal/version/            版本与产品信息
assets/                      应用图标与静态资源
scripts/                     构建与发布脚本
```

## 构建与测试

环境要求：Go 1.27+、Task、`mygo` CLI、`golangci-lint` 2.x、`gofumpt`、PowerShell 7（`pwsh`）；提交前检查可通过 `lefthook` 启用。

```sh
task quick                                          # gofumpt、go vet、mygo vet、go build、golangci-lint、go test
task check                                          # quick + Linux / macOS 交叉编译
pwsh -NoProfile -File scripts/build-installer.ps1   # 构建 Windows 便携版与安装包（dist/windows-amd64/）
```

## 致谢与许可证

界面结构、交互设计与提示词体系源自 Fr33 开发的 Frthink（包名 `com.frthink.app`，原版署名 `Power by Fr33`，[frthink.com](https://frthink.com)），版权归 Fr33 所有。本仓库原创代码与文档采用 [MIT 许可证](LICENSE)，版权归 Reylumina 所有；第三方依赖遵循各自许可证。
