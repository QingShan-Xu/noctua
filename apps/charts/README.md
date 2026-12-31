# Noctua Charts

公开页面专注阅读排行榜，可在同一屏浏览全站综合和各平台榜单。只读 API、JSON Feed 与 Atom 订阅、外部源配置（环境变量或 D1）、Relay 中转和 Push 推流均由后端配置与接口提供。

单个 Cloudflare Worker 托管 Vite 构建的 React 页面和 API。公开请求只读 D1，封面和外部源预览除外。

## 本地运行

在本目录执行以下命令。

```sh
pnpm install
pnpm run cf-typegen
pnpm dev
```

`pnpm dev` 先应用本地 D1 迁移。初始榜单为 `never_run`，可以调用管理刷新接口或推流填充。用忽略提交的 `.dev.vars` 配置本地 `ADMIN_TOKEN`，NYT 直连还需 `NYT_API_KEY`。不配置管理令牌时，所有管理和推流请求返回 503。

```sh
pnpm run typecheck
pnpm test
pnpm run build
pnpm exec wrangler deploy --dry-run
```

Vitest 通过 `@cloudflare/vitest-plugin` 启动 workerd，向本地 D1 应用同一份 SQL 迁移。上游 HTTP 使用可重复的测试响应。Vite 插件使用兼容 `wrangler.jsonc` 的 1.x 系列。Worker 类型由 `wrangler types` 生成。

## 阅榜界面

首页一次请求加载综合榜和各平台面板。热门、推荐、新书、口碑四种榜型同步切换，可按出版、网文或国际筛选。综合榜展示前 5 本，窄屏可横滑。各平台默认展示前 10 本，点击面板右上角可查看完整榜单。起点热门榜可切换月票和畅销，Apple Books 可切换地区。抓取失败时保留最近成功的书目和更新时间。

链接保存榜型、平台、筛选、搜索词和书籍详情。热门榜单墙为 `/?chart=popular`，综合热门 Top 50 为 `/?source=unified&chart=popular`，微信读书热门榜为 `/?source=weread&chart=popular`。

按 `/` 或 `⌘K` 聚焦搜索，在已加载的榜单预览或展开页中实时查找书名和作者。搜索保留原榜名次，隐藏未命中的面板。按 `Esc` 关闭书籍详情。主题默认跟随系统，点击图标切换深浅，按住 Shift 点击可恢复跟随系统。

## 部署

1. 用 `pnpm exec wrangler d1 create noctua-charts-db` 创建 D1，把 `wrangler.jsonc` 中全零的 `database_id` 换为实际 ID。
2. 执行 `pnpm exec wrangler d1 migrations apply DB --remote`。
3. 执行 `pnpm run cf-typegen`、`pnpm run build` 和 `pnpm exec wrangler deploy`。Wrangler 使用构建生成的部署配置和 SPA 静态资源。
4. 按需执行 `pnpm exec wrangler secret put ADMIN_TOKEN` 和 `pnpm exec wrangler secret put NYT_API_KEY`。密钥只通过交互输入。静态外部源配置含敏感请求头时，用密钥绑定管理配置，先移除同名普通变量。

## 读取契约

`src/shared/types.ts` 定义书目、平台、融合结果和读接口响应。`GET /api/v1/platforms` 返回 `platforms`、`charts`、`categories`。`platform.charts` 仅包含该来源支持的榜型。`GET /api/v1/noctua/catalog` 提供带绝对 URL 的目录和配置示例。

| 路径 | 结果与参数 |
| --- | --- |
| `/api/v1/wall` | `boards` 按平台权重降序返回非空面板，同权重保持目录顺序。`unified` 为完整榜单融合后的前 8 本，`unified_total` 为融合总数。支持 `chart`、`channel`、`region` 和每个面板的 `limit`（默认 10，范围 1–30）。 |
| `/api/v1/charts/{sourceId}/{chartId}` | `items` 为书目，含最近状态、`stale` 和最后成功时间。支持 `category`、`region`、`limit`。 |
| `/api/v1/unified` | `items` 为融合书目，`primary` 为展示版本。支持 `chart`、`channel`、`region`、`category`、`sources`、`weights` 和 `limit`。 |
| `/api/v1/status` | `charts` 为已运行榜单的状态和退避信息，`recent_runs` 为最近 50 次尝试。 |
| `/feeds/{sourceId}/{chartId}.json` | JSON Feed 1.1。`_noctua` 保留结构化字段。`sourceId` 可以是 `unified`。 |
| `/feeds/{sourceId}/{chartId}.xml` | Atom 1.0，与 JSON 订阅共享筛选条件。 |
| `/api/v1/cover?url=...` | 仅向允许的图床请求光栅图片。最多跟随 3 跳，每跳重验公开地址及图床名单，archive.org 仅允许作为跳转目标。 |
| `/health` | 进程健康检查。 |

