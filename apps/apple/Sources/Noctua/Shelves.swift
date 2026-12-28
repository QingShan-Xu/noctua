import SwiftUI

#if os(macOS)
    struct DesktopLinks: View {
        @Environment(Library.self) private var library
        @Environment(\.openSettings) private var openSettings
        @Environment(\.colorScheme) private var scheme
        private var accent: Color { scheme == .dark ? Color(hex: 0x85c7b8) : .jade }
        var body: some View {
            HStack(spacing: 15) {
                destination("首页", .now)
                separator
                destination("书架", .library)
                separator
                destination("思绪", .thoughts)
                if library.reader == nil {
                    separator
                    Button("导入", systemImage: "plus") { library.importing = true }.help("导入图书  ⌘O")
                }
                separator
                Button("工作台") { openSettings() }.help("工作台  ⌘,")
            }
            .font(.system(size: 14, weight: .medium)).foregroundStyle(Color.primary.opacity(0.66))
            .buttonStyle(.plain).fixedSize()
        }
        private var separator: some View { Divider().frame(height: 12) }
        private func destination(_ text: String, _ space: Space) -> some View {
            Button(text) {
                library.space = space
                library.query = ""
                Task { await library.close() }
            }.foregroundStyle(
                library.reader == nil && library.space == space ? accent : .primary.opacity(0.66))
        }
    }
#endif

