import SwiftUI
import UniformTypeIdentifiers

enum Space: Hashable {
    case now, library, thoughts, sources, studio
    case shelf(String)
    func title(_ shelves: [Shelf]) -> String {
        switch self {
        case .now: "正在读"
        case .library: "全部图书"
        case .thoughts: "思绪与笔记"
        case .sources: "插件书源"
        case .studio: "工作台"
        case .shelf(let id): shelves.first { $0.id == id }?.name ?? "书架"
        }
    }
}

enum LibraryLayout: String, CaseIterable {
    case grid = "网格"
    case list = "列表"
}

@MainActor @Observable
final class Library {
    var space: Space? = .now
    var books: [Book] = []
    var shelves: [Shelf] = []
    var notes: [Annotation] = []
    var stats: Stats?
    var covers: [String: Data] = [:]
    var api: NoctuaAPI?
    var loading = false
    var message: String?
    var reader: Reader?
    var palette = false
    var importing = false
    var query = ""
    var sort = "更新"
    var layout: LibraryLayout = .grid
    var selectedBookID: String?
    var showInspector = true
    var settings = ServerSettings()
    let plugins = Plugins()
    var studio = false
    var studioTab = "书库与 OPDS"
    var capture: URL?
    let core = GoCoreManager.shared

    init() {
        #if os(macOS)
            let args = CommandLine.arguments
            if let i = args.firstIndex(of: "--capture-dir"), i + 1 < args.count {
                capture = URL(filePath: args[i + 1], directoryHint: .isDirectory)
                return
            }
        #endif
        let env = ProcessInfo.processInfo.environment
        let saved = UserDefaults.standard
        settings.address = env["NOCTUA_SERVER_URL"] ?? saved.string(forKey: "server") ?? ""
        settings.token = env["NOCTUA_TOKEN"] ?? ""
        settings.provider = saved.string(forKey: "provider") ?? "ollama"
        settings.model = saved.string(forKey: "model") ?? ""
        settings.endpoint = saved.string(forKey: "endpoint") ?? ""
        settings.vault = saved.string(forKey: "vault") ?? ""
    }
    var active: Book? {
        books.sorted {
            ($0.progress?.updatedAt ?? 0, $0.updatedAt) > ($1.progress?.updatedAt ?? 0, $1.updatedAt)
        }.first
    }
    var selectedBook: Book? {
        if let id = selectedBookID, let match = books.first(where: { $0.id == id }) { return match }
        return active
    }
    func notes(for bookID: String) -> [Annotation] {
        notes.filter { $0.bookId == bookID && $0.kind != "bookmark" }
    }
    func filtered(matching matches: Set<String>) -> [Book] {
        var results = books
        if case .shelf(let id) = space { results = members(id) }
        if space == .now && query.isEmpty {
            let recent = books.sorted {
                ($0.progress?.updatedAt ?? 0, $0.updatedAt) > ($1.progress?.updatedAt ?? 0, $1.updatedAt)
            }
            results = Array(recent.prefix(7))
            if sort == "更新" { return results }
        }
        if !query.isEmpty {
            results = results.filter {
                matches.contains($0.id) || ($0.title + $0.author).localizedCaseInsensitiveContains(query)
            }
        }
        return results.sorted { lhs, rhs in
            switch sort {
            case "进度": return lhs.percent > rhs.percent
            case "书名": return lhs.title.localizedStandardCompare(rhs.title) == .orderedAscending
            case "分类":
                return (lhs.tags?.first ?? lhs.files?.first?.format ?? "", lhs.title) < (
                    rhs.tags?.first ?? rhs.files?.first?.format ?? "", rhs.title
                )
            default: return lhs.activity > rhs.activity
            }
        }
    }

    func members(_ id: String) -> [Book] {
        books.filter { $0.collections?.contains(id) == true || $0.tags?.contains(id) == true }.sorted {
            $0.updatedAt > $1.updatedAt
        }
    }
    func perform(_ work: @escaping @MainActor () async throws -> Void) {
        Task {
            do { try await work() } catch is CancellationError {} catch {
                message = error.localizedDescription
            }
        }
    }

