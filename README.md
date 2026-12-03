<div align="center">

<h1>Noctua</h1>

<p>
  <strong>Cross-platform Z-Library resource aggregator &amp; WeRead / Kindle transfer client</strong><br />
  Find books, auto-switch working domains, match covers &amp; metadata, and send to your reading devices (not an e-book reader).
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

Noctua is **not an e-book reader**. Backed by **Z-Library**, it brings book discovery, local organization, and device delivery into one desktop app:

| Common Pain Point | How Noctua Solves It |
| --- | --- |
| **Addresses keep dying?** | Auto-tests and switches to the fastest working Z-Library address in the background; supports proxies &amp; personal domains |
| **Scattered book lists?** | Aggregates Z-Library Recommended, Popular, Cloud Favorites, Download History, and your Local Library in one place |
| **Not enough daily quota?** | Multi-account switching (WIP...), plus automatic **In Library** matching to avoid duplicate downloads |
| **Tedious device transfers?** | One-click delivery straight to **WeRead** or **Kindle (Send to Kindle)** after downloading |
| **Missing covers / Reading?** | One-click Douban cover &amp; metadata matching; opens books directly in your preferred local reader |

---

## Download &amp; Installation

Get the latest prebuilt installer (**`v0.1.1`**, with built-in update checks) from **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)**:

| Platform | System | Installer | Notes |
| --- | --- | --- | --- |
| **macOS (Recommended)** | macOS 12+ (Apple Silicon &amp; Intel) | [`Noctua_0.1.1_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | Open `.dmg` and drag `Noctua.app` to Applications |
| **macOS (Portable)** | macOS 12+ (Apple Silicon &amp; Intel) | [`Noctua_0.1.1_macos_universal.app.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | Unzip and open `Noctua.app` |
| **Windows** | Windows 10/11 (64-bit x64) | [`Noctua_0.1.1_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | Unzip and run `Noctua.exe` |
| **Linux** | 64-bit x86_64 | [`Noctua_0.1.1_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | Requires `libgtk-3-0` &amp; `libwebkit2gtk-4.1-0` |

> [!NOTE]
> **macOS First Launch**: If macOS says the app cannot be verified or is damaged, run this once in Terminal and reopen:
> ```bash
> xattr -cr /Applications/Noctua.app
> ```

---

## Preview

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="Dark theme shelf" width="100%" /><br />
      <sub><strong>Light &amp; Dark Themes</strong>: One-click theme toggle</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="Book details and one-click transfer" width="100%" /><br />
      <sub><strong>Book Details</strong>: Download or send straight to WeRead &amp; Kindle</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="Unified transfers and history" width="100%" /><br />
      <sub><strong>Unified Transfers</strong>: Active tasks &amp; cloud history with In-Library tags</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="Address speed test and proxy" width="100%" /><br />
      <sub><strong>Address Speed Test &amp; Proxy</strong>: Auto-selects the lowest-latency line</sub>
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
