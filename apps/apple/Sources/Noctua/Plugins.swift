import KubaiIcons
import SwiftUI

@MainActor @Observable
final class Plugins {
    private(set) var api: NoctuaAPI?
    private(set) var installed: [InstalledPlugin] = []
    var sources: [InstalledPlugin] { installed.filter(\.isSource) }
    var canChooseFiles: Bool {
        guard let host = api?.base.host else { return false }
        return ["localhost", "127.0.0.1", "[::1]"].contains(host)
    }
    var market: [PluginRegistryEntry] = []
    var marketSource = ""
    var managing: InstalledPlugin?
    var selectedID = ""
    var selected: InstalledPlugin? { sources.first { $0.id == selectedID } ?? sources.first }
    var query = ""
    var categories: [Category] = []
    var results: [SourceBook] = []
    var detail: SourceBook?
    var acquired: [String: Book] = [:]
    var busy = false
    var status = ""
    var ui: InstalledPlugin?
    var notice = ""
    var page = 1
    var lastRequest: Request?
    private var generation = 0
    private var pending: Request?
    private var authorized = false

    struct Category: Decodable, Hashable {
        let name, url: String
    }
    enum Request: Equatable {
        case search(String, Int)
        case discover(String, Int)
        case detail(SourceBook.ID)
        case acquire(SourceBook.ID)
    }
    func connect(_ connection: NoctuaAPI?) {
        api = connection
        installed = []
        market = []
        marketSource = ""
        managing = nil
        select("")
    }
    func refresh() async throws {
        guard let api else { return }
        let list = try await api.plugins()
        guard self.api?.base == api.base else { return }
        installed = list
        if !sources.contains(where: { $0.id == selectedID }) { select(sources.first?.id ?? "") }
    }
    func loadMarket(_ source: String) async throws {
        guard let api else { return }
        let entries = try await api.pluginRegistry(source: source)
        // A remote index may not direct the server to install a local folder.
        guard !source.hasPrefix("https://") || entries.allSatisfy({ $0.packageUrl.hasPrefix("https://") }) else {
            throw ServiceError("远程市场只能引用 HTTPS 插件包。")
        }
        market = entries
        marketSource = source
    }
    func install(_ entry: PluginRegistryEntry) async throws {
        guard let api else { return }
        var package = entry.packageUrl
        if !package.hasPrefix("https://"), !package.hasPrefix("/"), !marketSource.isEmpty {
            let directory = (marketSource as NSString).deletingLastPathComponent
            if !directory.isEmpty { package = (directory as NSString).appendingPathComponent(package) }
        }
        _ = try await api.installPlugin(package: package, sha256: entry.sha256)
        try await refresh()
    }
    func select(_ id: String) {
        generation += 1
        selectedID = id
        results = []
        categories = []
        query = ""
        detail = nil
        ui = nil
        pending = nil
        authorized = false
        acquired = [:]
        lastRequest = nil
        busy = false
        page = 1
        status = ""
    }
    func loadCategories() async {
        guard let api, let source = selected, source.supports("categories") else { return }
        do {
            let response = try await api.callPlugin(source.id, method: "categories")
            guard selected?.id == source.id else { return }
            categories = try JSONDecoder().decode([Category].self, from: JSONEncoder().encode(response.result))
        } catch { /* Optional discovery metadata. Search remains available. */  }
    }
    func openUI(_ source: InstalledPlugin) {
        notice = ""
        pending = nil
        authorized = false
        ui = source
    }
    func authenticationChanged() { authorized = true }
    func uiDismissed(in library: Library) {
        defer {
            pending = nil
            authorized = false
            notice = ""
        }
        if authorized, let request = pending {
            Task { await run(request, in: library, retrying: true) }
        }
    }
    func run(_ request: Request, in library: Library, retrying: Bool = false) async {
        guard let api, let source = selected, !busy else { return }
        let id = source.id
        let revision = generation
        busy = true
        status = ""
        defer { if revision == generation { busy = false } }
        do {
            switch request {
            case .search(_, let number), .discover(_, let number):
                if number == 1 {
                    results = []
                    lastRequest = nil
                    page = 1
                }
                let books: [SourceBook]
                if case .search(let q, _) = request {
                    books = try await api.searchPlugin(id, query: q, page: number)
                } else if case .discover(let key, _) = request {
                    books = try await api.discoverPlugin(id, category: key, page: number)
                } else {
                    return
                }
                guard revision == generation else { return }
                if number > 1 && books.isEmpty {
                    status = "已到最后一页"
                    return
                }
                page = number
                lastRequest = request
                var refs = Set<String>()
                results = books.filter { refs.insert($0.bookUrl).inserted }
                if results.isEmpty { status = "没有找到相关图书。" }
            case .detail(let ref):
                let result = try await api.pluginDetail(id, ref: ref)
                if revision == generation { detail = result }
            case .acquire(let ref):
                let book = try await api.acquirePlugin(id, ref: ref)
                if revision == generation { acquired[ref] = book }
                try await library.refresh()
            }
        } catch let error as PluginAuthRequired {
            guard revision == generation, error.pluginId == id else { return }
            status = error.message
            if source.hasUi && !retrying {
                pending = request
                authorized = false
                notice = error.message
                ui = source
            }
        } catch {
            if revision == generation && !Task.isCancelled { status = error.localizedDescription }
        }
    }
}

