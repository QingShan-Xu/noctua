<div align="center">

<img src="docs/logo.svg" alt="Noctua" width="84" height="84" />

<h1>Noctua</h1>

<p>
  <strong>深夜里的私人电子书斋 · 找书，藏书，传书</strong><br />
  背靠 Z-Library · EAPI 验真选线与免配置跟随系统代理 · 铅字藏书卡 · 一键传微信读书 / Kindle
</p>

<p>
  <a href="./README.md">English</a> · <strong>简体中文</strong>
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

Noctua **不是一款看书软件**，也不只是一个冷冰冰的下书器。它背靠 **Z-Library**，把找书、整理本地书架与跨设备传书收进一间安静的**「深夜私人书斋」**：

| 常见痛点 | Noctua 怎么解决 |
| --- | --- |
| **域名总失效、还要手动配代理？** | 云端每日按官方 `/eapi/info/domains` 验真同步 + 四路 CDN 并发竞速；启动自动识别系统与本机代理（无需手动填端口），切回窗口自动复检自愈，也支持个人专属域名 |
| **书单零散、下完在文件夹吃灰？** | 一处聚合「今日展台」、推荐、热门、云端收藏、下载记录与本地藏书，并在本地书架提供 **「随手抽一册」** 飞书入桌体验 |
| **工具味重、缺乏阅读气氛？** | **浅色绵纸 + 深色胡桃木书斋**双主题配微噪点纸纹与铜版画夜猫，点击封面无缝飞入带虚线引线与入藏印记的**铅字藏书卡**，原书位留一扇长虹毛玻璃门板 |
| **传书到手机和 Kindle 太繁琐？** | 下载后一键直传 **微信读书** 或推送 **Kindle**，自动匹配本地书库标出「已入库」避免重复扣额度 |
| **缺封面 / 想校勘书目？** | 聚合豆瓣、Open Library、Goodreads、Google Books 与微信读书一键匹配封面与书目；无封面书自动生成古籍布面烫金封面；内置 SHA-256 校验的应用内一键更新 |

---

## 下载与安装

前往 **[GitHub Releases](https://github.com/QingShan-Xu/noctua/releases/latest)** 下载最新版本（当前 **`v0.1.8`**，支持应用内自动检查更新与 SHA-256 完整性校验）：

| 平台 | 系统要求 | 安装包 | 说明 |
| --- | --- | --- | --- |
| **macOS** | macOS 12+（Apple Silicon &amp; Intel 通用） | [`Noctua_0.1.8_macos_universal.dmg`](https://github.com/QingShan-Xu/noctua/releases/latest) | 双击打开 `.dmg`，拖入「应用程序」即可 |
| **Windows** | Windows 10/11（64 位 x64） | [`Noctua_0.1.8_windows_amd64.zip`](https://github.com/QingShan-Xu/noctua/releases/latest) | 解压后运行 `Noctua.exe`（需系统自带 WebView2） |
| **Linux** | 64 位 x86_64 | [`Noctua_0.1.8_linux_amd64.tar.gz`](https://github.com/QingShan-Xu/noctua/releases/latest) | 需安装 `libgtk-3-0` 与 `libwebkit2gtk-4.1-0` |

<details>
<summary><strong>macOS 首次打开提示「无法验证开发者」或「已损坏」怎么办？（点此展开零基础傻瓜教程）</strong></summary>

<br />

**1. 为什么会弹这个提示？**  
Noctua 是免费开源软件，没有向苹果支付每年 99 美元（约 688 元）的商业开发者签名年费。因此从浏览器下载后，苹果系统会自动给软件贴上一个「网络隔离标签」并默认拦截，**并不是软件真的损坏或有病毒**。

**2. 方法一：不用敲代码，在「系统设置」里点允许（优先试这个）**
1. 双击 `.dmg` 把 **Noctua** 拖进 **「应用程序」** 文件夹后，去「应用程序」里双击打开一次 **Noctua**。
2. 弹窗提示拦截时，先点 **「完成」** 或 **「取消」**（**千万不要点「移到废纸篓」**）。
3. 点击屏幕左上角苹果图标 ** → 系统设置 → 隐私与安全性**，一直往下滑到底部的「安全性」区域。
4. 看到「已阻止使用 Noctua」字样后，点击旁边的 **「仍要打开」**，输入你的电脑开机密码即可正常启动。

**3. 方法二：如果提示「已损坏，无法打开」且没有仍要打开按钮（1 分钟复制粘贴法，不会用终端也能照做）**
1. 先确认已经把 **Noctua** 拖进了 **「应用程序」** 文件夹。
2. 同时按下键盘上的 **`Command (⌘) + 空格键`** 呼出搜索框，输入 **`终端`**（英文系统输入 `Terminal`），按一下回车键，会弹出一个文字窗口。
3. 点击下方代码框右上角的「复制」小图标，粘贴到刚才打开的窗口里，再按一下键盘上的 **回车键（Return）**（按完回车没有报错提示就说明成功了）：
   ```bash
   xattr -cr /Applications/Noctua.app
   ```
4. 直接关掉终端窗口，回到「应用程序」里双击 **Noctua** 就能正常打开了。

**4. 这样做有什么后果？安全吗？**  
这行命令的作用**只是撕掉 `Noctua.app` 这一个软件身上的「浏览器下载隔离标签」**，相当于告诉你的电脑：「这个软件是我自己确认要打开的」。  
它**不会关闭苹果系统的安全防护或防火墙，不会修改任何系统文件，对电脑里的其他软件没有任何影响**；解锁一次后，之后每次打开都不会再弹窗。

</details>

---

## 界面预览

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/shelf-dark.png" alt="深焙胡桃木夜读主题" width="100%" /><br />
      <sub><strong>浅色绵纸 / 深色书斋双主题</strong>：微噪点纸纹与夜读胡桃木氛围</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/book-detail-overlay.png" alt="铅字藏书卡与长虹毛玻璃门板" width="100%" /><br />
      <sub><strong>铅字藏书卡抽屉</strong>：封面平滑飞入、原位长虹毛玻璃门板与一键传书</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/transfers.png" alt="下载记录与藏书印记" width="100%" /><br />
      <sub><strong>统一下载记录</strong>：实时进度与云端历史合一，自动盖出「已入库」印记</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mirror-probe.png" alt="线路管理与 EAPI 自动测速选线" width="100%" /><br />
      <sub><strong>免配置线路巡检</strong>：自动跟随系统代理并切换最快官方 EAPI 节点</sub>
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
