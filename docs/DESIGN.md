# Noctua 产品与技术架构设计方案

> **把 Calibre 的书库心脏、Legado 的内容触手、Koodo 的全端与知识流管道，全部隐形地封装进一块如纸般纯净、如光般通透的阅读器皿里。**
>
> 100% 开源 · 零付费墙 · 本地优先 · 内容与数据主权完全归用户。

---

## 1. 设计第一性原理：隐形的器皿，永恒的书本

> *"Design is not just what it looks like and feels like. Design is how it works."*

今天市面上所有的阅读工具，都在同一个地方割裂了：

- **商业旗舰（微信读书 / Kindle）**懂阅读的体面，但把你锁进封闭围墙——书不属于你、导入设限、随时下架、信息流与社交喧宾夺主。
- **开源神器（Calibre / Legado / KOReader / Koodo）**把自由还给了你，却把几十个按钮、正则输入框、格式角标、数据库表格堆到你的脸上，让你觉得自己不是在读书，而是在驾驶战斗机。

**Noctua 的答案不是“给工程师工具贴一层复古滤镜”，而是彻底的减法与重构：**

1. **书是唯一的主角，软件必须消失（Zero-Chrome Reading）**
   不画多余的插画、不贴仿古印章、不做廉价拟物纸纹、不堆砌视觉噪音。界面唯一存在的意义，是在你翻开书的那一瞬间安静退场，让文字、留白与光线接管屏幕。
2. **后台是引擎，前台是安静的艺术品（Complexity Inside, Simplicity Outside）**
   Calibre 级的万册书库管理、格式互转、元数据刮削，Legado 级的开放书源与正文净化，Koodo 级的多云同步与知识流导出——全部像精密机械表芯一样藏在表盘之下。普通读者日常零感知，极客掀开引擎盖拥有 100% 掌控权。
3. **从体验反推技术，而不是拿技术迁就体验**
   选择纯 Go 内核 + MyGo（原生系统外壳 + GPU 绘制）+ Astro，不是为了堆叠时髦名词，而是为了兑现三个不可妥协的体验底线：**毫秒级冷启、120Hz 物理跟手翻页、印刷级中文排版**。

### 四大能力基因的取舍矩阵

| 参考对象 | 架构角色 | 取其精华（核心纳入） | 坚决舍弃（彻底剔除） |
| --- | --- | --- | --- |
| **微信读书** | 体验与精读标杆 | 出版级中文排版、顺滑翻页与听书手感、无打扰划线批注、防剧透 AI 精读 | 封闭书城、上传数量限制、打卡弹窗、强社交喧闹 |
| **Calibre** | 书库心脏（底层引擎） | 统一个人图书馆、一书多格式聚合、元数据自动补全、格式互转、全文索引、OPDS 私有书库 | 2000 年代工程驾驶舱界面、繁琐手动流程 |
| **Legado** | 内容触手（源与净化） | 开放内容源协议（本地/OPDS/RSS/网页长文/规则源）、安全沙箱、TXT 智能分章、多级正文净化、追更与换源 | 内置侵权书源（严格守住纯引擎合规红线）、粗糙割裂的单端体验 |
| **Koodo Reader** | 全端与知识流管道 | 全平台覆盖、30+ 格式兼容、零付费墙多云同步（WebDAV/S3/iCloud/网盘/自托管）、知识库导出、插件化 TTS/词典/OCR | 移动端书籍上限、同步付费墙、Electron 臃肿内存占用 |

---

## 2. 视觉语言、信息架构与交互美学

**彻底告别过往版本的复古书斋皮肤**，建立一套纯粹、克制、经得起十年审视的**现代光学与印刷美学体系（Modern Optical & Editorial Craft）**。

### 2.1 视觉语言：现代光学材质 × 当代印刷工艺

- **中性画廊壳层，让封面成为唯一的色彩**
  - 应用外壳采用极净中性色调：浅色模式为通透纯白与极淡暖灰分层（`#FFFFFF` / `#F7F7F5`），暗色模式为深邃曜石黑（`#0A0A0B` / `#141416`）。
  - 书库不抢任何颜色——每一本书的封面带着真实装帧比例与柔和光学接触阴影陈列，封面本身就是空间的色彩。点开某本书时，背景仅从书封主色汲取一丝极低饱和的**环境折射微光（Ambient Tint）**，克制呼吸。
- **液态玻璃浮层（Liquid Glass）**
  - 顶栏、底栏、划线胶囊、听书浮条采用当代光学玻璃材质（macOS 26+ / iOS 调用系统原生玻璃容器，Windows / Linux / Android 由 GPU 着色器等效渲染）：内容在玻璃之下柔和滚动、边缘自带发丝高光与微妙折射，零生硬黑框切割。
