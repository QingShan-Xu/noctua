# Noctua plugins

Each plugin directory contains a `plugin.json` manifest and a relative entrypoint.
The [manifest schema](schema/plugin.schema.json) uses JSON Schema draft 2020-12.
The reader embeds it for offline validation. The five examples use a synchronous
JavaScript function named `run(input, host)`. These original examples
use fixture hosts in Node tests. Their manifests remain valid. New runtime
plugins expose named ES module exports and own their integrations.

| Capability | Input and result | Example |
| --- | --- | --- |
| `content_source` | Search an OPDS 2 feed and return normalized publication records | [Public catalog](examples/opds-public-catalog/) |
| `metadata_provider` | Look up a preprint ID and return descriptive fields or null | [arXiv metadata](examples/arxiv-metadata/) |
| `purify_transform` | Repair soft wraps in a prose block while preserving verse | [Editorial cleanup](examples/cjk-editorial-purify/) |
| `assist` | Send selected text and a bounded speed to a local speech engine | [Kokoro](examples/local-kokoro-tts/) |
| `export_knowledge` | Append a quoted selection and optional note to a daily note | [Obsidian](examples/obsidian-daily-notes/) |
| `deliver_book` | Deliver a temporary copy of a selected book | `deliver(path, meta)` |

## Manifest and integrity

Use a lowercase ID with dot or hyphen separators, a display name, a version
such as `1.0.0`, a description, one or more unique capabilities and a relative
entrypoint such as `main.js`. Permissions default to an empty list. Unknown
fields, duplicate keys and parent path segments fail validation.

`reader.ValidatePluginManifest` accepts JSON bytes. `reader.LoadPluginManifest`
takes a manifest filename, confines entrypoint lookup to its directory and
checks the optional `sha256` against the entrypoint bytes. Each example supplies
a digest. Refresh it after editing the script. A digest in a manifest detects
accidental changes. The installer must also verify the package against a digest
from a trusted source before loading any code.

The optional `icon` is display metadata. The optional `ui` points to a
regular file under `ui/`, typically `ui/index.html`. Parent segments,
absolute paths and symbolic links in packages are rejected.

## Registry and installation

A registry is a JSON array of objects with `id`, `name`, `version`,
`description`, `capabilities`, `package_url`, `sha256`, `has_ui` and optional
`author` and `icon`. A wrapper with a single `plugins` array is also accepted.
It contains no code or settings. Obtain the digest from a trusted source.

- For an HTTPS zip, send the SHA-256 of the archive bytes. A local zip uses
  the same digest. Place `plugin.json` at the root or in one top-level folder.
- For a local directory, use `plugin.DirectorySHA256`. In Go's `fs.WalkDir`
  order, feed each regular file's relative slash-separated UTF-8 name, a NUL
  byte and its binary SHA-256 digest into one SHA-256 hash. Encode the final
  digest as hex. This includes UI assets and the manifest.
- Local development installs without an expected package hash require the
  manifest's entrypoint digest. This detects accidental changes to the entry
  script only. The manager records the installed tree digest and checks it
  again at startup. Each package is limited to 32 MiB and 1,024 entries.
- Installation creates `plugins/<id>/pkg`, `data` and `state.json` in the
  application data directory. Installation enables the plugin. Disabling
  preserves its data. Uninstalling removes the entire plugin directory.

## Runtime

MoeJS v0.2.0-alpha.7 links relative `.js`, `.mjs` and `.ts` imports inside
the package. Each call gets a fresh runtime, event loop, a 32 MiB JavaScript
memory limit and a 60-second deadline by default. The runtime disables
dynamic code generation. The host waits for promises and exchanges JSON.
The only Noctua global contains `noctua.pluginId` and `noctua.dataDir`
(`/data`). Use `node:buffer` or the global `Buffer` for binary data.

| Permission | Access |
| --- | --- |
| `network:http` | Public HTTP and HTTPS via fetch, with streams, URL and AbortController |
| `network:https` | Public HTTPS only |
| `storage:sandbox`, `storage:plugin` | `node:fs` and `node:fs/promises` on the plugin's private writable mount |
| `ui:webview` | Declare a bundled UI using the manifest's `ui` field |
| `assist:local-tts`, `export:markdown` | Legacy manifest grants for the corresponding examples |

