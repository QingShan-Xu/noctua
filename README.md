<div align="center">

<img src="docs/logo.svg" alt="Noctua" width="84" height="84" />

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