- **五张光学级阅读纸面（拒绝廉价皮肤市场）**
  不塞给用户二十套粗糙皮肤，只以 APCA 感知对比度精准校准五张久读不累的纸面：
  1. **晴空纸（Pure Paper）**：`#FDFDFB` 底 + `#1A1A1A` 字 —— 日光下如高克重道林纸般清朗。
  2. **象牙纸（Soft Ivory）**：`#F5F1E8` 底 + `#23201B` 字 —— 室内灯光长时沉浸最舒缓。
  3. **松烟绿（Sage Mist）**：`#E3F0E3` 底 + `#1E2A20` 字 —— 低饱和柔绿护眼纸面，长时阅读舒缓视疲劳。
  4. **静谧灰（Quiet Slate）**：`#252629` 底 + `#CFCFD4` 字 —— 低对比弱光防眩晕。
  5. **深邃黑（True Night）**：`#000000` 底 + `#C4C4C8` 字 —— 深夜与 OLED 零漏光。
  *(墨水屏设备自动切换为高对比零阴影纯黑白模式。)*
- **印刷级中文排版即产品灵魂**
  - **开箱即艺术品**：内置 3 套出版级排印预设（「经典文学·宋体」「现代精读·黑体」「典籍竖排」），默认参数即达到精装书水准，同时保留高级排版微调入口。
  - **严格遵循现代中文排印工艺**：标点挤压、行首行尾避头尾禁则、**光学边距对齐（Optical Margin Alignment，标点微悬于版心外缘使左右边缘如刀切般平直）**、中西文与数字自动 1/6 em 呼吸间距、诗文/引文/脚注版式识别、中/西/等宽三段式字体回退链、强制覆写劣质出版商 CSS。
  - **化腐朽为神奇**：任何杂乱的 TXT、网页长文或连载章节，在 Noctua 中打开的瞬间都会静默净化重排，呈现出精装出版物的版面质感。

### 2.2 信息架构：开阔画布、悬浮双页书卡与右侧悬浮工具列

桌面端（macOS 原生 SwiftUI 与 Web 端）摒弃笨重的常驻左侧大侧栏，采用源自微信读书网页版并经乔布斯级克制提纯的**「开阔雾面画布 + 悬浮圆角双页书卡 + 右侧悬浮圆形工具列」**空间架构；移动端保持原生底部 `TabView` 与沉浸单页手势：

| 空间 / 入口 | 桌面端呈现（macOS SwiftUI / Web） | 移动端呈现（iOS / Android） |
| --- | --- | --- |
| **首页与书库（Home / Library）** | 极净浅雾画布（`#F4F5F7` / 暗色 `#161618`），顶部居中品牌与超大圆角搜索胶囊（即 `⌘K` 全局检索），右上角极简文字导航（`首页 \| 书架 \| 思绪 \| 导入 \| 工作台`），下方 4 列纯白大圆角精装书卡 + 2×2 分组文件夹卡；一书一格、拖入静默入库 | 原生底部 Tab（正在读 / 书库 / 思绪）+ 3 列实体书封网格与 2×2 分组卡 |
| **悬浮书页阅读器（Reader）** | 柔和低对比雾底中央托起一张**圆角双页大书卡**（亮色 `#FFFFFF` 浮于 `#F4F5F7`，暗色 `#171718` 浮于 `#1C1C1E`，松烟绿 `#E6F2E6` 浮于 `#D7E7D7`）；与书卡同宽的极简顶栏；**左封面/右简介的双页扉页**自然翻入**默认双栏实体书对页正文**（左下 `< 上一页`，右下 `下一页 >`，一键切单栏/竖排） | 全屏沉浸扉页左滑进入零干扰正文，轻点中央呼出液态玻璃顶底栏与五大 Sheet 面板 |
| **右侧悬浮圆形工具列（Right Rail）** | 紧贴书页卡片右侧外缘漂浮 7 颗克制圆形玻璃按钮（悬停显极轻文字）：`目录`、`AI 问书`、`笔记`、`听书`、`单/双栏/竖排`、`排版 A`、`纸面/日夜`；点选即在书页右侧浮出精致圆角浮层卡片（目录浮层含书内搜索、小封面、当前章高亮与 `+ 书签`） | 收敛为底部五键栏（目录 / 笔记 / 进度 / 纸面 / 排版）+ 右下角悬浮 `AI` / `听` 圆钮 |
| **思绪（Thoughts）** | 私人精装摘录集，跨书高亮与想法按时间线/书籍排布，一键导出 Obsidian / Markdown / 极简日历书摘卡 | 同源摘录流与一键分享日历书摘卡 |
| **工作台（Studio）** | 隐藏于右上角轻入口或 `⌘,` 的引擎盖空间：Legado 书源与净化调试、Calibre 批量转格式与元数据、OPDS `/opds` & `/opds/v2`、WebDAV/S3 同步与 BYOK AI 模型 | 设置页二级入口按需展开 |

### 2.3 物理手感与克制微交互

