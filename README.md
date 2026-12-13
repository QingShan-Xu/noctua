<div align="center">

<img src="docs/logo.svg" alt="Noctua" width="84" height="84" />

<h1>Noctua</h1>

<p>
  <strong>A Midnight Book Study for Finding, Collecting &amp; Sending E-Books</strong><br />
  Powered by Z-Library · EAPI-verified mirrors &amp; auto system proxy · Colophon Book Card · One-click to WeRead / Kindle
</p>

<p>
  <strong>English</strong> · <a href="./README.zh-CN.md">简体中文</a>
</p>

<p>
  <a href="https://github.com/QingShan-Xu/noctua/releases/latest">
    <img src="https://img.shields.io/github/v/release/QingShan-Xu/noctua?display_name=tag&style=flat-square&color=2A231B" alt="Latest Release" />
  </a>
  <a href="https://github.com/QingShan-Xu/noctua/releases">
    <img src="https://img.shields.io/github/downloads/QingShan-Xu/noctua/total?style=flat-square&color=9E4B2D" alt="Downloads" />
  </a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-5C5346?style=flat-square" alt="Platforms" />
  <a href="./LICENSE">
    <img src="https://img.shields.io/github/license/QingShan-Xu/noctua?style=flat-square&color=4D7A63" alt="License" />
  </a>
</p>

<p>
  <a href="#what-it-solves">What It Solves</a> ·
  <a href="#download--installation">Download</a> ·
  <a href="#preview">Preview</a> ·
  <a href="#disclaimer--license">Disclaimer</a> ·
  <a href="#acknowledgments">Acknowledgments</a>
</p>

<br />

<img src="docs/screenshots/shelf-light.png" alt="Noctua Z-Library desktop shelf" width="100%" />

</div>

---

## What It Solves

Noctua is **not an e-book reader**, nor just a cold file downloader. Backed by **Z-Library**, it turns book discovery, local organization, and device delivery into a quiet **midnight book study**:

| Common Pain Point | How Noctua Solves It |
| --- | --- |
| **Mirrors dying & manual proxy hassle?** | Daily official `/eapi/info/domains`-verified mirror sync with 4-way CDN racing, **zero-config automatic system/local proxy detection**, personal domains, and window-focus recovery |
| **Scattered shelves & forgotten books?** | Aggregates Featured Volume (`今日展台`), Recommended, Popular, Cloud Favorites, Download Records, and Local Library with **`Draw a Book` (`随手抽一册`)** to rediscover your shelf |
| **Harsh utility look?** | **Day Vellum & Night Roasted Walnut** themes with micro-paper grain, copperplate Ex Libris Night Cat, cover-flight transitions into a **Colophon Book Card** with dashed leader lines & dated Ex Libris stamps |
| **Tedious device transfers?** | One-click delivery straight to **WeRead** or **Kindle (Send to Kindle)**, plus automatic **In-Library** matching to prevent duplicate downloads |
| **Missing covers / Reading?** | Multi-source cover & metadata matching (Douban, Open Library, Goodreads, Google Books, WeRead) + antique clothbound foil fallback covers; opens directly in your system reader; SHA-256 verified in-app updates |

---

## Download &amp; Installation

Get the latest prebuilt installer (**`v0.1.8`**, with built-in SHA-256 verified auto-updates) from **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)**:

| Platform | System | Installer | Notes |
| --- | --- | --- | --- |
| **macOS** | macOS 12+ (Apple Silicon &amp; Intel) | [`Noctua_0.1.8_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | Open `.dmg` and drag `Noctua.app` to Applications |
| **Windows** | Windows 10/11 (64-bit x64) | [`Noctua_0.1.8_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | Unzip and run `Noctua.exe` (WebView2 required) |
| **Linux** | 64-bit x86_64 | [`Noctua_0.1.8_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | Requires `libgtk-3-0` &amp; `libwebkit2gtk-4.1-0` |

<details>
<summary><strong>macOS says &ldquo;cannot be verified&rdquo; or &ldquo;is damaged&rdquo; on first launch? (Click to expand beginner step-by-step guide)</strong></summary>

<br />

**1. Why does this happen?**  
Noctua is a free open-source project and does not pay Apple's USD 99/year commercial developer certificate fee. Because of that, macOS automatically attaches a &ldquo;downloaded from the internet&rdquo; quarantine tag to the app and blocks it on first launch. **The file is not actually damaged or infected.**

**2. Option A (No Terminal needed, System Settings click-through — try this first):**
1. Open the `.dmg`, drag **Noctua** into the **Applications** folder, then double-click **Noctua** once.
2. When the popup appears, click **Done** or **Cancel** (**do NOT click Move to Trash**).
3. Click the Apple menu ** → System Settings → Privacy &amp; Security**, then scroll down to the **Security** section at the bottom.
4. Click **Open Anyway** next to the message about Noctua, enter your Mac login password, and it will open normally.

**3. Option B (If macOS says &ldquo;Noctua is damaged&rdquo; with no Open Anyway button, 1-minute copy &amp; paste):**
1. Make sure **Noctua** has already been dragged into your **Applications** folder.
2. Press **`Command (⌘) + Space`** on your keyboard to open Spotlight Search, type **`Terminal`**, and press **Return** to open a text window.
3. Click the copy icon in the top-right corner of the box below, paste it into that Terminal window, and press **Return** (nothing printed afterward means it succeeded):
   ```bash
   xattr -cr /Applications/Noctua.app
   ```
4. Close the Terminal window and double-click **Noctua** in **Applications** to open it right away.

**4. What does this do &amp; are there any side effects?**  
This command **only removes the browser-download quarantine tag on `Noctua.app` itself** (telling your Mac: &ldquo;I trust this specific app&rdquo;). It **does NOT turn off macOS Gatekeeper, firewall, or any global system protection**, modifies no system files, and affects no other apps. Once unlocked, Noctua will open normally every time afterward.

</details>

---

## Preview

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="Night Roasted Walnut theme shelf" width="100%" /><br />
      <sub><strong>Day Vellum &amp; Night Study</strong>: Warm paper grain and roasted walnut tones</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="Colophon book card drawer and frosted door" width="100%" /><br />
      <sub><strong>Colophon Book Card</strong>: Smooth cover flight, frosted shelf door &amp; one-click send</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="Unified download records and Ex Libris tags" width="100%" /><br />
      <sub><strong>Download Records</strong>: Active tasks &amp; cloud history with Ex Libris stamps</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="Mirror speed test and auto selection" width="100%" /><br />
      <sub><strong>Zero-Config Mirrors</strong>: Auto-detects system proxy &amp; selects fastest EAPI node</sub>
    </td>
  </tr>
</table>

---

## Disclaimer &amp; License

> [!WARNING]
> **Disclaimer**: This project is for personal learning, technical communication, and research reference only. Any illegal distribution, copyright infringement, or commercial use is strictly prohibited. Users bear full responsibility for compliance with local laws.

Released under the [MIT License](./LICENSE).

---

## Acknowledgments

Special thanks to **[heartleo/zlib](https://github.com/heartleo/zlib)** (MIT License) and all its contributors, whose core packages power Noctua's underlying Z-Library, WeRead/Kindle transfer, and e-book metadata capabilities.
