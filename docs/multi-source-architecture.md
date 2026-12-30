# 多书源发现与聚合架构

Noctua 通过一套混合多源架构统一管理异构书源，涵盖沙箱 JavaScript 插件（`content_source`）、OPDS 书库、RSS/Atom 订阅源以及兼容 Legado 规则的声明式书源。

## 设计目标

1. **渐进显隐（Progressive Disclosure）**：仅启用 1 个首页书源时，首页直接呈现该源的内容与榜单，不展示多余的书源切换控件；启用 2 个及以上首页书源时，自动展开跨源聚合、按源分栏书架带、按源切榜以及「按书源浏览」入口。
2. **标准分类 + 原生分类**：书源可在声明原生分类路径与名称的同时，映射至 Noctua 统一标准分类（如 `科幻`、`历史`、`玄幻`）与频道（`publish` 出版图书 / `webnovel` 网络小说），兼顾跨源筛选与单源特色栏目。
3. **单源超时与故障隔离**：每个远程书源请求均在独立的单源超时上下文中并发执行；某个书源超时、离线或需要登录时，仅在其自身状态位提示，不影响其他正常书源的结果返回与首屏渲染。
4. **零迁移首页可见性治理**：书源是否参与首页推荐（`show_on_home`）不依赖 SQLite 表结构迁移，未显式配置时默认均为 `true`。

## 数据模型（`core/model/source.go`）

- **`SourceBook`**：新增可选字段 `isbn` 与 `channel`，用于跨源 ISBN 去重及出版/网文频道归类。
- **`SourceCategory`**：向后兼容地扩展三个可选字段：
  - `channel`：`"publish"` 或 `"webnovel"`
  - `standard`：映射到的标准分类名称，供跨源筛选使用
  - `kind`：`"category"` 或 `"chart"`
- **`SourceChart`**：描述单个书源对外提供的排行榜定义（`id`、`name`、可选 `description`）。
- **`MergedBook`**：表示跨源去重合并后的逻辑图书（`key`、`primary` 主展示版本，以及按优先级保留的全部 `sources` 来源版本）。
- **`HomeSourceInfo`**：描述已启用内容源的首页元数据（`id`、`name`、`kind`、`enabled`、`show_on_home`、`priority`、`charts`、`categories`）。
- **`SourceConfig.ShowOnHome()` / `SetShowOnHome(bool)`**：在 `config_json` 中读写 `"show_on_home"` 字段并无损保留其余配置键；字段缺失或为空时默认返回 `true`。
- **`InstalledPlugin.ShowOnHome`**：以可选指针 `*bool`（`show_on_home`）持久化在各插件的 `state.json` 中，缺省时默认为 `true`。

## 榜单扩展协议与加权融合模式（`core/source/provider.go`、`core/source/chart_fusion.go`）

`core/source` 定义可选接口 `ChartProvider`（完整插件运行时、权限与导出规范见 [插件体系架构](plugin-architecture.md)）：

```go
type ChartProvider interface {
    Charts(ctx context.Context) ([]model.SourceChart, error)
    Chart(ctx context.Context, chartID, category string, page int) ([]model.SourceBook, error)
}
```

### 目录发现源与下载线路分离

- **内置免登录榜单插件**：仓库在 `plugins/noctua/` 下内嵌 4 个纯榜单发现插件——微信读书榜单（`noctua.weread-charts`，默认权重 `1.0`）、豆瓣读书榜单（`noctua.douban-charts`，默认权重 `0.95`）、Apple Books 榜单（`noctua.apple-books-charts`，默认权重 `0.65`）与 Open Library 榜单（`noctua.openlibrary-charts`，默认权重 `0.60`）。这些插件仅导出 `charts` / `categories` / `chart` / `discover` / `getDetail`，在端侧实时抓取并写入插件私有 `/data/cache.json`（6 小时新鲜缓存 + 24 小时过期降级 + 限流退避），**不导出 `search` 与 `download`**。
- **搜索与下载只走真实线路**：`HomeSourceInfo` 携带 `can_search`、`can_download`、`chart_only` 与 `chart_weight`。`⌘K` 搜索与线路解析自动跳过 `chart_only` 发现插件，仅向已启用的可搜索书源线路（如 Z-Library、OPDS、Legado 规则源）并发检索。
- **一书多线按需解析（`ResolveBookRoutes`）**：点开首页或排行榜中的任意发现书籍时，宿主拿着书名、作者与 ISBN 并发检查本地书库与全部已启用的可搜索线路插件，按精确 ISBN 或清洗后的书名/作者匹配可用下载线路，并向未登录线路（如未登录的 Z-Library）返回 `auth_needed` 提示。