- **开书即沉浸扉页与零干扰正文**：打开书籍以优雅的沉浸扉页（封面、书名、作者、字数与极简进度）自然过渡至正文；正文页仅保留极淡的章节页眉与页码，轻点空白处呼出液态玻璃顶底栏与右下角克制悬浮的 `AI` / `听` 圆钮，翻页即自动隐去。
- **五大极简阅读抽屉（桌面原生 Popover / Inspector，移动原生 Sheet）**：
  1. **目录与检索**：顶部三段切换 `搜本书 | 目录 | AI 大纲`，高亮「当前读到」并支持直达书签；
  2. **本书笔记**：按章节分组的划线与想法清单（Mac 宽屏支持原生右侧 `.inspector` 并行对照）；
  3. **阅读进度**：`阅读进度 % | 阅读时长 | 笔记数` + 顺滑拖杆 + 「回到上次读到」回退锚点；
  4. **纸面与亮度**：五张光学纸面（含松烟绿）与亮度微调；
  5. **直观排版**：字号 `- 20 +`、边距 `小/中/大`、行距 `紧/适/松`、字体样式、首行缩进与单页/双页/滚动/竖排切换。
- **120Hz 弹簧物理动效**：封面展开、面板滑出、卷页回弹按真实弹簧物理阻尼驱动；支持平滑覆盖翻页、仿真卷页、无级滚动、古籍竖排、宽屏实体书双栏对页，以及墨水屏瞬切。
- **铅笔般精准的划线与美术馆书摘卡**：移动端支持划词放大镜，全端拖选后浮出深色磨砂液态玻璃胶囊（**复制 · 划线 · 写想法 · 书摘 · 查词 · AI 问书 · 听当前**）；点「划线」立即展开 **3 种笔触（马克笔底色 / 实线下划线 / 波浪线）× 5 种雅色（琥珀 / 珊瑚 / 松绿 / 雾蓝 / 暮紫）** 即点即换；点「书摘」一秒生成极简日历书摘卡片（大号日期 + 斜杠 + 引文 + 书名作者）并支持换模板与保存。
- **如音乐播放器般优雅的听书（TTS）**：收起为底部极轻的液态玻璃播控胶囊，正文逐句柔和跟随，系统锁屏与媒体键原生接管，眼累时闭眼无缝续听。
- **无压迫感的阅读记录**：绝不做红点催促、打卡弹窗或排行榜攀比；只在「思绪」深处安静呈现你的每日专注时长与年度阅读轨迹。

### 2.4 AI 交互哲学：不召不来，一召即懂（Quiet Intelligence）

界面上**绝不放常驻聊天侧边栏，也不放闪烁的 AI 按钮**。AI 只在阅读真正需要帮助的四个瞬间悄然现身、用完即散，且完全 **BYOK（自带任意模型 / 本地 Ollama 优先）**：

1. **页边眉批（语境释义）**：选中典故、专业术语或外文长难句点击「释义」，在页边浮现一张安静的注疏卡片，可一键收入批注。
2. **前情提要**：一本长书隔了很多天再次打开，页首浮现一行极轻提示，轻点即得 30 秒防剧透回顾，滑走即消。
3. **防剧透问书**：在书内通过 `⌘K` 提问（如“这个伏笔之前在哪出现过”），检索范围**严格截断在当前阅读进度之前**，回答附带可一键跳回原文的定位锚点。
4. **人物与脉络卡片**：随阅读进度在后台静默生长，仅在你主动展开目录抽屉时安静陈列。

---

## 3. 技术栈与软件选型

### 3.1 全端原生客户端：Apple 官方 SwiftUI + 其他平台 MyGo GPU 绘制

所有端共享同一套 **Pure Go Core（`core/*`）** 业务内核，客户端界面严格按平台给出最地道的原生体验，**绝不用自绘引擎去“仿”苹果官方 UI**：

1. **macOS / iOS / iPadOS —— 100% 苹果官方 SwiftUI（`apps/apple/`）**
   - 直接采用苹果官方 **SwiftUI**（`WindowGroup`、`NavigationSplitView`、`Settings` 场景、原生 `.glassEffect` Liquid Glass 工具栏与侧栏、原生 `.searchable`、原生 `.inspector` 工作台、原生 `ScrollView` 物理阻尼、原生中文输入法与文本选区、`AVFoundation` 听书播控、`Vision` 离线 OCR）。
   - 底层直连同一套 **Go `Noctua Core`**（内嵌启动或链接编译好的 `core/service` + `core/reader` 引擎，零逻辑重复），兼得苹果官方 100% 原生果味与全套 Calibre / Legado / Koodo / 防剧透 AI 能力。
