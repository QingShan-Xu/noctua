import KubaiIcons
import SwiftUI
import WebKit

enum PluginEvent: Equatable {
    case authChanged, close
    case toast(String)
}

struct PluginSheet: View {
    let plugin: InstalledPlugin
    let api: NoctuaAPI
    var notice: String = ""
    var onAuth: () -> Void = {}
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var scheme
    @State private var message = ""
    @State private var error: String?
    @State private var revision = 0
    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 12) {
                PluginIcon(icon: plugin.manifest.icon)
                Text(plugin.manifest.name).font(.headline).lineLimit(1)
                Text("v" + plugin.manifest.version).font(.callout).foregroundStyle(.secondary)
                Spacer()
                Button {
                    dismiss()
                } label: {
                    NoctuaIcon(
                        name: .x, size: 14, strokeWidth: 1.9,
                        color: scheme == .dark ? Color.white : .black.opacity(0.68), label: "关闭")
                }
                .buttonStyle(.plain)
                .frame(width: 30, height: 30).glass(Circle()).keyboardShortcut(.cancelAction)
            }.padding(.horizontal, 20).frame(height: 58)
            Divider()
            if let error {
                ContentUnavailableView {
                    Label {
                        Text("无法打开插件")
                    } icon: {
                        NoctuaIcon(name: .triangleAlert, size: 26, strokeWidth: 1.5, color: .secondary)
                    }
                } description: {
                    Text(error)
                } actions: {
                    Button("重新加载") {
                        self.error = nil
                        revision += 1
                    }
                }
            } else {
                PluginWebView(
                    plugin: plugin, api: api,
                    onEvent: { event in
                        switch event {
                        case .authChanged:
                            onAuth()
                            dismiss()
                        case .close: dismiss()
                        case .toast(let value): message = value
                        }
                    }, onError: { self.error = $0 }
                ).id(revision)
                    .overlay(alignment: .top) {
                        if !message.isEmpty {
                            Text(message).font(.callout).lineLimit(3).padding(.horizontal, 18).padding(.vertical, 10)
                                .background(.regularMaterial, in: Capsule()).shadow(radius: 6).padding(.top, 10)
                                .allowsHitTesting(false)
                        }
                    }
            }
        }
        .onAppear { message = notice }
        .task(id: message) {
            guard !message.isEmpty else { return }
            try? await Task.sleep(for: .seconds(2))
            if !Task.isCancelled { message = "" }
        }
        #if os(macOS)
            .padding(.bottom, 15)
            .frame(width: 560, height: 736)
            .background(scheme == .dark ? Color(hex: 0x202124) : .white)
            .clipShape(RoundedRectangle(cornerRadius: 22))
        #endif
    }
}

#if os(macOS)
    typealias PluginViewRepresentable = NSViewRepresentable
#else
    typealias PluginViewRepresentable = UIViewRepresentable
#endif

struct PluginWebView: PluginViewRepresentable {
    let plugin: InstalledPlugin
    let api: NoctuaAPI
    let onEvent: @MainActor (PluginEvent) -> Void
    let onError: @MainActor (String) -> Void

    // The Core document runs at a sandboxed opaque origin. Keep its notify function,
    // but bind calls before any inline script can cache the frozen bridge object.
    private static let bridge = """
        (() => {
            let bound;
            const call = async (method, ...args) => {
                const request = JSON.stringify({method, args});
                const reply = await window.webkit.messageHandlers.noctuaRPC.postMessage(request);
                return JSON.parse(reply);
            };
            Object.defineProperty(window, 'noctuaPlugin', {
                get() { return bound; },
                set(api) {
                    if (!bound && typeof api?.notify === 'function')
                        bound = Object.freeze({notify: (event, payload = null) => api.notify(event, payload), call});
                },
                configurable: false
            });
        })();
        """