`chart` 默认为 `popular`。`sources` 用逗号分隔，`weights` 可写成 `weread:1,douban:0.95` 或 URL 编码的 JSON 对象。单榜和综合榜的 `limit` 范围为 1 到 100，`item_count` 是截取前数量。按原榜名次进行加权 RRF，每个平台只贡献一次最佳名次。相同 ISBN 或规范化书名与作者可关联版本。

榜单墙的 `channel` 可选 `publish`、`webnovel`，`region` 可选 `cn`、`global`、`jp`、`tw`。墙和综合榜都支持 `international=1` 筛选中国大陆以外的平台。起点热门月票榜、Apple Books 美国区无数据时，墙可回退到畅销榜或有数据的其他地区，`variant` 标识所用榜单或地区。综合榜传入 `wall=1` 可复用该选择顺序，指定分类、来源或权重时按自定义查询处理。

单榜查询 Apple Books 默认美国区，可指定 `region=us`、`jp` 或 `tw`。台湾区仅抓取免费推荐榜。起点额外热销榜使用 `popular?category=hotsales`。微信读书和 Open Library 的独立分类榜仅用于 `popular`，其他榜型按书目标签筛选。

## 外部源

`EXTERNAL_SOURCES_JSON` 为配置数组，D1 同 ID 动态配置覆盖静态项，包括 `enabled: false`。以下三个对象也可逐个提交到 `POST /api/v1/admin/external-sources`。`id` 须独立于内置平台，Relay 通过 `target_source_id` 关联内置适配器。

```json
[
  {
    "id": "sample-feed",
    "kind": "external_feed",
    "name": "示例书单",
    "channel": "publish",
    "region": "global",
    "weight": 0.8,
    "base_url": "https://example.com",
    "charts": { "popular": "/popular.json", "newest": "/newest.json" },
    "field_map": { "items_path": "data.items", "title": "book.title", "authors": "book.authors", "book_url": "book.url", "rank": "position" }
  },
  {
    "id": "sample-relay",
    "kind": "relay",
    "target_source_id": "books-tw",
    "base_url": "https://relay.example.com"
  },
  {
    "id": "sample-push",
    "kind": "push",
    "name": "外部投稿",
    "channel": "webnovel",
    "region": "cn",
    "weight": 1,
    "charts": ["popular"]
  }
]
```

单一标准源可直接配置 `feed_url`，默认抓取 `popular`。无需字段映射即可读取 `items`、`books`、书目数组或本站 JSON Feed。自定义 `field_map` 使用点路径，`items_path` 相对根对象，其他字段相对每条书目。可选 `headers` 只用于服务器请求，不出现在公开响应中。动态配置存于 D1，数据库访问者能够读取这些请求头。

`POST /api/v1/proxy/external-preview` 接受 `{"url":"https://example.com/books.json","field_map":{"items_path":"data.items"}}`。仅预览，不写入，不转发来访请求头。只接受 HTTP(S) 域名和默认端口，拒绝 IP 字面量、本地域名及重定向，8 秒超时，解压后上限 1 MiB。

## 管理与推流

管理和写入请求使用 `Authorization: Bearer <token>`。

- `GET /api/v1/admin/external-sources` 列出动态配置摘要。`POST` 同路径新增或替换完整配置。`DELETE /api/v1/admin/external-sources/{id}` 删除覆盖项，重新启用同 ID 静态配置。
- `POST /api/v1/admin/refresh` 无请求体时预热第一组定时任务（含外部拉取和 Apple 地区榜）。可选 JSON `{"source_id":"weread","force":true}`，指定平台时刷新其所有主榜，默认遵守退避，`force` 可跳过退避。返回逐榜结果数组，`skipped` 表示仍在退避。
- `POST /api/v1/admin/refresh/{sourceId}/{chartId}` 可立即重试单榜，跳过定时退避。支持 Apple 地区与独立分类参数。查看响应的 `status` 判断上游结果。
- `POST /api/v1/ingest/{sourceId}/{chartId}` 接收 `{"items":[{"title":"示例","authors":["甲"],"book_url":"https://example.com/books/1"}]}`。可选 `category`。内置源和已注册源均可接收支持榜型的明文推送。
- 通过环境变量提供 `CHARTS_BASE_URL` 和 `ADMIN_TOKEN`，执行 `pnpm run push-snapshot sample-push popular snapshot.json`。文件可为书目数组或包含 `items` 的对象。

## 调度与失败处理

三组 UTC 定时任务分摊抓取，最多三个任务并发。每三小时刷新微信读书、Apple Books、Open Library、豆瓣和外部拉取源。其余平台与分类榜分两组，每四小时刷新。推流源不轮询。

内置主榜至少 3 条有效书目，独立分类、外部源和推流至少 1 条。每榜最多 100 条，规范化后上限 1 MiB。失败只更新尝试状态和审计，保留最近成功快照，退避从 15 分钟翻倍至最多 24 小时。数据库触发器只在内容哈希变化时保存历史版本。写入批次的审计序号与平台清单摘要参与边缘缓存键，推流后再次读取即可看到更新。
