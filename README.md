<div align="center">

<h1>Noctua</h1>

<p>
  <strong>A native cross-platform Z-Library desktop resource aggregator &amp; transfer workbench</strong><br />
  Search, auto-probe mirrors, manage downloads without wasting daily quota, scrape metadata, and send books to WeRead &amp; Kindle — not an e-book reader.
</p>

<p>
  <strong>English</strong> · <a href="./README.zh-CN.md">简体中文</a>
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
  <a href="#why-noctua">Why Noctua</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#features--workflows">Features</a> ·
  <a href="#download--installation">Download</a> ·
  <a href="#development--building">Development</a> ·
  <a href="#disclaimer--license">Disclaimer</a> ·
  <a href="#acknowledgments">Acknowledgments</a>
</p>

<br />

<img src="docs/screenshots/shelf-light.png" alt="Noctua Z-Library desktop resource aggregator shelf (Light Paper theme)" width="100%" />

</div>

> [!WARNING]
> **Disclaimer**: This project is strictly intended for personal learning, technical research, and educational reference only. Any illegal distribution, copyright infringement, or commercial use is strictly prohibited. Users assume full responsibility for compliance with local laws and regulations.

---

## Why Noctua

**Noctua is not an e-book reader, nor is it just a barebones download script.**

Built with **Wails v3 (Go + React 19 + TypeScript + Tailwind CSS v4)** and backed by **Z-Library**, Noctua is a **desktop book-information aggregator and resource management workbench** designed to eliminate the friction of finding, organizing, and moving e-books across your reading devices:

- **Unified Resource Aggregation & Deduplication**: Brings Z-Library's Recommended shelves, Most Popular lists, Cloud Favorites, Download History, and your Local Library into one workspace. Automatically matches books by Z-Library ID and ISBN to badge already-owned titles as **In Library**, preventing duplicate downloads that waste your daily quota.
- **Resilient Mirror Health Monitoring**: Runs a background health monitor every 30 seconds to track latency and availability of your active Z-Library domain. Supports custom personal domains, HTTP/SOCKS5 proxies, and one-click **Probe & Apply** to switch automatically to the lowest-latency mirror.
- **Seamless Bridge to Your Reading Devices**: Focuses purely on the `Search → Download → Organize Metadata → Deliver` pipeline. Push EPUB/PDF/MOBI/AZW3 titles straight to **WeRead** or **Kindle (Send to Kindle)**, or open downloaded files directly in your favorite reader (Apple Books, Readest, Calibre, etc.).

---

## Screenshots

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="Noctua Dark Graphite theme shelf" width="100%" /><br />
      <sub><strong>Dark Graphite Theme</strong>: Instant Light Paper &amp; Dark Graphite switching with uniform 5:7 cover cards</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="Floating right-side book detail drawer" width="100%" /><br />
      <sub><strong>Zero-Reflow Detail Drawer</strong>: 400px floating overlay keeps the 5-column shelf untouched behind it</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="Unified Transfers and Cloud Download History" width="100%" /><br />
      <sub><strong>Unified Transfers &amp; History</strong>: Live transfer queue and cloud history merged with In-Library badges</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="Z-Library mirror latency probing and proxy settings" width="100%" /><br />
      <sub><strong>Mirror Health Monitor &amp; Proxy</strong>: 30s background checks, custom domains, and one-click fastest mirror</sub>
    </td>
  </tr>
</table>

---

## Features & Workflows

### 1. Z-Library Discovery & Multi-Faceted Search
- **Curated Shelves**: Displays Recommended and Most Popular sections (20 books per section with Load More on the overview, and automatic infinite scroll inside dedicated tabs).
- **Fast Search & Filtering**: Press `⌘K` to search by title, author, or ISBN with recent search history, plus format (`EPUB`, `PDF`, `MOBI`, `AZW3`, `TXT`), language, and sort filters across Card and List layouts.
- **Zero-Reflow Book Inspector**: Clicking any book opens a floating `400px` overlay sheet without shrinking the grid. Step through neighboring titles with `←` / `→` arrow keys and dismiss with `Esc`.

### 2. Unified Transfers & Local Library Management
- **All-in-One Transfer Center**: Combines active downloads/uploads with your cloud download history (`All | Active | History`), offering live progress bars, task cancellation, quick open in system reader, and reveal in Finder / Explorer.
- **Smart Quota Protection**: Cross-references your local library automatically so books you already own show an **In Library** badge with a direct **Open** button.
- **Local Import & Metadata Scraping**: Drag-and-drop or import local EPUB / PDF / MOBI / AZW3 files, filter by format, and enrich missing covers and book metadata (e.g., via Douban) directly into the files.