2. **Windows / Linux / Android —— MyGo GPU 绘制客户端（`apps/client/`，`github.com/egoist/mygo`）**
   - 纯 Go `CGO_ENABLED=0` 跨平台编译，零 WebView、低内存、毫秒冷启，直接由 GPU 绘制跨端界面与核心阅读画布，并适配对应平台官方交互规范：
     - **Windows**：Win32 原生窗口/对话框/通知 + Fluent / Mica 风格与 `plugins/glass` 着色器 + **Direct3D 11**（含 WARP 回退）与 DirectWrite 渲染；
     - **Android**：`mygo.NewTabs` / `SystemStack` 原生 Material Bottom Navigation & Toolbar + `kotlin/` 原生模块（音频焦点、墨水屏低刷新模式）+ **OpenGL ES** 绘制；
     - **Linux**：GTK 4 原生窗口/门户/通知 + Adwaita 风格 + **Vulkan / OpenGL** 绘制与 Pango / FreeType 排版。

| 平台 | 客户端框架与原生外壳 | 图形后端 | 共享内核 |
| --- | --- | --- | --- |
| **macOS** | **苹果官方 SwiftUI**（`apps/apple/`：原生 `NavigationSplitView`、Liquid Glass 工具栏、原生菜单/快捷键/`Inspector`/Vision/AVFoundation） | **Metal**（SwiftUI / Core Animation + 可选阅读画布） | Pure Go `Noctua Core` |
| **iOS / iPadOS** | **苹果官方 SwiftUI**（`apps/apple/`：原生 TabView / NavigationStack、Liquid Glass 浮层、原生手势与 iCloud 协同） | **Metal** | Pure Go `Noctua Core` |
| **Windows** | **MyGo**（`apps/client/`：Win32 原生窗口/对话框 + Fluent 风格 + `plugins/glass`） | **Direct3D 11** | Pure Go `Noctua Core` |
| **Android** | **MyGo**（`apps/client/`：Material 原生 Bottom Navigation / Toolbar + `kotlin/` Native Module） | **OpenGL ES** | Pure Go `Noctua Core` |
| **Linux** | **MyGo**（`apps/client/`：GTK 4 原生窗口/门户 + Adwaita 风格） | **Vulkan / OpenGL** | Pure Go `Noctua Core` |

#### 阅读正文渲染双管线

为同时实现“流式文字的极致 120Hz 排版手感”与“重度精排书/PDF 的完整还原”，阅读画布采用可插拔双管线，对外共享同一套选区、划线、锚点与纸面主题协议：

1. **主管线 — Pure Go 出版级中文排版引擎 + MyGo GPU 直绘**：
   - 承接 **TXT、Markdown、规则书源章节、RSS/网页长文、标准流式 EPUB / FB2 / MOBI / AZW3**。
   - Go 侧完成 CJK 断行、光学边距对齐、标点挤压、分页与竖排计算；GPU 直接渲染动态字形图集、Multiply 渗透高亮与弹簧翻页动画。
2. **补充管线 — 复杂固定版式兜底**：
   - **重度 CSS 精排 EPUB / 交互式图书**：自动切换至 MyGo 系统级 `ui.WebView` 渲染，注入一致的纸面主题变量、字体与划线桥接。
   - **PDF / DjVu / 漫画（CBZ/CBR）**：按视口光栅化为高分纹理分块（Tile）送入 GPU 绘制，支持自动切白边、双栏论文分栏放大、文字层选取、文字重排（Reflow）与 OCR 挂钩。

### 3.2 落地页与 Web 端：统一采用 Astro

官网与 Web 阅读端收敛在同一个 **Astro** 工程内，共享同一套现代光学视觉系统与三空间交互逻辑：

- **落地页与文档站（SSG）**：
  - 替代现有手写 `site/`，以苹果产品页级的极简留白与超大实景排版特写讲清核心价值；零多余 JS，内置中/英 i18n、MDX 文档与 GitHub Releases 自动下载卡片。
  - 首屏直达「在线试翻一页」入口，让用户零安装感受 Noctua 的排版美学。
- **Web 阅读与书库端（Astro Islands / Hybrid）**：
  - 复用 `正在读 / 书库 / 思绪` 三空间与 `⌘K` 命令栏，以轻量 Island 承载交互，支持双模式：
    1. **联机私有云模式**：直连自托管 **Noctua Server（Go + Docker）**，打开任意浏览器即得私有版现代阅读器与书库控制台；
    2. **纯浏览器离线模式**：基于 File System Access API + IndexedDB，直接拖入本地电子书即可离线精读与导出笔记。

### 3.3 共享核心引擎：Pure Go Core

所有业务逻辑沉淀于平台无关的 Go 模块，同时驱动四个入口：

- **MyGo 全端客户端**（单机本地运行，或无缝连接远程 Noctua Server）
- **Noctua Server**（单二进制 / Docker 镜像，提供 Web API、Sync Server 与 OPDS 服务）
- **CLI / TUI**（保留现有命令行与终端自动化能力）
- **MCP Server**（供外部 AI Agent 检索书库、读取批注、补全元数据与导入文件）

---

## 4. 系统整体架构与现有底层复用