struct Shelves: View {
    @Environment(Library.self) private var library
    @Environment(\.colorScheme) private var scheme
    @State private var newShelf = ""
    @State private var creating = false
    @State private var matches = Set<String>()
    private var canvas: Color { Color(hex: scheme == .dark ? 0x161618 : 0xF4F5F7) }
    private var card: Color { Color(hex: scheme == .dark ? 0x1E1F22 : 0xFFFFFF) }
    private var current: Space { library.space ?? .now }
    private var selectedShelf: Bool {
        if case .shelf = current { return true }
        return false
    }
    var body: some View {
        Group {
            #if os(macOS)
                if current == .sources {
                    PluginSources(store: library.plugins)
                } else {
                    desktop
                }
            #else
                mobile
            #endif
        }
        .background(canvas.ignoresSafeArea())
        .onChange(of: library.plugins.sources.map(\.id)) {
            if current == .sources && library.plugins.sources.isEmpty { library.space = .now }
        }
        .onChange(of: library.space) { library.query = "" }
        .task(id: library.query) {
            matches = []
            guard !library.query.isEmpty, let api = library.api else { return }
            do {
                try await Task.sleep(for: .milliseconds(160))
                let hits = try await api.search(library.query)
                try Task.checkCancellation()
                matches = Set(
                    hits.filter { $0.kind == "passage" || $0.kind == "annotation" }.compactMap(\.bookId))
            } catch { if !Task.isCancelled { library.message = error.localizedDescription } }
        }
        .alert("新建书架", isPresented: $creating) {
            TextField("书架名称", text: $newShelf)
            Button("取消", role: .cancel) {}
            Button("新建") {
                library.change("create", fields: ["name": newShelf])
                newShelf = ""
            }.disabled(newShelf.trimmingCharacters(in: .whitespaces).isEmpty)
        }
    }
    #if os(macOS)
        private var desktop: some View {
            GeometryReader { geo in
                let compact = geo.size.height < 720
                let width = min(1140, geo.size.width * 0.86)
                VStack(spacing: 0) {
                    VStack(spacing: 0) {
                        HStack {
                            Spacer()
                            DesktopLinks()
                        }.padding(.horizontal, 34).frame(height: 46)
                        if current == .now {
                            HStack(spacing: 11) {
                                if Bundle.main.object(forInfoDictionaryKey: "CFBundleIconFile") != nil {
                                    Image(nsImage: NSApp.applicationIconImage).resizable().frame(
                                        width: 42, height: 42)
                                } else {
                                    Image(systemName: "book.fill").font(.system(size: 20)).foregroundStyle(.white)
                                        .frame(width: 34, height: 34).background(
                                            Color.jade.gradient, in: RoundedRectangle(cornerRadius: 10))
                                }
                                Text("Noctua").font(.system(size: 30, weight: .semibold, design: .serif))
                            }.padding(.bottom, compact ? 14 : 24)
                        }
                        searchBar.frame(maxWidth: min(660, width * 0.76))
                        HStack(spacing: 12) {
                            filter("最近在读", .now)
                            filter("全部藏书", .library)
                            if let shelf = library.shelves.first(where: { $0.name == "文学经典" })
                                ?? library.shelves.first
                            {
                                filter(shelf.name, .shelf(shelf.id))
                            }
                            filter("思绪", .thoughts)
                            if !library.plugins.sources.isEmpty { filter("书源", .sources) }
                        }.padding(.top, compact ? 13 : 21).padding(.bottom, compact ? 21 : 38)
                    }
                    .frame(maxWidth: .infinity)
                    .background(
                        Color(hex: scheme == .dark ? 0x1A1B1E : 0xEDEFF2).ignoresSafeArea(edges: .top))
                    HStack(spacing: 18) {
                        Text(library.query.isEmpty ? current.title(library.shelves) : "搜索结果")
                            .font(.system(size: 19, weight: .semibold)).lineLimit(1)
                        Spacer()
                        HStack(spacing: 20) { actions }.buttonStyle(.plain).foregroundStyle(.secondary)
                    }.frame(width: width).padding(.top, compact ? 22 : 44).padding(.bottom, 9)
                    content(width: width, compact: compact, columns: 4)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
        }
        private var searchBar: some View {
            @Bindable var lib = library
            return HStack(spacing: 13) {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                TextField("搜索书名、作者、正文", text: $lib.query)
                    .textFieldStyle(.plain).onSubmit { library.palette = true }
                if !library.query.isEmpty {
                    Button("清除", systemImage: "xmark.circle.fill") { library.query = "" }
                        .labelStyle(.iconOnly).buttonStyle(.plain).foregroundStyle(.secondary)
                }
                Button("⌘ K") { library.palette = true }
                    .buttonStyle(.plain).font(.system(size: 13, weight: .medium))
                    .foregroundStyle(.secondary).padding(.horizontal, 9).padding(.vertical, 5)
                    .glass(RoundedRectangle(cornerRadius: 8)).help("搜索与命令")
            }.padding(.leading, 21).padding(.trailing, 15).font(.system(size: 17))
                .frame(height: 52).background(card, in: Capsule())
                .shadow(color: .black.opacity(0.025), radius: 6, y: 2)
        }
        private func filter(_ label: String, _ space: Space) -> some View {
            let active = space == current
            return Button {
                library.space = space
                library.query = ""
            } label: {
                Text(label).lineLimit(1).font(.system(size: 13, weight: .medium))
                    .foregroundStyle(active ? Color.white : .primary.opacity(0.63))
                    .padding(.horizontal, 18).frame(height: 31)
                    .background(active ? Color.jade : .primary.opacity(0.045), in: Capsule())
            }.buttonStyle(.plain)
        }
    #else
        private var mobile: some View {
            return TabView(
                selection: Binding(get: { selectedShelf ? .library : current }, set: { library.space = $0 })
            ) {
                Tab("正在读", systemImage: "book.pages", value: Space.now) { mobilePage }
                Tab("书架", systemImage: "books.vertical", value: Space.library) { mobilePage }
                Tab("思绪", systemImage: "quote.opening", value: Space.thoughts) { mobilePage }
                if !library.plugins.sources.isEmpty {
                    Tab("书源", systemImage: "globe", value: Space.sources) { PluginSources(store: library.plugins) }
                }
            }
        }
        private var mobilePage: some View {
            @Bindable var lib = library
            return NavigationStack {
                GeometryReader { geo in
                    content(width: geo.size.width - 32, compact: true, columns: geo.size.width < 660 ? 2 : 4)
                }
                .navigationTitle(current.title(library.shelves))
                .searchable(text: $lib.query, prompt: "搜索书名、作者、正文")
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        if selectedShelf {
                            Button("全部藏书", systemImage: "chevron.left") { library.space = .library }
                        } else {
                            Button("工作台", systemImage: "slider.horizontal.3") { library.studio = true }
                        }
                    }
                    ToolbarItemGroup(placement: .topBarTrailing) {
                        actions
                        Button("导入", systemImage: "plus") { library.importing = true }
                    }
                }
            }
        }
    #endif

