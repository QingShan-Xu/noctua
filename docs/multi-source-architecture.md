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

## 插件协议（`core/plugin/`、`core/source/provider.go`）

`core/source` 新增可选接口 `ChartProvider`：

```go
type ChartProvider interface {
    Charts(ctx context.Context) ([]model.SourceChart, error)
    Chart(ctx context.Context, chartID, category string, page int) ([]model.SourceBook, error)
}
```

沙箱插件适配器（`core/plugin/provider.go`）实现了 `source.ChartProvider`，并对未导出新钩子的旧插件提供向后兼容回退：

| 插件导出函数 | 正常导出时的行为 | 未导出（`ErrHookNotFound`）时的回退策略 |
| --- | --- | --- |
| `charts()` | 直接返回 `[]model.SourceChart`。 | 从 `categories()` 中筛选 `kind == "chart"` 的条目合成榜单列表；若也未实现则返回空切片。 |
| `chart(chartId, category, page)` | 按插件自身逻辑执行榜单排序与分类过滤并返回 `[]model.SourceBook`。 | `category == ""` 时调用 `discover(chartID, page)`；指定分类时调用 `discover("q:"+category, page)`。 |

内置 Z-Library 插件（`plugins/noctua/zlibrary/main.js`）完整实现了 `charts()`（`热门`、`推荐`、`新书`、`口碑`）、`chart(chartId, category, page)`、带 `channel`/`standard`/`kind` 的 `categories()` 以及 `mapBook()` 中的 `isbn` 提取。所有书源网络请求均限制在插件沙箱内，由 `core/plugin/boundary_test.go` 保证 `core/...` 绝不依赖 `internal/zlib`。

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
| 拉取首页聚合发现流 | 仅查询 `ShowOnHome == true` 的启用源 | `App.DiscoverHomeAggregated(ctx, category, page)` | `GET /api/v1/sources/discover` |
| 全局跨源搜索 | **全部**启用源（不受 `ShowOnHome` 关闭影响） | `App.SearchAllSources(ctx, query, page)` | `GET /api/v1/sources/search` |
| 切换插件首页展示 | 持久化 `show_on_home` 至插件 `state.json` | `App.SetPluginShowOnHome(id, show)` | `PATCH /api/v1/plugins/{id}` |
| 切换书源首页展示 | 持久化 `show_on_home` 至 `sources.config_json` | `App.SetSourceShowOnHome(id, show)` | `PATCH /api/v1/sources/{id}` |

`apps/client/data.Client` 对上述 6 项能力均提供了同名方法，在本地嵌入桌面模式下直接调用 `c.Local`，在远程服务端模式下透明转发至对应 HTTP 接口。

## 客户端交互呈现（`apps/client/views/`）

- **单源模式（≤ 1 个首页可见启用源）**：保持极简首页，不展示额外书源切换器；右侧排行榜沿用当前 4 榜（`热门`、`推荐`、`新书`、`口碑`）并与顶部分类联动。
- **多源模式（≥ 2 个首页可见启用源）**：
  - **分类弹窗**：在「出版图书」「网络小说」标准分组下方展示「按书源浏览」区及选中书源的原生分类；
  - **主阅读流**：顶部焦点与推荐采用跨源去重结果，下方增加分源横向书架带（Swimlanes），单源未登录或异常仅在对应行内轻提示；
  - **右侧排行榜**：自动出现轻量书源切换控件，按当前选中的书源动态渲染其声明的榜单 Tab，不做跨源硬排；
  - **书籍详情抽屉**：同一本书来自多个书源时展示「可用书源 (N)」列表，支持逐源选择格式并下载；
  - **全局搜索（`⌘K`）**：默认并发检索本地书库与所有启用书源并按书去重合并；
  - **书源设置**：在「设置 → 书源与净化」中为每个插件和书源提供独立的「首页展示」开关。
