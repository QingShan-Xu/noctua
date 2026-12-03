<div align="center">

<h1>Noctua</h1>

<p>
  <strong>背靠 Z-Library 的跨平台电子书资源聚合与多端传书桌面端</strong><br />
  集书目检索、镜像线路自动测速、下载去重、元数据刮削与微信读书 / Kindle 一键推送于一体（非内置阅读器）
</p>

<p>
  <a href="./README.md">English</a> · <strong>简体中文</strong>
</p>

<p>
  <a href="https://github.com/QingShan-Xu/noctua/releases/latest">
    <img src="https://img.shields.io/github/v/release/QingShan-Xu/noctua?display_name=tag&style=flat-square&color=111827" alt="Latest Release" />
  </a>
  <a href="https://github.com/QingShan-Xu/noctua/releases">
    <img src="https://img.shields.io/github/downloads/QingShan-Xu/noctua/total?style=flat-square&color=2563eb" alt="Downloads" />
  </a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-4b5563?style=flat-square" alt="Platforms" />
  <a href="./LICENSE">
    <img src="https://img.shields.io/github/license/QingShan-Xu/noctua?style=flat-square&color=059669" alt="License" />
  </a>
</p>

<p>
  <a href="#产品定位">产品定位</a> ·
  <a href="#界面预览">界面预览</a> ·
  <a href="#核心能力与使用场景">核心能力</a> ·
  <a href="#下载与安装">下载与安装</a> ·
  <a href="#本地开发与打包">本地开发与打包</a> ·
  <a href="#免责声明与协议">免责声明</a> ·
  <a href="#致谢">致谢</a>
</p>

<br />

<img src="docs/screenshots/shelf-light.png" alt="Noctua Z-Library 桌面资源聚合精选书架（浅色纸感）" width="100%" />

</div>

> [!WARNING]
> **免责声明**：本项目仅供个人学习、技术交流与研究参考，严禁用于任何违反当地法律法规或侵犯版权的非法传播、分发及商业用途。使用本项目及其衍生构建所产生的一切行为与后果均由使用者自行承担。

---

## 产品定位

**Noctua 不是一款内置看书界面的电子书阅读器，也不只是一个零散的下书脚本。**

它基于 **Wails v3（Go + React 19 + TypeScript + Tailwind CSS v4）** 构建，背靠 **Z-Library**，是一款**书目信息聚合与电子书资源整合工作台**，专为重度电子书检索与多端阅读用户打造，解决日常「找书难、换源烦、传书碎、书库乱」四个高频痛点：

- **信息聚合与去重**：把 Z-Library 的「为你推荐」「热门排行」「云端收藏」「下载历史」与你的「本地藏书」整合在同一个桌面视图中，自动按书目与 ISBN 识别 **「已入库」**，避免重复下载白白消耗每日额度。
- **线路稳定聚合**：后台常驻巡检当前 Z-Library 镜像延迟与可用性，支持自定义个人域名、代理设置以及一键「测速并应用」，自动切换至延迟最低的可用线路。
- **下载到阅读端无缝衔接**：专注打通「检索 → 下载 → 元数据整理 → 推送阅读端」链路，支持一键直传 **微信读书（WeRead）** 与 **Kindle（Send to Kindle）**，或直接调用你喜欢的本地阅读器（如 Apple Books、Readest、Calibre 等）打开阅读。

---

## 界面预览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="Z-Library 桌面端深色墨感主题书架" width="100%" /><br />
      <sub><strong>深色墨感主题</strong>：浅色纸感与深色墨感一键切换，统一 5:7 书封排版</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="右侧浮层书籍详情与微信读书/Kindle一键推送" width="100%" /><br />
      <sub><strong>右侧浮层书籍详情</strong>：400px 浮层抽屉，底层 5 列书架零挤压，直达下载与多端传书</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="统一传输列表与云端下载历史" width="100%" /><br />
      <sub><strong>统一传输列表</strong>：实时下载/传书队列与云端历史合二为一，自动标记「已入库」</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="Z-Library 线路与代理自动测速切换" width="100%" /><br />
      <sub><strong>线路巡检与一键测速</strong>：每 30 秒后台健康监测，支持自动择优与代理配置</sub>
    </td>
  </tr>
</table>

---

## 核心能力与使用场景

### 1. Z-Library 书目聚合与多维检索
- **发现书架**：首页聚合「为你推荐」与「热门排行」（默认各展示 20 本并支持继续加载），切入单板块后支持滚动自动加载。
- **高效搜书**：支持 `⌘K` 全局检索书名、作者与 ISBN，保留最近搜索记录，并按格式（EPUB / PDF / MOBI / AZW3 / TXT）、语言与热度/出版年份筛选，支持卡片与列表双视图。
- **零重排详情抽屉**：点击书籍弹出 `400px` 右侧浮层详情，底层多列书架保持原位不挤压，支持 `←` / `→` 方向键快速翻阅相邻书目与 `Esc` 关闭。

### 2. 统一传输管理与本地藏书整合
- **传输列表合二为一**：实时下载/传书队列与云端下载历史统一在一个页面管理（`全部 | 正在传输 | 下载历史`），支持进度展示、取消任务、清空已完成、调用系统阅读器打开以及在文件管理器中定位。
- **防重复消耗额度**：自动对照本地藏书库标注「已入库」，已下载的书籍可直接打开阅读。
- **本地藏书与元数据刮削**：支持点击导入与直接拖拽本地 EPUB / PDF / MOBI / AZW3 入库，内置豆瓣等在线元数据与封面匹配写回，告别残缺书名与空白封面。

