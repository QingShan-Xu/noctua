# Noctua 插件体系架构

> 本文是 Noctua 插件体系的唯一规范文档，涵盖架构定位、能力契约、零 UI 声明式认证流、宿主密钥托管、安全沙箱、分发验签、服务接口与开发示例。

---

## 1. 一句话定位与设计原则

**Noctua 本体只做纯净的阅读器与本地书库；所有面向外部网站、第三方账号、元数据刮削、正文净化、语音朗读、知识导出和设备投递的扩展能力，全部通过无 UI 的沙箱 JS/TS 插件实现。**

核心设计原则：

1. **核心与外设彻底解耦**：核心引擎（`core/...`）不包含任何第三方书源账号、域名或抓取逻辑，由 `core/plugin/boundary_test.go` 强制守卫。
2. **插件零 UI（Zero Plugin UI）**：插件不允许携带 HTML/CSS/WebView 前端页面。所有登录、配置与状态界面均由插件返回**声明式认证步骤 JSON**，由客户端以原生 UI 统一渲染；标准 OAuth 流程按 **RFC 8252** 拉起系统默认浏览器并经本机回环回调完成，绝不使用内嵌 WebView。
3. **默认零权限 + 凭证宿主托管**：未在 `plugin.json` 显式申请的权限一律拒绝；账号密码、Token、Cookie 等敏感凭据统一经宿主加密密钥库（`noctua.secrets`）按插件隔离保存，绝不明文落入普通文件目录。
4. **无状态短生命周期 + 完整性校验**：每次插件调用均启动全新运行时（内存与超时硬限）并在结束后立即销毁；远程市场索引不执行任何代码，安装与每次启动均做 SHA-256 完整性校验。

### 整体分层架构

```text
┌──────────────────────────────────────────────────────────────────────────┐
│                     客户端（MyGo 原生 GPU / 远程客户端）                    │
│  通用声明式认证渲染器（form / qr / oauth）  ·  系统浏览器 RFC 8252 回调      │
└────────────────────────────────────┬─────────────────────────────────────┘
                                     │ 本地 Go 直调 / HTTP API (/api/v1/plugins/*)
┌────────────────────────────────────┴─────────────────────────────────────┐
│                   业务编排层（core/service/plugins.go）                    │
│  安装/启停/卸载 · 注册 content_source 到书源管理器 · 认证流编排 · 书库导入    │
└────────────────────────────────────┬─────────────────────────────────────┘
                                     │
┌────────────────────────────────────┴─────────────────────────────────────┐
│                      插件宿主引擎（core/plugin/）                          │
│  • Manager：包校验、DirectorySHA256 防篡改、单插件并发互斥锁、状态持久化      │
│  • Runtime：每次调用新建 MoeJS 运行时（32 MiB / 60s / 禁用动态代码生成）     │
│  • Secrets：AES-256-GCM 加密密钥库（按 pluginId 派生子密钥，/data 不可见）   │
│  • Auth Flow：authStatus / authStep / authPoll / logout + PKCE 回环监听     │
│  • Provider：适配 source.Provider / ChartProvider 与安全文件中转区          │
│  • HTTP Boundary：DNS 预解析、防 SSRF、重定向与跨源凭据剥离                  │
└────────────────────────────────────┬─────────────────────────────────────┘
                                     │ JSON RPC + Promise
┌────────────────────────────────────┴─────────────────────────────────────┐
│                   无 UI 沙箱插件包（plugins/<id>/）                         │
│  pkg/（只读：plugin.json + main.js） │ data/（/data） │ .secrets.enc（宿主） │
└──────────────────────────────────────────────────────────────────────────┘
```

---

## 2. 插件包结构与 Manifest 规范

一个标准插件是一个独立目录（或 zip 压缩包），根目录（或压缩包内唯一顶层目录）包含 `plugin.json` 与入口脚本，**不包含任何前端界面目录**：

```text
my-source-plugin/
├── plugin.json        # 插件清单（身份、能力、权限、入口与校验和）
├── main.js            # ES Module 入口（支持 .js / .mjs / .ts）
└── helper.js          # 可选：相对路径模块（仅允许包内 ./ 与 ../ 引用）
```

清单由离线内嵌的 JSON Schema（`plugins/noctua/schema/plugin.schema.json`，draft 2020-12）严格校验，拒绝未知字段（包括任何 `ui` 字段）、重复键名、绝对路径与 `..` 越界路径。

