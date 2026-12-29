import KubaiIcons
import SwiftUI

private enum PaletteScope: String, CaseIterable, Identifiable {
    case all = "全部"
    case book = "图书"
    case passage = "正文"
    case annotation = "笔记"
    case actions = "AI 与命令"
    var id: String { rawValue }

    var icon: KubaiLineName {
        switch self {
        case .all: .compass
        case .book: .bookOpen
        case .passage: .alignLeft
        case .annotation: .quote
        case .actions: .sparkles
        }
    }

    func matches(_ hit: Hit) -> Bool {
        switch self {
        case .all: true
        case .book: hit.kind == "book"
        case .passage: hit.kind == "passage"
        case .annotation: hit.kind == "annotation"
        case .actions: hit.kind == "ai_ask" || hit.kind == "command"
        }
    }
}

struct Palette: View {
    @Environment(Library.self) private var library
    @Environment(\.colorScheme) private var scheme
    @FocusState private var focus: Bool
    @State private var query = ""
    @State private var scope: PaletteScope = .all
    @State private var results: [Hit] = []
    @State private var index = 0
    @State private var error = ""
    #if os(macOS)
        @Environment(\.openSettings) private var openSettings
    #endif
    private let commands = ["import": "导入图书", "paper": "更换纸面", "export": "导出思绪", "studio": "打开工作台"]
    private var active: Book? { library.reader?.book ?? library.active }
    private var visibleResults: [Hit] { results.filter { scope.matches($0) } }

