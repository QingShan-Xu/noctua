<div align="center">

<h1>Noctua</h1>

<p>
  <strong>背靠 Z-Library 的跨平台电子书资源聚合与多端传书桌面端</strong><br />
  找书聚合、自动切换可用地址、封面信息匹配、一键传微信读书 / Kindle（非阅读器）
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
  <a href="#能解决什么问题">能解决什么</a> ·
  <a href="#下载与安装">下载安装</a> ·
  <a href="#界面预览">界面预览</a> ·
  <a href="#免责声明与协议">免责声明</a> ·
  <a href="#致谢">致谢</a>
</p>

<br />

<img src="docs/screenshots/shelf-light.png" alt="Noctua 精选书架" width="100%" />

</div>

---

## 能解决什么问题

Noctua **不是一款看书软件**，而是背靠 **Z-Library** 的电子书资源整合与传书桌面工具，集中解决找书与传书全流程痛点：

| 常见痛点 | Noctua 怎么解决 |
| --- | --- |
| **地址总失效？** | 后台自动测速并切换可用地址，支持代理与个人专属域名 |
| **找书信息散？** | 一处聚合 Z-Library 推荐、热门、云端收藏、下载历史与本地藏书 |
| **额度不够用？** | 支持多账号切换（开发中...），并自动匹配本地书库标出「已入库」防重复下载 |
| **传书步骤碎？** | 下载后一键直传 **微信读书** 或推送 **Kindle** |
| **缺封面 / 想看书？** | 一键匹配豆瓣封面与书目信息；**不内置阅读器**，直接调用系统阅读器打开 |

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)** 下载最新版本（**`v0.1.1`**，内置自动检查更新）：

| 平台 | 系统要求 | 安装包 | 说明 |
| --- | --- | --- | --- |
| **macOS（推荐）** | macOS 12+（Apple Silicon &amp; Intel 通用） | [`Noctua_0.1.1_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | 双击打开 `.dmg`，拖入「应用程序」即可 |
| **macOS（便携版）** | macOS 12+（Apple Silicon &amp; Intel 通用） | [`Noctua_0.1.1_macos_universal.app.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后直接打开 `Noctua.app` |
| **Windows** | Windows 10/11（64 位 x64） | [`Noctua_0.1.1_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后运行 `Noctua.exe` |
| **Linux** | 64 位 x86_64 | [`Noctua_0.1.1_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | 需安装 `libgtk-3-0` 与 `libwebkit2gtk-4.1-0` |

> [!NOTE]
> **macOS 首次打开提示**：如系统提示「无法验证开发者」或「已损坏」，在终端执行一次以下命令再打开即可：
> ```bash
> xattr -cr /Applications/Noctua.app
> ```

---

## 界面预览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="深色墨感主题" width="100%" /><br />
      <sub><strong>浅色 / 深色双主题</strong>：一键切换外观</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="书籍详情与一键传书" width="100%" /><br />
      <sub><strong>书籍详情抽屉</strong>：直达下载、传微信读书与推 Kindle</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="统一传输列表" width="100%" /><br />
      <sub><strong>统一传输列表</strong>：下载队列与历史合二为一，自动标出「已入库」</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="地址测速与代理" width="100%" /><br />
      <sub><strong>地址测速与代理</strong>：自动切换延迟最低的可用线路</sub>
    </td>
  </tr>
</table>

---

## 免责声明与协议

> [!WARNING]
> **免责声明**：本项目仅供个人学习、技术交流与研究参考，严禁用于任何违反当地法律法规或侵犯版权的非法传播、分发及商业用途。使用本项目所产生的一切行为与后果均由使用者自行承担。

本项目采用 [MIT License](./LICENSE) 开源协议。

---

## 致谢

衷心感谢上游开源项目 **[heartleo/zlib](https://github.com/heartleo/zlib)**（MIT License）的作者及所有贡献者，Noctua 底层核心通信、传书与电子书元数据处理能力均基于该项目构建。