    @ViewBuilder private var actions: some View {
        @Bindable var lib = library
        if current == .thoughts {
            Button("导出", systemImage: "square.and.arrow.up") { library.export() }
        } else {
            if library.core.hasTools {
                Button("新建书架", systemImage: "folder.badge.plus") { creating = true }
                    .labelStyle(.iconOnly).help("新建书架")
            }
            Menu {
                Picker("排序", selection: $lib.sort) {
                    ForEach(["更新", "进度", "书名", "分类"], id: \.self) { Text($0) }
                }
            } label: {
                Label(
                    "按" + (library.sort == "更新" ? "最近更新" : library.sort), systemImage: "arrow.up.arrow.down")
            }
            #if os(macOS)
                .menuStyle(.borderlessButton).fixedSize()
            #endif
        }
    }
    @ViewBuilder private func content(width: CGFloat, compact: Bool, columns: Int) -> some View {
        if library.api == nil && !library.loading {
            ContentUnavailableView {
                Label("未连接书库", systemImage: "externaldrive.badge.questionmark")
            } actions: {
                Button("连接服务器") { library.studio = true }
            }
        } else if current == .thoughts {
            Thoughts()
        } else {
            let spacing: CGFloat = columns == 2 ? 14 : 22
            let cover = min(compact ? 96 : 116, width / CGFloat(columns) * 0.47)
            let books = library.filtered(matching: matches)
            let shelves = selectedShelf || !library.query.isEmpty ? [] : library.shelves
            ScrollView {
                LazyVGrid(
                    columns: Array(repeating: GridItem(.flexible(), spacing: spacing), count: columns),
                    spacing: spacing
                ) {
                    ForEach(books) { book in
                        Button {
                            library.perform { try await library.open(book) }
                        } label: {
                            ShelfCard(
                                title: book.title, subtitle: book.author,
                                detail: book.progress == nil ? "未读" : "已读 \(Int(book.percent))%", compact: compact,
                                fill: card
                            ) {
                                Cover(book: book, width: cover)
                            }
                        }.buttonStyle(.plain).contextMenu {
                            Button("查看扉页") { library.perform { try await library.open(book, title: true) } }
                            if library.core.hasTools {
                                ForEach(library.shelves) { shelf in
                                    let inside = book.collections?.contains(shelf.id) == true
                                    Button((inside ? "移出" : "加入") + "「\(shelf.name)」") {
                                        library.change(
                                            inside ? "remove" : "add",
                                            fields: ["collection": shelf.id, "book": book.id])
                                    }
                                }
                            }
                        }
                    }
                    ForEach(shelves) { shelf in
                        let members = library.members(shelf.id)
                        Button {
                            library.space = .shelf(shelf.id)
                        } label: {
                            ShelfCard(
                                title: shelf.name, subtitle: "书架", detail: "\(members.count) 本藏书", compact: compact,
                                fill: card
                            ) {
                                FolderArt(books: members, width: cover)
                            }
                        }.buttonStyle(.plain)
                    }
                }.frame(width: width).padding(.top, 12).padding(.bottom, 38)
                    .frame(maxWidth: .infinity)
            }.overlay {
                if books.isEmpty && shelves.isEmpty && !library.loading {
                    ContentUnavailableView(
                        "未找到图书", systemImage: "books.vertical", description: Text("将文件拖到窗口，或点按导入。"))
                }
            }
        }
    }
}

private struct ShelfCard<Art: View>: View {
    let title: String
    let subtitle: String
    let detail: String
    let compact: Bool
    let fill: Color
    @ViewBuilder var art: () -> Art
    @State private var hovered = false
    var body: some View {
        VStack(spacing: 0) {
            art().padding(.bottom, compact ? 18 : 29)
            Text(title).font(.system(size: compact ? 15 : 17, weight: .semibold)).minimumScaleFactor(0.8)
            Text(subtitle).font(.system(size: compact ? 13 : 14)).foregroundStyle(.secondary).padding(
                .top, 8)
            Text(detail).font(.system(size: 13)).foregroundStyle(.secondary.opacity(0.8)).padding(
                .top, 12)
        }
        .lineLimit(1).padding(.horizontal, 12).padding(.vertical, compact ? 21 : 38)
        .frame(maxWidth: .infinity).background(fill, in: RoundedRectangle(cornerRadius: 16))
        .contentShape(RoundedRectangle(cornerRadius: 16))
        .shadow(color: .black.opacity(hovered ? 0.07 : 0.025), radius: hovered ? 14 : 9, y: 4)
        .animation(.easeOut(duration: 0.18), value: hovered)
        .onHover { hovered = $0 }
    }
}

private struct FolderArt: View {
    let books: [Book]
    let width: CGFloat
    var body: some View {
        let side = width * 0.39
        Grid(horizontalSpacing: width * 0.07, verticalSpacing: width * 0.1) {
            ForEach(0..<2) { row in
                GridRow {
                    ForEach(0..<2) { col in
                        let i = 2 * row + col
                        if i < books.count {
                            Cover(book: books[i], width: side)
                        } else {
                            RoundedRectangle(cornerRadius: 4).fill(.primary.opacity(0.05))
                                .frame(width: side, height: side * 1.5)
                        }
                    }
                }
            }
        }.frame(width: width, height: width * 1.5)
            .background(.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 12))
    }
}
