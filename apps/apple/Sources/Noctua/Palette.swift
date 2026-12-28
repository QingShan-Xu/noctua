import SwiftUI

struct Palette: View {
    @Environment(Library.self) private var library
    @FocusState private var focus: Bool
    @State private var query = ""
    @State private var results: [Hit] = []
    @State private var index = 0
    @State private var error = ""
    #if os(macOS)
        @Environment(\.openSettings) private var openSettings
    #endif
    private let commands = ["import": "导入图书", "paper": "更换纸面", "export": "导出思绪", "studio": "打开工作台"]
    private var active: Book? { library.reader?.book ?? library.active }
    var body: some View {
        ZStack {
            Color.black.opacity(0.16).ignoresSafeArea().onTapGesture { library.palette = false }
            VStack(spacing: 0) {
                HStack(spacing: 14) {
                    Image(systemName: "magnifyingglass").font(.system(size: 23)).foregroundStyle(Color.jade)
                    TextField("搜索书名、正文、笔记或命令", text: $query)
                        .font(.system(size: 21)).textFieldStyle(.plain).focused($focus)
                        .onSubmit { if results.indices.contains(index) { choose(results[index]) } }
                        .onKeyPress(.downArrow) {
                            index = min(results.count - 1, index + 1)
                            return .handled
                        }
                        .onKeyPress(.upArrow) {
                            index = max(0, index - 1)
                            return .handled
                        }
                        .onKeyPress(.escape) {
                            library.palette = false
                            return .handled
                        }
                    Button("关闭", systemImage: "xmark.circle.fill") { library.palette = false }.buttonStyle(
                        .plain
                    )
                    .labelStyle(.iconOnly).foregroundStyle(Color.jade)
                }.padding(.horizontal, 23).frame(height: 70)
                Divider()
                if !error.isEmpty { Text(error).padding() }
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(spacing: 2) {
                            ForEach(results.indices, id: \.self) { i in
                                let hit = results[i]
                                Button {
                                    choose(hit)
                                } label: {
                                    HStack(spacing: 14) {
                                        Image(systemName: hit.symbol).frame(width: 26).foregroundStyle(
                                            i == index ? Color.white : Color.jade)
                                        VStack(alignment: .leading, spacing: 3) {
                                            Text(label(hit)).font(.system(size: 15, weight: .medium)).lineLimit(1)
                                            if let detail = hit.snippet ?? hit.subtitle, !detail.isEmpty {
                                                Text(detail).font(.callout).lineLimit(1).opacity(0.74)
                                            }
                                        }
                                        Spacer()
                                        if i == index { Image(systemName: "return").opacity(0.7) }
                                    }.padding(.horizontal, 14).frame(height: 55).contentShape(Rectangle())
                                }
                                .buttonStyle(.plain).foregroundStyle(i == index ? Color.white : Color.primary)
                                .background(
                                    i == index ? Color.jade : .clear, in: RoundedRectangle(cornerRadius: 11)
                                )
                                .id(i)
                            }
                        }.padding(10)
                    }
                    .frame(height: min(355, CGFloat(results.count) * 57 + 20))
                    .onChange(of: index) { proxy.scrollTo(index) }
                }
            }.frame(maxWidth: 610).glass(RoundedRectangle(cornerRadius: 25))
                .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 25))
                .shadow(color: .black.opacity(0.15), radius: 30, y: 12).padding(.horizontal, 24)
                .onAppear {
                    focus = true
                    query = library.capture == nil ? library.query : "清风"
                }
        }
        .task(id: query) {
            guard let api = library.api else { return }
            do {
                try await Task.sleep(for: .milliseconds(115))
                var hits = try await api.search(query, book: library.reader?.book.id)
                if !query.isEmpty {
                    let local = commands.filter { $0.value.contains(query) }
                    for (key, title) in local where !hits.contains(where: { $0.id == key }) {
                        hits.append(Hit(id: key, kind: "command", title: title))
                    }
                }
                if let active, !hits.contains(where: { $0.kind == "ai_ask" }) {
                    hits.append(
                        Hit(id: "ask", kind: "ai_ask", title: "问书", subtitle: query, bookId: active.id))
                }
                if !library.plugins.sources.isEmpty {
                    hits.append(Hit(id: "source-search", kind: "command", title: "在书源中搜索", subtitle: query))
                }
                try Task.checkCancellation()
                results = hits
                index = 0
                error = ""
            } catch { if !Task.isCancelled { self.error = error.localizedDescription } }
        }
    }
    private func label(_ hit: Hit) -> String {
        if hit.kind == "command" { return commands[hit.id] ?? hit.title }
        if hit.kind == "ai_ask" { return "AI 问书 · " + (active?.title ?? "") }
        return hit.title
    }
    func choose(_ hit: Hit) {
        library.palette = false
        switch hit.id {
        case "source-search":
            library.perform {
                await library.close()
                library.space = .sources
                library.plugins.query = query
                if !query.isEmpty { await library.plugins.run(.search(query, 1), in: library) }
            }
        case "import": library.importing = true
        case "export": library.export()
        case "studio":
            #if os(macOS)
                openSettings()
            #else
                library.studio = true
            #endif
        case "paper", "ask":
            guard let active else { return }
            library.perform {
                if library.reader == nil {
                    try await library.open(active, at: active.progress?.locator ?? Locator(chapterIndex: 0))
                }
                guard let reader = library.reader else { return }
                try await reader.beginIfNeeded()
                if hit.id == "ask" {
                    reader.question = query
                    #if os(macOS)
                        reader.clearSelection()
                        reader.panel = .ask
                    #else
                        reader.sheet = .ask
                    #endif
                } else {
                    #if os(iOS)
                        reader.hud = true
                    #endif
                    reader.panel = .paper
                }
            }
        default:
            guard let book = library.books.first(where: { $0.id == hit.bookId }) else { return }
            library.perform { try await library.open(book, at: hit.locator) }
        }
    }
}