### `plugin.json` 字段说明

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `id` | 是 | 小写唯一标识，仅允许字母、数字与 `.` / `-` 分隔（如 `example.catalog`），最长 128 字符 |
| `name` | 是 | 展示名称 |
| `version` | 是 | 语义化版本号（如 `1.0.0`） |
| `description` | 是 | 插件简介 |
| `capabilities` | 是 | 声明实现的能力列表（非空、不可重复，见第 3 节） |
| `entrypoint` | 是 | 包内相对入口脚本路径（如 `main.js`） |
| `permissions` | 否 | 申请的权限列表，默认为空数组（见第 5 节） |
| `author` / `license` | 否 | 作者与开源协议 |
| `icon` | 否 | 展示图标标识（映射至宿主内置图标集） |
| `sha256` | 否 | 入口脚本的 64 位十六进制 SHA-256 摘要（本地开发安装未传包哈希时必填） |

---

## 3. 能力矩阵与标准导出契约

插件在 `capabilities` 中声明角色，并在入口脚本中按需导出对应 ES Module 函数（分页参数 `page` 统一从 `1` 开始）。

### 6 种插件能力

| Capability | 定位 | 标准导出函数 |
| --- | --- | --- |
| `content_source` | 书源发现、搜索、排行榜与下载入库 | `search`、`discover`、`categories`、`charts`、`chart`、`getDetail`、`getTOC`、`getChapter`、`download` |
| `metadata_provider` | 图书元数据与封面补全 | `lookupMetadata(input)` |
| `purify_transform` | 正文排版修复与净化 | `purify(input)` |
| `assist` | 语音朗读（TTS）与阅读辅助 | 通过通用 RPC 导出自定义方法 |
| `export_knowledge` | 划线与笔记导出（如 Obsidian） | 通过通用 RPC 导出自定义方法 |
| `deliver_book` | 将本地电子书投递至外部设备/服务 | `deliver(path, meta)` |

### 业务方法约定

| 导出函数 | 返回结构与宿主处理 |
| --- | --- |
| `search(query, page)` / `discover(category, page)` | 返回书目数组，每项至少含 `title`、`book_url`（插件私有引用），可选 `authors`、`isbn`、`channel`（`publish` / `webnovel`）、`format`、`cover_url`、`description`、`tags`；宿主自动补齐 `source_id` 与 `source_name` |
| `categories()` | 返回分类数组：`{ name, url, channel?, standard?, kind? }`（`kind` 可为 `category` 或 `chart`） |
| `charts()` | 返回榜单定义数组：`{ id, name, description? }`；未导出时宿主自动从 `categories()` 中筛选 `kind == "chart"` 项回退 |
| `chart(chartId, category, page)` | 按指定榜单与可选分类返回书目数组；未导出时自动回退至 `discover()` |
| `getDetail(ref)` | 返回单本 `SourceBook` 详情 |
| `getTOC(ref)` / `getChapter(href)` | 在线连载目录与正文；未导出时标记为 `ErrAcquisitionOnly`（仅支持整书下载） |
| `download(ref, destPath)` | 将电子书写入宿主提供的 `/data/.downloads/<id>.bin`，返回 `{ path, format }` 或路径字符串 |
| `deliver(path, meta)` | 读取宿主放入 `/data/.inbox/` 的临时文件副本与元数据（`book_id`、`title`、`authors`、`isbn`、`format`），返回 JSON 结果 |

### 认证解耦与错误约定

- **触发登录**：任意业务方法返回 `{ "needsAuth": true, "message": "提示文案" }` 时，宿主在业务接口上将其转换为 `ErrAuthRequired`（HTTP `401`，响应体含 `needs_auth: true` 与 `plugin_id`），引导用户进入宿主原生的插件登录流；通用 `/call/{method}` 接口在正常 JSON 信封中保留 `needs_auth`。
- **业务错误**：返回 `{ "error": "原因说明" }` 转为 `PublicError`（HTTP `422`），绝不向客户端泄漏 JS 堆栈、宿主机路径或底层传输错误。

---

## 4. 零 UI 声明式认证流（Host-Rendered Auth Flow）

需要账号登录的插件导出以下 4 个无 UI 钩子（按需实现）：

| 导出函数 | 作用 |
| --- | --- |
| `authStatus()` | 返回非敏感登录态：`{ logged_in, account?, description?, error?, meta? }`（宿主自动在设置页展示已登录/未登录徽标） |
| `authStep(stepId, input)` | 状态机入口：`stepId == ""` 时返回初始步骤；提交用户输入后校验并推进至下一步或返回 `done` |
| `authPoll(pollToken)` | 仅 `qr`（扫码 / 设备码）步骤使用，由宿主按间隔轮询直至返回 `done` 或 `error` |
| `logout()` | 可选清理远端/本地非敏感状态；宿主调用后**无条件清空**该插件在 `noctua.secrets` 中的全部密钥 |

