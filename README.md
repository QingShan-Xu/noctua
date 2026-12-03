<div align="center">

<h1>Noctua</h1>

<p><strong>轻量、优雅的原生跨平台电子书桌面客户端</strong><br />基于 Wails v3（Go + React 19 + TypeScript + Tailwind CSS v4）构建</p>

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
  <a href="#界面预览">界面预览</a> ·
  <a href="#核心特性">核心特性</a> ·
  <a href="#下载与安装">下载与安装</a> ·
  <a href="#本地开发与打包">本地开发与打包</a> ·
  <a href="#免责声明与协议">免责声明与协议</a> ·
  <a href="#致谢">致谢</a>
</p>

<br />

<img src="docs/screenshots/shelf-light.png" alt="Noctua 精选书架（浅色纸感）" width="100%" />

</div>

> [!WARNING]
> **免责声明**：本项目仅供个人学习、技术交流与研究参考，严禁用于任何违反当地法律法规或侵犯版权的非法传播、分发及商业用途。使用本项目及其衍生构建所产生的一切行为与后果均由使用者自行承担。

---

## 界面预览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="深色墨感主题" width="100%" /><br />
      <sub><strong>深色墨感主题</strong>：浅色纸感与深色墨感一键切换</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="右侧浮层书籍详情" width="100%" /><br />
      <sub><strong>右侧浮层书籍详情</strong>：400px 浮层抽屉，底层 5 列书架零挤压</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="统一传输列表" width="100%" /><br />
      <sub><strong>统一传输列表</strong>：实时传输队列与云端下载历史合二为一</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="线路与代理测速" width="100%" /><br />
      <sub><strong>线路健康巡检与一键测速</strong>：每 30 秒后台巡检并支持自动择优</sub>
    </td>
  </tr>
</table>

---

## 核心特性

- **精选书架与高效检索**
  - 首页展示「为你推荐」与「热门排行」（默认各 20 本 + 继续加载），进入单板块后支持滚动自动加载。
  - 统一 `5:7` 比例书封卡片排版，支持卡片 / 列表双视图切换、`⌘K` 全局检索、最近搜索记录及格式/语言/排序筛选。
- **右侧浮层书籍详情**
  - 点击任意书籍以 `400px` 浮层抽屉展示详情与元数据，底层多列书架保持原位不挤压、不重排。
  - 支持点击左侧遮罩或 `Esc` 关闭，以及方向键 `←` / `→` 连续切换浏览相邻书籍。
- **统一传输列表**
  - 将实时下载/传书任务与云端下载历史整合为同一页面，支持 `全部 | 正在传输 | 下载历史` 分段视图与「清空已完成」。
  - 自动匹配本地藏书并标记「已入库」，支持取消进行中的任务、一键打开阅读及在文件管理器中定位。
- **微信读书与 Kindle 传书**
  - 顶部栏聚合「传书」设备状态面板，支持微信读书扫码绑定上传与 Kindle SMTP 推送，未配置时按需引导并在绑定后自动续传。
- **本地藏书与元数据匹配**
  - 支持点击导入与文件直接拖入书库，按格式快速过滤，支持本地电子书封面预览与豆瓣等在线元数据刮削写回。
- **后台线路健康巡检与代理**
  - 后台服务每 30 秒定时检测当前活跃线路状态，右上角实时展示绿色延迟或红色不可用状态。
  - 支持自定义个人域名、HTTP/SOCKS5 代理配置，以及一键「测速并应用」（自动模式优先切换至延迟最低的可用线路）。

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)** 下载最新稳定版本（当前版本：**`v0.1.0`**）的预编译安装包：

| 平台 | 系统要求 | 安装包文件 | 安装方式 |
| --- | --- | --- | --- |
| **macOS（推荐）** | macOS 12+（Apple Silicon & Intel 通用） | [`Noctua_0.1.0_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | 双击打开 `.dmg`，将 `Noctua.app` 拖入「应用程序」 |
| **macOS（便携版）** | macOS 12+（Apple Silicon & Intel 通用） | [`Noctua_0.1.0_macos_universal.app.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后直接运行 `Noctua.app` |
| **Windows** | Windows 10/11（64 位 x64） | [`Noctua_0.1.0_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后运行 `Noctua.exe`（需系统自带 WebView2） |
| **Linux** | 64 位 x86_64 | [`Noctua_0.1.0_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压运行 `noctua`（需安装 `libgtk-3-0` 与 `libwebkit2gtk-4.1-0`） |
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
