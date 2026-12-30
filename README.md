# Noctua

**An open-source, local-first reading workspace and personal e-book library.**

English · [简体中文](./README.zh-CN.md)

Noctua combines a pure Go library and typesetting core with native Apple SwiftUI, cross-platform MyGo GPU, Astro web, and self-hosted server apps. Your books, highlights, notes, and sync state stay under your control with zero paywalls.

See [docs/DESIGN.md](./docs/DESIGN.md) for the full product and technical architecture.

## Highlights

- **Personal Library & Formats (`core/library`, `core/format`)**: SQLite + FTS5 full-text search, multi-format editions per book, EPUB/TXT/Markdown/HTML/DOCX/FB2/MOBI/AZW3/PDF handling, EPUB 3 conversion, and built-in OPDS 1.2 / 2.0 feeds.
- **Optical Reading & Typesetting (`core/reader`)**: CJK optical margin alignment and line-breaking engine, unified text locators across formats and devices, five calibrated reading papers, highlights, notes, and calendar quote cards.
- **Open Content Sources & Purification (`core/source`, `core/purify`)**: Unified source abstraction for local files, OPDS, RSS/Atom, Readability web articles, and sandboxed Legado rule imports with multi-scope text purification and Chinese conversion.
- **Sync & Knowledge Flow (`core/sync`, `core/knowledge`)**: Incremental OpLog/HLC sync over local directories, WebDAV, S3-compatible storage, or Noctua Server with optional client-side encryption; export thoughts to Markdown, Obsidian, Anki, CSV, and SVG quote cards.
- **Quiet BYOK AI & Assist (`core/assist`)**: Spoiler-free Ask Book bounded to your current reading position, recap, margin gloss, character notes, StarDict lookup, vocabulary, and TTS — Ollama by default or any OpenAI-compatible provider.
- **Sandboxed Plugins (`core/plugin`, `plugins/noctua`)**: Manifest-validated, SHA-256 verified JavaScript plugins running in a memory- and time-bounded MoeJS runtime with strict network/filesystem isolation and optional sandboxed UI frames.

## Repository Structure

| Path | Description |
| --- | --- |
| [`core/`](./core/) | Platform-independent pure Go core (`library`, `format`, `source`, `purify`, `reader`, `sync`, `knowledge`, `assist`, `plugin`, `server`, `service`, `model`) |
| [`apps/apple/`](./apps/apple/README.md) | Native SwiftUI app for macOS, iOS, and iPadOS backed by Noctua Core |
| [`apps/client/`](./apps/client/) | Cross-platform MyGo GPU client (Windows, Linux, Android) with native bridges |
| [`apps/server/`](./apps/server/README.md) | Standalone Go HTTP/SSE API, OPDS 1.2/2.0, and Sync server (single binary & Docker) |
| [`apps/web/`](./apps/web/) | Astro landing page, documentation site, and browser/PWA reader |
| [`plugins/noctua/`](./plugins/noctua/) | Plugin JSON Schema and bundled plugin packages |
| [`internal/`](./internal/) | Reused pure Go packages (`ebookmeta`, `metasource`, `weread`, `guard`) |
| [`docs/DESIGN.md`](./docs/DESIGN.md) | Product philosophy and technical architecture specification |
| [`docs/plugin-architecture.md`](./docs/plugin-architecture.md) | Sandboxed plugin architecture, security model, and contract specification |

## Quick Start

### Run the Server & Web App

```sh
# Build the web app
(cd apps/web && pnpm install && pnpm run build)

# Start Noctua Server serving the web app at http://127.0.0.1:8787/app/
CGO_ENABLED=0 go run ./apps/server --web-dir apps/web/dist
```

Or run the API-only server in Docker — see [apps/server/README.md](./apps/server/README.md).

### Build the Apple App (macOS)

```sh
cd apps/apple
scripts/build-app.sh release <output-directory>
```

See [apps/apple/README.md](./apps/apple/README.md) for Xcode requirements, remote server configuration, and integration tests.

### Development Checks

```sh
go vet ./...
go test ./...
node --test plugins/noctua/examples.test.mjs
```

## License & Acknowledgments

Released under the [MIT License](./LICENSE).

The reused pure Go packages under `internal/` (`ebookmeta`, `metasource`, `weread`, and `guard`) originate from **[heartleo/zlib](https://github.com/heartleo/zlib)** (MIT License).