### 3. 一键传微信读书 & 推送 Kindle
- 顶部栏常驻「传书」设备状态面板，直观查看 **微信读书**（扫码绑定）与 **Kindle**（SMTP 邮件推送）配置状态。
- 无论是在线检索到的新书，还是本地导入的电子书，均可一键下载并直传微信读书或推送至 Kindle；未绑定时按需弹出配置并在完成后自动续传。

### 4. Z-Library 镜像线路自动巡检、代理与应用内更新
- 后台服务每 30 秒自动检测当前活跃线路延迟，顶部状态徽标实时显示绿色延迟（如 `389 ms`）或红色「不可用」。
- 在「线路与代理」中支持添加个人专属域名、配置 HTTP / SOCKS5 代理、一键「测速并应用」以及自动/手动切源模式。
- 内置 GitHub Releases 更新中心：支持启动自动检测与手动检查新版本、应用内下载对应平台安装包，并通过 `SHA256SUMS.txt` 强制校验完整性后一键打开安装。

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)** 下载最新稳定版本（当前版本：**`v0.1.1`**）的预编译安装包：

| 平台 | 系统要求 | 安装包文件 | 安装方式 |
| --- | --- | --- | --- |
| **macOS（推荐）** | macOS 12+（Apple Silicon & Intel 通用） | [`Noctua_0.1.1_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | 双击打开 `.dmg`，将 `Noctua.app` 拖入「应用程序」 |
| **macOS（便携版）** | macOS 12+（Apple Silicon & Intel 通用） | [`Noctua_0.1.1_macos_universal.app.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后直接运行 `Noctua.app` |
| **Windows** | Windows 10/11（64 位 x64） | [`Noctua_0.1.1_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后运行 `Noctua.exe`（需系统自带 WebView2） |
| **Linux** | 64 位 x86_64 | [`Noctua_0.1.1_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压运行 `noctua`（需安装 `libgtk-3-0` 与 `libwebkit2gtk-4.1-0`） |
| **SHA-256 校验** | 全平台 | [`SHA256SUMS.txt`](https://github.com/QingShan-Xu/noctua/releases/latest) | 使用 `shasum -a 256 -c SHA256SUMS.txt` 校验文件完整性 |

> [!NOTE]
> **macOS 首次打开提示**：预编译的 macOS 应用采用本地 ad-hoc 签名，未经过 Apple 公证。如首次打开时系统提示「无法验证开发者」或「已损坏」，请在终端执行以下命令解除隔离属性后再启动：
> ```bash
> xattr -cr /Applications/Noctua.app
> ```

---

## 本地开发与打包

### 环境要求

- Go 1.26+
- Node.js 20+ 与 pnpm

### 目录结构

```text
.
├── desktop/                # Wails v3 桌面端 Go 服务与窗口入口
│   ├── main.go             # 桌面应用入口（支持 --preview-http 浏览器预览）
│   ├── service.go          # 核心业务、认证与后台线路健康巡检
│   ├── service_library.go  # 本地书库扫描、导入、封面与元数据刮削
│   ├── service_transfer.go # 下载、微信读书上传与 Kindle 推送任务管理
│   ├── http_mux.go         # 封面代理、静态资源与 HTTP RPC 预览路由
│   └── frontend/           # React 19 + TypeScript + Tailwind CSS v4 前端
├── internal/               # 复用的核心协议、传书与电子书元数据包
├── cmd/                    # 命令行工具入口
├── docs/screenshots/       # README 展示用软件实机截图
└── scripts/
    └── package-macos.sh    # macOS Universal .app / .dmg / .zip 打包脚本
```

### 构建、测试与打包

```bash
# 1. 安装前端依赖并构建
cd desktop/frontend
pnpm install
pnpm run build

# 2. 运行桌面端 Go 检查与单元测试
cd ../..
go vet ./desktop/...
go test -v ./desktop/...

# 3. 打包 macOS Universal 安装包（输出 .app、.dmg、.app.zip 与 SHA256SUMS.txt）
VERSION=0.1.0 ARCH=universal ./scripts/package-macos.sh
open -a "build/bin/Noctua.app"
```

### 本地浏览器 HTTP 预览模式

```bash
"build/bin/Noctua.app/Contents/MacOS/noctua" --preview-http 127.0.0.1:19421
```

启动后在浏览器访问 `http://127.0.0.1:19421` 即可调试完整界面与接口交互。

### 发布新版本（GitHub Actions）

仓库已配置 [`.github/workflows/release.yml`](.github/workflows/release.yml)，推送形如 `v0.1.0` 的版本标签即可自动构建全平台安装包并发布至 GitHub Releases：

```bash
git tag v0.1.0
git push origin v0.1.0
```

---

## 免责声明与协议

- **合规与免责声明**：本项目仅供个人学习、技术交流与研究参考，请勿用于任何非法传播、版权侵犯及商业用途。
- **开源协议**：本项目延续采用 [MIT License](./LICENSE)，并完整保留上游项目的原始版权声明。

---

## 致谢

衷心感谢上游开源项目 **[heartleo/zlib](https://github.com/heartleo/zlib)**（MIT License）的作者及所有贡献者。Noctua 桌面客户端在底层通信、账号鉴权、下载解析、微信读书上传、Kindle 推送及电子书元数据读写等核心能力上直接受益并复用了该项目的 `internal/` 核心模块。
