# Frthink Desktop

![Platform](https://img.shields.io/badge/Platform-Windows_10%2F11%20%7C%20macOS%20%7C%20Linux-black?style=flat-square)
[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)

**Frthink Desktop** 是基于 Go 与 [MyGo](https://github.com/egoist/mygo) 构建的桌面端长篇小说创作工作台，支持 Windows 安装包分发以及 macOS / Linux 编译运行。

## 1. 创作与阅读

- **书架与项目分支**：多书项目管理、回收站与书名搜索，支持为同一书稿创建平行分支隔离正文与对话；书架采用按视口裁剪的虚拟滚动列表。
- **流式续写与多版本切换**：支持流式生成正文与独立折叠的思考过程；对话回复默认折叠，点击可展开或收起，码字机回复、折叠预览与用户气泡共享统一的 12–20 pt 正文字号与字体；右侧锚点轨支持平滑弹簧跳转与悬停预览；同一轮指令可重新生成并切换候选版本，支持选区改写、撤回与回滚。
- **快捷指令与语料收集库**：支持在写作设置中配置可开关的聊天快捷指令并在输入框上方一键插入；语料收集库支持粘贴文本、按标签检索及从当前书对话气泡增量提取语料。
- **阅读与翻译**：阅读器支持目录跳转、全文搜索、书签与独立的阅读字号/行距/段距调节；翻译工作台支持分段对照与长文分页加载。
- **主题与排版**：内置 6 套浅/深色桌面主题与系统/浅色/深色三合一外观切换，支持独立配置「界面字体」与「阅读字体」。

## 2. 世界与提示词编排

- **世界工作台**：管理当前书的世界设定、角色、世界书词条与事件，支持挂接跨书「共享宇宙世界书」。
- **本地参考资料**：支持导入 `.txt` / `.md` 资料（自动识别 UTF-8 / UTF-16 / GB18030 编码），按整篇或指定起止字符区间注入上下文。
- **稳定前缀编排**：按固定 14 段顺序组装上下文，将变化频率较低的设定与规则前置；历史消息支持单条标记「仅发摘要 / 不发送」、隐藏历史 AI 回复，并在提示词回看面板中展示实际发送内容。
- **分层提示词与规则**：支持全局写作预设、可开关技能、单书写作规则与长期规则归纳；支持写作 Agent（`AgentProfile` / `SkillProfile` 绑定）与修改/世界观审批门控。
- **PC Core 局域网 / Tailscale 联动**：内置可开关 HTTP 服务（32+ 位设备令牌鉴权），支持 Android（`v0.8.227` / `v0.8.236`）连接执行重型蒸馏（`/v1/distillation/*`）、事件重放（`/v1/events/replay`）与正文同步/正文锁保护（`/v1/body-sync/*`）。
- **KV Cache 与任务诊断**：按稳定前缀编排配合多协议缓存统计，在「存储与用量」展示全局 KV Cache 命中率；支持增量草稿日志恢复与 `Frthink-任务诊断.json` 导出。

## 3. 模型供应方

在设置页配置服务地址、API Key 与模型，内置的五个初始服务商默认锁定不可删除，可按需新增并删除自定义服务商，支持分别指定创作模型、翻译模型与摘要模型：

| 供应方 / 协议 | 说明 |
|---|---|
| OpenAI 兼容接口 | 支持 Chat Completions 与常见国内/自定义兼容服务端点，支持思考深度配置与用量统计 |
| OpenAI Responses | `/v1/responses` 协议，支持推理摘要、工具调用与 4xx 参数兼容降级 |
| Anthropic Messages | `/v1/messages` 协议，支持自动切换国内预设端点、思考过程与缓存命中统计 |
| Gemini | 原生 REST 协议，支持思考配置与用量统计 |

## 4. 数据与存储

- **本地加密存储**：单书工作区（`payload.json` 与正文分页）使用 `AES-256-GCM` 加密保存，密钥缺失或文件损坏时返回错误而不覆盖原数据。
- **存档与文本互通**：支持 `.frthink` 归档导入与导出，支持 UTF-8 / UTF-16 / GB18030 文本导入及 `.txt` 导出。

## 5. 构建与安装

### 环境要求

- Go 1.27 及以上
- Windows 10/11（安装包构建需 PowerShell）

### 编译与测试

```sh
gofmt -l internal main.go
go vet ./...
go build -o dist/windows-amd64/Frthink.exe .
go test ./... -count=1
```

交叉编译检查：

```sh
GOOS=linux GOARCH=amd64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

构建 Windows 安装程序（输出 `dist/windows-amd64/FrthinkSetup.exe`）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-installer.ps1
```

## 致谢与许可证

灵感与部分提示词体系源自 Fr33 开发的 [Frthink](https://frthink.com)（`Power by Fr33`），原应用及原版提示词版权归原作者 Fr33 所有。
