import KubaiIcons
import SwiftUI
import UniformTypeIdentifiers

struct Rule: Encodable {
    var name = ""
    var pattern = ""
    var replacement = ""
    var isRegex = false
    var scope = "global"
    var text = ""
}

struct Studio: View {
    @Environment(Library.self) private var library
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var scheme
    var embedded = false

    @State private var status = ""
    @State private var busy = false
    @State private var sources: [Entry] = []
    @State private var rules: [Entry] = []
    @State private var name = ""
    @State private var url = ""
    @State private var kind = "opds"
    @State private var importing = false
    @State private var rule = Rule()
    @State private var preview = ""
    @State private var backend = "Obsidian"
    @State private var endpoint = ""
    @State private var bucket = ""
    @State private var region = ""
    @State private var account = ""
    @State private var secret = ""
    @State private var format = "md"
    @State private var selected = Set<String>()
    @State private var settings = ServerSettings()
    @State private var chooseVault = false
    @State private var confirmSync = false

    var body: some View {
        VStack(spacing: 0) {
            @Bindable var lib = library
            HStack(spacing: 14) {
                #if os(macOS)
                    if !embedded {
                        Text("工作台").font(.headline)
                        Spacer()
                    }
                #endif
                Picker("工作台", selection: $lib.studioTab) {
                    ForEach(["书库与 OPDS", "书源与净化", "同步与导出", "AI 模型", "插件"], id: \.self) {
                        Text($0)
                    }
                }
                .labelsHidden()
                .pickerStyle(.segmented)
                .frame(maxWidth: 520)
                if embedded { Spacer() }
            }
            .padding(.horizontal, 22)
            .frame(minHeight: 54)
            Divider().overlay(NoctuaTheme.hairline(scheme))
            if library.studioTab == "插件" {
                PluginManager(store: library.plugins)
            } else {
                Form {
                    switch library.studioTab {
                    case "书源与净化": sourceForm
                    case "同步与导出": syncForm
                    case "AI 模型": aiForm
                    default: libraryForm
                    }
                }
                .formStyle(.grouped)
                .scrollContentBackground(.hidden)
                .background(NoctuaTheme.canvas(scheme))
                .disabled(busy)
            }
            if !embedded || busy || !status.isEmpty {
                Divider().overlay(NoctuaTheme.hairline(scheme))
                HStack {
                    if busy { ProgressView().controlSize(.small) }
                    Text(status).font(.callout).foregroundStyle(.secondary).lineLimit(2)
                    Spacer()
                    if !embedded {
                        Button("完成") { dismiss() }
                            .buttonStyle(NoctuaPrimaryButtonStyle(compact: true))
                            .keyboardShortcut(.cancelAction)
                    }
                }
                .padding(.horizontal, 18)
                .padding(.vertical, 10)
            }
        }
        .background(NoctuaTheme.canvas(scheme))
        .onAppear { settings = library.settings }
        .task(id: library.api?.base) {
            do { try await loadSources() } catch { status = error.localizedDescription }
        }
        .fileImporter(isPresented: $importing, allowedContentTypes: [.json]) { result in
            run {
                let file = try result.get()
                let scoped = file.startAccessingSecurityScopedResource()
                defer { if scoped { file.stopAccessingSecurityScopedResource() } }
                guard let api = library.api else { throw ServiceError("未连接书库。") }
                _ = try await api.request("api/v1/sources/import-legado", "POST", body: Data(contentsOf: file))
                try await loadSources()
            }
        }
        .fileImporter(isPresented: $chooseVault, allowedContentTypes: [.folder]) { result in
            if case .success(let folder) = result { settings.vault = folder.path }
        }
        .confirmationDialog("将书籍、文件及笔记与选定的存储位置同步？", isPresented: $confirmSync) {
            Button("同步") { synchronize() }
            Button("取消", role: .cancel) {}
        }
    }
    private var libraryForm: some View {
        Group {
            Section("Noctua Server") {
                TextField("服务器地址", text: $settings.address, prompt: Text("留空使用内置书库"))
                SecureField("访问令牌", text: $settings.token)
                apply
            }
            if let api = library.api {
                Section("OPDS · 连接需要当前服务器的授权") {
                    ForEach(["opds", "opds/v2"], id: \.self) { path in
                        let link = api.base.appending(path: path).absoluteString
                        HStack {
                            Text(link).textSelection(.enabled).lineLimit(1)
                            Spacer()
                            Button {
                                copyText(link)
                            } label: {
                                HStack(spacing: 5) {
                                    NoctuaIcon(
                                        name: .copy, size: 12.5, strokeWidth: 1.75,
                                        color: scheme == .dark ? .white.opacity(0.9) : Color(hex: 0x1A1A1A))
                                    Text("复制")
                                }
                            }
                            .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))
                            Button("检查") { run { _ = try await api.request(path) } }
                                .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))
                        }
                    }
                }
                Section("批量转换为 EPUB") {
                    ForEach(library.books) { book in
                        Toggle(
                            book.title,
                            isOn: Binding(
                                get: { selected.contains(book.id) },
                                set: { value in
                                    if value { selected.insert(book.id) } else { selected.remove(book.id) }
                                })
                        )
                        #if os(macOS)
                            .toggleStyle(.checkbox)
                        #endif
                    }
                    Button("转换所选图书") {
                        run {
                            for id in selected { _ = try await api.request("api/v1/books/\(id)/convert", "POST") }
                            selected.removeAll()
                            try await library.refresh()
                        }
                    }.disabled(selected.isEmpty)
                }
            }
        }
    }

    private var apply: some View {
        HStack {
            Text("密钥仅保留在当前会话。").font(.caption).foregroundStyle(.secondary)
            Spacer()
            Button("应用并重新连接") {
                run {
                    await library.close()
                    if settings.address != library.settings.address && !settings.token.isEmpty
                        && settings.token == library.settings.token
                    {
                        throw ServiceError("更换地址时请清空或更换令牌。")
                    }
                    if (settings.provider != library.settings.provider
                        || settings.endpoint != library.settings.endpoint) && !settings.key.isEmpty
                        && settings.key == library.settings.key
                    {
                        throw ServiceError("更换提供方时请清空或更换密钥。")
                    }
                    if !settings.endpoint.isEmpty { _ = try NoctuaAPI(address: settings.endpoint, token: "") }
                    library.settings = settings
                    await library.start()
                    if let message = library.message { throw ServiceError(message) }
                }
            }
            .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))
            .disabled(library.loading)
        }
    }
    @ViewBuilder private var sourceForm: some View {
        if let api = library.api {
            Section("书源") {
                ForEach(sources) { item in existing(item, path: "sources") }
                Picker("类型", selection: $kind) {
                    Text("OPDS").tag("opds")
                    Text("RSS").tag("rss")
                }
                TextField("名称", text: $name)
                TextField("订阅地址", text: $url)
                HStack {
                    Button("导入 Legado JSON…") { importing = true }
                    Spacer()
                    Button("添加书源") {
                        run {
                            let _: Entry = try await api.send("sources", ["kind": kind, "base_url": url, "name": name])
                            try await loadSources()
                            url = ""
                            name = ""
                        }
                    }.disabled(url.isEmpty || name.isEmpty)
                }
            }
            Section("正文净化") {
                ForEach(rules) { item in existing(item, path: "purify") }
                TextField("匹配", text: $rule.pattern)
                TextField("替换为", text: $rule.replacement)
                Toggle("正则表达式", isOn: $rule.isRegex)
                TextField("测试原文", text: $rule.text, axis: .vertical).lineLimit(2...5)
                LabeledContent("预览") { Text(preview).lineLimit(4).textSelection(.enabled) }
                    .task(id: rule.text + "|" + rule.pattern + "|" + rule.replacement + String(rule.isRegex)) {
                        do {
                            try await Task.sleep(for: .milliseconds(200))
                            let result: PreviewResult = try await api.send("purify/preview", rule)
                            try Task.checkCancellation()
                            preview = result.after
                        } catch { if !Task.isCancelled { preview = "请检查规则" } }
                    }
                Button("保存为全局规则") {
                    run {
                        rule.name = rule.pattern
                        let _: Entry = try await api.send("purify", rule)
                        try await loadSources()
                    }
                }.disabled(rule.pattern.isEmpty)
            }
        } else {
            Text("请先连接书库。")
        }
    }

    private func existing(_ item: Entry, path: String) -> some View {
        HStack {
            Text(item.name)
            Spacer()
            Button(role: .destructive) {
                run {
                    _ = try await library.api?.request("api/v1/" + path + "/" + item.id, "DELETE")
                    try await loadSources()
                }
            } label: {
                NoctuaIcon(name: .trash, size: 14, color: Color(hex: 0xFF453A), label: "删除")
            }
            .buttonStyle(.plain)
        }
    }

    private var syncForm: some View {
        Group {
            Section("导出思绪") {
                Picker("格式", selection: $format) {
                    ForEach(["md", "json", "csv", "html", "txt", "anki"], id: \.self) { Text($0.uppercased()).tag($0) }
                }
                Button("导出…") { library.export(format) }
            }
            if library.core.hasTools {
                Section("同步") {
                    Picker("存储位置", selection: $backend) {
                        ForEach(["Obsidian", "WebDAV", "S3"], id: \.self) { Text($0) }
                    }.onChange(of: backend) {
                        account = ""
                        secret = ""
                        endpoint = ""
                    }
                    if backend == "Obsidian" {
                        TextField("Obsidian Vault", text: $settings.vault)
                        Button("选择文件夹…") { chooseVault = true }
                        Text("立即同步导出已有笔记。应用并重新连接后，新增笔记也会自动写入此文件夹。").font(.caption)
                        apply
                    } else {
                        TextField("HTTPS 地址", text: $endpoint)
                        if backend == "S3" {
                            TextField("存储桶", text: $bucket)
                            TextField("区域", text: $region)
                        }
                        TextField(backend == "S3" ? "Access Key ID" : "用户名", text: $account)
                        SecureField(backend == "S3" ? "Secret Access Key" : "密码", text: $secret)
                    }
                    Button("立即同步…") { confirmSync = true }
                        .disabled(backend == "Obsidian" ? settings.vault.isEmpty : endpoint.isEmpty)
                }
            } else if let api = library.api {
                Button("运行服务器同步") { run { _ = try await api.request("api/v1/sync", "POST") } }
            }
        }
    }

    private var aiForm: some View {
        Section("仅在请求时发送当前阅读范围内的文本") {
            if library.core.directory != nil {
                Picker("提供方", selection: $settings.provider) {
                    Text("OpenAI").tag("openai")
                    Text("Anthropic").tag("anthropic")
                    Text("Gemini").tag("gemini")
                    Text("Ollama").tag("ollama")
                }
                TextField("模型", text: $settings.model)
                TextField("服务地址", text: $settings.endpoint, prompt: Text("可选"))
                SecureField("API Key", text: $settings.key)
                apply
            } else {
                Text("外部书库的模型由 Noctua Server 管理。")
            }
        }
    }

    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        busy = true
        status = ""
        Task {
            do {
                try await action()
                status = "已完成"
            } catch { status = error.localizedDescription }
            busy = false
        }
    }
    private func loadSources() async throws {
        guard let api = library.api else { return }
        sources = try await api.get("sources")
        rules = try await api.get("purify")
    }
    private func synchronize() {
        run {
            try await library.core.tool(
                "sync",
                [
                    "backend": backend, "endpoint": backend == "Obsidian" ? settings.vault : endpoint,
                    "account": account, "secret": secret, "bucket": bucket, "region": region,
                ])
            try await library.refresh()
        }
    }
}