    func start() async {
        guard !loading else { return }
        loading = true
        defer { loading = false }
        message = nil
        plugins.connect(nil)
        api = nil
        books = []
        notes = []
        shelves = []
        covers = [:]
        do {
            let connection = try await core.connect(settings, capture: capture != nil)
            try await Edition.seed(connection, core: core)
            api = connection
            plugins.connect(connection)
            try? await plugins.refresh()
            try await refresh()
            if capture == nil {
                let saved = UserDefaults.standard
                for (key, value) in [
                    "server": settings.address, "provider": settings.provider, "model": settings.model,
                    "endpoint": settings.endpoint, "vault": settings.vault,
                ] {
                    saved.set(value, forKey: key)
                }
            }
        } catch { message = error.localizedDescription }
    }

    func refresh() async throws {
        guard let api else { return }
        let current = try await api.books()
        let thoughts = try await api.notes()
        let metrics = try await api.stats()
        var groups: [Shelf] = []
        if core.hasTools {
            groups = try NoctuaAPI.decode([Shelf].self, await core.tool("list"))
        } else {
            let ids = Set(current.flatMap { $0.collections ?? [] } + current.flatMap { $0.tags ?? [] })
            groups = ids.sorted().map { Shelf(id: $0, name: $0) }
        }
        guard self.api?.base == api.base else { return }
        books = current
        shelves = groups
        notes = thoughts
        stats = metrics
    }

    func change(_ action: String, fields: [String: String]) {
        perform { [self] in
            try await core.tool(action, fields)
            try await refresh()
        }
    }

    func loadCover(_ book: Book) async {
        guard let api, let hash = book.coverHash, covers[hash] == nil else { return }
        if let data = try? await api.request("api/v1/books/\(book.id)/cover") { covers[hash] = data }
    }

    func open(_ book: Book, at locator: Locator? = nil, title: Bool = false) async throws {
        guard let api else { return }
        if let reader, reader.book.id == book.id, let locator {
            try await reader.load(locator)
            return
        }
        if reader != nil { await close() }
        let toc = try await api.toc(book.id)
        if toc.isEmpty {
            #if os(macOS)
                if book.files?.first?.format == "PDF" {
                    let data = try await api.request(
                        "api/v1/books/\(book.id)/download", query: ["format": "PDF"])
                    let file = FileManager.default.temporaryDirectory.appending(
                        path: UUID().uuidString + ".pdf")
                    try data.write(to: file)
                    NSWorkspace.shared.open(file)
                    return
                }
            #endif
            throw ServiceError("本书没有可读的文本章节。")
        }
        let session = Reader(book: book, toc: toc, api: api, library: self)
        if !title, let locator = locator ?? book.progress?.locator { try await session.load(locator) }
        reader = session
    }

    func close() async {
        guard let old = reader else { return }
        reader = nil
        await old.finish()
        do { try await refresh() } catch { message = error.localizedDescription }
    }

    func importBooks(_ urls: [URL]) {
        guard let api else { return }
        perform { [self] in
            var failed = 0
            for url in urls {
                do { _ = try await api.upload(file: url) } catch { failed += 1 }
            }
            try await refresh()
            space = .library
            if failed > 0 { throw ServiceError("\(failed) 本书未能导入，请检查格式和大小。") }
        }
    }

    func export(_ format: String = "md") {
        guard let api else { return }
        perform {
            let data = try await api.request("api/v1/thoughts/export", query: ["format": format])
            try await saveFile(data, "Noctua.\(format)")
        }
    }

    func convertBook(_ book: Book) async throws {
        guard let api else { return }
        _ = try await api.request("api/v1/books/\(book.id)/convert", "POST")
        try await refresh()
    }