```text
┌────────────────────────────────────────────────────────────────────────────┐
│                                 表现与入口层                                 │
│  MyGo 客户端 (macOS / iOS / Win / Linux / Android)  │  Astro (官网 + Web)   │
│  官方原生壳 + NativeView(SwiftUI/Kotlin) + GPU画布   │  CLI / TUI / MCP      │
└────────────────────────────────────┬───────────────────────────────────────┘
                                     │ 本地 Go 直调  /  HTTP + SSE + Sync API + OPDS
┌────────────────────────────────────┴───────────────────────────────────────┐
│                            Noctua Core (Pure Go)                           │
│                                                                            │
│  ┌──────────────────────┐  ┌──────────────────────┐  ┌──────────────────┐  │
│  │  1. 书库心脏 (Calibre)│  │  2. 内容触手 (Legado) │  │  3. 同步与知识流  │  │
│  │  • SQLite + FTS5     │  │  • 统一 Source 接口   │  │    (Koodo)       │  │
│  │  • 一书多格式聚合     │  │  • 声明式规则沙箱     │  │  • 增量 OpLog    │  │
│  │  • 元数据静默补全     │  │  • TXT 智能分章      │  │  • 多云/WebDAV/S3│  │
│  │  • Book IR 格式互转  │  │  • 正文多级净化管道   │  │  • 知识库自动导出 │  │
│  │  • OPDS 1.2/2.0 服务 │  │  • 追更/预缓存/换源   │  │  • TTS/词典/OCR  │  │
│  └──────────────────────┘  └──────────────────────┘  └──────────────────┘  │
│                                                                            │
│  ┌──────────────────────────────────────────────────────────────────────┐  │
│  │  4. 出版级排版与安静 AI 内核                                            │  │
│  │  • CJK 光学排版引擎  • Unified Locator  • 划线思绪  • 专注阅读统计     │  │
│  │  • 防剧透 AI 问书 / 前情提要 / 页边眉批 / 人物脉络 (BYOK + Ollama)     │  │
│  └──────────────────────────────────────────────────────────────────────┘  │
└────────────────────────────────────┬───────────────────────────────────────┘
                                     │
┌────────────────────────────────────┴───────────────────────────────────────┐
│                              存储与外部生态层                                │
│  SQLite (WAL + FTS5) │ 内容寻址文件库 (SHA-256) │ 本地缓存与插件目录         │
│  WebDAV / S3 / iCloud / 网盘 / Noctua Sync │ Z-Library / WeRead / Kindle   │
└────────────────────────────────────────────────────────────────────────────┘
```

### 现有 Noctua Go 底层资产复用（只复引擎，重塑体验）

UI 视觉体系全面推倒重做，底层经过验证的纯 Go 模块直接演进复用：

| 现有模块 | 已有能力 | 在新架构中的演进定位 |
| --- | --- | --- |
| `internal/ebookmeta` | 纯 Go 读写 EPUB / MOBI / AZW3 / FB2 / DOCX / PDF 元数据与封面、ISBN 扫描 | 扩展为 **书库心脏** 的全格式元数据与 Book IR 读取底座 |
| `internal/metasource` | 豆瓣、Open Library、Goodreads、Google Books、WeRead 多源刮削与规范重命名 | 升级为入库时的**后台静默补全引擎**，同时在 Studio 保留字段级精细校对 |
| `internal/zlib` | Z-Library EAPI 镜像同步、CDN 竞速、自动代理探测、Kindle SMTP 投递 | 封装为可选内容源 Provider 与 Kindle 外部投递出口 |
| `internal/weread` | 微信读书扫码登录与 COS 直传 | 保留为 WeRead 外部设备兼容出口 |
| `desktop/service_*.go` | 本地目录扫描、任务队列、SSE 广播、自动代理、SHA-256 自更新 | 抽离为平台无关的 `core/service` 层，统一供全端与 Server 调用 |

---

## 5. 四大核心子系统详细设计

### 5.1 书库心脏（Calibre 能力层）

- **一书多格式聚合**：逻辑 `Book` 可同时绑定多个物理格式（EPUB / PDF / AZW3 / TXT）与在线追更源；支持托管目录（SHA-256 内容去重 + 规整镜像）或无侵入挂载既有文件夹。
- **静默元数据补全与万册检索**：新书拖入即在后台提取 ISBN/书名并补齐高清封面与元数据；支持书架、层级标签、丛书序号、阅读状态与 SQLite `FTS5` 毫秒级跨书全文搜句。
- **Book IR 与格式转换流水线**：
  - 读取覆盖 30+ 格式：流式（`EPUB 2/3`、`MOBI`、`AZW3`、`AZW`、`FB2`、`TXT`、`MD`、`HTML`、`RTF`、`DOCX`、`ODT`、`UMD`）与固定版式/漫画（`PDF`、`DjVu`、`CBZ`、`CBR`、`CBT`、`CB7`）。
  - 统一中间模型 **Book IR** 原生完成常用流式格式互转（如 `TXT / MOBI / AZW3 / DOCX ⇄ 标准 EPUB`）、编码探测、目录重建与繁简转换；本机若存在 `ebook-convert` / `pandoc` 可自动作为增强后端挂接。