### 宿主原生支持的 4 种认证原语（`PluginAuthStep.kind`）

| `kind` | 宿主渲染行为 | 典型适用场景 |
| --- | --- | --- |
| **`form`** | 按字段列表渲染原生控件（`text` / `password` / `textarea` / `select` / `checkbox` / `info`），支持通过 `methods` 提供多标签页登录方式（如「邮箱密码」与「Cookie 会话」），支持多步向导（如二次验证码 / base64 图形验证码 `image_data`）与字段级错误 `field_errors` | Z-Library、Calibre-Web、OPDS、RSS/WebDAV、API Key、强风控网站粘贴 Cookie 兜底 |
| **`qr`** | 宿主直接以原生图形绘制二维码（`qr_data` 或 `qr_image_data`），可选展示设备码 `user_code` 与外部验证链接 `verification_url`，按 `poll_interval_ms` 自动调用 `authPoll(poll_token)` | 微信读书扫码、国内阅读站点、OAuth Device Code Flow（RFC 8628） |
| **`oauth`** | 需声明 `auth:oauth` 权限。宿主在 `127.0.0.1:<随机端口>` 启动临时回环监听，生成 PKCE `code_verifier` / `S256` `code_challenge` 与防重放 `state`，拉起**系统默认浏览器**完成授权，拦截回环回调后自动调用 `authStep("oauth_callback", { code, redirect_uri, code_verifier, state })` 换取 Token | Notion、Readwise、Google Drive、Dropbox、OneDrive 等标准 OAuth 2.0 服务（RFC 8252） |
| **`done` / `error`** | `done` 携带最新 `status`，宿主关闭表单并自动刷新对应书源与榜单；`error` 展示可理解的失败提示 | 认证流收口 |

```text
用户打开设置页 / 触发 needsAuth
  ├─ 1. 宿主调用 authStatus() → 未登录时自动调用 authStep("", {})
  ├─ 2. 根据返回的 kind，由宿主用原生 UI 渲染 form / qr / oauth
  ├─ 3. 用户提交表单 / 扫码轮询 / 系统浏览器回环回调
  ├─ 4. 插件校验凭据，通过 noctua.secrets.set() 交给宿主加密保管，返回 { kind: "done", status }
  └─ 5. 宿主刷新账号状态并触发 source:updated 事件
```

---

## 5. 沙箱运行时、密钥库与安全隔离模型

### 单次调用生命周期（`core/plugin/runtime.go`）

1. 获取该插件实例的独占互斥锁（单个慢插件不阻塞其他插件）；
2. 创建全新 MoeJS `Runtime` + `eventloop`（默认 **32 MiB** JS 内存上限、**60 秒**超时中断、`DisableDynamicCode: true` 禁止 `eval` / `new Function`）；
3. 始终暴露 `Buffer` / `node:buffer` 与只读全局对象 `noctua = { pluginId, dataDir: "/data" }`，再按 `permissions` 装配能力；
4. 载入预编译模块（仅缓存不可变代码，相对导入限制在包根目录内），以 JSON 交换参数与返回值并等待 Promise 完结；
5. 立即终止 `eventloop` 并释放本次运行时资源。

### 权限声明表

| 权限 | 放行范围 |
| --- | --- |
| `network:https` | 仅允许访问公网 `https://` 地址（`fetch`、Streams、`URL`、`AbortController`） |
| `network:http` | 允许访问公网 `http://` 与 `https://` 地址 |
| `storage:plugin` / `storage:sandbox` | 通过 `node:fs` 与 `node:fs/promises` 读写插件私有 `/data` 目录 |
| `secrets` | 允许通过 `noctua.secrets`（`get` / `set` / `delete` / `clear`）读写宿主加密托管的本插件密钥 |
| `auth:oauth` | 允许在 `authStep` 中返回 `kind: "oauth"`，由宿主拉起系统浏览器执行 RFC 8252 回环 PKCE 授权 |
| `assist:local-tts` / `export:markdown` | 对应 `assist` / `export_knowledge` 能力的细分权限声明 |

### 宿主密钥库（`core/plugin/secrets.go`）

- 仅在声明 `secrets` 权限时向沙箱注入 `noctua.secrets`（键名限 `^[a-zA-Z0-9._-]{1,64}$`，单插件最多 64 项、单值上限 32 KiB）。
- 密文持久化在 `<dataDir>/plugins/<plugin-id>/.secrets.enc`（权限 `0600`，位于 `/data` 挂载点之外，插件 `node:fs` 无法直接读取或拷贝），采用 **AES-256-GCM** 加密，密钥按 `HKDF-SHA256(masterKey, pluginID)` 逐插件派生隔离。
- 执行登出（`AuthLogout`）或卸载（`Uninstall`）时，宿主强制清空该插件的全部密钥。