    func makeCoordinator() -> Coordinator { Coordinator(self) }
    private func makeWebView(_ coordinator: Coordinator) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.preferences.javaScriptCanOpenWindowsAutomatically = false
        let controller = config.userContentController
        controller.add(coordinator, name: "noctua")
        controller.addScriptMessageHandler(coordinator, contentWorld: .page, name: "noctuaRPC")
        controller.addUserScript(
            WKUserScript(source: Self.bridge, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        let view = WKWebView(frame: .zero, configuration: config)
        view.navigationDelegate = coordinator
        coordinator.web = view
        do {
            let request = try api.pluginUIRequest(plugin)
            coordinator.entry = request.url
            view.load(request)
        } catch { Task { onError(error.localizedDescription) } }
        return view
    }
    #if os(macOS)
        func makeNSView(context: Context) -> WKWebView { makeWebView(context.coordinator) }
        func updateNSView(_ view: WKWebView, context: Context) {}
        static func dismantleNSView(_ view: WKWebView, coordinator: Coordinator) { coordinator.detach(view) }
    #else
        func makeUIView(context: Context) -> WKWebView { makeWebView(context.coordinator) }
        func updateUIView(_ view: WKWebView, context: Context) {}
        static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) { coordinator.detach(view) }
    #endif

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate, WKScriptMessageHandler, WKScriptMessageHandlerWithReply {
        let parent: PluginWebView
        weak var web: WKWebView?
        var entry: URL?
        init(_ parent: PluginWebView) { self.parent = parent }

        func detach(_ view: WKWebView) {
            web = nil
            view.stopLoading()
            view.navigationDelegate = nil
            view.configuration.userContentController.removeAllScriptMessageHandlers()
        }
        private func matches(_ url: URL?) -> Bool {
            guard let entry, let url else { return false }
            return url.scheme == entry.scheme && url.host == entry.host && url.port == entry.port
                && url.user == nil && url.password == nil
                && url.path(percentEncoded: true) == entry.path(percentEncoded: true)
        }
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy
        {
            guard action.targetFrame?.isMainFrame == true, action.request.httpMethod == "GET",
                matches(action.request.url)
            else { return .cancel }
            return .allow
        }
        func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse) async
            -> WKNavigationResponsePolicy
        {
            guard let http = response.response as? HTTPURLResponse, (200..<300).contains(http.statusCode),
                let url = http.url, matches(url), parent.api.isScopedDocument(url), response.isForMainFrame
            else {
                parent.onError("服务器未提供可用的独立插件界面。")
                return .cancel
            }
            return .allow
        }
        func webView(
            _ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error
        ) {
            if (error as NSError).code != NSURLErrorCancelled { parent.onError("无法连接插件界面。") }
        }
        func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            if (error as NSError).code != NSURLErrorCancelled { parent.onError("插件界面加载失败。") }
        }
        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { parent.onError("插件界面已停止。") }

        private func trusted(_ message: WKScriptMessage) -> Bool {
            guard let web, message.webView === web, message.frameInfo.isMainFrame,
                let url = web.url, matches(url), parent.api.isScopedDocument(url)
            else { return false }
            return true
        }

        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            guard trusted(message), let body = message.body as? [String: Any],
                body["type"] as? String == "noctua-plugin", body["plugin_id"] as? String == parent.plugin.id,
                let event = body["event"] as? String
            else { return }
            switch event {
            case "close": parent.onEvent(.close)
            case "auth-changed": parent.onEvent(.authChanged)
            case "toast":
                let value = body["payload"]
                if let text = value as? String ?? (value as? [String: Any])?["message"] as? String {
                    parent.onEvent(.toast(String(text.prefix(256))))
                }
            default: break
            }
        }
        func userContentController(
            _ controller: WKUserContentController, didReceive message: WKScriptMessage,
            replyHandler: @escaping @MainActor @Sendable (Any?, String?) -> Void
        ) {
            struct Call: Decodable {
                let method: String
                let args: [PluginValue]
            }
            guard trusted(message), let raw = message.body as? String, raw.utf8.count <= 4_194_304,
                let call = try? JSONDecoder().decode(Call.self, from: Data(raw.utf8)),
                parent.plugin.supports(call.method)
            else {
                replyHandler(nil, "无效的插件请求。")
                return
            }
            Task {
                do {
                    let response = try await parent.api.callPlugin(
                        parent.plugin.id, method: call.method, args: call.args)
                    let result = try JSONEncoder().encode(response.result)
                    replyHandler(String(decoding: result, as: UTF8.self), nil)
                } catch { replyHandler(nil, error.localizedDescription) }
            }
        }
    }
}
