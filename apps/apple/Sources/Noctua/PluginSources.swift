import SwiftUI

struct PluginSources: View {
    @Environment(Library.self) private var library
    @Environment(\.colorScheme) private var scheme
    @Bindable var store: Plugins
    private var card: Color { scheme == .dark ? Color(hex: 0x1E1F22) : .white }
    private var canvas: Color { scheme == .dark ? Color(hex: 0x161618) : Color(hex: 0xF4F5F7) }

    var body: some View {
        GeometryReader { geo in
            let narrow = geo.size.width < 680
            let width = min(1060, geo.size.width - (narrow ? 36 : 120))
            VStack(spacing: 0) {
                #if os(macOS)
                    HStack {
                        Button("返回", systemImage: "chevron.left") { library.space = .now }
                            .buttonStyle(.plain).foregroundStyle(.secondary)
                        Spacer()
                        DesktopLinks()
                    }.frame(height: 48)
                #endif
                if let plugin = store.selected {
                    HStack(spacing: 12) {
                        PluginIcon(icon: plugin.manifest.icon)
                        Menu {
                            ForEach(store.sources) { plugin in
                                Button(plugin.manifest.name) { store.select(plugin.id) }
                            }
                        } label: {
                            HStack {
                                Text(plugin.manifest.name).font(.system(size: narrow ? 18 : 24, weight: .semibold))
                                    .lineLimit(1)
                                Image(systemName: "chevron.down").font(.caption).foregroundStyle(.secondary)
                            }
                        }.menuStyle(.button).buttonStyle(.plain).fixedSize(horizontal: false, vertical: true)
                        Spacer()
                        if plugin.hasUi {
                            Button(narrow ? "打开界面" : "打开插件界面", systemImage: "rectangle.on.rectangle") {
                                store.openUI(plugin)
                            }.buttonStyle(.bordered).buttonBorderShape(.capsule).disabled(store.busy)
                        }
                    }.padding(.vertical, narrow ? 16 : 27)
                    HStack(spacing: 12) {
                        Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                        TextField("搜索此书源", text: $store.query).textFieldStyle(.plain).onSubmit(search)
                        if !store.query.isEmpty {
                            Button("清除", systemImage: "xmark.circle.fill") { store.query = "" }
                                .buttonStyle(.plain).labelStyle(.iconOnly).foregroundStyle(.secondary)
                        }
                        Button("搜索", action: search).buttonStyle(.borderedProminent).buttonBorderShape(.capsule)
                            .controlSize(.large).disabled(
                                store.busy || store.query.trimmingCharacters(in: .whitespaces).isEmpty)
                    }.font(.system(size: 17)).padding(.leading, 20).padding(.trailing, 9).frame(height: 54)
                        .background(card, in: Capsule()).disabled(!plugin.supports("search"))
                    if plugin.supports("discover") {
                        ScrollView(.horizontal) {
                            HStack(spacing: 22) {
                                Button("发现") { discover("") }
                                ForEach(store.categories, id: \.self) { entry in
                                    Button(entry.name) { discover(entry.url) }
                                }
                            }.font(.system(size: 14, weight: .medium)).buttonStyle(.plain)
                                .foregroundStyle(.secondary).disabled(store.busy).padding(.horizontal, 9)
                        }.scrollIndicators(.hidden).padding(.top, 20)
                    }
                    HStack {
                        if store.busy { ProgressView().controlSize(.small) }
                        if !store.status.isEmpty {
                            Text(store.status).foregroundStyle(.secondary)
                        } else if !store.results.isEmpty {
                            Text("找到 \(store.results.count) 本书").font(.headline)
                        }
                        Spacer()
                        if !store.results.isEmpty {
                            Button("上一页", systemImage: "chevron.left") { page(-1) }.disabled(store.page == 1)
                            Text("\(store.page)").monospacedDigit()
                            Button("下一页", systemImage: "chevron.right") { page(1) }
                        }
                    }.buttonStyle(.plain).labelStyle(.iconOnly).padding(.top, 26).disabled(store.busy)
                    ScrollView {
                        LazyVGrid(
                            columns: Array(
                                repeating: GridItem(.flexible(), spacing: 20),
                                count: width < 480 ? 1 : width < 830 ? 2 : 3), spacing: 20
                        ) {
                            ForEach(store.results) { book in
                                VStack(spacing: 8) {
                                    SourceCover(book: book, width: narrow ? 78 : 108).padding(.bottom, 14)
                                    Text(book.title).font(.system(size: 17, weight: .semibold)).lineLimit(2)
                                        .multilineTextAlignment(.center)
                                    Text(book.author).foregroundStyle(.secondary).lineLimit(1)
                                    Text(book.metadata).foregroundStyle(.secondary).font(.callout).lineLimit(2)
                                        .minimumScaleFactor(0.8)
                                    HStack(spacing: 22) {
                                        Button("详情") {
                                            if plugin.supports("getDetail") {
                                                run(.detail(book.id))
                                            } else {
                                                store.detail = book
                                            }
                                        }.buttonStyle(.plain)
                                        acquireButton(book)
                                            #if os(macOS)
                                                .background {
                                                    if library.capture != nil && book.id == store.results.first?.id {
                                                        ReviewTarget()
                                                    }
                                                }
                                            #endif
                                    }.padding(.top, 12).disabled(store.busy)
                                }.padding(24).frame(maxWidth: .infinity)
                                    .background(card, in: RoundedRectangle(cornerRadius: 16))
                                    .shadow(color: .black.opacity(0.026), radius: 8, y: 4)
                            }
                        }.padding(.vertical, 18).padding(.horizontal, 3)
                    }.id(store.page)
                        .overlay {
                            if store.results.isEmpty && store.status.isEmpty && !store.busy {
                                ContentUnavailableView(
                                    "探索书源", systemImage: "books.vertical", description: Text("选择分类或输入书名开始查找。"))
                            }
                        }
                }
            }.frame(width: width).frame(maxWidth: .infinity)
        }
        .background(canvas.ignoresSafeArea())
        .task(id: store.selected?.id) { await store.loadCategories() }
        .overlay {
            if let book = store.detail {
                ZStack {
                    Color.black.opacity(0.2).ignoresSafeArea().onTapGesture { store.detail = nil }
                    VStack(alignment: .leading, spacing: 18) {
                        HStack {
                            Text("图书详情").font(.headline)
                            Spacer()
                            Button("关闭", systemImage: "xmark.circle.fill") { store.detail = nil }
                                .labelStyle(.iconOnly).buttonStyle(.plain).keyboardShortcut(.cancelAction)
                        }
                        HStack(spacing: 20) {
                            SourceCover(book: book, width: 84)
                            VStack(alignment: .leading, spacing: 10) {
                                Text(book.title).font(.title2.bold()).lineLimit(3)
                                Text(book.author).foregroundStyle(.secondary)
                                Text(book.metadata).font(.callout).foregroundStyle(.secondary)
                            }
                        }
                        ScrollView {
                            Text(book.description ?? "暂无简介").lineSpacing(6).frame(
                                maxWidth: .infinity, alignment: .leading)
                        }
                        .frame(maxHeight: 180)
                        HStack {
                            Spacer()
                            acquireButton(book)
                        }
                    }.padding(26).frame(maxWidth: 480).background(card, in: RoundedRectangle(cornerRadius: 22))
                        .shadow(color: .black.opacity(0.12), radius: 24, y: 8).padding()
                }
            }
        }
        .sheet(item: $store.ui, onDismiss: { store.uiDismissed(in: library) }) { item in
            if let api = store.api {
                PluginSheet(plugin: item, api: api, notice: store.notice, onAuth: { store.authenticationChanged() })
            }
        }
    }
    private func acquireButton(_ book: SourceBook) -> some View {
        Button(
            store.acquired[book.id] == nil ? "下载入库" : "立即阅读",
            systemImage: store.acquired[book.id] == nil ? "arrow.down.circle" : "book.fill"
        ) {
            store.detail = nil
            if let local = store.acquired[book.id] {
                library.perform {
                    try await library.open(local, at: local.progress?.locator ?? Locator(chapterIndex: 0))
                }
            } else {
                run(.acquire(book.id))
            }
        }.buttonStyle(.borderedProminent).buttonBorderShape(.capsule).controlSize(.large)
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