### 3. One-Click Send to WeRead & Kindle
- Top-bar transfer status popover tracks both **WeRead** (QR code sign-in) and **Kindle** (SMTP Send-to-Kindle) configurations at a glance.
- Download and forward online books—or push local library files—in one click. Missing device setups prompt on demand and resume the transfer automatically once configured.

### 4. Background Mirror Probing, Proxy & In-App Updates
- Live status pill in the top-right shows green latency (e.g. `389 ms`) when healthy and turns red if the active mirror goes offline.
- Add personal Z-Library domains, configure HTTP/SOCKS5 proxies, and toggle between **Auto** (auto-applies the lowest-latency reachable mirror) and **Manual** selection.
- Built-in GitHub Releases update checker automatically detects new versions, downloads the matching platform installer in-app, and verifies `SHA256SUMS.txt` integrity before opening.

---

## Download & Installation

Download prebuilt installers from **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)** (latest version: **`v0.1.1`**):

| Platform | Requirements | Installer Asset | How to Install |
| --- | --- | --- | --- |
| **macOS (Recommended)** | macOS 12+ (Apple Silicon & Intel Universal) | [`Noctua_0.1.1_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | Open `.dmg` and drag `Noctua.app` into Applications |
| **macOS (Portable)** | macOS 12+ (Apple Silicon & Intel Universal) | [`Noctua_0.1.1_macos_universal.app.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | Unzip and launch `Noctua.app` |
| **Windows** | Windows 10/11 (64-bit x64) | [`Noctua_0.1.1_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | Unzip and run `Noctua.exe` (uses built-in WebView2) |
| **Linux** | 64-bit x86_64 | [`Noctua_0.1.1_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | Extract and run `noctua` (requires `libgtk-3-0` & `libwebkit2gtk-4.1-0`) |
| **Checksums** | All platforms | [`SHA256SUMS.txt`](https://github.com/QingShan-Xu/noctua/releases/latest) | Verify with `shasum -a 256 -c SHA256SUMS.txt` |

> [!NOTE]
> **macOS First-Launch Tip**: Prebuilt macOS releases are ad-hoc signed rather than Apple-notarized. If macOS reports the app cannot be verified or is damaged on first launch, clear the quarantine attribute in Terminal and reopen:
> ```bash
> xattr -cr /Applications/Noctua.app
> ```

---

## Development & Building

### Prerequisites

- Go 1.26+
- Node.js 20+ and pnpm

### Project Structure

```text
.
├── desktop/                # Wails v3 desktop Go services & entrypoint
│   ├── main.go             # Desktop entrypoint (supports --preview-http)
│   ├── service.go          # Auth, feeds, and 30s background mirror health monitor
│   ├── service_library.go  # Local library scanner, drag/drop import & metadata scraper
│   ├── service_transfer.go # Download, WeRead upload & Kindle SMTP push manager
│   ├── http_mux.go         # Cover proxy, static assets & HTTP RPC preview routes
│   └── frontend/           # React 19 + TypeScript + Tailwind CSS v4 UI
├── internal/               # Reused core protocol, transfer & e-book metadata packages
├── cmd/                    # CLI entrypoint
├── docs/screenshots/       # App screenshots for README
└── scripts/
    └── package-macos.sh    # macOS Universal .app / .dmg / .zip packaging script
```

### Build, Test & Package Locally

```bash
# 1. Install frontend dependencies and build
cd desktop/frontend
pnpm install
pnpm run build

# 2. Run Go static checks and desktop unit tests
cd ../..
go vet ./desktop/...
go test -v ./desktop/...

# 3. Package macOS Universal installers (.app, .dmg, .app.zip & SHA256SUMS.txt)
VERSION=0.1.0 ARCH=universal ./scripts/package-macos.sh
open -a "build/bin/Noctua.app"
```

### Local Browser HTTP Preview Mode

```bash
"build/bin/Noctua.app/Contents/MacOS/noctua" --preview-http 127.0.0.1:19421
```

Open `http://127.0.0.1:19421` in your browser to inspect and test the full UI and API flow.

### Automated Releases (GitHub Actions)

[`.github/workflows/release.yml`](.github/workflows/release.yml) builds all platform installers and publishes a GitHub Release automatically whenever a version tag (`v*`) is pushed:

```bash
git tag v0.1.0
git push origin v0.1.0
```

---

## Disclaimer & License

- **Disclaimer**: This software is provided solely for personal study, technical communication, and research reference. Please do not use it for illegal redistribution, copyright infringement, or commercial purposes.
- **License**: Released under the [MIT License](./LICENSE), preserving the original upstream copyright notice.

---

## Acknowledgments

Special thanks to the author and contributors of the upstream open-source project **[heartleo/zlib](https://github.com/heartleo/zlib)** (MIT License). Noctua directly builds upon and reuses its `internal/` core packages for Z-Library communication, authentication, download resolution, WeRead/Kindle delivery, and e-book metadata handling.
