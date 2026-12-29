import KubaiIcons
import SwiftUI

private enum StatusFilter: String, CaseIterable, Identifiable {
    case all = "全部"
    case reading = "在读"
    case unread = "未读"
    var id: String { rawValue }
}

struct Shelves: View {
    @Environment(Library.self) private var library
    @Environment(\.colorScheme) private var scheme
    @State private var newShelf = ""
    @State private var creating = false
    @State private var matches = Set<String>()
    @State private var statusFilter: StatusFilter = .all
    @State private var exportPopover = false
    #if os(macOS)
        @State private var columnVisibility: NavigationSplitViewVisibility = .all
    #endif

    private var current: Space { library.space ?? .now }
    private var selectedShelf: Bool {
        if case .shelf = current { return true }
        return false
    }
    private var isBookSpace: Bool {
        switch current {
        case .now, .library, .shelf: true
        case .thoughts, .sources, .studio: false
        }
    }

    var body: some View {
        Group {
            #if os(macOS)
                desktop
            #else
                mobile
            #endif
        }
        .onChange(of: library.space) {
            library.query = ""
            statusFilter = .all
        }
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

    private func displayedBooks(from books: [Book]) -> [Book] {
        switch statusFilter {
        case .all:
            return books
        case .reading:
            return books.filter { $0.percent > 0 }
        case .unread:
            return books.filter { $0.progress == nil || $0.percent <= 0 }
        }
    }

    #if os(macOS)
        private var desktop: some View {
            @Bindable var lib = library
            let baseBooks = library.filtered(matching: matches)
            let visibleBooks = displayedBooks(from: baseBooks)
            return NavigationSplitView(columnVisibility: $columnVisibility) {
                sidebar
                    .navigationSplitViewColumnWidth(min: 200, ideal: 218, max: 264)
            } detail: {
                detailContent(books: visibleBooks, totalInSpace: baseBooks.count)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(NoctuaTheme.canvas(scheme).ignoresSafeArea())
                    .navigationTitle(
                        library.query.isEmpty ? current.title(library.shelves) : "搜索结果")
                    .navigationSubtitle(subtitle(books: visibleBooks))
                    .toolbar { desktopToolbar }
                    .inspector(
                        isPresented: Binding(
                            get: { isBookSpace && library.showInspector },
                            set: { library.showInspector = $0 })
                    ) {
                        BookInspector()
                            .inspectorColumnWidth(min: 262, ideal: 284, max: 328)
                    }
            }
            .modifier(
                ConditionalSearch(
                    enabled: isBookSpace || current == .thoughts,
                    query: $lib.query,
                    prompt: current == .thoughts ? "搜索书名、摘录或想法" : "搜索书名、作者、正文",
                    onSubmit: { if !library.query.isEmpty && isBookSpace { library.palette = true } }
                ))
        }

        private var sidebar: some View {
            let noteCount = library.notes.filter { $0.kind != "bookmark" }.count
            return ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    VStack(alignment: .leading, spacing: 2) {
                        sidebarSectionLabel("阅读")
                        SidebarNavItem(
                            title: "正在读", icon: .bookOpen, badge: nil, active: current == .now
                        ) { library.space = .now }
                        SidebarNavItem(
                            title: "全部图书", icon: .library, badge: library.books.count,
                            active: current == .library
                        ) { library.space = .library }
                        SidebarNavItem(
                            title: "思绪与笔记", icon: .quote, badge: noteCount,
                            active: current == .thoughts
                        ) { library.space = .thoughts }
                    }

                    VStack(alignment: .leading, spacing: 2) {
                        HStack {
                            sidebarSectionLabel("书架")
                            Spacer()
                            if library.core.hasTools {
                                Button {
                                    creating = true
                                } label: {
                                    NoctuaIcon(name: .plus, size: 13, strokeWidth: 1.9, color: .secondary)
                                        .frame(width: 22, height: 22)
                                        .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .help("新建书架")
                            }
                        }
                        ForEach(library.shelves) { shelf in
                            SidebarNavItem(
                                title: shelf.name, icon: .folder,
                                badge: library.members(shelf.id).count,
                                active: current == .shelf(shelf.id)
                            ) { library.space = .shelf(shelf.id) }
                        }
                        if library.shelves.isEmpty && library.core.hasTools {
                            Button {
                                creating = true
                            } label: {
                                HStack(spacing: 8) {
                                    NoctuaIcon(name: .folderPlus, size: 14, color: .secondary)
                                    Text("新建书架…")
                                        .font(.system(size: 13))
                                }
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    VStack(alignment: .leading, spacing: 2) {
                        sidebarSectionLabel("扩展与工具")
                        SidebarNavItem(
                            title: "插件书源", icon: .globe,
                            badge: library.plugins.sources.isEmpty ? nil : library.plugins.sources.count,
                            active: current == .sources
                        ) { library.space = .sources }
                        SidebarNavItem(
                            title: "工作台", icon: .sliders, badge: nil,
                            active: current == .studio
                        ) { library.space = .studio }
                    }
                }
                .padding(.horizontal, 10)
                .padding(.top, 8)
                .padding(.bottom, 16)
            }
            .scrollIndicators(.hidden)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(NoctuaTheme.sidebar(scheme).ignoresSafeArea())
            .safeAreaInset(edge: .bottom, spacing: 0) {
                sidebarFooter
            }
        }

        private func sidebarSectionLabel(_ title: String) -> some View {
            Text(title)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(.secondary.opacity(0.76))
                .padding(.horizontal, 10)
                .padding(.bottom, 4)
        }

        private var sidebarFooter: some View {
            VStack(spacing: 0) {
                Divider().overlay(NoctuaTheme.hairline(scheme))
                HStack(spacing: 8) {
                    Circle()
                        .fill(library.api != nil ? NoctuaTheme.statusGreen : Color.orange)
                        .frame(width: 6.5, height: 6.5)
                    Text(
                        library.api == nil
                            ? "未连接"
                            : (library.core.directory != nil ? "内置书库" : (library.api?.base.host ?? "远程书库"))
                    )
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    Spacer()
                    if let minutes = library.stats.map({ $0.totalSeconds / 60 }), minutes > 0 {
                        Text("\(minutes) 分钟")
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(.tertiary)
                    } else {
                        Text("\(library.books.count) 本")
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(.tertiary)
                    }
                    Button {
                        library.palette = true
                    } label: {
                        Text("⌘K")
                            .font(.system(size: 10, weight: .medium, design: .rounded))
                            .foregroundStyle(.secondary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(
                                NoctuaTheme.surfaceElevated(scheme),
                                in: RoundedRectangle(cornerRadius: 5)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: 5)
                                    .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                            )
                    }
                    .buttonStyle(.plain)
                    .help("搜索与命令面板  ⌘K")
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
            }
            .background(NoctuaTheme.sidebar(scheme))
        }

        private func subtitle(books: [Book]) -> String {
            switch current {
            case .now:
                return library.query.isEmpty ? "\(books.count) 本近期书目" : "找到 \(books.count) 本匹配图书"
            case .library:
                return "\(books.count) 本藏书 · \(library.shelves.count) 个书架"
            case .shelf:
                return "\(books.count) 本藏书"
            case .thoughts:
                let count = library.notes.filter { $0.kind != "bookmark" }.count
                return "\(count) 条划线与想法"
            case .sources:
                return library.plugins.sources.isEmpty
                    ? "未启用书源插件" : "\(library.plugins.sources.count) 个可用书源"
            case .studio:
                return library.studioTab
            }
        }

        @ToolbarContentBuilder
        private var desktopToolbar: some ToolbarContent {
            if isBookSpace {
                ToolbarItemGroup(placement: .primaryAction) {
                    Button {
                        library.importing = true
                    } label: {
                        NoctuaIcon(name: .plus, size: 15, strokeWidth: 1.85, color: .primary, label: "导入图书")
                    }
                    .help("导入图书  ⌘O")

                    Button {
                        library.showInspector.toggle()
                    } label: {
                        NoctuaIcon(
                            name: .panelRight, size: 15, strokeWidth: 1.7,
                            color: library.showInspector ? Color.jadeInk : .primary,
                            label: "图书详情")
                    }
                    .help("显示或隐藏图书详情  ⌘⌥I")
                }
            } else if current == .thoughts {
                ToolbarItemGroup(placement: .primaryAction) {
                    Button {
                        exportPopover.toggle()
                    } label: {
                        NoctuaIcon(name: .export, size: 15, strokeWidth: 1.7, color: .primary, label: "导出思绪")
                    }
                    .help("导出全部思绪与笔记")
                    .popover(isPresented: $exportPopover, arrowEdge: .bottom) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("导出思绪与笔记")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                            ForEach(
                                [
                                    ("Markdown (.md)", "md"),
                                    ("Obsidian / HTML", "html"),
                                    ("JSON 数据", "json"),
                                    ("CSV 表格", "csv"),
                                    ("Anki 卡片", "anki"),
                                ], id: \.1
                            ) { label, fmt in
                                Button {
                                    exportPopover = false
                                    library.export(fmt)
                                } label: {
                                    HStack {
                                        Text(label).font(.callout)
                                        Spacer()
                                    }
                                    .padding(.horizontal, 10)
                                    .frame(height: 30)
                                    .contentShape(RoundedRectangle(cornerRadius: 7))
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(8)
                        .frame(width: 176)
                    }
                }
            } else {
                ToolbarItemGroup(placement: .primaryAction) {
                    Button {
                        library.importing = true
                    } label: {
                        NoctuaIcon(name: .plus, size: 15, strokeWidth: 1.85, color: .primary, label: "导入图书")
                    }
                    .help("导入图书  ⌘O")
                }
            }
        }

        @ViewBuilder
        private func detailContent(books: [Book], totalInSpace: Int) -> some View {
            if library.api == nil && !library.loading && current != .studio {
                ContentUnavailableView {
                    Label("未连接书库", systemImage: "externaldrive.badge.questionmark")
                } description: {
                    Text("启动内置书库失败，或尚未配置远程 Noctua Server。")
                } actions: {
                    Button("打开工作台") { library.space = .studio }
                        .buttonStyle(NoctuaPrimaryButtonStyle())
                }
            } else {
                switch current {
                case .thoughts:
                    Thoughts()
                case .sources:
                    PluginSources(store: library.plugins)
                case .studio:
                    Studio(embedded: true)
                case .now, .library, .shelf:
                    VStack(spacing: 0) {
                        canvasFilterBar(count: books.count, total: totalInSpace)
                        Divider().overlay(NoctuaTheme.hairline(scheme))
                        bookWorkspace(books: books)
                    }
                }
            }
        }

        private func canvasFilterBar(count: Int, total: Int) -> some View {
            @Bindable var lib = library
            return HStack(spacing: 10) {
                ScrollView(.horizontal) {
                    HStack(spacing: 6) {
                        ForEach(StatusFilter.allCases) { filter in
                            filterPill(filter.rawValue, active: statusFilter == filter) {
                                statusFilter = filter
                            }
                        }

                        if !library.shelves.isEmpty {
                            Divider()
                                .frame(height: 14)
                                .overlay(NoctuaTheme.hairlineStrong(scheme))
                                .padding(.horizontal, 4)

                            ForEach(library.shelves) { shelf in
                                let activeShelf = current == .shelf(shelf.id)
                                Button {
                                    library.space = activeShelf ? .library : .shelf(shelf.id)
                                } label: {
                                    HStack(spacing: 5) {
                                        NoctuaIcon(
                                            name: .folder, size: 12.5, strokeWidth: 1.7,
                                            color: activeShelf
                                                ? (scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                                                : .secondary)
                                        Text(shelf.name)
                                            .font(.system(size: 12, weight: activeShelf ? .semibold : .medium))
                                    }
                                    .foregroundStyle(
                                        activeShelf
                                            ? (scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                                            : Color.primary.opacity(0.78)
                                    )
                                    .padding(.horizontal, 10)
                                    .frame(height: 27)
                                    .background(
                                        activeShelf
                                            ? (scheme == .dark ? Color.white : Color(hex: 0x141416))
                                            : NoctuaTheme.surface(scheme),
                                        in: Capsule()
                                    )
                                    .overlay(
                                        Capsule()
                                            .strokeBorder(
                                                activeShelf ? .clear : NoctuaTheme.hairline(scheme),
                                                lineWidth: 0.75)
                                    )
                                    .contentShape(Capsule())
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }
                }
                .scrollIndicators(.hidden)

                Spacer(minLength: 8)

                if statusFilter != .all || !library.query.isEmpty {
                    Text("\(count) / \(total)")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                }

                HStack(spacing: 5) {
                    NoctuaIcon(name: .arrowUpDown, size: 12.5, strokeWidth: 1.75, color: .secondary)
                    Menu {
                        Picker("排序方式", selection: $lib.sort) {
                            ForEach(["更新", "进度", "书名", "分类"], id: \.self) { option in
                                Text("按" + (option == "更新" ? "最近更新" : option)).tag(option)
                            }
                        }
                    } label: {
                        Text(library.sort)
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(.primary.opacity(0.86))
                    }
                    .menuStyle(.borderlessButton)
                    .fixedSize()
                }
                .padding(.horizontal, 10)
                .frame(height: 27)
                .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 7))
                .overlay(
                    RoundedRectangle(cornerRadius: 7)
                        .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                )
                .help("排序方式")

                HStack(spacing: 2) {
                    layoutToggleButton(.grid, icon: .layoutGrid, help: "网格视图  ⌘1")
                    layoutToggleButton(.list, icon: .list, help: "列表视图  ⌘2")
                }
                .padding(2)
                .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 8))
                .overlay(
                    RoundedRectangle(cornerRadius: 8)
                        .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                )
            }
            .padding(.horizontal, 24)
            .padding(.vertical, 9)
            .background(NoctuaTheme.canvas(scheme))
        }

        private func filterPill(_ title: String, active: Bool, action: @escaping () -> Void) -> some View {
            Button(action: action) {
                Text(title)
                    .font(.system(size: 12, weight: active ? .semibold : .medium))
                    .foregroundStyle(
                        active
                            ? (scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                            : Color.primary.opacity(0.76)
                    )
                    .padding(.horizontal, 11)
                    .frame(height: 27)
                    .background(
                        active
                            ? (scheme == .dark ? Color.white : Color(hex: 0x141416))
                            : NoctuaTheme.surface(scheme),
                        in: Capsule()
                    )
                    .overlay(
                        Capsule()
                            .strokeBorder(active ? .clear : NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                    )
                    .contentShape(Capsule())
            }
            .buttonStyle(.plain)
        }

        private func layoutToggleButton(_ mode: LibraryLayout, icon: KubaiLineName, help: String) -> some View {
            let active = library.layout == mode
            return Button {
                library.layout = mode
            } label: {
                NoctuaIcon(
                    name: icon, size: 13.5, strokeWidth: 1.75,
                    color: active ? (scheme == .dark ? .white : Color(hex: 0x111111)) : .secondary)
                    .frame(width: 26, height: 23)
                    .background(
                        active ? NoctuaTheme.activeRow(scheme) : .clear,
                        in: RoundedRectangle(cornerRadius: 6)
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 6))
            }
            .buttonStyle(.plain)
            .help(help)
        }

        @ViewBuilder
        private func bookWorkspace(books: [Book]) -> some View {
            if books.isEmpty && !library.loading {
                ContentUnavailableView {
                    Label {
                        Text(
                            !library.query.isEmpty
                                ? "未找到匹配图书"
                                : (statusFilter == .all ? "书架暂无图书" : "暂无「\(statusFilter.rawValue)」图书"))
                    } icon: {
                        NoctuaIcon(
                            name: library.query.isEmpty ? .library : .search,
                            size: 28, strokeWidth: 1.5, color: .secondary)
                    }
                } description: {
                    Text(
                        !library.query.isEmpty
                            ? "尝试更换关键词，或按 ⌘K 在全库与插件书源中搜索。"
                            : (statusFilter == .all
                                ? "将 EPUB、TXT、PDF 或 Markdown 文件拖入窗口，或点按右上角“+”导入。"
                                : "切换筛选条件查看其他图书。"))
                } actions: {
                    if !library.query.isEmpty || statusFilter != .all {
                        Button("重置筛选") {
                            library.query = ""
                            statusFilter = .all
                        }
                        .buttonStyle(NoctuaSecondaryButtonStyle())
                    } else {
                        Button("导入图书…") { library.importing = true }
                            .buttonStyle(NoctuaPrimaryButtonStyle())
                    }
                }
            } else if library.layout == .list {
                BookListView(books: books, shelves: library.shelves)
            } else {
                ScrollView {
                    VStack(alignment: .leading, spacing: 26) {
                        if current == .now && library.query.isEmpty && statusFilter == .all,
                            let active = library.active
                        {
                            ContinueReadingBanner(book: active)
                        }

                        VStack(alignment: .leading, spacing: 14) {
                            if current == .now && library.query.isEmpty && statusFilter == .all {
                                HStack {
                                    Text("最近书目")
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .foregroundStyle(.primary.opacity(0.88))
                                    Spacer()
                                    Button {
                                        library.space = .library
                                    } label: {
                                        HStack(spacing: 4) {
                                            Text("全部 \(library.books.count) 本")
                                            NoctuaIcon(name: .chevronRight, size: 12, strokeWidth: 1.8, color: Color.jadeInk)
                                        }
                                        .font(.callout)
                                        .foregroundStyle(Color.jadeInk)
                                    }
                                    .buttonStyle(.plain)
                                }
                            }

                            LazyVGrid(
                                columns: [GridItem(.adaptive(minimum: 158, maximum: 186), spacing: 18)],
                                alignment: .leading,
                                spacing: 20
                            ) {
                                ForEach(books) { book in
                                    BookGridTile(
                                        book: book,
                                        selected: library.selectedBook?.id == book.id,
                                        noteCount: library.notes(for: book.id).count
                                    )
                                    .contextMenu { bookContextMenu(book) }
                                }
                            }
                        }

                        if current == .library && library.query.isEmpty && statusFilter == .all
                            && !library.shelves.isEmpty
                        {
                            VStack(alignment: .leading, spacing: 12) {
                                HStack {
                                    Text("书架分组")
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .foregroundStyle(.primary.opacity(0.88))
                                    Spacer()
                                    if library.core.hasTools {
                                        Button {
                                            creating = true
                                        } label: {
                                            HStack(spacing: 5) {
                                                NoctuaIcon(name: .folderPlus, size: 13.5, color: Color.jadeInk)
                                                Text("新建书架")
                                            }
                                            .font(.callout)
                                            .foregroundStyle(Color.jadeInk)
                                        }
                                        .buttonStyle(.plain)
                                    }
                                }
                                LazyVGrid(
                                    columns: [GridItem(.adaptive(minimum: 224, maximum: 288), spacing: 14)],
                                    alignment: .leading,
                                    spacing: 14
                                ) {
                                    ForEach(library.shelves) { shelf in
                                        let members = library.members(shelf.id)
                                        Button {
                                            library.space = .shelf(shelf.id)
                                        } label: {
                                            ShelfGroupRow(shelf: shelf, books: members)
                                        }
                                        .buttonStyle(.plain)
                                    }
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 24)
                    .padding(.vertical, 20)
                }
            }
        }

        @ViewBuilder
        private func bookContextMenu(_ book: Book) -> some View {
            Button("立即阅读", systemImage: "book.fill") {
                library.perform { try await library.open(book) }
            }
            Button("查看扉页", systemImage: "doc.richtext") {
                library.perform { try await library.open(book, title: true) }
            }
            Button("在详情栏查看", systemImage: "sidebar.right") {
                library.selectedBookID = book.id
                library.showInspector = true
            }
            Divider()
            if library.core.hasTools && !library.shelves.isEmpty {
                Menu("书架") {
                    ForEach(library.shelves) { shelf in
                        let inside = book.collections?.contains(shelf.id) == true
                        Button(
                            (inside ? "移出" : "加入") + "「\(shelf.name)」",
                            systemImage: inside ? "checkmark" : "folder"
                        ) {
                            library.change(
                                inside ? "remove" : "add",
                                fields: ["collection": shelf.id, "book": book.id])
                        }
                    }
                }
            }
            if !book.formats.contains("EPUB") {
                Button("转换为 EPUB", systemImage: "arrow.triangle.2.circlepath") {
                    library.perform { try await library.convertBook(book) }
                }
            }
            Divider()
            Button("删除图书", systemImage: "trash", role: .destructive) {
                library.deleteBook(book)
            }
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
                    Tab("书源", systemImage: "globe", value: Space.sources) {
                        PluginSources(store: library.plugins)
                    }
                }
            }
        }
        private var mobilePage: some View {
            @Bindable var lib = library
            return NavigationStack {
                GeometryReader { geo in
                    mobileContent(width: geo.size.width - 32, columns: geo.size.width < 660 ? 2 : 4)
                }
                .navigationTitle(current.title(library.shelves))
                .searchable(text: $lib.query, prompt: "搜索书名、作者、正文")
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        if selectedShelf {
                            Button {
                                library.space = .library
                            } label: {
                                NoctuaIcon(name: .chevronLeft, size: 16, color: .primary, label: "全部图书")
                            }
                        } else {
                            Button {
                                library.studio = true
                            } label: {
                                NoctuaIcon(name: .sliders, size: 16, color: .primary, label: "工作台")
                            }
                        }
                    }
                    ToolbarItemGroup(placement: .topBarTrailing) {
                        if current == .thoughts {
                            Button {
                                library.export()
                            } label: {
                                NoctuaIcon(name: .export, size: 16, color: .primary, label: "导出")
                            }
                        } else {
                            Menu {
                                Picker("排序", selection: $lib.sort) {
                                    ForEach(["更新", "进度", "书名", "分类"], id: \.self) { Text($0) }
                                }
                            } label: {
                                NoctuaIcon(name: .arrowUpDown, size: 16, color: .primary, label: "排序")
                            }
                        }
                        Button {
                            library.importing = true
                        } label: {
                            NoctuaIcon(name: .plus, size: 16, color: .primary, label: "导入")
                        }
                    }
                }
            }
        }
        @ViewBuilder
        private func mobileContent(width: CGFloat, columns: Int) -> some View {
            if current == .thoughts {
                Thoughts()
            } else {
                let books = library.filtered(matching: matches)
                ScrollView {
                    LazyVGrid(
                        columns: Array(repeating: GridItem(.flexible(), spacing: 14), count: columns),
                        spacing: 18
                    ) {
                        ForEach(books) { book in
                            Button {
                                library.perform { try await library.open(book) }
                            } label: {
                                VStack(alignment: .leading, spacing: 6) {
                                    Cover(book: book, width: min(124, width / CGFloat(columns) - 24))
                                    Text(book.title).font(.subheadline.weight(.semibold)).lineLimit(1)
                                    Text(book.author).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                                }
                            }.buttonStyle(.plain)
                        }
                    }.padding(16)
                }
            }
        }
    #endif
}

#if os(macOS)
    private struct SidebarNavItem: View {
        @Environment(\.colorScheme) private var scheme
        let title: String
        let icon: KubaiLineName
        let badge: Int?
        let active: Bool
        let action: () -> Void
        @State private var hovered = false

        var body: some View {
            Button(action: action) {
                HStack(spacing: 9) {
                    NoctuaIcon(
                        name: icon,
                        size: 15,
                        strokeWidth: active ? 1.85 : 1.65,
                        color: active
                            ? (scheme == .dark ? Color.white : Color(hex: 0x111111))
                            : (hovered ? Color.primary.opacity(0.86) : Color.secondary),
                        isActive: hovered
                    )
                    .frame(width: 18)
                    Text(title)
                        .font(.system(size: 13.5, weight: active ? .medium : .regular))
                        .foregroundStyle(
                            active
                                ? (scheme == .dark ? Color.white : Color(hex: 0x111111))
                                : (hovered ? Color.primary : Color.primary.opacity(0.76))
                        )
                        .lineLimit(1)
                    Spacer()
                    if let badge, badge > 0 {
                        Text("\(badge)")
                            .font(.system(size: 11, weight: .medium).monospacedDigit())
                            .foregroundStyle(active ? Color.primary.opacity(0.78) : Color.secondary.opacity(0.72))
                    }
                }
                .padding(.horizontal, 10)
                .frame(height: 31)
                .background(
                    active
                        ? NoctuaTheme.activeRow(scheme)
                        : (hovered ? NoctuaTheme.hoverRow(scheme) : .clear),
                    in: RoundedRectangle(cornerRadius: 8)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 8)
                        .strokeBorder(
                            active ? NoctuaTheme.hairline(scheme) : .clear,
                            lineWidth: 0.75)
                )
                .contentShape(RoundedRectangle(cornerRadius: 8))
            }
            .buttonStyle(.plain)
            .onHover { hovered = $0 }
        }
    }

    private struct ContinueReadingBanner: View {
        @Environment(Library.self) private var library
        @Environment(\.colorScheme) private var scheme
        let book: Book

        var body: some View {
            let noteCount = library.notes(for: book.id).count
            let progress = min(100, max(0, book.percent))

            ZStack {
                NoctuaTheme.surface(scheme)

                RadialGradient(
                    colors: [
                        book.ambient.opacity(scheme == .dark ? 0.34 : 0.14),
                        book.ambient.opacity(scheme == .dark ? 0.12 : 0.04),
                        .clear,
                    ],
                    center: UnitPoint(x: 0.86, y: 0.44),
                    startRadius: 16,
                    endRadius: 360
                )

                LinearGradient(
                    colors: [
                        NoctuaTheme.surface(scheme).opacity(scheme == .dark ? 0.92 : 0.7),
                        NoctuaTheme.surface(scheme).opacity(scheme == .dark ? 0.45 : 0.15),
                        .clear,
                    ],
                    startPoint: .leading,
                    endPoint: .trailing
                )

                HStack(alignment: .center, spacing: 26) {
                    VStack(alignment: .leading, spacing: 11) {
                        HStack(spacing: 8) {
                            Text("正在读")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(Color.jadeInk)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background(Color.jade.opacity(scheme == .dark ? 0.16 : 0.1), in: Capsule())

                            Text(book.primaryFormat)
                                .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 7)
                                .padding(.vertical, 3)
                                .background(
                                    scheme == .dark ? Color.white.opacity(0.07) : Color.black.opacity(0.05),
                                    in: Capsule())

                            if noteCount > 0 {
                                HStack(spacing: 4) {
                                    NoctuaIcon(name: .highlighter, size: 11.5, color: .secondary)
                                    Text("\(noteCount) 条笔记")
                                }
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            }
                        }

                        VStack(alignment: .leading, spacing: 4) {
                            Text(book.title)
                                .font(.system(size: 27, weight: .bold, design: .serif))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                            Text(book.author)
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }

                        if let synopsis = book.synopsis {
                            Text(synopsis.replacingOccurrences(of: "\n", with: " "))
                                .font(.system(size: 13))
                                .foregroundStyle(.secondary)
                                .lineSpacing(3.5)
                                .lineLimit(2)
                                .frame(maxWidth: 480, alignment: .leading)
                        }

                        HStack(spacing: 14) {
                            HStack(spacing: 8) {
                                Capsule()
                                    .fill(scheme == .dark ? Color.white.opacity(0.12) : Color.black.opacity(0.1))
                                    .frame(width: 110, height: 3.5)
                                    .overlay(alignment: .leading) {
                                        Capsule()
                                            .fill(Color.jade)
                                            .frame(width: max(progress > 0 ? 6 : 0, 110 * progress / 100), height: 3.5)
                                    }
                                Text(book.progress == nil ? "尚未开始" : "已读 \(Int(progress))%")
                                    .font(.caption.monospacedDigit())
                                    .foregroundStyle(.secondary)
                            }
                        }
                        .padding(.top, 2)

                        HStack(spacing: 10) {
                            Button {
                                library.perform { try await library.open(book) }
                            } label: {
                                HStack(spacing: 7) {
                                    NoctuaIcon(
                                        name: .bookOpen, size: 14.5, strokeWidth: 1.9,
                                        color: scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                                    Text(book.percent > 0 ? "继续阅读" : "开始阅读")
                                }
                                .frame(minWidth: 104)
                            }
                            .buttonStyle(NoctuaPrimaryButtonStyle())

                            Button {
                                library.perform { try await library.open(book, title: true) }
                            } label: {
                                NoctuaIcon(
                                    name: .bookText, size: 15, strokeWidth: 1.7,
                                    color: scheme == .dark ? .white.opacity(0.88) : Color(hex: 0x1A1A1A),
                                    label: "查看扉页")
                            }
                            .buttonStyle(NoctuaCircleIconButtonStyle())
                            .help("查看扉页")

                            Button {
                                library.selectedBookID = book.id
                                library.showInspector.toggle()
                            } label: {
                                NoctuaIcon(
                                    name: .panelRight, size: 15, strokeWidth: 1.7,
                                    color: library.showInspector
                                        ? Color.jadeInk
                                        : (scheme == .dark ? .white.opacity(0.88) : Color(hex: 0x1A1A1A)),
                                    label: "图书详情")
                            }
                            .buttonStyle(NoctuaCircleIconButtonStyle(active: library.showInspector))
                            .help("显示或隐藏详情栏")
                        }
                        .padding(.top, 4)
                    }

                    Spacer(minLength: 8)

                    Cover(book: book, width: 112)
                        .shadow(color: .black.opacity(scheme == .dark ? 0.48 : 0.16), radius: 18, y: 9)
                        .onTapGesture {
                            library.perform { try await library.open(book) }
                        }
                }
                .padding(.horizontal, 24)
                .padding(.vertical, 22)
            }
            .clipShape(RoundedRectangle(cornerRadius: 16))
            .overlay(
                RoundedRectangle(cornerRadius: 16)
                    .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
            )
            .contentShape(RoundedRectangle(cornerRadius: 16))
            .onTapGesture { library.selectedBookID = book.id }
            .onTapGesture(count: 2) { library.perform { try await library.open(book) } }
        }
    }

    private struct BookGridTile: View {
        @Environment(Library.self) private var library
        @Environment(\.colorScheme) private var scheme
        let book: Book
        let selected: Bool
        let noteCount: Int
        @State private var hovered = false

        var body: some View {
            let progress = min(100, max(0, book.percent))
            VStack(alignment: .leading, spacing: 0) {
                ZStack {
                    LinearGradient(
                        colors: [
                            book.ambient.opacity(scheme == .dark ? (hovered ? 0.24 : 0.15) : (hovered ? 0.12 : 0.07)),
                            NoctuaTheme.surface(scheme),
                        ],
                        startPoint: .top,
                        endPoint: .bottom
                    )

                    Cover(book: book, width: 108)
                        .shadow(color: .black.opacity(scheme == .dark ? 0.42 : 0.14), radius: 12, y: 6)
                        .offset(y: hovered ? -3 : 0)

                    if hovered {
                        VStack {
                            Spacer()
                            Button {
                                library.perform { try await library.open(book) }
                            } label: {
                                HStack(spacing: 5) {
                                    NoctuaIcon(
                                        name: .bookOpen, size: 12.5, strokeWidth: 1.9,
                                        color: scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                                    Text("阅读")
                                }
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundStyle(scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                                .padding(.horizontal, 12)
                                .padding(.vertical, 5)
                                .background(
                                    scheme == .dark ? Color.white : Color(hex: 0x141416),
                                    in: Capsule()
                                )
                                .shadow(color: .black.opacity(0.36), radius: 10, y: 4)
                            }
                            .buttonStyle(.plain)
                            .padding(.bottom, 10)
                        }
                        .transition(.opacity.combined(with: .move(edge: .bottom)))
                    }
                }
                .frame(maxWidth: .infinity)
                .frame(height: 186)
                .overlay(alignment: .topTrailing) {
                    Text(book.primaryFormat)
                        .font(.system(size: 9.5, weight: .bold, design: .monospaced))
                        .foregroundStyle(.white.opacity(0.92))
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2.5)
                        .background(.black.opacity(0.62), in: RoundedRectangle(cornerRadius: 5))
                        .padding(8)
                        .opacity(hovered ? 1 : 0)
                }

                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 5) {
                        if selected {
                            Circle()
                                .fill(Color.jade)
                                .frame(width: 5.5, height: 5.5)
                        }
                        Text(book.title)
                            .font(.system(size: 13.5, weight: .semibold))
                            .foregroundStyle(.primary)
                            .lineLimit(1)
                    }
                    Text(book.author)
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)

                    HStack(spacing: 7) {
                        Capsule()
                            .fill(scheme == .dark ? Color.white.opacity(0.1) : Color.black.opacity(0.09))
                            .frame(height: 3)
                            .overlay(alignment: .leading) {
                                GeometryReader { geo in
                                    Capsule()
                                        .fill(progress > 0 ? Color.jade : Color.clear)
                                        .frame(width: progress > 0 ? max(5, geo.size.width * progress / 100) : 0)
                                }
                            }
                        Text(book.progress == nil ? "未读" : "\(Int(progress))%")
                            .font(.system(size: 10.5).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .fixedSize()
                        if noteCount > 0 {
                            HStack(spacing: 2.5) {
                                NoctuaIcon(name: .highlighter, size: 10.5, strokeWidth: 1.7, color: .secondary)
                                Text("\(noteCount)")
                            }
                            .font(.system(size: 10.5).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .fixedSize()
                        }
                    }
                    .padding(.top, 4)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 11)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(selected ? NoctuaTheme.surfaceElevated(scheme) : NoctuaTheme.surface(scheme))
            }
            .clipShape(RoundedRectangle(cornerRadius: 13))
            .overlay(
                RoundedRectangle(cornerRadius: 13)
                    .strokeBorder(
                        selected
                            ? (scheme == .dark ? Color.white.opacity(0.24) : Color.black.opacity(0.22))
                            : (hovered ? NoctuaTheme.hairlineStrong(scheme) : NoctuaTheme.hairline(scheme)),
                        lineWidth: selected ? 1 : 0.75)
            )
            .contentShape(RoundedRectangle(cornerRadius: 13))
            .animation(.easeOut(duration: 0.16), value: hovered)
            .onHover { hovered = $0 }
            .onTapGesture(count: 2) {
                library.selectedBookID = book.id
                library.perform { try await library.open(book) }
            }
            .onTapGesture {
                library.selectedBookID = book.id
            }
        }
    }

    private struct BookListView: View {
        @Environment(Library.self) private var library
        @Environment(\.colorScheme) private var scheme
        let books: [Book]
        let shelves: [Shelf]

        var body: some View {
            VStack(spacing: 0) {
                HStack(spacing: 14) {
                    Text("书名与作者").frame(maxWidth: .infinity, alignment: .leading)
                    Text("格式").frame(width: 58, alignment: .leading)
                    Text("书架").frame(width: 110, alignment: .leading)
                    Text("进度").frame(width: 122, alignment: .leading)
                    Text("笔记").frame(width: 44, alignment: .trailing)
                    Spacer().frame(width: 68)
                }
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 24)
                .padding(.vertical, 9)
                .background(NoctuaTheme.sidebar(scheme))

                Divider().overlay(NoctuaTheme.hairline(scheme))

                ScrollView {
                    LazyVStack(spacing: 0) {
                        ForEach(books) { book in
                            BookListRow(
                                book: book,
                                shelfNames: shelfNames(for: book),
                                noteCount: library.notes(for: book.id).count,
                                selected: library.selectedBook?.id == book.id
                            )
                            Divider()
                                .overlay(NoctuaTheme.hairline(scheme))
                                .padding(.leading, 70)
                                .opacity(0.6)
                        }
                    }
                }
            }
        }

        private func shelfNames(for book: Book) -> String {
            let names = shelves.filter { book.collections?.contains($0.id) == true }.map(\.name)
            return names.isEmpty ? "—" : names.joined(separator: "、")
        }
    }

    private struct BookListRow: View {
        @Environment(Library.self) private var library
        @Environment(\.colorScheme) private var scheme
        let book: Book
        let shelfNames: String
        let noteCount: Int
        let selected: Bool
        @State private var hovered = false

        var body: some View {
            let progress = min(100, max(0, book.percent))
            HStack(spacing: 14) {
                HStack(spacing: 12) {
                    Cover(book: book, width: 30)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(book.title)
                            .font(.system(size: 13.5, weight: .semibold))
                            .lineLimit(1)
                        Text(book.author)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)

                Text(book.primaryFormat)
                    .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2.5)
                    .background(NoctuaTheme.surfaceElevated(scheme), in: RoundedRectangle(cornerRadius: 5))
                    .frame(width: 58, alignment: .leading)

                Text(shelfNames)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .frame(width: 110, alignment: .leading)

                HStack(spacing: 8) {
                    Capsule()
                        .fill(scheme == .dark ? Color.white.opacity(0.1) : Color.black.opacity(0.09))
                        .frame(width: 68, height: 3.5)
                        .overlay(alignment: .leading) {
                            Capsule()
                                .fill(progress > 0 ? Color.jade : .clear)
                                .frame(width: progress > 0 ? max(5, 68 * progress / 100) : 0, height: 3.5)
                        }
                    Text(book.progress == nil ? "未读" : "\(Int(progress))%")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                }
                .frame(width: 122, alignment: .leading)

                Text(noteCount > 0 ? "\(noteCount)" : "—")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(noteCount > 0 ? .primary : .tertiary)
                    .frame(width: 44, alignment: .trailing)

                Group {
                    if hovered || selected {
                        Button("阅读") {
                            library.perform { try await library.open(book) }
                        }
                        .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))
                    } else {
                        Color.clear
                    }
                }
                .frame(width: 68, alignment: .trailing)
            }
            .padding(.horizontal, 24)
            .padding(.vertical, 9)
            .overlay(alignment: .leading) {
                if selected {
                    Rectangle()
                        .fill(Color.jade)
                        .frame(width: 2.5)
                }
            }
            .background(
                selected
                    ? NoctuaTheme.surface(scheme)
                    : (hovered ? NoctuaTheme.hoverRow(scheme) : .clear)
            )
            .contentShape(Rectangle())
            .onHover { hovered = $0 }
            .onTapGesture(count: 2) {
                library.selectedBookID = book.id
                library.perform { try await library.open(book) }
            }
            .onTapGesture {
                library.selectedBookID = book.id
            }
        }
    }

