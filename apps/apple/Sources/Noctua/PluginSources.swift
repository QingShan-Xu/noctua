import KubaiIcons
import SwiftUI

struct PluginSources: View {
    @Environment(Library.self) private var library
    @Environment(\.colorScheme) private var scheme
    @Bindable var store: Plugins
    private var card: Color { NoctuaTheme.surface(scheme) }

    var body: some View {
        Group {
            if let plugin = store.selected {
                VStack(spacing: 0) {
                    HStack(spacing: 12) {
                        PluginIcon(icon: plugin.manifest.icon)
                        Menu {
                            ForEach(store.sources) { item in
                                Button(item.manifest.name) { store.select(item.id) }
                            }
                        } label: {
                            Text(plugin.manifest.name)
                                .font(.system(size: 16, weight: .semibold))
                                .lineLimit(1)
                        }
                        .menuStyle(.borderlessButton)
                        .fixedSize()

                        HStack(spacing: 8) {
                            NoctuaIcon(name: .search, size: 14, strokeWidth: 1.75, color: .secondary)
                            TextField("在此书源中搜索书名或作者…", text: $store.query)
                                .textFieldStyle(.plain)
                                .onSubmit(search)
                            if !store.query.isEmpty {
                                Button {
                                    store.query = ""
                                } label: {
                                    NoctuaIcon(name: .circleX, size: 14, color: .secondary, label: "清除")
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, 12)
                        .frame(height: 34)
                        .background(.primary.opacity(0.055), in: RoundedRectangle(cornerRadius: 9))
                        .disabled(!plugin.supports("search"))

                        Button("搜索", action: search)
                            .buttonStyle(.borderedProminent)
                            .disabled(
                                !plugin.supports("search") || store.busy
                                    || store.query.trimmingCharacters(in: .whitespaces).isEmpty)

                        if plugin.hasUi {
                            Button {
                                store.openUI(plugin)
                            } label: {
                                HStack(spacing: 6) {
                                    NoctuaIcon(name: .appWindows, size: 14, color: .primary)
                                    Text("插件界面")
                                }
                            }
                            .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))
                            .disabled(store.busy)
                        }
                    }
                    .padding(.horizontal, 22)
                    .padding(.vertical, 12)

                    if plugin.supports("discover") {
                        ScrollView(.horizontal) {
                            HStack(spacing: 8) {
                                categoryChip("发现", url: "")
                                ForEach(store.categories, id: \.self) { entry in
                                    categoryChip(entry.name, url: entry.url)
                                }
                            }
                            .padding(.horizontal, 22)
                            .padding(.bottom, 10)
                        }
                        .scrollIndicators(.hidden)
                        .disabled(store.busy)
                    }

                    Divider()

                    if store.busy || !store.status.isEmpty || !store.results.isEmpty {
                        HStack(spacing: 10) {
                            if store.busy { ProgressView().controlSize(.small) }
                            if !store.status.isEmpty {
                                Text(store.status).font(.callout).foregroundStyle(.secondary)
                            } else if !store.results.isEmpty {
                                Text("找到 \(store.results.count) 本书")
                                    .font(.callout.weight(.medium))
                                    .foregroundStyle(.secondary)
                            }
                            Spacer()
                            if !store.results.isEmpty {
                                Button {
                                    page(-1)
                                } label: {
                                    NoctuaIcon(name: .chevronLeft, size: 14, color: .secondary, label: "上一页")
                                }
                                .disabled(store.page == 1 || store.busy)
                                Text("第 \(store.page) 页")
                                    .font(.caption.monospacedDigit())
                                    .foregroundStyle(.secondary)
                                Button {
                                    page(1)
                                } label: {
                                    NoctuaIcon(name: .chevronRight, size: 14, color: .secondary, label: "下一页")
                                }
                                .disabled(store.busy)
                            }
                        }
                        .buttonStyle(.borderless)
                        .padding(.horizontal, 22)
                        .padding(.vertical, 8)
                    }

                    ScrollView {
                        LazyVGrid(
                            columns: [GridItem(.adaptive(minimum: 250, maximum: 340), spacing: 16)],
                            spacing: 16
                        ) {
                            ForEach(store.results) { book in
                                HStack(alignment: .top, spacing: 14) {
                                    SourceCover(book: book, width: 68)
                                    VStack(alignment: .leading, spacing: 5) {
                                        Text(book.title)
                                            .font(.system(size: 14.5, weight: .semibold))
                                            .lineLimit(2)
                                        Text(book.author)
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                            .lineLimit(1)
                                        if !book.metadata.isEmpty {
                                            Text(book.metadata)
                                                .font(.caption2)
                                                .foregroundStyle(.tertiary)
                                                .lineLimit(2)
                                        }
                                        Spacer(minLength: 6)
                                        HStack(spacing: 8) {
                                            acquireButton(book)
                                                #if os(macOS)
                                                    .background {
                                                        if library.capture != nil && book.id == store.results.first?.id {
                                                            ReviewTarget()
                                                        }
                                                    }
                                                #endif
                                            Button("详情") {
                                                if plugin.supports("getDetail") {
                                                    run(.detail(book.id))
                                                } else {
                                                    store.detail = book
                                                }
                                            }
                                            .buttonStyle(.bordered)
                                            .controlSize(.small)
                                        }
                                        .disabled(store.busy)
                                    }
                                    Spacer(minLength: 0)
                                }
                                .padding(14)
                                .frame(maxWidth: .infinity, minHeight: 132, alignment: .topLeading)
                                .background(card, in: RoundedRectangle(cornerRadius: 12))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 12)
                                        .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                                )
                            }
                        }
                        .padding(.horizontal, 22)
                        .padding(.vertical, 16)
                    }
                    .id(store.page)
                    .overlay {
                        if store.results.isEmpty && store.status.isEmpty && !store.busy {
                            ContentUnavailableView {
                                Label {
                                    Text("探索书源")
                                } icon: {
                                    NoctuaIcon(name: .globe, size: 26, strokeWidth: 1.5, color: .secondary)
                                }
                            } description: {
                                Text("输入书名搜索，或点按上方分类浏览目录。")
                            }
                        }
                    }
                }
            } else {
                ContentUnavailableView {
                    Label {
                        Text("暂无已启用的插件书源")
                    } icon: {
                        NoctuaIcon(name: .puzzle, size: 26, strokeWidth: 1.5, color: .secondary)
                    }
                } description: {
                    Text("在工作台安装并启用支持内容源能力的插件后，可在此直接检索并一键下载入库。")
                } actions: {
                    Button("前往工作台管理插件") {
                        library.studioTab = "插件"
                        library.space = .studio
                    }
                    .buttonStyle(NoctuaPrimaryButtonStyle())
                }
            }
        }
        .task(id: store.selected?.id) { await store.loadCategories() }
        .overlay {
            if let book = store.detail {
                ZStack {
                    Color.black.opacity(0.22).ignoresSafeArea().onTapGesture { store.detail = nil }
                    VStack(alignment: .leading, spacing: 16) {
                        HStack {
                            Text("图书详情").font(.headline)
                            Spacer()
                            Button {
                                store.detail = nil
                            } label: {
                                NoctuaIcon(name: .circleX, size: 16, color: .secondary, label: "关闭")
                            }
                            .buttonStyle(.plain)
                            .keyboardShortcut(.cancelAction)
                        }
                        HStack(spacing: 16) {
                            SourceCover(book: book, width: 78)
                            VStack(alignment: .leading, spacing: 8) {
                                Text(book.title).font(.title3.bold()).lineLimit(3)
                                Text(book.author).foregroundStyle(.secondary)
                                Text(book.metadata).font(.callout).foregroundStyle(.secondary)
                            }
                        }
                        ScrollView {
                            Text(book.description ?? "暂无简介")
                                .lineSpacing(5)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                        .frame(maxHeight: 180)
                        HStack {
                            Spacer()
                            acquireButton(book)
                        }
                    }
                    .padding(22)
                    .frame(maxWidth: 460)
                    .background(card, in: RoundedRectangle(cornerRadius: 16))
                    .overlay(
                        RoundedRectangle(cornerRadius: 16)
                            .strokeBorder(Color.primary.opacity(0.1), lineWidth: 0.75)
                    )
                    .shadow(color: .black.opacity(0.16), radius: 24, y: 8)
                    .padding()
                }
            }
        }
        .sheet(item: $store.ui, onDismiss: { store.uiDismissed(in: library) }) { item in
            if let api = store.api {
                PluginSheet(
                    plugin: item, api: api, notice: store.notice,
                    onAuth: { store.authenticationChanged() })
            }
        }
    }

    private func categoryChip(_ title: String, url: String) -> some View {
        Button(title) { discover(url) }
            .buttonStyle(.plain)
            .font(.caption.weight(.medium))
            .foregroundStyle(.secondary)
            .padding(.horizontal, 11)
            .padding(.vertical, 5)
            .background(.primary.opacity(0.055), in: Capsule())
    }

    private func acquireButton(_ book: SourceBook) -> some View {
        Button {
            store.detail = nil
            if let local = store.acquired[book.id] {
                library.perform {
                    try await library.open(local, at: local.progress?.locator ?? Locator(chapterIndex: 0))
                }
            } else {
                run(.acquire(book.id))
            }
        } label: {
            HStack(spacing: 5) {
                NoctuaIcon(
                    name: store.acquired[book.id] == nil ? .circleArrowDown : .bookOpen,
                    size: 13.5, strokeWidth: 1.85,
                    color: scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                Text(store.acquired[book.id] == nil ? "下载入库" : "立即阅读")
            }
        }
        .buttonStyle(NoctuaPrimaryButtonStyle(compact: true))
    }

    private func search() {
        let text = store.query.trimmingCharacters(in: .whitespacesAndNewlines)
        if !text.isEmpty { run(.search(text, 1)) }
    }
    private func discover(_ key: String) {
        store.query = ""
        run(.discover(key, 1))
    }
    private func page(_ delta: Int) {
        switch store.lastRequest {
        case .search(let query, let number): run(.search(query, number + delta))
        case .discover(let key, let number): run(.discover(key, number + delta))
        default: break
        }
    }
    private func run(_ request: Plugins.Request) { Task { await store.run(request, in: library) } }
}

private struct SourceCover: View {
    let book: SourceBook
    let width: CGFloat
    var body: some View {
        let fallback = Book(id: book.id, title: book.title, authors: book.authors)
        if let raw = book.coverUrl, let url = URL(string: raw), url.scheme == "https", url.user == nil,
            url.password == nil
        {
            AsyncImage(url: url) { phase in
                if let image = phase.image {
                    image.resizable().scaledToFit().frame(width: width, height: width * 1.5)
                        .shadow(color: .black.opacity(0.14), radius: 6, y: 5)
                } else {
                    Cover(book: fallback, width: width)
                }
            }
        } else {
            Cover(book: fallback, width: width)
        }
    }
}