### 加权融合算法（Weighted RRF + 多榜共振）

`FuseCharts` 与 `Manager.ChartFused` 将多个榜单源的排名合并为 Noctua 统一的「综合排行榜」（`热门` / `推荐` / `新书` / `口碑`）：

1. **跨榜归一匹配**：同时按 ISBN-13 与清洗后的「书名｜作者」（剥离 `[中]`/`（美）` 国籍前缀、`著`/`编著` 后缀及 `（全三册）`/`（精装）` 版本括号）建立双索引，使一方有 ISBN、一方无 ISBN 的榜单条目也能准确归并。
2. **加权倒数排名融合（RRF）与多榜共振加成**：
   - `RankScore(B) = sum(weight_s / (12 + rank_{s,B}))`
   - `Consensus(B) = 1 + 0.25 * (count(sources) - 1)`
   - `FusionScore(B) = RankScore(B) * Consensus(B) + qualityTieBreak(B)`
3. **字段级补齐与来源归因**：保留信息最完整的条目为 `Primary`，同时用其余命中榜单补齐缺失的封面、简介、ISBN、星级评分与标签；在 `MergedBook.ChartSources` 中记录每个上榜来源的排名与权重。
4. **零迁移权重配置**：插件权重持久化在 `state.json` 的 `chart_weight`（范围 `0.1`～`3.0`），自定义书源持久化在 `sources.config_json` 的 `chart_weight`，可在设置页一键调整并实时重排综合榜。

沙箱插件适配器（`core/plugin/provider.go`）实现了 `source.ChartProvider`，并对未导出 `charts()` / `chart()` 的旧插件自动从 `categories(kind="chart")` 与 `discover()` 回退；内置 Z-Library 插件（`plugins/noctua/zlibrary/main.js`）完整实现了 `热门`、`推荐`、`新书`、`口碑` 四个榜单、全站搜索与下载线路。

## 跨源去重与并发聚合引擎（`core/source/aggregate.go`）

### 规范化去重键与主版本选择

`DeduplicateBooks(books []model.SourceBook) []model.MergedBook` 使用 `CanonicalBookKey` 将不同来源的同一本书归并：

1. **ISBN 优先**：移除 `ISBN-13`/`ISBN-10` 前缀与分隔符，并将有效的 10 位 ISBN 规范化转换为 13 位 ISBN，确保同书不同位数版本命中同一键值。
2. **书名 + 作者兜底**：对书名与第一作者依次执行全角转半角、转小写、繁简转换（`purify.Options{Conversion: "t2s", StripInvisible: true}`）及字母数字/汉字字符提取，拼接为 `<title>|<author>`。

合并结果保持稳定的首次出现顺序。在每个分组内：
- 自动折叠重复的 `(source_id, book_url)` 条目；
- 按确定性评分规则挑选信息最完整的版本作为 `Primary`（依次优先有 `cover_url`、有 `description`、`epub` 格式、含 `isbn`、含 `download_url`、含 `authors`，分数相同时保持先到先得）。

### 并发调度与超时隔离

- `Manager.Providers(onlyEnabled bool)` 按稳定 ID 顺序返回已注册书源。
- `Manager.DiscoverAggregated(ctx, sourceIDs, category, page, perSourceTimeout)` 并发请求选中的启用源，每个源独立绑定 `context.WithTimeout(ctx, perSourceTimeout)`（默认 `4s`）：
  - `RuleProvider` 与 `OPDSProvider` 会先将标准分类名解析为各自对应的原生分类地址后再抓取；
  - 单源失败信息记录在 `AggregateResult.Errors[sourceID]` 与对应 `SourceSwimlane`（插件需要登录时标记 `NeedsAuth`），绝不丢弃其他健康书源的结果。