### 四道硬性安全边界

1. **网络防 SSRF 与凭据保护（`core/plugin/http.go`）**：建连前强制解析 DNS 并校验目标 IP，拦截私有网段、回环、链路本地与云元数据地址；最多 10 次重定向，禁止 HTTPS 降级 HTTP，跨源重定向剥离 `Referer` 及白名单之外的全部请求头；代理配置依次读取 `Options.Proxy`、`NOCTUA_PROXY`、`HTTPS_PROXY`、`HTTP_PROXY`、`ZLIB_PROXY`。
2. **文件系统限域（`core/plugin/runtime.go`）**：代码读取与 `/data` 写入全部通过 Go `os.Root` 约束，杜绝路径穿越与符号链接逃逸。
3. **下载与投递中转核验（`core/plugin/provider.go`）**：`Acquire` 仅接收 `/data/.downloads/` 下的非空常规文件，经 `ebookmeta.Detect` 探测格式后原子移出插件目录并核验 `os.SameFile`；`Deliver` 仅向 `/data/.inbox/` 放入临时副本并在调用结束后删除。
4. **内核依赖边界（`core/plugin/boundary_test.go`）**：测试守卫禁止 `core/...` 依赖 `internal/zlib`。

---

## 6. 分发、安装与生命周期管理

- **静态市场索引（`registry.json`）**：纯静态 JSON（顶层数组或 `{ "plugins": [...] }`，上限 **2 MiB**），加载不执行代码；每条含 `id`、`name`、`version`、`description`、`capabilities`、`package_url`、`sha256` 及可选 `author`、`icon`。
- **安装校验（`core/plugin/manager.go`）**：支持远程 HTTPS zip（必传 64 位 `sha256`）、本地 zip 与本地目录；单包上限 **32 MiB**、最多 **1,024** 个文件，拒绝符号链接；按 `fs.WalkDir` 顺序计算整树摘要 `DirectorySHA256` 写入 `state.json`，每次启动重新比对防篡改。
- **磁盘布局**：
  ```text
  <dataDir>/plugins/
  ├── .vault.key            # 主密钥材料（0600，或由外部主密钥注入）
  └── <plugin-id>/
      ├── pkg/              # 只读插件代码（0400，启动校验整树 SHA-256）
      ├── data/             # 插件私有非敏感数据（沙箱内挂载为 /data，含 .downloads / .inbox）
      ├── .secrets.enc      # 宿主加密密钥库（0600，对插件 /data 不可见）
      └── state.json        # { enabled, show_on_home, installed_at, sha256 }
  ```
- **启停、首页治理与内置插件**：启用 `content_source` 自动注册至 `core/source.Manager`；停用保留数据与密钥；卸载彻底删除目录与密钥。`show_on_home` 与 `chart_weight` 控制是否参与首页/综合榜权重融合（详见 [多书源发现与聚合架构](multi-source-architecture.md)）。官方内置插件位于 `plugins/noctua/`（包含 `zlibrary` 下载线路插件与 `weread-charts`、`douban-charts`、`apple-books-charts`、`openlibrary-charts` 四个免登录榜单发现插件），经 `plugins/noctua/embed.go` 内嵌并在桌面端启动时由 `apps/client/app/seed.go` 自动安装升级。

---

## 7. 服务端 HTTP API（`core/server/plugins.go`）

前缀统一为 `/api/v1/plugins`：

