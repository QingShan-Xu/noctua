# Noctua

**开源、本地优先的跨平台阅读器与个人电子书库。**

[English](./README.md) · 简体中文

Noctua 以纯 Go 核心引擎为底座，搭配苹果官方 SwiftUI 原生客户端、MyGo 跨平台 GPU 客户端、Astro 官网与 Web 阅读端，以及可自托管的 Go Server。书籍、划线、批注与同步数据完全归你所有，零付费墙。

完整的产品理念与技术架构设计请参阅 [docs/DESIGN.md](./docs/DESIGN.md)。

## 核心能力

- **个人书库与格式引擎（`core/library`、`core/format`）**：SQLite + FTS5 全文检索、一书多格式聚合、支持 EPUB / TXT / Markdown / HTML / DOCX / FB2 / MOBI / AZW3 / PDF 解析与 EPUB 3 转换，内置 OPDS 1.2 / 2.0 书库服务。
- **光学纸面与中文排版（`core/reader`）**：纯 Go 中文断行与光学边距对齐引擎、跨格式与跨设备统一文本定位锚点（Unified Locator）、五张校准纸面、划线批注与日历书摘卡。
- **开放内容源与正文净化（`core/source`、`core/purify`）**：统一内容源抽象，支持本地文件、OPDS、RSS/Atom、网页正文提取与受限沙箱 Legado 规则导入，内置多级正文净化与中文繁简转换。
- **全端同步与知识流（`core/sync`、`core/knowledge`）**：基于 OpLog + HLC 的增量同步，支持本地目录、WebDAV、S3 兼容存储与自托管 Noctua Server 及可选端到端加密；支持导出至 Markdown、Obsidian、Anki、CSV 与 SVG 书摘卡。
- **克制的 BYOK AI 精读（`core/assist`）**：严格按当前阅读进度截断的防剧透问书、前情提要、页边眉批、人物脉络，以及离线 StarDict 词典、生词本与听书——默认支持本地 Ollama，也可接入任意兼容模型。
- **沙箱插件生态（`core/plugin`、`plugins/noctua`）**：基于 JSON Schema 与 SHA-256 校验的 JavaScript 插件体系，在内存与超时受限的 MoeJS 运行时中执行，严格隔离网络与文件系统，并支持独立沙箱 UI。

## 仓库结构

| 路径 | 说明 |
| --- | --- |
| [`core/`](./core/) | 平台无关的纯 Go 核心引擎（`library`、`format`、`source`、`purify`、`reader`、`sync`、`knowledge`、`assist`、`plugin`、`server`、`service`、`model`） |
| [`apps/apple/`](./apps/apple/README.md) | 面向 macOS / iOS / iPadOS 的原生 SwiftUI 客户端 |
| [`apps/client/`](./apps/client/) | 面向 Windows / Linux / Android 的 MyGo GPU 客户端与原生桥接 |
| [`apps/server/`](./apps/server/README.md) | 独立运行的 Noctua Server（HTTP/SSE API、OPDS 1.2/2.0、Sync 服务，单二进制与 Docker） |
| [`apps/web/`](./apps/web/) | Astro 官网落地页、文档站与浏览器/离线 Web 阅读端 |
| [`plugins/noctua/`](./plugins/noctua/) | 插件 Manifest JSON Schema 与内置插件包 |
| [`internal/`](./internal/) | 复用的纯 Go 底层包（`ebookmeta`、`metasource`、`weread`、`guard`） |
| [`docs/DESIGN.md`](./docs/DESIGN.md) | 产品与技术架构设计方案 |
| [`docs/plugin-architecture.md`](./docs/plugin-architecture.md) | 插件体系架构、安全隔离模型与协议规范 |

## 快速开始

### 启动 Server 与 Web 端

```sh
# 构建 Web 端
(cd apps/web && pnpm install && pnpm run build)

# 启动 Noctua Server，浏览器访问 http://127.0.0.1:8787/app/
CGO_ENABLED=0 go run ./apps/server --web-dir apps/web/dist
```

也可通过 Docker 部署纯服务端，详见 [apps/server/README.md](./apps/server/README.md)。

### 构建 Apple 客户端（macOS）

```sh
cd apps/apple
scripts/build-app.sh release <output-directory>
```

Xcode 环境要求、远程服务端连接与集成测试说明请参阅 [apps/apple/README.md](./apps/apple/README.md)。

### 开发检查

```sh
go vet ./...
go test ./...
node --test plugins/noctua/examples.test.mjs
```

## 开源协议与致谢

本项目采用 [MIT License](./LICENSE) 开源协议。

`internal/` 目录下复用的纯 Go 底层包（`ebookmeta`、`metasource`、`weread` 与 `guard`）源自 **[heartleo/zlib](https://github.com/heartleo/zlib)**（MIT License）。