    func deleteBook(_ book: Book) {
        guard let api else { return }
        perform { [self] in
            _ = try await api.request("api/v1/books/\(book.id)", "DELETE")
            if selectedBookID == book.id { selectedBookID = nil }
            try await refresh()
        }
    }

    func deleteAnnotation(_ note: Annotation) {
        guard let api else { return }
        perform { [self] in
            _ = try await api.request("api/v1/annotations/\(note.id)", "DELETE")
            notes.removeAll { $0.id == note.id }
            try await refresh()
        }
    }
}

@MainActor
func saveFile(_ data: Data, _ filename: String) async throws {
    #if os(macOS)
        let panel = NSSavePanel()
        panel.nameFieldStringValue = filename
        panel.allowedContentTypes = [
            UTType(filenameExtension: (filename as NSString).pathExtension) ?? .data
        ]
        if await panel.begin() == .OK, let url = panel.url { try data.write(to: url, options: .atomic) }
    #else
        let url = URL.documentsDirectory.appending(path: filename)
        try data.write(to: url, options: .atomic)
    #endif
}

@MainActor
func copyText(_ text: String) {
    #if os(macOS)
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    #else
        UIPasteboard.general.string = text
    #endif
}

extension View {
    @ViewBuilder func glass<S: Shape>(_ shape: S, dark: Bool = false) -> some View {
        if #available(macOS 26.0, iOS 26.0, *) {
            self.glassEffect(dark ? .clear : .regular, in: shape)
                .background(
                    (dark ? Color(hex: 0x252928).opacity(0.97) : Color.primary.opacity(0.06)), in: shape)
        } else {
            self.background(.ultraThinMaterial, in: shape)
                .background(dark ? Color.black.opacity(0.85) : .clear, in: shape)
        }
    }
}

struct GlassGroup<Content: View>: View {
    @ViewBuilder var content: () -> Content
    var body: some View {
        if #available(macOS 26.0, iOS 26.0, *) {
            GlassEffectContainer(spacing: 10, content: content)
        } else {
            content()
        }
    }
}

struct Cover: View {
    @Environment(Library.self) private var library
    let book: Book
    let width: CGFloat

    @ViewBuilder var art: some View {
        if let hash = book.coverHash, let data = library.covers[hash],
            let image = CGImageSourceCreateWithData(data as CFData, nil).flatMap({
                CGImageSourceCreateImageAtIndex($0, 0, nil)
            })
        {
            Image(decorative: image, scale: 1).resizable()
        } else if let edition = Edition.all.first(where: {
            $0.name == book.title && $0.author == book.author
        }) {
            Jacket(edition: edition)
        } else {
            ZStack {
                Rectangle().fill(book.ambient.gradient)
                VStack(alignment: .leading, spacing: width * 0.08) {
                    Rectangle().frame(width: width * 0.22, height: 1.5)
                    Text(book.title).font(.system(size: width * 0.13, design: .serif)).minimumScaleFactor(
                        0.55)
                    Spacer()
                    Text(book.author).font(.system(size: width * 0.073)).lineLimit(2)
                }.foregroundStyle(.white).padding(width * 0.12).frame(
                    maxWidth: .infinity, alignment: .leading)
            }
        }
    }

    var body: some View {
        art.frame(width: width, height: width * 1.5)
            .overlay(alignment: .leading) {
                LinearGradient(
                    colors: [.black.opacity(0.19), .white.opacity(0.18), .black.opacity(0.10), .clear],
                    startPoint: .leading, endPoint: .trailing
                )
                .frame(width: width * 0.055)
            }
            .clipShape(RoundedRectangle(cornerRadius: width * 0.025))
            .overlay(
                RoundedRectangle(cornerRadius: width * 0.025).strokeBorder(
                    .black.opacity(0.08), lineWidth: 0.6)
            )
            .shadow(color: .black.opacity(0.18), radius: width * 0.016, y: width * 0.019)
            .shadow(color: .black.opacity(0.14), radius: width * 0.06, y: width * 0.06)
            .task(id: book.coverHash) { await library.loadCover(book) }
    }
}