- `Manager.SearchMerged(ctx, query, page, perSourceTimeout)` 使用相同的单源超时边界并发检索所有启用源，同时返回分源 `Swimlanes` 与去重后的 `Merged` 列表。

## 首页治理、服务层与接口（`core/service/`、`core/server/`、`apps/client/data/`）

| 能力 | 覆盖范围 | Service 方法 | HTTP 路由 |
| --- | --- | --- | --- |
| 查询首页可用书源 | 所有已启用的 `content_source` 插件与 OPDS/RSS/规则源，按 `Priority` 降序、`Name` 升序排列；`Charts` 与 `Categories` 使用 `2s` 单源超时拉取 | `App.ListHomeSources(ctx)` | `GET /api/v1/sources/home` |
| 拉取单源排行榜 | 单个启用源（支持 `ChartProvider`，不支持时自动回退至 `Discover`） | `App.DiscoverSourceChart(ctx, sourceID, chartID, category, page)` | `GET /api/v1/sources/{id}/chart` |
| 拉取加权综合排行榜 | 所有 `ShowOnHome == true` 的启用源按权重与多榜共振融合 | `App.DiscoverUnifiedChart(ctx, chartID, category, page)` | `GET /api/v1/sources/chart` |
| 解析单书可用线路 | 本地书库 + 全部可搜索线路并发匹配，返回线路列表与需登录提示 | `App.ResolveBookRoutes(ctx, title, author, isbn)` | `GET /api/v1/sources/routes` |
| 拉取首页聚合发现流 | 仅查询 `ShowOnHome == true` 的启用源并按权重融合 | `App.DiscoverHomeAggregated(ctx, category, page)` | `GET /api/v1/sources/discover` |
| 全局跨源搜索 | **全部**可搜索启用源（跳过 `chart_only` 发现源，不受 `ShowOnHome` 关闭影响） | `App.SearchAllSources(ctx, query, page)` | `GET /api/v1/sources/search` |
| 切换插件首页展示 / 权重 | 持久化 `show_on_home` / `chart_weight` 至插件 `state.json` | `App.SetPluginShowOnHome` / `App.SetPluginChartWeight` | `PATCH /api/v1/plugins/{id}` |
| 切换书源首页展示 / 权重 | 持久化 `show_on_home` / `chart_weight` 至 `sources.config_json` | `App.SetSourceShowOnHome` / `App.SetSourceChartWeight` | `PATCH /api/v1/sources/{id}` |

`apps/client/data.Client` 对上述 6 项能力均提供了同名方法，在本地嵌入桌面模式下直接调用 `c.Local`，在远程服务端模式下透明转发至对应 HTTP 接口。

## 客户端交互呈现（`apps/client/views/`）

- **单源模式（≤ 1 个首页可见启用源）**：保持极简首页，不展示额外书源切换器；右侧排行榜沿用当前 4 榜（`热门`、`推荐`、`新书`、`口碑`）并与顶部分类联动。
- **多源模式（≥ 2 个首页可见启用源）**：
  - **分类弹窗**：在「出版图书」「网络小说」标准分组下方展示「按书源浏览」区及选中书源的原生分类；
  - **主阅读流**：顶部焦点与推荐采用跨源去重结果，下方增加分源横向书架带（Swimlanes），单源未登录或异常仅在对应行内轻提示；
  - **右侧排行榜**：默认进入「综合排行榜」权重融合模式（`热门` / `推荐` / `新书` / `口碑`），多榜命中条目显示「N 榜融合」标识，并支持一键切入任意单一书源查看原生榜；
  - **书籍详情抽屉**：展示「上榜来源 · 权重融合」排名标签，并自动并发匹配本地书库与所有已启用下载线路，按线路呈现格式、体积与一键下载/登录引导；
  - **全局搜索（`⌘K`）**：并发检索本地书库与全部可搜索书源线路（自动跳过纯榜单发现源）并按书去重合并；
  - **书源设置**：在「设置 → 书源与净化」中区分「排行榜发现」与「书源线路」，并为每个插件和书源提供独立的「权重」与「首页展示」开关。