    private struct ConditionalSearch: ViewModifier {
        let enabled: Bool
        @Binding var query: String
        let prompt: String
        let onSubmit: () -> Void

        func body(content: Content) -> some View {
            if enabled {
                content
                    .searchable(text: $query, placement: .toolbar, prompt: prompt)
                    .onSubmit(of: .search, onSubmit)
            } else {
                content
            }
        }
    }

    private struct ShelfGroupRow: View {
        @Environment(\.colorScheme) private var scheme
        let shelf: Shelf
        let books: [Book]
        @State private var hovered = false

        var body: some View {
            HStack(spacing: 14) {
                ZStack {
                    RoundedRectangle(cornerRadius: 8)
                        .fill(NoctuaTheme.surfaceElevated(scheme))
                    HStack(spacing: 3) {
                        ForEach(books.prefix(2)) { book in
                            Cover(book: book, width: 24)
                        }
                        if books.isEmpty {
                            NoctuaIcon(name: .folder, size: 18, color: .secondary)
                        }
                    }
                }
                .frame(width: 62, height: 50)

                VStack(alignment: .leading, spacing: 3) {
                    Text(shelf.name)
                        .font(.system(size: 14, weight: .semibold))
                        .lineLimit(1)
                    Text("\(books.count) 本藏书")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Spacer()
                NoctuaIcon(name: .chevronRight, size: 13, strokeWidth: 1.8, color: .secondary)
            }
            .padding(12)
            .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 12))
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .strokeBorder(
                        hovered ? NoctuaTheme.hairlineStrong(scheme) : NoctuaTheme.hairline(scheme),
                        lineWidth: 0.75)
            )
            .contentShape(RoundedRectangle(cornerRadius: 12))
            .onHover { hovered = $0 }
        }
    }
#endif