The transport checks addresses before connecting, including proxy targets.
It blocks private networks, loopback, link-local and metadata services.
Redirects are limited to ten. Credentials are stripped across origins.
A configured proxy is trusted to enforce its own DNS and egress policy too.

## Named exports

Export only the methods the plugin implements. Pages start at one. The
opaque reference in `book_url` belongs to the plugin. The provider supplies
`source_id` and `source_name` from the installed manifest.

| JavaScript method | Result |
| --- | --- |
| `search(query, page)`, `discover(category, page)` | Array of source books with `title`, `book_url` and optional `authors`, `format`, `cover_url`, `description` and `tags` |
| `categories()` | Array of objects with `name` and `url` |
| `getDetail(ref)` | One source book |
| `getTOC(ref)` | Array of chapters with `chapter_index`, `title` and `href` |
| `getChapter(href)` | Chapter text |
| `download(ref, destPath)` | Write a nonempty file to the supplied `/data/.downloads/<id>.bin`. Return `{path: destPath, format: "epub"}` or name a file directly under the same directory. |
| `deliver(path, meta)` | JSON result. The temporary copy is under `/data/.inbox/`. Metadata includes `book_id`, `title`, `authors`, `isbn` and `format`. |
| `lookupMetadata(input)`, `purify(input)` | Metadata and text transformations through the general RPC endpoint |

Other named exports are private UI operations. A business method can return
`{needsAuth: true, message: "Sign in"}` to request the plugin's UI or an
`error` string for a public failure. Keep secrets out of results and messages.

## Client integration

All paths below are relative to `/api/v1/plugins`. Use the server bearer when
configured. Filesystem sources follow the server's book import boundary.
Without a configured import directory, only direct loopback clients without
an Origin header can supply paths.

| Method and path | Input | Success |
| --- | --- | --- |
| GET collection | None | Installed plugins with manifest, enabled, has_ui, ui_url, methods and installed_at in Unix milliseconds |
| GET `/registry` | `source` query with a local path or HTTPS URL | Registry entries |
| POST `/install` | JSON with either `path` or `url`, and `sha256` | 201 and installed plugin |
| PATCH `/{id}` | JSON with boolean `enabled` | Updated plugin |
| DELETE `/{id}` | None | 204 |
| POST `/{id}/call/{method}` | JSON with an `args` array | JSON with `result`, `needs_auth` and `message` |
| GET `/{id}/search`, `/{id}/discover` | `q` or `category`, optional `page` | Source books |
| GET `/{id}/detail` | `ref` | Source book |
| POST `/{id}/acquire` | JSON with `ref` | Imported book and a `book:imported` event |
| POST `/{id}/deliver` | JSON with `book_id` | RPC result |
| GET `/{id}/ui/` | Optional relative asset path | Sandboxed HTML entry or static file |

On a business endpoint, HTTP 401 with `needs_auth: true`, `plugin_id` and
`message` means the client should open that plugin's `ui_url`. A normal
server authentication failure has no `needs_auth` field. Public business
errors return HTTP 422. Generic calls keep the authentication flag in the
successful RPC envelope.

Embed the UI in its own iframe or web view. Prefer an Authorization header.
For navigation, only UI GET requests also accept the server token in
`ui_token`. Avoid recording query strings in logs. The CSP isolates the
document in an opaque origin. The injected bridge uses a one-hour bearer
scoped to this plugin's assets and calls. It prefers a client-provided
`window.__NOCTUA_TOKEN__` when present.

- `await window.noctuaPlugin.call(method, ...args)` resolves to the unwrapped
  result. To use a parent proxy, set `window.__NOCTUA_PROXY__` in the frame.
  The parent receives `type: "noctua-plugin-call"`, `plugin_id`, `method`
  and `args`. Check the source window and bound plugin ID before replying
  on `event.ports[0]` with `{result}` or `{error}`.
- `window.noctuaPlugin.notify(event, payload)` sends a message with
  `type: "noctua-plugin"`, `plugin_id`, `event` and `payload` to the parent
  and to the SwiftUI WebKit handler named `noctua`. Handle `auth-changed`,
  `close` and `toast` in the client.
