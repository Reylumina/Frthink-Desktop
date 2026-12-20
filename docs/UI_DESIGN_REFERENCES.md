# UI 设计规范、组件体系和动效调研汇总

> 状态说明：本文件是设计调研与参考存档，不是 Frthink Desktop 的当前实现规范。当前实现以 `docs/DESIGN.md`、`docs/STATUS.md` 和代码为准。

> 覆盖 17 个前端设计规范、组件库、动效原语和可视化工具，按**五大类别**分门别类提炼**配色体系、字体层级、留白规范、核心交互模式**四项核心维度，并在文末汇总可直接落地的跨项目工程基线。

---

## 总览矩阵

| 类别 | 资源 | 样式定位 | 核心关注点 |
| :--- | :--- | :--- | :--- |
| **AI 设计规范和评审** | [anthropics/skills (`frontend-design`)](https://github.com/anthropics/skills) | 设计思维和反模式约束 | 极端鲜明的视觉基调、破格排版、禁止 AI 模板套路 |
| | [pbakaus/impeccable](https://github.com/pbakaus/impeccable) | 多工具设计词汇表和静态检查 | OKLCH 着色中性色、防卡片套卡片、分级审计（P0 至 P3） |
| **样式系统和图标** | [Tailwind CSS v4](https://github.com/tailwindlabs/tailwindcss) | 原子化 CSS 引擎（`@theme`） | OKLCH P3 广色域、4px 基准步进、CSS-first 令牌 |
| | [daisyUI](https://github.com/saadeghi/daisyui) | Tailwind 语义主题和 CSS 组件 | 单属性 `data-theme` 切换、35 套主题、结构圆角令牌 |
| | [Tabler Icons](https://github.com/tabler/tabler-icons) | 开源矢量图标库（6,000 余个） | 24×24 网格、2px 圆角描边、`currentColor` 继承 |
| **原语、命令面板和组件库** | [Radix Primitives](https://github.com/radix-ui/primitives) | **完全无样式**无障碍原语 | FocusScope、RovingFocus、DismissableLayer、Portal |
| | [cmdk](https://github.com/pacocoursey/cmdk) | **完全无样式**命令菜单 | `⌘K` 模糊搜索、Vim 键位、异步过滤、`--cmdk-list-height` |
| | [shadcn/ui](https://github.com/shadcn-ui/ui) | 源码复制式组件（Radix 和 Tailwind） | 成对语义 Token、OKLCH 变量、`--radius` 派生体系 |
| | [Mantine](https://github.com/mantinedev/mantine) | 全功能 React 组件和 Hooks 库 | 10 阶色板、Spotlight 命令面板、完备布局和交互 Hooks |
| **动效和微交互** | [App Animation](https://zacharyzhang.com/blog/app-animation) | 跨端连续过渡实战教程 | 8 种连续过渡模式、防重影时序、仅用 GPU 合成属性 |
| | [UI Moments](https://github.com/guanmo-ai/ui-moments) | 触感微交互陈列馆（MIT） | 可中断弹簧物理（$k$/$\zeta$）、1:1 直接操纵手势 |
| | [Magic UI](https://github.com/magicuidesign/magicui) | 高表现力营销动效组件（150 余个） | 光束/流光/跑马灯、动态文本、`useSpring` Dock 放大 |
| | [Sonner](https://github.com/emilkowalski/sonner) | 有主见的堆叠式 Toast 通知 | 抛弃 `@keyframes` 改用可中断 `transition`、手势滑动关闭 |
| | [Vaul](https://github.com/emilkowalski/vaul) | **无样式**原生手感抽屉 | 1:1 跟手拖拽和惯性接管、iOS 曲线、背景景深缩放 |
| **数据可视化、仪表盘和工作台** | [Tremor](https://github.com/tremorlabs/tremor) | 仪表盘和 KPI 卡片组件 | 4 级仪表盘字阶、`tabular-nums`、趋势语义色、`Tabs` 联动 |
| | [Recharts](https://github.com/recharts/recharts) | React 声明式 SVG 图表库 | SVG 渐变、`ResponsiveContainer`、`activeDot`、`Brush` 缩放 |
| | [Storybook](https://github.com/storybookjs/storybook) | 组件隔离开发和状态工作台 | 状态矩阵、`Controls` 实时调参、`play` 交互测试、a11y 审计 |

---

## 一、AI 设计规范和审美评审

### 1. `anthropics/skills`：`frontend-design`
- **定位**：要求模型在编码前先完成 Design Thinking（明确目标、选定鲜明基调、梳理记忆点），以独立设计工作室水准产出避免“AI 味”的前端界面。
- **配色体系**：
  - 强调**高占比主色和锐利强调色**，反对保守、均分的多色调色板。
  - 使用 CSS 自定义属性锁定主题一致性；通过网格渐变（gradient meshes）、噪点/颗粒纹理、几何底纹和多层半透明营造质感。
  - **禁用清单**：明确禁止“白底紫蓝渐变”等典型 AI 模板配色。
- **字体层级**：
  - **禁用清单**：明确禁止 **Inter、Roboto、Arial 及系统默认字体**，并警惕模型在避开上述字体后再次收敛到 **Space Grotesk** 等次级默认字体。
  - 主张**鲜明展示字体（Display）和精致正文字体（Body）**配对，通过明显的字阶跃迁拉出强层级。
- **留白规范**：
  - 打破千篇一律的多栏 SaaS 卡片流，鼓励**非对称布局、元素重叠、斜向视觉流、破格元素（grid-breaking）**。
  - 留白取向必须极端明确：要么采用**充裕负空间**，要么采用**高度受控的高密度排版**。
- **核心交互模式**：
  - 反对全页面零散抖动；将动效集中于高冲击力时刻，例如**一次精心编排的首屏加载**（配合 `animation-delay` 错峰显现）和关键滚动触发，优先纯 CSS 方案。

### 2. `pbakaus/impeccable`（Impeccable）
- **定位**：多工具 AI 设计词汇表和确定性反模式检查框架（支持 Claude Code / Cursor / Copilot / Codex）。
- **配色体系**：
  - 强制使用感知均匀的 **`oklch(lightness% chroma hue)`**。
  - **严格禁用纯黑 `#000000` 和纯白 `#ffffff`**；中性色须向品牌色相微调着色（极低彩度约 `0.005 至 0.01`）。
  - 色彩投入策略三档：克制型（强调色表面积 ≤ 10%）、投入型（单一高饱和色承载 30% 至 60%）、全沉浸型。
  - 正文和占位符对比度 **≥ 4.5:1**（大字号 ≥ 3:1）；有色表面次级文字须基于背景/前景色调色，**禁用纯灰（flat gray）**；阴影须有真实方向偏移，禁用零偏移廉价发光。
- **字体层级**：
  - 通过 `overused-font` 规则拦截无品牌依据的默认字（Inter、Roboto、Fraunces、Plus Jakarta Sans 等）。
  - **产品/工具界面**：反对对标题使用流体 `clamp()`，主张固定 `rem` 字阶和紧凑比例（**1.125 至 1.2**），单个调校良好的无衬线字族即可覆盖全场景。
  - 移动端输入框和正文设定 **16px 最低字号**（防 iOS Safari 自动缩放）；正文行宽 **65 至 75ch**；大号展示字距收紧下限约 **`-0.04em`**；数据数字强制 `tabular-nums`。
- **留白规范**：
  - 基于 **4px / 8px** 步进尺度建立间距 Token，组内紧凑、组间疏朗（标题上方留白 > 下方留白）。
  - 改布局前先做**眯眼测试（squint test）**检验视觉层级。
  - **严格禁止**：“卡片套卡片永远是错的”，反对均等尺寸的“圆角图标、标题和正文”卡片阵和套路化 Hero 指标块。
- **核心交互模式**：
  - **分层动效时长**：即时反馈 **100 至 150ms**、常规状态 **150 至 300ms**（产品 UI 常取 150 至 250ms）、浮层/视图切换 **300 至 500ms**、刻意编排的焦点入场 **500 至 800ms**；退出须快于进入。
  - 推荐自然减速曲线 **`cubic-bezier(0.16, 1, 0.3, 1)`**，只对 `transform`/`opacity` 做动画，强制支持 `prefers-reduced-motion`。
  - **工作流指令（`/impeccable <command>`）**：`init` / `document` / `extract`（上下文和 `DESIGN.md` 提取）、`audit`（P0 至 P3 分级审计）、`critique`（可用性启发式评分）、`polish` / `distill` / `clarify` / `harden` / `bolder` / `quieter` / `live`（实时热改）等。

---

## 二、样式系统、主题和图标

### 3. Tailwind CSS（v4, `tailwindlabs/tailwindcss`）
- **配色体系**：
  - 默认调色板改用 **`oklch(L C H)`**（Display P3 广色域）。
  - 内置 **22 个色系** × **11 个色阶**（`50` 至 `950`），通过 `--color-*` 命名空间自动生成颜色工具类，底层基于 `color-mix()` 原生支持透明度修饰（如 `bg-brand-500/40`）。
- **字体层级**：
  - 通过 `--font-*`、`--text-*`、`--text-*--line-height` 等变量管理 **13 级默认字号阶梯**：`text-xs` (`0.75rem`/12px, 行高 `1rem`)、`text-sm` (`0.875rem`/14px, `1.25rem`)、`text-base` (`1rem`/16px, `1.5rem`)、`text-lg` (`1.125rem`/18px, `1.75rem`) 直至 `text-9xl` (`8rem`/128px, 行高 `1`)。
- **留白规范**：
  - 单一比例基数 **`--spacing: 0.25rem`（4px）**，所有间距/宽高类动态输出 `calc(var(--spacing) * N)`（如 `p-4` = `1rem` = 16px）。支持 `--radius-*` 统一圆角。
- **核心交互模式**：
  - **CSS-first `@theme`**：直接在 CSS 中用 `@theme { ... }` 声明令牌，同时导出原生 CSS 变量和工具类。
  - 状态变体：`hover:` 在 v4 默认包裹 `@media (hover: hover)` 防止移动端黏滞悬停；`focus-visible:` 仅响应键盘聚焦；`active:` 处理按压反馈；支持命名分组 `group-hover/name`、`aria-*:` 和 `data-*:`。

### 4. daisyUI（`saadeghi/daisyui`）
- **配色体系**：
  - 基于 OKLCH 的语义化令牌：品牌色（`primary`、`secondary`、`accent`）、中性和表面层级（`neutral`、`base-100`、`base-200`、`base-300`）、状态色（`info`、`success`、`warning`、`error`），均成对配置 `--color-*-content` 前景色确保对比度。
  - 内置 **35 套开箱即用主题**（`light`、`dark`、`nord`、`dracula`、`dim` 等）。
- **字体层级**：
  - 文本颜色自动继承 `--color-base-content`，原生兼容 `@tailwindcss/typography` 的 `prose` 类。
  - 控件内置字号阶梯（如按钮 `btn-xs` 11px、`btn-sm` 12px、`btn-md` 14px、`btn-lg` 18px、`btn-xl` 22px）。
- **留白规范**：
  - 结构令牌（v5）：`--radius-box`（大容器）、`--radius-field`（中控件）、`--radius-selector`（小控件）；`--size-field` / `--size-selector`（默认 `0.25rem`）、`--border`、`--depth`（立体阴影开关）、`--noise`（噪点纹理开关）。
  - 按钮高度由 `calc(var(--size-field) * 乘数)` 计算：`btn-xs` 24px / `btn-sm` 32px / `btn-md` 40px / `btn-lg` 48px / `btn-xl` 56px。
- **核心交互模式**：
  - 通过单属性 **`data-theme="theme-name"`** 在根节点或局部子节点一键切换主题。
  - 提供零 JS 的 `theme-controller` 主题切换器，以及基于原生 `<details>` / Popover API / 隐藏 checkbox 的 CSS-only 交互组件（`collapse`、`dropdown`、`swap`）。

### 5. Tabler Icons（`tabler/tabler-icons`）
- **配色体系**：
  - Outline 图标默认 `fill="none"`、`stroke="currentColor"`，自动继承父级文字颜色并响应亮暗主题和悬停状态。提供 **Outline（5,200 余个）** 和 **Filled（1,000 余个）** 双风格，总计 **6,000 余个** 图标。
- **字体层级**：
  - SVG 默认 `24×24`；与文本混排时推荐 Flex/Grid `align-items: center` 和 `gap`，或在行内流设置 `vertical-align: -0.125em` 做光学对齐。Tabler UI 默认 `--icon-size: $font-size-base * $line-height-base`。
- **留白规范**：
  - 统一 **24×24 像素网格**（`viewBox="0 0 24 24"`），内置占位边界路径和安全边距防贴边裁切，默认居中 **2px 描边**。
- **核心交互模式**：
  - 统一使用 `stroke-linecap="round"` 和 `stroke-linejoin="round"`；支持通过 CSS 或组件 props（如 `size` 和 `stroke`，轻量 UI 常用 `1.5`）动态调整尺寸和线宽。

---

## 三、无头原语、命令面板和组件库

### 6. Radix Primitives（`radix-ui/primitives`）
- **配色 / 字体 / 留白规范**：**完全无样式（Unstyled）**，不包含任何内置颜色、字体、间距或圆角 Token。通过暴露 `data-state="open" | "closed"`、`data-disabled` 等属性供外部绑定样式，并支持 `asChild`（`<Slot>`）将行为无包装合并至子元素。
- **核心交互模式**：
  - 完整 WAI-ARIA 语义和角色映射。
  - `FocusScope`（模态内 Tab 焦点锁定和关闭后焦点恢复）、`RovingFocus`（工具栏/菜单栏方向键循环和 Type-ahead 预输入定位）。
  - `DismissableLayer`（统一处理 `Escape` 和层外点击，支持多层堆栈仅关顶层）、`Portal`（挂载至 `body` 防裁切）、`useControllableState`（统一受控和非受控状态）。

### 7. cmdk（`pacocoursey/cmdk` / `dip/cmdk`）
- **配色 / 字体 / 留白规范**：**完全无样式（Zero CSS）**，通过稳定属性选择器暴露结构和状态：`[cmdk-root]`、`[cmdk-input]`、`[cmdk-list]`、`[cmdk-group-heading]`、`[cmdk-item]`、`[data-selected="true"]`、`[data-disabled="true"]`、`[cmdk-hidden]`。唯一内置布局变量为动态列表高度 **`--cmdk-list-height`**（用于平滑高度过渡）。
- **核心交互模式**：
  - 组合式 API（`<Command.Dialog>` 基于 Radix Dialog 构建，自动获得 Portal 和 Focus Trap）。
  - 支持 `ArrowUp`/`ArrowDown`/`Enter`/`Escape` 和 `loop` 循环，默认开启 **`vimBindings`**（`Ctrl N/J/P/K`）。
  - 内置 `command-score` 模糊搜索和排序，支持 `shouldFilter={false}` 接入服务端异步检索或虚拟列表，以及 `useCommandState` 细粒度订阅。

### 8. shadcn/ui（`shadcn-ui/ui`）
- **定位**：基于 Radix Primitives、`cmdk` 和 Tailwind CSS 的源码复制式组件集合。
- **配色体系**：
  - 成对语义 CSS 变量（表面色和 `-foreground` 前景色）：`--background`/`--foreground`、`--card`/`--card-foreground`、`--popover`/`--popover-foreground`、`--primary`/`--primary-foreground`、`--secondary`、`--muted`、`--accent`、`--destructive`，以及 `--border`、`--input`、`--ring`。
  - 新版默认采用 OKLCH，通过 `:root` 和 `.dark` 类切换亮暗主题。
- **字体层级**：
  - `--font-sans` 和 `--font-mono` 变量；官方排版类示例：`h1` (`text-4xl font-extrabold tracking-tight`)、`h2` (`text-3xl font-semibold border-b pb-2`)、`h3` (`text-2xl font-semibold`)、`p` (`leading-7 [&:not(:first-child)]:mt-6`)。
  - `Kbd` 组件：`h-5 min-w-5 rounded-sm px-1 text-xs font-medium bg-muted text-muted-foreground`；`CommandShortcut`：`ml-auto text-xs tracking-widest text-muted-foreground`。
- **留白规范**：
  - 根圆角 **`--radius`**（常见 `0.5rem` 或 `0.625rem`），内层通过 `calc(var(--radius) - 2px)` 派生。
  - `DialogContent` 默认 **`p-6`（24px）**；`CommandInput` `h-11 py-3`、`CommandList` `max-h-[300px]`、`CommandGroup` `p-1`、`CommandItem` `px-2 py-1.5`。
- **核心交互模式**：继承 Radix Primitives（焦点陷阱、Portal、ARIA）和 `cmdk`（`⌘K` 唤起受控 `CommandDialog` 和键盘导航）。

### 9. Mantine（`mantinedev/mantine`）
- **配色体系**：
  - 基于 Open Color 的 **10 阶色板（`0` 至 `9`）**，通过 `MantineProvider` 生成 `--mantine-color-*-*` 变量；语义 Token 含 `--mantine-color-body`、`--mantine-color-text`、`--mantine-color-dimmed`；原生支持 `light`/`dark`/`auto`（`data-mantine-color-scheme`）。
- **字体层级**：
  - `--mantine-font-family`（系统无衬线栈）和 `--mantine-font-family-monospace`（用于 `Code`/`Kbd`）。
  - 5 档字号 `xs` 至 `xl`（`0.75rem` 至 `1.25rem`）和对应行高（全局默认 `1.55`）；`h1` 至 `h6` 字号 `2.125rem`（34px）至 `0.875rem`（14px），统一 `font-weight: 700`。
- **留白规范**：
  - Spacing 刻度：`xs` 10px、`sm` 12px、`md` 16px、`lg` 20px、`xl` 32px；Radius 刻度：`xs` `0.125rem` 至 `xl` `2rem`（默认 `0.5rem`）。
  - 交互控件提供 `compact-*` 紧凑变体（如 `compact-sm` 高 26px、`compact-md` 高 30px）；`Modal` / `Spotlight` 默认 `padding="md"`（16px）。
- **核心交互模式**：
  - `@mantine/spotlight` 开箱支持 `mod K` 命令面板、查询高亮和空态提示。
  - `@mantine/hooks` 提供 `use-hotkeys`、`use-disclosure`、`use-focus-trap`、`use-uncontrolled` 等完整状态和无障碍原语。

---

## 四、动效和微交互

### 10. `zacharyzhang.com/blog/app-animation`（跨端连续过渡教程）
- **配色 / 字体 / 留白规范**：**由宿主应用决定**。仅约定：迷你栏展开时底层页面**变暗 30% 并缩放到 `0.94`**；禁止对 `font-size`、`padding`、`margin`、`width`、`height` 做动画；字号变化应复用同一节点并通过 `transform` 等比缩放；网格重排跨行元素须行尾退、行首入（禁止斜穿）。
- **核心交互模式**：
  - **8 种连续过渡模式（a 至 h）**：页面导航、卡片展开、迷你栏展开、搜索和筛选（Command Palette）、数据摘要展开、控件展开面板、标签栏切换（前导边先动、尾随边滞后）、布局重排。
  - **曲线和时长**：快起慢止 **`cubic-bezier(.32, .72, 0, 1)`** 或平台原生 spring；移动端全屏展开 **450 至 700ms**、抽屉 **350 至 500ms**、胶囊切换 **400 至 450ms**；**桌面端统一缩短 1/3**（键盘触发更短）。
  - **防重影和错峰**：旧内容在前 **30%** 内淡出，新内容在位移过 **50% 至 55%** 后淡入；列表错峰间隔 **20 至 50ms**（面板子项 **25ms**）；`prefers-reduced-motion` 下移除位移/缩放，仅保留约 **150ms** 淡入淡出。

### 11. `guanmo-ai/ui-moments`（UI Moments）
- **配色 / 字体 / 留白规范**：**无全局统一规范**，每个自包含演示组件按场景独立定义样式（涵盖控件、手势和色彩工具如 *Hue Orbit*）。
- **核心交互模式**：
  - 强调**可中断非线性弹簧物理（刚度 $k$、阻尼 $c$/$\zeta$）**和**直接操纵（Direct Manipulation）**：按住拖拽时按指针坐标 1:1 实时计算，松手瞬间从中断态衔接弹簧结算。
  - 典型原语：棘轮阻尼旋钮（*DetentDial*）、长按防误触（*HoldToConfirm*）、流体开关（*InkSwitch*）、滚轮步进器（*Odometer Stepper*）、滑动确认、弹性弦、吸附网格、果冻方块。

### 12. Magic UI（`magicuidesign/magicui`）
- **配色体系**：兼容 shadcn/ui CSS 变量并支持明暗主题；部分特效内置默认色：`border-beam` / `animated-beam` 默认 **`#ffaa40` → `#9c40ff`**，`shimmer-button` 默认黑底白光，`rainbow-button` 使用 `--color-1..N` 变量。
- **字体层级**：继承宿主 Tailwind 和 `--font-sans`；提供 `text-animate`（按字/词/行拆分动画）、`number-ticker`（视口数字滚动）、`typing-animation`、极光/渐变文本等动态排版组件。
- **留白规范**：继承 `--radius: 0.5rem`；`marquee` 默认 `--gap: 1rem`；`dock` 默认 `iconSize: 40`、`iconMagnification: 60`、`iconDistance: 140`；`bento-grid` 支持跨行跨列并在窄屏折叠为单列。
- **核心交互模式**：结合 CSS Keyframes（`--duration`、`--speed`）和 Motion（`useSpring`、`inView` 触发），包含离屏暂停动画循环优化。典型参数：`blur-fade`（`0.4s`, `blur: 6px`）、`border-beam`（`6s`）、`marquee`（`40s` 线性无限滚动）、`dock`（鼠标距离驱动弹簧放大）。

### 13. Sonner（`emilkowalski/sonner`）
- **配色体系**：内置 `--gray1` 至 `--gray12` 和 `--normal-bg`/`--normal-border`/`--normal-text`，支持 `data-sonner-theme="light" | "dark"`；开启 `richColors` 后提供 Success / Info / Warning / Error 语义色板。
- **字体层级**：继承宿主 `font-family`，内部区分标题和描述文本层级。
- **留白规范**：精确几何常量：宽 **`356px`**、最多显示 **`3` 条**、堆叠间距 **`14px`**、桌面视口边距 **`24px`**、移动端（`< 600px`）边距 **`16px`**、默认圆角 **`8px`**、容器 `z-index: 999999999`。
- **核心交互模式**：
  - **可中断过渡**：放弃 `@keyframes`，使用 `transition: transform 400ms ease, opacity 400ms ease`，高频触发不跳变。
  - 默认驻留 **`4000ms`**、卸载缓冲 **`200ms`**、滑动关闭阈值 **`45px`**；内置 **`Alt T`** 快捷键聚焦通知栈和 `aria-live` 播报。

### 14. Vaul（`emilkowalski/vaul`）
- **配色 / 字体规范**：**无样式设计（由宿主决定）**，常见遮罩设为 `rgba(0,0,0,0.4)`，提供 `Drawer.Title` 语义容器。
- **留白规范**：整体由宿主控制，`constants.ts` 定义核心空间常量：顶部视口偏移 **`WINDOW_TOP_OFFSET = 26px`**、缩放背景圆角 **`BORDER_RADIUS = 8px`**、嵌套抽屉位移 **`NESTED_DISPLACEMENT = 16px`**（部分版本 `22px`）。
- **核心交互模式**：
  - **两段式原生手感**：拖拽期（Pointer Down）通过 `translateY` **1:1 零缓动跟手**（超界施加橡皮筋阻力）；释放期（Pointer Up）按 **`cubic-bezier(0.32, 0.72, 0, 1)`（`0.5s`）** 动量接管。
  - 结合位移比例 **`CLOSE_THRESHOLD`（`0.25` / `0.5`）** 和轻拂速度 **`VELOCITY_THRESHOLD = 0.4`** 判定关闭；支持 `snapPoints` 多档吸附、`shouldScaleBackground` 景深缩放、`SCROLL_LOCK_TIMEOUT = 500ms` 滚动防误触，底层继承 Radix Dialog 焦点陷阱和 `Escape` 关闭。

---

## 五、数据可视化、仪表盘和组件工作台

### 15. Tremor（`tremorlabs/tremor`）
- **配色体系**：
  - 定义 `tremor` / `dark-tremor` 语义命名空间（`brand`、`background`、`border`、`ring`、`content`）。
  - 图表默认 9 色序列（映射 Tailwind `-500`）：`blue`、`emerald`、`violet`、`amber`、`gray`、`cyan`、`pink`、`lime`、`fuchsia`。
  - `BadgeDelta` 趋势语义色：`increase` 默认 `emerald`、`decrease` 默认 `rose`、`unchanged` 为 `gray`（支持 `isIncreasePositive={false}` 反转）。
- **字体层级**：
  - 4 级仪表盘专用字阶：`tremor-label`（12px/16px）、`tremor-default`（14px/20px）、`tremor-title`（18px/28px）、`tremor-metric`（30px/36px）。
  - KPI 数值强制配合 **`tabular-nums`** 防止实时刷新抖动。
- **留白规范**：卡片常用 **`p-6`（24px）**，圆角 `0.375rem`/`0.5rem`/`9999px`；栅格使用 `gap-4`/`gap-6`；卡片内标题和指标间距 `mt-2`，指标和图表间距 `mt-4`，图表显式定高（如 `h-72`、`h-80`）。
- **核心交互模式**：新版采用本地源码复制模式（Recharts、Tailwind 和 Radix UI），通过 `Tabs` 切换指标维度，`valueFormatter` 和 `onValueChange` 响应图表数据点选中，通用提示复用 Radix Tooltip。

### 16. Recharts（`recharts/recharts`）
- **配色体系**：通过 `<Line>`/`<Bar>`/`<Area>` 的 `stroke` 和 `fill` 指定色值，支持 SVG `<defs><linearGradient>` 引用渐变；`<Tooltip>` 提供 `contentStyle`、`wrapperStyle`、`itemStyle`、`labelStyle` 四槽样式定制。
- **字体层级**：`XAxis`/`YAxis` 通过 `tick={{ fontSize: 12, fill: '#333' }}` 配置刻度文本；`Legend` 支持 `formatter` 定制字号颜色；`Tooltip` 区分 `labelStyle` 和 `itemStyle`。
- **留白规范**：`<ResponsiveContainer>` 依赖 `ResizeObserver`（父元素须有明确宽高）；图表默认 `margin={{ top: 5, right: 5, bottom: 5, left: 5 }}`（加入 `<Brush>` 时需增大 `margin.bottom` 至约 `30`）；`XAxis`/`YAxis` 支持 `padding` 防止首尾数据点贴边裁切。
- **核心交互模式**：悬停 `Tooltip`（默认过渡约 `400ms`）、`activeDot` 悬停圆点高亮、入场动画（`isAnimationActive` / `animationDuration` 常见 `1500ms`），以及 `<Brush>` 区间拖拽缩放和平移。

### 17. Storybook（`storybookjs/storybook`）
- **配色体系**：通过 `create({ base: 'light' | 'dark', ... })` 定制工作台主题（`colorPrimary`、`colorSecondary`、`appBg`、`appContentBg`、`textColor`）；`Backgrounds` 插件支持工具栏一键切换明暗画布背景。
- **字体层级**：Manager/Docs 提供 `fontBase`（默认 `"Nunito Sans", sans-serif`）和 `fontCode`（`monospace`）；`<Typeset />` 块以 `s1 至 s3`（12/14/16）、`m1 至 m3`（20/24/28）、`l1 至 l3`（32/40/48）展示字号体系。
- **留白规范**：`parameters.layout` 提供三种画布留白模式：**`'padded'`**（默认外围 `1rem`/16px）、**`'centered'`**（居中）、**`'fullscreen'`**（零内边距铺满）；`Viewport` 插件验证多设备断点留白。
- **核心交互模式**：**Stories 状态矩阵**覆盖全变体和边界态；**Controls 面板**依据 `args`/`argTypes` 实时调参；**`play` 函数**自动回放点击/输入/悬停并断言；**`@storybook/addon-a11y`** 基于 `axe-core` 实时审计对比度和 WCAG 合规性。

---

## 六、跨资源横向提炼：可直接落地的工程基线

综合以上 17 个资源的高频共识，实际项目可直接采用以下四条硬性基线：

1. **配色基线**
   - 统一采用 **`oklch()`** 定义调色板和语义变量（`background` / `foreground`、`base-100..300` / `content`、`muted`、`accent`、`destructive`）。
   - **禁止纯黑 `#000` 和纯白 `#fff`**，中性灰向品牌色相微调着色（chroma `0.005 至 0.01`）；**禁止白底紫蓝渐变**；正文和占位符对比度 ≥ `4.5:1`。
2. **字体基线**
   - 避开无品牌依据的 **Inter / Roboto / Arial**；工具/桌面应用采用紧凑固定 `rem` 字阶（`1.125 至 1.2`）和单一无衬线字族，营销页可配对表现力展示字体。
   - 数据/KPI 数值强制 **`tabular-nums`**；移动端输入字号 ≥ **`16px`**；正文行宽控制在 **`65 至 75ch`**。
3. **留白基线**
   - 以 **`4px`（`0.25rem`）** 为唯一比例基数；圆角采用根变量 `--radius` 派生（容器 `calc(var(--radius))`、内层 `-2px`、小控件 `-4px`）。
   - 弹窗/卡片内边距取 **`24px`（`p-6`）**，紧凑控件/列表项取 **`px-2 py-1.5`**；坚持**组内紧凑、组间疏朗**，禁止**卡片套卡片**。
4. **交互和动效基线**
   - **只对 `transform` 和 `opacity` 做动画**，严禁对布局几何属性和 `font-size` 做动画。
   - 优先使用**可中断 `transition` 和弹簧物理**，退出快于进入；跨端统一参考曲线 **`cubic-bezier(0.32, 0.72, 0, 1)`**（iOS/连续过渡）和 **`cubic-bezier(0.16, 1, 0.3, 1)`**（产品 UI 减速）；桌面端时长比移动端**缩短 1/3**（常规 150 至 250ms）。
   - 全流程内置 **WAI-ARIA、Focus Trap / RovingFocus、`prefers-reduced-motion`（退化为 ~150ms fade）**，并用 Storybook `play` 和 `axe-core` 做状态矩阵和无障碍回归。

### 推荐组合链路（`Skill → Component → Style → Animation → Chart → Done`）
- **规范和评审**：`frontend-design`（立意破局）、`impeccable`（`audit` / `polish` 质检）
- **组件和无障碍底座**：`Radix Primitives` 和 `cmdk`（或直接使用 `shadcn/ui` / `Mantine`）
- **样式和图标**：`Tailwind CSS v4` 和 `daisyUI`（若需快速多主题）、`Tabler Icons`
- **动效和反馈**：`Sonner`（Toast）、`Vaul`（Drawer）、`Magic UI`（展示动效）、`app-animation` / `ui-moments` 物理原则
- **图表和验证**：`Recharts`、`Tremor`（KPI/仪表盘）、`Storybook`（状态矩阵和 a11y 门禁）