- **开放协议与外部设备输出**：内置 **OPDS 1.2 / 2.0 Server**，直连 KOReader、静读天下与各类墨水屏；内置轻量 EPUB 目录/样式修复微工具；保留一键推 Kindle 与 WeRead 能力。

### 5.2 内容触手（Legado 能力层）

- **统一 `ContentSource` 抽象**：所有内容来源共享同一协议（`Search` / `Discover` / `GetDetail` / `GetTOC` / `GetContent`），内置 Local File、OPDS、RSS/Atom & Read-it-Later（含 Readability 网页长文正文提取）、Z-Library（可选）及声明式规则书源引擎。
- **声明式规则引擎与纯 Go 沙箱**：
  - 支持 CSS Selector、XPath、JSONPath、Regex 链式提取，提供 Legado 常见 JSON 书源结构的导入适配；
  - 规则内自定义脚本运行在纯 Go 受限 JS 沙箱（如 `goja`）中，禁用本地文件 I/O、进程调用与内网探测，强制超时与内存限额；
  - 支持自动追更、预缓存、按章节相似度**无感换源对齐进度**，以及将连载一键固化为标准 EPUB 收入本地书库。
- **TXT 流式分章与多级正文净化**：
  - 几十 MB 大 TXT 流式建立章节索引，秒开零卡顿；内置中英文卷/章规则库并支持自定义正则；
  - 多级净化管道（全局 / 按源 / 按书作用域）：空白与错位断行修复、乱码与全半角规范、OpenCC 词表级繁简转换、站点水印/插播广告正则清除。
- **严格开源合规红线**：官方仓库与发行版**零内置任何侵权书源或 DRM 破解逻辑**，仅提供开放协议规范、保留域名测试源与规则调试器。

### 5.3 全端同步与知识流管道（Koodo 能力层）

- **零付费墙分层同步引擎**：
  - **状态层（OpLog + HLC 逻辑时钟）**：书目元数据、书架、阅读进度、书签、划线、批注、阅读统计、书源与净化规则以增量日志同步；划线与批注按 UUID 做 CRDT 集合合并，多端离线编辑永不互相覆盖。
  - **资产层（SHA-256 按需拉取）**：书籍原文件与封面按内容哈希存储；移动端默认仅同步元数据与缩略封面，打开或标记离线时再按需拉取实体文件，并配本地容量配额与 LRU 清理。
  - **可选端到端加密（E2EE）**：上传至公共云盘前支持 Argon2id + AES-256-GCM / XChaCha20 客户端加密，云端不可读用户书单与笔记。
- **全存储后端支持**：WebDAV、S3 兼容存储（R2 / MinIO / OSS / S3）、iCloud（Apple 原生无缝协同）、OneDrive / Google Drive / Dropbox / 阿里云盘 / 百度网盘、SFTP / SMB、Syncthing 目录，以及 Docker 一键部署的 **Noctua Sync Server**。
- **知识流无损流出**：支持自定义模板导出 Markdown / HTML / CSV / JSON / PDF；支持静默增量写入 **Obsidian / Logseq** 本地库；通过用户自带 Token 插件对接 **Notion / Readwise / Flomo / Anki**。
- **插件化听书、词典与 OCR**：
  - TTS：系统原生离线语音 + 本地神经网络语音（Kokoro / Piper 等）+ BYOK 云端拟真语音；
  - 词典与翻译：离线 StarDict / MDX 词典 + 划词翻译 + 生词本（SM-2 间隔重复）；
  - OCR：Apple `Vision`（macOS/iOS 原生模块）/ 本地离线 Tesseract & PaddleOCR / BYOK 视觉模型。

### 5.4 出版级排版与安静 AI 精读（核心体验闭环）

- 正文排版、视觉层次、物理交互与克制 AI 规范统一遵循 **第 2 章** 确立的体验标准，并在内核层提供：
  - **排版引擎（`core/reader`）**：独立于平台渲染器的布局与断行内核，保证 macOS / iOS / Win / Linux / Android / Web 拥有一致的出版级中文排印质量；
  - **防剧透 AI 检索管线（`core/assist`）**：基于书籍章节分块与本地索引，所有问书与总结请求均以当前 `Unified Locator` 章节号作为硬性上界过滤，从机制上杜绝剧透。

---

## 6. 核心数据模型与扩展协议

### 6.1 统一文本定位锚点（Unified Locator）

确保跨设备、改字号、换格式甚至从连载源切换为本地 EPUB 后，进度与划线依然精准回落：

```json
{
  "chapter_index": 12,
  "chapter_href": "Text/ch012.xhtml",
  "epub_cfi": "/6/26!/4/18/1:24",
  "progression": 0.4285,
  "total_progression": 0.1931,
  "quote": {
    "exact": "待定位的目标句段",
    "prefix": "前导十六字上下文",
    "suffix": "后继十六字上下文"
  }
}
```

