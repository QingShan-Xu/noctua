# Noctua Server

From the repository root, start a local library with the compiled web app.

```sh
CGO_ENABLED=0 go run ./apps/server --web-dir apps/web/dist
```

Open `http://127.0.0.1:8787/app/`. Omit `--web-dir` for an API-only server.
The web directory is public. Point it at a static build separate from private data.

| Flag | Environment | Default |
| --- | --- | --- |
| `--addr` | `NOCTUA_ADDR` | `127.0.0.1:8787` |
| `--data-dir` | `NOCTUA_DATA_DIR` | `noctua-data` |
| `--web-dir` | `NOCTUA_WEB_DIR` | Disabled |
| `--token` | `NOCTUA_TOKEN` | Unset |
| `--origins` | `NOCTUA_ORIGINS` | Same origin and loopback web clients |
| `--import-dir` | `NOCTUA_IMPORT_DIR` | Direct loopback path imports only |
| `--external-search` | `NOCTUA_EXTERNAL_SEARCH` | Disabled |

Set a token and terminate TLS before exposing the service beyond loopback.
A token protects all API and OPDS requests. Sync requires a token even on
loopback. Use the environment to keep the token out of process arguments.
List trusted browser origins separated by commas.

## Container

```sh
docker build -f apps/server/Dockerfile -t noctua-server .
docker run --rm -p 127.0.0.1:8787:8787 -e NOCTUA_TOKEN -v noctua-data:/data noctua-server
```

The container listens on port 8787 as UID 65532. It uses the volume's
`inbox` directory for path imports. File uploads need no shared directory.

## HTTP integration

All resource paths in this table are relative to `/api/v1/`. Lists are JSON
arrays. Chapter indices are zero-based. Offsets count Unicode code points
in the purified text with a single line feed between blocks.

| Resource | Requests |
| --- | --- |
| `health`, `reading-now`, `stats` | GET |
| `books` | GET with optional `q`, `status`, `collection_id`, `author`, `tag`, `format`, `limit`, `offset` |
| `books/import` | POST a multipart `file` or a JSON object with one of `path` and `url`. TXT imports also create an EPUB. |
| `books/{id}` | GET, PATCH metadata, DELETE |
| `books/{id}/cover`, `books/{id}/download` | GET the cover or original file. Select an edition with `?format=epub` or `?file_id=...`. |
| `books/{id}/convert` | POST to attach EPUB 3 and return the updated book |
| `books/{id}/chapters`, `books/{id}/chapters/{idx}` | GET purified blocks and text. Add `?toc=true` to the list for metadata only. |
| `books/{id}/progress`, `books/{id}/sessions` | PUT reading progress, POST a reading session |
| `annotations`, `annotations/{id}` | GET or POST on the list, PATCH or DELETE by ID |
| `thoughts/export`, `thoughts/card` | GET with `format` and optional `book_id`, POST `annotation_id` or `quote` for SVG |
| `search` | GET with `q` and optional active `book_id` |
| `sources`, `purify` | GET, POST, DELETE with `?id=...` or an ID path segment |
| `sources/import-legado`, `purify/preview` | POST a Legado object or array, POST an object with `text` and `rule` |
| `ai/ask`, `ai/recap`, `ai/gloss`, `ai/characters` | POST `book_id`, `current_chapter_index`, optional exclusive `char_offset`, and a `question` or `selection` where applicable |
| `events` | GET an SSE stream. Refresh library state after reconnecting. |
| `sync` | POST with authentication to reconcile the server library with its configured backends |

The default body limit is 128 MiB for imports and Sync and 2 MiB for
other requests. Article imports use the source engine's anonymous HTTP
client, which rejects private destinations.

Use `/opds` or `/api/v1/opds` for Atom navigation, `/opds/all` and
`/opds/recent` for acquisition feeds, `/opds/opensearch.xml` for the search
template, and `/opds/v2` for JSON. Both `/opds/search` and `/opds/v2`
accept `q`.

The opaque Sync object API lives at `/api/sync/objects`. A
`sync.NoctuaServerBackend` takes the server origin as its base URL.
Object uploads do not automatically apply remote changes to the library.
Use `POST /api/v1/sync` to exchange changes with the server's own library.
For client-only encryption, keep the server as an opaque object store
and configure the same passphrase on the participating clients.

## Go integration

Open `service.Open(service.Config{DataDir: dir})`, defer `app.Close()` and
pass the app to `server.NewHandler(app, server.ServerConfig{})`.
Run `go doc ./core/service App` and `go doc ./core/server ServerConfig`
for the exact signatures.

| Capability | App methods and fields |
| --- | --- |
| Library | `Store`, `Migration`, `ImportFile`, `ImportBytes`, `ImportReader`, `ImportURL`, `ConvertToEPUB`, `BookFile` |
| Providers | `Sources`, `OmniSearch`, `SaveSource`, `DeleteSource`, `ImportLegado`, `SwitchSource` |
| Reading | `GetBookChapters`, `GetChapterContent`, `OpenReader`, `SaveProgress`, `RecordReadingSession`, `GetStats` |
| Notes | `CreateAnnotation`, `UpdateAnnotation`, `DeleteAnnotation`, `Thoughts`, `ExportThoughts`, `QuoteCard`, `SyncVault`, `PushThoughts` |
| Assistance | `AskBook`, `Recap`, `MarginGloss`, `ExtractCharacters`, `Sentences`, `Dictionary` |
| Replication and devices | `SyncStore`, `Sync`, `EnsureBlob`, `SubscribeEvents`, `SendToKindle`, `SendToWeRead` |

Set `NOCTUA_LEGACY_DIR` to import an existing v0.1.x library,
`NOCTUA_OBSIDIAN_DIR` to mirror annotations or `NOCTUA_STARDICT` to open
a dictionary's IFO file. AI requests use local Ollama with `llama3.2` by
default. Configure `NOCTUA_AI_PROVIDER`, `NOCTUA_AI_MODEL`,
`NOCTUA_AI_URL` and `NOCTUA_AI_KEY` for another provider. The URL is the
provider origin, with any reverse proxy prefix. The client adds the API path.
