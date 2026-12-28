# Noctua for Apple platforms

Use the full Xcode 27 toolchain and Go from the repository module. From
`apps/apple`, run `scripts/build-app.sh release <output-directory>` to create
a locally signed Noctua.app. Use `debug` for a development build. The script
selects the macOS SDK, builds both Go executables without cgo, generates the
icon and verifies the signature. Run `swift test` after packaging to include
the integration test against those binaries. It creates a private, disposable
library on loopback.

The macOS app starts its own authenticated Core process by default. The
companion program calls Core directly for EPUB assembly, collections and
storage backends that have no HTTP configuration route. A remote connection
uses only the server API. Set the server address under Library in Settings or
supply `NOCTUA_SERVER_URL` and `NOCTUA_TOKEN` when launching the executable.
Remote URLs require HTTPS except on loopback. iOS and iPadOS use this
remote connection. Keys entered in Settings last for the current session.

Use Command-O to import, Command-K for search and actions, and Command-comma
for Settings. The home view shows up to seven recent books and the collection
cards. Open the bookshelf for the complete library.

On macOS, the desktop reader opens as a two-page spread. Use the right rail
to open the contents, ask about the book, review notes, listen, change the
layout, adjust typography or choose a paper. Click the page count to jump to
a reading position. Arrow keys and Space turn pages. Escape closes the current
panel or returns to the shelf. On iOS, tap an empty margin for reading controls.

Click a sentence, double-click a paragraph or drag across a passage to
annotate it. In a desktop spread, hover over the quote action to preview a
short selection on the opposite page. Click it to choose a template and
export a Retina PNG.

The optional `--capture-dir <output-directory>` argument runs a window review
with an isolated local library and quits afterward. Use an unlocked desktop
for ScreenCaptureKit to capture the system compositor. If no stream is available,
the app captures its own live AppKit backing views. This cannot reproduce
all active-window and translucent system effects. Set the optional
`NOCTUA_CAPTURE_EXTRAS` environment variable to a second output directory
to inspect the calendar sheet and the smaller window layouts as well.

The bundled public-domain texts are classical Chinese prose and the complete
English novel from the [plain-text edition of book 1342](https://www.gutenberg.org/ebooks/1342).
The jackets are rendered locally. No account, external model or network
download is needed for the starter library.

## Plugins

Open the Plugins section of Settings to load a registry, install a directory,
manage extensions or open an extension's own UI. Local paths are interpreted
on the server. Enabled content sources appear in the library and command menu.
Only a plugin authentication challenge for the selected source can start an
automatic UI flow. After an authentication change, the failed action retries
once. Closing the sheet cancels that retry.

Each UI uses a nonpersistent WebKit store. The server exchanges the initial
navigation credential for a scoped document URL. The native bridge forwards
only the bound plugin's exported methods and preserves JSON keys. The server
sandbox and content security policy remain in effect.

### Isolated integration tests

Build the application first. With the Xcode developer directory and macOS
SDK selected, run the tests from this directory. Keep the plugin package,
registry and fixture scenario outside the source tree.

~~~sh
python3 scripts/test-plugins.py --registry <registry-file> < <scenario-file>
python3 scripts/test-plugins.py --registry <registry-file> --app <application-bundle> --capture-dir <output-directory> < <scenario-file>
~~~

The external scenario is JSON. Supply an edition object for the EPUB helper
(name, author, language and chapter text), a query, an optional FTS phrase,
an RPC method and args, and a routes object keyed by HTTP method and path.
Each route supplies json and optional form and header expectations, status
and event name. The runner substitutes {provider} and {file} with the two
loopback fixture URLs. Use only synthetic data. For a UI review, steps can
specify a field and value, click a control by ID, wait for a visible or
enabled control, request a capture, wait for a closed sheet or reopen it.
Optional testEvents and reviewEvents maps specify expected request counts.

The production server rejects loopback plugin requests. The runner checks
installation and the initial challenge against the production binary first.
It runs the network portion against the same Go service and REST handler in
a separate temporary test host with loopback enabled. Its proxy accepts only
the two fixture listeners. This host is excluded from the app bundle.