定位回落顺序：`epub_cfi` 精确命中 → `chapter_href` + 前后缀上下文指纹匹配 → 章节内 `progression` 百分比回退。

### 6.2 SQLite 核心表结构（WAL + FTS5）

| 表名 | 职责与核心字段 |
| --- | --- |
| `books` | 逻辑书籍主表：`id (ULID)`, `title`, `sort_title`, `authors_json`, `publisher`, `published_at`, `languages_json`, `series`, `series_index`, `isbn`, `description`, `rating`, `status`, `cover_hash`, `ambient_color`, `custom_meta_json`, `created_at`, `updated_at`, `deleted_at` |
| `book_files` | 一书多格式实体表：`id`, `book_id`, `format`, `sha256`, `file_size`, `local_path`, `remote_key`, `source_id`, `source_book_url`, `is_primary` |
| `collections` / `book_collections` | 书架、分组与标签多维关联 |
| `sources` | 内容源定义表：`id`, `kind (local/opds/rss/zlib/rule)`, `name`, `config_json`, `enabled`, `priority`, `health_json` |
| `chapters` | 章节目录与缓存表：`book_id`, `chapter_index`, `title`, `href`, `word_count`, `cached_hash`, `updated_at` |
| `reading_progress` | 阅读进度表：`book_id`, `device_id`, `locator_json`, `percent`, `updated_at` |
| `annotations` | 高亮、书签与批注表：`id (ULID)`, `book_id`, `kind (highlight/note/bookmark)`, `locator_json`, `end_locator_json`, `style_color`, `selected_text`, `note_markdown`, `tags_json`, `created_at`, `updated_at`, `deleted_at` |
| `reading_sessions` | 专注阅读时长流水表：`id`, `book_id`, `device_id`, `started_at`, `ended_at`, `duration_sec`, `words_read` |
| `purify_rules` | 正文净化规则表：`id`, `scope (global/source/book)`, `scope_id`, `name`, `pattern`, `replacement`, `is_regex`, `enabled`, `order_index` |
| `sync_oplog` | 增量同步变更日志：`op_id`, `hlc_ts`, `device_id`, `entity_type`, `entity_id`, `op_kind (upsert/delete)`, `payload_json`, `synced_at` |
| `books_fts` / `content_fts` | FTS5 虚拟表：书目/批注实时检索 + 按需正文全文检索 |
| `ai_context` | 防剧透 AI 缓存表：`book_id`, `up_to_chapter`, `summary_json`, `characters_json`, `updated_at` |

### 6.3 Plugin architecture

The market publishes a static `registry.json` index of metadata, package
locations and SHA-256 digests. Loading the index executes no code. An installed
plugin owns its business logic, settings, authentication and account state.

Each call starts a fresh MoeJS runtime and event loop with a 32 MiB JavaScript
memory budget, a context deadline and dynamic code generation disabled.
Relative ES modules resolve under the read-only package root. Web APIs provide
fetch, streams, URLs and cancellation. The Node file APIs mount only the
plugin's private data directory at `/data` through `os.Root`.

A separate iframe or web view renders the package's `ui/` files. The injected
`window.noctuaPlugin` bridge calls the same plugin's exports and sends events
to the embedding client. A business response with `needsAuth` asks the client
to open that plugin's UI. Core has no account form or service-specific API.

Enabled `content_source` plugins register as providers. Optional exports are
`search`, `discover`, `categories`, `getDetail`, `download`, `getTOC`,
`getChapter`, `deliver`, `lookupMetadata` and `purify`. Acquisition imports
a verified file through the normal library pipeline. Delivery exposes a
temporary copy and selected metadata. See the
[plugin contract](../plugins/noctua/README.md) for request and response shapes.

---

## 7. 仓库目录与工程结构规划