    var body: some View {
        ZStack {
            Color.black.opacity(scheme == .dark ? 0.58 : 0.18).ignoresSafeArea().onTapGesture {
                library.palette = false
            }
            VStack(spacing: 0) {
                HStack(spacing: 12) {
                    NoctuaIcon(name: .search, size: 17, strokeWidth: 1.85, color: .secondary)
                    TextField("搜索书名、正文、笔记或命令", text: $query)
                        .font(.system(size: 16.5)).textFieldStyle(.plain).focused($focus)
                        .onSubmit {
                            let list = visibleResults
                            if list.indices.contains(index) { choose(list[index]) }
                        }
                        .onKeyPress(.downArrow) {
                            index = min(max(0, visibleResults.count - 1), index + 1)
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
                    if !query.isEmpty {
                        Button {
                            query = ""
                        } label: {
                            NoctuaIcon(name: .circleX, size: 15, strokeWidth: 1.75, color: .secondary, label: "清除")
                        }
                        .buttonStyle(.plain)
                    }
                    Button {
                        library.palette = false
                    } label: {
                        Text("ESC")
                            .font(.system(size: 10, weight: .semibold, design: .rounded))
                            .foregroundStyle(.secondary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 3)
                            .background(NoctuaTheme.surfaceElevated(scheme), in: RoundedRectangle(cornerRadius: 5))
                            .overlay(
                                RoundedRectangle(cornerRadius: 5)
                                    .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                            )
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 18)
                .frame(height: 54)

                Divider().overlay(NoctuaTheme.hairline(scheme))

                HStack(alignment: .top, spacing: 0) {
                    scopeRail
                    Divider().overlay(NoctuaTheme.hairline(scheme))
                    resultsColumn
                }
                .frame(height: 310)
            }
            .frame(maxWidth: 660)
            .background(
                scheme == .dark ? Color(hex: 0x131316) : Color.white,
                in: RoundedRectangle(cornerRadius: 16)
            )
            .clipShape(RoundedRectangle(cornerRadius: 16))
            .overlay(
                RoundedRectangle(cornerRadius: 16)
                    .strokeBorder(NoctuaTheme.hairlineStrong(scheme), lineWidth: 0.75)
            )
            .shadow(color: .black.opacity(scheme == .dark ? 0.6 : 0.18), radius: 36, y: 16)
            .padding(.horizontal, 24)
            .onAppear {
                focus = true
                scope = .all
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

    private var scopeRail: some View {
        VStack(alignment: .leading, spacing: 3) {
            ForEach(PaletteScope.allCases) { item in
                let count = results.filter { item.matches($0) }.count
                let selected = scope == item
                Button {
                    scope = item
                    index = 0
                } label: {
                    HStack(spacing: 8) {
                        NoctuaIcon(
                            name: item.icon, size: 14, strokeWidth: selected ? 1.85 : 1.65,
                            color: selected
                                ? (scheme == .dark ? .white : Color(hex: 0x111111))
                                : .secondary)
                        Text(item.rawValue)
                            .font(.system(size: 12.5, weight: selected ? .semibold : .regular))
                            .lineLimit(1)
                        Spacer()
                        if count > 0 {
                            Text("\(count)")
                                .font(.system(size: 10.5, weight: .medium).monospacedDigit())
                                .foregroundStyle(
                                    selected ? Color.primary.opacity(0.75) : Color.secondary.opacity(0.65))
                        }
                    }
                    .foregroundStyle(
                        selected
                            ? (scheme == .dark ? Color.white : Color(hex: 0x111111))
                            : Color.primary.opacity(0.72)
                    )
                    .padding(.horizontal, 10)
                    .frame(height: 32)
                    .background(
                        selected ? NoctuaTheme.activeRow(scheme) : .clear,
                        in: RoundedRectangle(cornerRadius: 8)
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 8))
                }
                .buttonStyle(.plain)
            }
            Spacer(minLength: 0)
        }
        .padding(10)
        .frame(width: 148)
        .background(NoctuaTheme.sidebar(scheme))
    }

    private var resultsColumn: some View {
        VStack(spacing: 0) {
            if !error.isEmpty {
                Text(error)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .padding(14)
            }
            ScrollViewReader { proxy in
                ScrollView {
                    let list = visibleResults
                    VStack(spacing: 3) {
                        if list.isEmpty && error.isEmpty {
                            Text("当前分类暂无匹配结果")
                                .font(.callout)
                                .foregroundStyle(.secondary)
                                .frame(maxWidth: .infinity, alignment: .center)
                                .padding(.vertical, 36)
                        }
                        ForEach(list.indices, id: \.self) { i in
                            hitRow(list[i], index: i)
                                .id(i)
                        }
                    }
                    .padding(10)
                }
                .onChange(of: index) { proxy.scrollTo(index) }
            }
        }
        .frame(maxWidth: .infinity)
    }

    private func hitRow(_ hit: Hit, index i: Int) -> some View {
        let selected = i == index
        return Button {
            choose(hit)
        } label: {
            HStack(spacing: 12) {
                hitBadge(hit, selected: selected)
                VStack(alignment: .leading, spacing: 2.5) {
                    HStack(spacing: 6) {
                        Text(label(hit))
                            .font(.system(size: 13.5, weight: .semibold))
                            .lineLimit(1)
                        Text(kindTag(hit.kind))
                            .font(.system(size: 10, weight: .medium))
                            .foregroundStyle(.secondary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(NoctuaTheme.surfaceElevated(scheme), in: Capsule())
                    }
                    if let detail = hit.snippet ?? hit.subtitle, !detail.isEmpty {
                        Text(detail)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }
                Spacer(minLength: 8)
                if selected {
                    NoctuaIcon(
                        name: .cornerDownLeft, size: 13, strokeWidth: 1.8,
                        color: Color.jadeInk)
                }
            }
            .padding(.horizontal, 12)
            .frame(height: 52)
            .background(
                selected ? NoctuaTheme.activeRow(scheme) : .clear,
                in: RoundedRectangle(cornerRadius: 9)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 9)
                    .strokeBorder(
                        selected ? NoctuaTheme.hairlineStrong(scheme) : .clear,
                        lineWidth: 0.75)
            )
            .contentShape(RoundedRectangle(cornerRadius: 9))
        }
        .buttonStyle(.plain)
        .foregroundStyle(.primary)
    }

    @ViewBuilder
    private func hitBadge(_ hit: Hit, selected: Bool) -> some View {
        if hit.kind == "book", let id = hit.bookId, let book = library.books.first(where: { $0.id == id }) {
            Cover(book: book, width: 24)
        } else {
            ZStack {
                RoundedRectangle(cornerRadius: 7)
                    .fill(selected ? Color.jade.opacity(0.18) : NoctuaTheme.surfaceElevated(scheme))
                NoctuaIcon(
                    name: hit.kubaiIcon, size: 14.5, strokeWidth: 1.75,
                    color: selected ? Color.jadeInk : .secondary)
            }
            .frame(width: 30, height: 30)
        }
    }

    private func kindTag(_ kind: String) -> String {
        switch kind {
        case "book": "书目"
        case "passage": "正文"
        case "annotation": "摘录"
        case "ai_ask": "AI"
        default: "命令"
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
                if library.reader == nil {
                    library.space = .studio
                } else {
                    openSettings()
                }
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