| 方法与路径 | 请求参数 | 作用与返回 |
| --- | --- | --- |
| `GET /api/v1/plugins` | 无 | 列出已安装插件（含清单、启停状态、`supports_auth`、`show_on_home`、导出方法名） |
| `GET /api/v1/plugins/registry` | `source` | 读取静态市场索引 |
| `POST /api/v1/plugins/install` | `{ path \| url, sha256 }` | 校验并安装插件（`201`） |
| `PATCH /api/v1/plugins/{id}` | `{ enabled?, show_on_home? }` | 切换启用或首页展示状态 |
| `DELETE /api/v1/plugins/{id}` | 无 | 卸载插件并清除目录与密钥（`204`） |
| `GET /api/v1/plugins/{id}/auth/status` | 无 | 查询插件登录状态（`PluginAuthStatus`） |
| `POST /api/v1/plugins/{id}/auth/step` | `{ step_id?, input? }` | 获取初始认证步骤或提交当前步骤输入（`PluginAuthStep`） |
| `POST /api/v1/plugins/{id}/auth/poll` | `{ poll_token }` | 轮询二维码 / 设备码认证状态（`PluginAuthStep`） |
| `POST /api/v1/plugins/{id}/auth/logout` | 无 | 退出登录并清空插件加密密钥（`PluginAuthStatus`） |
| `POST /api/v1/plugins/{id}/call/{method}` | `{ args: [...] }` | 通用 RPC 调用，返回 `{ result, needs_auth, message }` |
| `GET /api/v1/plugins/{id}/search` / `discover` | `q` 或 `category`、可选 `page` | 书源搜索与发现 |
| `GET /api/v1/plugins/{id}/detail` | `ref` | 获取单本书详情 |
| `POST /api/v1/plugins/{id}/acquire` | `{ ref }` | 下载并导入本地书库，触发 `book:imported` |
| `POST /api/v1/plugins/{id}/deliver` | `{ book_id }` | 将指定图书投递给插件处理 |

---

## 8. 最小可运行插件示例（含零 UI 认证）

以下示例使用保留域名 `catalog.example`，展示如何用零 UI 声明式认证与宿主密钥库接入一个需要登录的书源：

**`plugin.json`**

```json
{
  "id": "example.catalog",
  "name": "Example Catalog",
  "version": "1.0.0",
  "description": "Search and download books from Example Catalog.",
  "capabilities": ["content_source"],
  "entrypoint": "main.js",
  "permissions": ["network:https", "secrets"]
}
```

**`main.js`**

```js
import { writeFile } from "node:fs/promises";
import { Buffer } from "node:buffer";

const BASE = "https://catalog.example/api";

export async function authStatus() {
  const token = noctua.secrets.get("token");
  const email = noctua.secrets.get("email") || "";
  return { logged_in: Boolean(token), account: email };
}

export async function authStep(stepId = "", input = {}) {
  if (!stepId) {
    return {
      kind: "form",
      step_id: "credentials",
      title: "登录 Example Catalog",
      submit_label: "登录",
      fields: [
        { name: "email", label: "邮箱", kind: "text", placeholder: "user@example.com", required: true },
        { name: "password", label: "密码", kind: "password", required: true },
      ],
    };
  }
  const res = await fetch(`${BASE}/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email: input.email, password: input.password }),
  });
  if (!res.ok) {
    return { kind: "form", step_id: "credentials", message: "账号或密码错误", fields: (await authStep("", {})).fields };
  }
  const data = await res.json();
  noctua.secrets.set("token", data.token);
  noctua.secrets.set("email", input.email);
  return { kind: "done", status: await authStatus() };
}

export async function logout() {
  noctua.secrets.clear();
  return { logged_in: false };
}

export async function search(query, page = 1) {
  const token = noctua.secrets.get("token");
  if (!token) return { needsAuth: true, message: "请先登录 Example Catalog" };
  const res = await fetch(`${BASE}/search?q=${encodeURIComponent(query)}&page=${page}`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (res.status === 401) return { needsAuth: true, message: "登录已过期，请重新登录" };
  if (!res.ok) return { error: `搜索失败 (${res.status})` };
  return (await res.json()).items || [];
}

export async function download(ref, destPath) {
  const token = noctua.secrets.get("token");
  if (!token) return { needsAuth: true, message: "请先登录 Example Catalog" };
  const res = await fetch(`${BASE}/books/${encodeURIComponent(ref)}/download`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) return { error: `下载失败 (${res.status})` };
  await writeFile(destPath, Buffer.from(await res.arrayBuffer()));
  return { path: destPath, format: "epub" };
}
```

### 源码索引

| 模块 | 路径 |
| --- | --- |
| 认证流与清单数据模型 | `core/model/source.go`、`core/model/plugin_auth.go` |
| 清单离线 Schema 与校验 | `plugins/noctua/schema/plugin.schema.json`、`core/reader/plugin_validator.go` |
| 沙箱运行时与加密密钥库 | `core/plugin/runtime.go`、`core/plugin/secrets.go` |
| 声明式认证与 RFC 8252 OAuth | `core/plugin/auth.go` |
| 包管理、书源适配与防 SSRF | `core/plugin/manager.go`、`core/plugin/provider.go`、`core/plugin/http.go` |
| 业务服务、HTTP 路由与原生渲染 | `core/service/plugins.go`、`core/server/plugins.go`、`apps/client/views/plugin_auth.go` |
| 内置参考插件（Z-Library） | `plugins/noctua/zlibrary/plugin.json`、`plugins/noctua/zlibrary/main.js` |