```text
noctua/
├── core/                       # 平台无关的纯 Go 核心引擎
│   ├── library/                # SQLite + FTS5 书库、多格式聚合、静默目录监听
│   ├── format/                 # Book IR、格式解析与互转、TXT 流式分章
│   ├── source/                 # ContentSource 抽象、Legado 规则沙箱、OPDS/RSS/Readability
│   ├── purify/                 # 多级正文净化与 OpenCC 繁简管道
│   ├── reader/                 # CJK 光学排版引擎、Unified Locator、翻页状态机
│   ├── sync/                   # OpLog/CRDT 同步、E2EE 与多云存储驱动
│   ├── knowledge/              # 思绪中心、Markdown/Obsidian/Anki/Readwise 导出
│   ├── assist/                 # TTS、词典、翻译、OCR、防剧透 AI 调度
│   └── server/                 # HTTP/SSE API、OPDS 1.2/2.0 Server、Sync Server
├── internal/                   # 复用的现有底层包
│   ├── ebookmeta/              # 电子书元数据与封面读写
│   ├── metasource/             # 多源元数据刮削与重命名
│   ├── zlib/                   # Z-Library EAPI 与 Kindle SMTP 投递
│   ├── weread/                 # WeRead 登录与直传投递
│   ├── config/                 # 配置与凭证边界
│   └── cli/                    # CLI / TUI / MCP 入口
├── apps/
│   ├── apple/                  # 100% 苹果官方 SwiftUI 客户端（macOS / iOS / iPadOS）
│   │   ├── Package.swift       # Swift 6 工程与多平台目标配置
│   │   └── Sources/NoctuaApp/  # 原生 NavigationSplitView、Liquid Glass、阅读器、⌘K、工作台与 Go 内核桥接
│   ├── client/                 # MyGo GPU 绘制客户端（Windows / Linux / Android）
│   │   ├── app/                # 应用状态、路由（含 Android SystemStack）与 ⌘K 命令调度
│   │   ├── design/             # 光学色板、排印预设、Liquid Glass 材质与弹簧物理参数
│   │   ├── canvas/             # D3D11/Vulkan/GLES 正文阅读画布与翻页着色器
│   │   ├── views/              # reading_now / library / thoughts / reader / studio
│   │   └── native/             # MyGo Native Modules (//mygo:native)：kotlin/(Android)、rust/
│   ├── server/                 # 独立部署的 Noctua Server（单二进制 & Docker）
│   └── web/                    # Astro 工程（落地页 + 文档站 + Noctua Web 阅读端）
│       ├── src/pages/          # 发布会级落地页、i18n 文档、Web 应用路由
│       ├── src/islands/        # Web 正在读 / 书库 / 思绪 / 试读画布交互岛
│       └── src/styles/         # 与客户端同源的光学 Design Tokens
├── cmd/                        # CLI / Server / Tooling 可执行入口
├── plugins/                    # 官方插件协议示例与标准插件包
└── docs/                       # 架构文档、插件协议规范与用户指南
```

---

## 8. 性能指标、安全隐私与关键工程风险

### 8.1 体验与性能硬指标

- **冷启动**：桌面与移动端 MyGo 原生客户端 `< 300ms` 呈现「正在读」画面。
- **开书与大文件**：10 MB 本地 TXT 首次流式分章并出首屏 `< 500ms`，二次打开 `< 100ms`；标准 EPUB `< 150ms`。
- **帧率与内存**：正文翻页与封面 Hero 展开稳定 60–120fps；桌面常规阅读常驻内存目标 `< 120 MB`；静置零轮询。
- **书库响应**：万册书库下，`⌘K` 实时搜索、标签筛选与视图切换 `< 50ms`。

### 8.2 安全与隐私红线

- **零账号绑定与零遥测**：本地优先，绝不向第三方回传书单、阅读进度、批注或统计数据。
- **凭证系统级隔离**：云盘 Token、S3 Key、SMTP 密码、AI API Key 全部存入 OS 钥匙串（Keychain / Credential Manager / Secret Service / Android Keystore），绝不明文落入同步日志。
- **Sandboxing and SSRF**. Rule scripts have no filesystem access. Plugins can access only their private mount. Both block private network targets and process execution.
- **Integrity**. Verify application updates and plugin packages with SHA-256.

### 8.3 关键工程风险与应对

| 风险点 | 潜在挑战 | 架构应对策略 |
| --- | --- | --- |
| **CJK 光学排版与复杂 CSS EPUB 边界** | 纯手工在 GPU 中实现完整 HTML/CSS 规范成本极高 | 坚持**双管线分工**：GPU 主管线专注把 TXT/书源/网页长文/标准流式 EPUB 做到印刷级极致；复杂 CSS 精排书自动降级至 `ui.WebView` 并共享同一套纸面主题与划线协议 |
| **Apple 官方 UI 与跨端 GPU UI 协同** | macOS/iOS 嵌入 SwiftUI 与 Win/Linux/Android GPU 绘制易产生双套状态分裂 | 领域状态与 ViewModel 100% 留在纯 Go；移动端导航直用 MyGo 内置 `NewTabs`/`SystemStack`，Apple 专属官方视图与系统框架统一收口在 `native/swift/`（`//mygo:native` + `ui.NativeView`），正文画布全端共享 |
| **MyGo `//mygo:native` 实验性演进** | 跨语言原生模块语法随 MyGo 版本可能出现破坏性变更 | 所有 OS 强相关能力收敛在 `apps/client/native/` 极薄接口层，核心业务与排版引擎完全与框架解耦 |
| **多端大书库存储与同步冲突** | 数 GB 书库全量同步拖垮移动端空间，离线划线易互相覆盖 | 元数据 OpLog（KB 级 CRDT 合并）与书籍实体（SHA-256 按需拉取 + LRU 配额）严格解耦 |
| **v0.1.x 老用户无损迁移** | 已有 `~/.config/zlib/` 配置与本地书库目录 | 首次启动自动运行无损迁移器，仅建立 SQLite 索引并承接旧配置，绝不修改或删除用户已有电子书原文件 |