struct PluginIcon: View {
    let icon: String?
    var body: some View {
        Group {
            if let icon, !icon.isEmpty, icon.count <= 3 {
                Text(verbatim: icon).font(.system(size: 23))
            } else {
                NoctuaIcon(name: .puzzle, size: 19, strokeWidth: 1.7, color: Color.jade)
            }
        }.frame(width: 40, height: 40).background(Color.jade.opacity(0.09), in: RoundedRectangle(cornerRadius: 11))
    }
}

struct PluginManager: View {
    @Bindable var store: Plugins
    @Environment(\.colorScheme) private var scheme
    @State private var destination = ""
    @State private var local = ""
    @State private var uninstall: InstalledPlugin?
    @State private var status = ""
    @State private var busy = false
    private var card: Color { NoctuaTheme.surface(scheme) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 15) {
                HStack {
                    Text("已安装").font(.title3.bold())
                    Text("\(store.installed.count)").foregroundStyle(.secondary)
                    Spacer()
                    if busy { ProgressView().controlSize(.small) }
                    Button {
                        run { try await store.refresh() }
                    } label: {
                        NoctuaIcon(name: .rotateCw, size: 15, color: .secondary, label: "刷新")
                    }
                    .buttonStyle(.plain).help("刷新插件")
                }
                if store.installed.isEmpty { Text("还没有安装插件").foregroundStyle(.secondary).padding(.vertical, 8) }
                ForEach(store.installed) { item in
                    VStack(alignment: .leading, spacing: 10) {
                        HStack {
                            identity(
                                item.manifest.name, item.manifest.version, item.manifest.icon,
                                item.manifest.capabilities)
                            Spacer()
                            Toggle(
                                "启用",
                                isOn: Binding(
                                    get: { item.enabled },
                                    set: { value in
                                        run {
                                            _ = try await store.api?.enablePlugin(item.id, enabled: value)
                                            try await store.refresh()
                                        }
                                    })
                            ).labelsHidden().toggleStyle(.switch).tint(.jade)
                        }
                        HStack(spacing: 14) {
                            Text(item.manifest.description).font(.callout).foregroundStyle(.secondary).lineLimit(3)
                            Spacer(minLength: 0)
                            if item.hasUi {
                                Button("打开界面") { store.managing = item }.disabled(!item.enabled)
                                    .buttonStyle(.borderedProminent).buttonBorderShape(.capsule).tint(.jade)
                            }
                            Button("卸载", role: .destructive) { uninstall = item }.buttonStyle(.borderless)
                        }
                    }.padding(17).background(card, in: RoundedRectangle(cornerRadius: 16))
                }
                Text("插件市场").font(.title3.bold()).padding(.top, 4)
                VStack(spacing: 14) {
                    HStack(spacing: 10) {
                        NoctuaIcon(name: .globe, size: 15, color: .secondary)
                        TextField(
                            store.marketSource.isEmpty
                                ? "市场索引地址或路径" : "已载入 · " + (store.marketSource as NSString).lastPathComponent,
                            text: $destination
                        )
                        .textFieldStyle(.plain).onSubmit(load)
                        #if os(macOS)
                            if store.canChooseFiles {
                                Button {
                                    choose(folder: false)
                                } label: {
                                    NoctuaIcon(name: .folder, size: 15, color: .secondary, label: "选择索引")
                                }
                                .buttonStyle(.plain)
                            }
                        #endif
                        Button(store.marketSource.isEmpty ? "载入" : "重新载入", action: load).disabled(
                            destination.isEmpty && store.marketSource.isEmpty)
                    }
                    ForEach(store.market) { entry in
                        Divider()
                        HStack {
                            identity(entry.name, entry.version, entry.icon, entry.capabilities)
                            Spacer()
                            if store.installed.contains(where: { $0.id == entry.id }) {
                                HStack(spacing: 5) {
                                    NoctuaIcon(name: .circleCheck, size: 14, color: .secondary)
                                    Text("已安装")
                                }.foregroundStyle(.secondary)
                            } else {
                                Button("安装") { run { try await store.install(entry) } }
                            }
                        }
                        if !store.installed.contains(where: { $0.id == entry.id }) {
                            Text(entry.description).foregroundStyle(.secondary).frame(
                                maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }.padding(17).background(card, in: RoundedRectangle(cornerRadius: 16))
                Text("本地安装").font(.title3.bold()).padding(.top, 4)
                HStack(spacing: 10) {
                    NoctuaIcon(name: .folder, size: 15, color: .secondary)
                    TextField("服务器上的插件目录或压缩包路径", text: $local).textFieldStyle(.plain)
                    #if os(macOS)
                        if store.canChooseFiles { Button("选择目录…") { choose(folder: true) } }
                    #endif
                    Button("安装") {
                        run {
                            _ = try await store.api?.installPlugin(package: local)
                            local = ""
                            try await store.refresh()
                        }
                    }.disabled(local.isEmpty)
                }.padding(17).background(card, in: RoundedRectangle(cornerRadius: 16))
                if !status.isEmpty { Text(status).foregroundStyle(.red).font(.callout) }
            }.padding(.horizontal, 24).padding(.vertical, 12).disabled(busy || store.api == nil)
        }
        .background(NoctuaTheme.canvas(scheme))
        .task { do { try await store.refresh() } catch { status = error.localizedDescription } }
        .sheet(item: $store.managing) { plugin in
            if let api = store.api { PluginSheet(plugin: plugin, api: api) }
        }
        .confirmationDialog(
            "卸载插件并删除它的独立数据？", isPresented: Binding(get: { uninstall != nil }, set: { if !$0 { uninstall = nil } }),
            presenting: uninstall
        ) { plugin in
            Button("卸载 " + plugin.manifest.name, role: .destructive) {
                run {
                    try await store.api?.removePlugin(plugin.id)
                    try await store.refresh()
                }
            }
            Button("取消", role: .cancel) {}
        }
    }
    private func identity(_ name: String, _ version: String, _ icon: String?, _ capabilities: [String]) -> some View {
        HStack(spacing: 12) {
            PluginIcon(icon: icon)
            VStack(alignment: .leading, spacing: 5) {
                HStack {
                    Text(name).font(.headline).lineLimit(1)
                    Text("v" + version).foregroundStyle(.secondary).font(.callout)
                }
                let names = [
                    "content_source": "内容书源", "metadata_provider": "元数据", "purify_transform": "净化", "assist": "辅助",
                    "export_knowledge": "导出", "deliver_book": "推送",
                ]
                Text(capabilities.map { names[$0] ?? $0 }.joined(separator: " · ")).font(.caption)
                    .foregroundStyle(Color.jadeInk).padding(.horizontal, 9).padding(.vertical, 3)
                    .background(Color.jade.opacity(0.12), in: Capsule())
            }
        }
    }
    private func load() {
        let path =
            destination.isEmpty ? store.marketSource : destination.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !path.isEmpty else { return }
        run {
            try await store.loadMarket(path)
            destination = ""
        }
    }
    private func run(_ work: @escaping @MainActor () async throws -> Void) {
        busy = true
        status = ""
        Task {
            defer { busy = false }
            do { try await work() } catch { status = error.localizedDescription }
        }
    }
    #if os(macOS)
        private func choose(folder: Bool) {
            let panel = NSOpenPanel()
            panel.canChooseDirectories = folder
            panel.canChooseFiles = !folder
            panel.allowsMultipleSelection = false
            if !folder { panel.allowedContentTypes = [.json] }
            if panel.runModal() == .OK, let path = panel.url?.path {
                if folder {
                    local = path
                } else {
                    destination = path
                    load()
                }
            }
        }
    #endif
}
