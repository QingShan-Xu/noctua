#if os(macOS)
    import AppKit
    import WebKit
    import SwiftUI

    // A non-interactive anchor under the first result, available only in capture mode.
    struct ReviewTarget: NSViewRepresentable {
        final class Anchor: NSView {
            override func hitTest(_ point: NSPoint) -> NSView? { nil }
        }
        static weak var current: Anchor?
        func makeNSView(context: Context) -> Anchor {
            let view = Anchor()
            Self.current = view
            return view
        }
        func updateNSView(_ view: Anchor, context: Context) { Self.current = view }
        static func click() throws {
            guard let anchor = current, let window = anchor.window else { throw ServiceError("No button anchor") }
            let point = anchor.convert(NSPoint(x: anchor.bounds.midX, y: anchor.bounds.midY), to: nil)
            for type in [NSEvent.EventType.leftMouseDown, .leftMouseUp] {
                guard
                    let event = NSEvent.mouseEvent(
                        with: type, location: point, modifierFlags: [], timestamp: ProcessInfo.processInfo.systemUptime,
                        windowNumber: window.windowNumber, context: nil, eventNumber: 1, clickCount: 1, pressure: 1)
                else { throw ServiceError("Cannot create window event") }
                window.sendEvent(event)
            }
        }
    }

    // An opt-in review on a disposable local test server. The fixture owns the UI
    // selectors. No extension-specific script or account information is bundled.
    @MainActor enum PluginReview {
        private struct Step: Decodable {
            let field, value, click, visible, enabled, capture: String?
            let reopen, closed: Bool?
        }

        static var webView: WKWebView? {
            func locate(_ view: NSView) -> WKWebView? {
                if let web = view as? WKWebView { return web }
                for child in view.subviews where !child.isHidden {
                    if let web = locate(child) { return web }
                }
                return nil
            }
            for window in NSApp.windows where window.isVisible {
                if let root = window.contentView, let web = locate(root) { return web }
            }
            return nil
        }
        private static func waitFor(_ label: String, _ predicate: () async throws -> Bool) async throws {
            for _ in 0..<140 {
                if try await predicate() { return }
                try await Task.sleep(for: .milliseconds(120))
            }
            throw ServiceError("Timed out waiting for " + label)
        }
        private static func interact(_ step: Step) async throws {
            let args = [
                "field": step.field, "value": step.value, "click": step.click,
                "visible": step.visible, "enabled": step.enabled,
            ].compactMapValues { $0 }
            try await waitFor("WebKit interaction") {
                guard let web = webView, !web.isLoading, web.url != nil else { return false }
                return try await withCheckedThrowingContinuation { continuation in
                    web.callAsyncJavaScript(
                        """
                        const get = id => document.getElementById(id);
                        if (!window.noctuaPlugin || document.readyState !== "complete") return false;
                        if (step.visible && !get(step.visible)?.getClientRects().length) return false;
                        if (step.enabled && (!get(step.enabled) || get(step.enabled).disabled)) return false;
                        if (step.field) {
                            const el = get(step.field);
                            if (!el || el.disabled) return false;
                            el.value = step.value;
                            el.dispatchEvent(new Event('input', {bubbles:true}));
                        }
                        if (step.click) {
                            const el = get(step.click);
                            if (!el || el.disabled || !el.getClientRects().length) return false;
                            el.click();
                        }
                        return true;
                        """, arguments: ["step": args], in: nil, in: .page
                    ) { result in
                        switch result {
                        case .success(let response): continuation.resume(returning: response as? Bool == true)
                        case .failure: continuation.resume(throwing: ServiceError("WebKit interaction failed"))
                        }
                    }
                }
            }
        }

        static func run(_ library: Library, shot: (String) async throws -> Void) async throws {
            let env = ProcessInfo.processInfo.environment
            let store = library.plugins
            guard library.core.directory != nil, store.installed.isEmpty,
                let address = env["NOCTUA_TEST_SERVER"], address.hasPrefix("http://127.0.0.1:"),
                let registry = env["NOCTUA_TEST_REGISTRY"], let script = env["NOCTUA_REVIEW_STEPS"]
            else {
                throw ServiceError("Expected an empty local fixture server")
            }
            let steps = try JSONDecoder().decode([Step].self, from: Data(script.utf8))
            try await store.loadMarket(registry)
            guard let entry = store.market.first(where: { $0.hasUi && $0.capabilities.contains("content_source") })
            else { throw ServiceError("No fixture provider") }
            try await store.install(entry)
            guard let embedded = store.selected, let bundled = store.api else {
                throw ServiceError("Missing installation")
            }
            let query = env["NOCTUA_TEST_QUERY"] ?? "Fixture"
            do {
                _ = try await bundled.searchPlugin(embedded.id, query: query)
                throw ServiceError("Expected authentication on clean install")
            } catch let auth as PluginAuthRequired where auth.pluginId == embedded.id {
                print("Bundled Core: verified installation and scoped 401")
            }
            library.studioTab = "插件"
            library.studio = true
            try await shot("09-apple-studio-plugins")
            library.studio = false
            try await Task.sleep(for: .milliseconds(500))
            // The shipped server blocks loopback destinations. Only a disposable test host
            // with the Core test policy may contact the local provider and file fixtures.
            library.settings.address = address
            library.settings.token = env["NOCTUA_TEST_TOKEN"] ?? ""
            await library.start()
            guard store.api?.base.host == "127.0.0.1", store.installed.isEmpty, library.books.isEmpty else {
                throw ServiceError("Expected an empty local test server")
            }
            try await store.loadMarket(registry)
            try await store.install(entry)
            guard let source = store.selected, source.id == embedded.id else { throw ServiceError("Fixture mismatch") }
            library.space = .sources
            store.query = query
            try await Task.sleep(for: .milliseconds(350))
            await store.run(.search(store.query, 1), in: library)
            guard store.ui?.id == source.id else { throw ServiceError("No authentication request") }
            for (index, step) in steps.enumerated() {
                if step.reopen == true {
                    try await waitFor("search retry") { !store.results.isEmpty && !store.busy }
                    store.openUI(source)
                }
                if step.closed == true {
                    try await waitFor("UI notification") { store.ui == nil && webView == nil }
                } else {
                    try await interact(step)
                }
                if step.capture != nil {
                    try await Task.sleep(for: .seconds(2))
                    try await shot("10-apple-plugin-webview-ui")
                }
                print("WebKit step \(index + 1) complete")
            }
            try await waitFor("retried search") { store.ui == nil && !store.busy && !store.results.isEmpty }
            try await shot("11-apple-plugin-search-results")
            guard let first = store.results.first else { throw ServiceError("No fixture result") }
            await store.run(.detail(first.id), in: library)
            guard store.detail != nil else { throw ServiceError("Detail unavailable") }
            store.detail = nil
            try await Task.sleep(for: .milliseconds(330))
            try ReviewTarget.click()
            try await waitFor("acquire button") { store.acquired[first.id] != nil && !store.busy }
            guard let local = store.acquired[first.id], library.books.contains(where: { $0.id == local.id }) else {
                throw ServiceError("Acquisition failed")
            }
            try await Task.sleep(for: .milliseconds(370))
            try ReviewTarget.click()
            try await waitFor("reader button") { library.reader?.book.id == local.id }
            guard let reader = library.reader, !reader.text.isEmpty else { throw ServiceError("No text") }
            try await shot("12-apple-plugin-acquired-reader")
            print("Verified authenticated search, detail, acquisition and reading")
        }
    }
#endif
