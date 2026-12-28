#if os(macOS)
    import SwiftUI

    struct ContentsCard: View {
        @Bindable var reader: Reader
        @State private var query = ""
        @State private var tab = "目录"
        @State private var hits: [Hit] = []
        @State private var outline = ""
        @State private var searching = false
        @Environment(\.colorScheme) private var scheme
        private var accent: Color { scheme == .dark ? .mint : .jade }
        var body: some View {
            VStack(spacing: 0) {
                HStack(spacing: 9) {
                    Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                    TextField("搜索本书", text: $query).textFieldStyle(.plain)
                    if !query.isEmpty {
                        Button("清除搜索", systemImage: "xmark.circle.fill") { query = "" }
                            .labelStyle(.iconOnly).buttonStyle(.plain)
                    }
                }.padding(.horizontal, 14).frame(height: 37).background(
                    .primary.opacity(0.05), in: Capsule())
                Button {
                    reader.showTitle()
                } label: {
                    HStack(spacing: 19) {
                        Cover(book: reader.book, width: 52)
                        VStack(alignment: .leading, spacing: 8) {
                            Text(reader.book.title).font(.system(size: 17, weight: .semibold)).lineLimit(2)
                            Text(reader.book.author).font(.callout).foregroundStyle(.secondary).lineLimit(1)
                        }
                        Spacer()
                    }.contentShape(Rectangle())
                }.buttonStyle(.plain).padding(.vertical, 24)
                if query.isEmpty {
                    Picker("查看", selection: $tab) {
                        Text("目录").tag("目录")
                        Text("AI 大纲").tag("AI 大纲")
                    }.labelsHidden().pickerStyle(.segmented).controlSize(.large).padding(.bottom, 12)
                    if tab == "目录" { chapters } else { overview }
                } else {
                    searchResults
                }
            }.padding([.horizontal, .top], 24)
                .font(.system(size: 14))
                .task(id: query) {
                    hits = []
                    guard !query.isEmpty else {
                        searching = false
                        return
                    }
                    searching = true
                    do {
                        try await Task.sleep(for: .milliseconds(180))
                        let results = try await reader.api.search(query, book: reader.book.id)
                        try Task.checkCancellation()
                        hits = results.filter { $0.locator != nil && $0.bookId == reader.book.id }
                        searching = false
                    } catch {
                        if !Task.isCancelled {
                            searching = false
                            reader.library.message = error.localizedDescription
                        }
                    }
                }
        }
        private var chapters: some View {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(spacing: 0) {
                        Button {
                            reader.showTitle()
                        } label: {
                            Text("扉页").frame(maxWidth: .infinity, minHeight: 50, alignment: .leading)
                                .contentShape(Rectangle()).foregroundStyle(reader.title ? accent : .primary)
                        }
                        ForEach(reader.toc) { item in
                            let active = !reader.title && item.id == reader.chapter
                            VStack(spacing: 0) {
                                Divider().opacity(0.5)
                                HStack(spacing: 12) {
                                    Button {
                                        reader.go(Locator(chapterIndex: item.id))
                                    } label: {
                                        VStack(alignment: .leading, spacing: 6) {
                                            Text(item.title).fontWeight(active ? .semibold : .regular).lineLimit(2)
                                            if active { Text("当前读到").font(.caption) }
                                        }.frame(maxWidth: .infinity, minHeight: active ? 64 : 51, alignment: .leading)
                                            .foregroundStyle(active ? accent : .primary).contentShape(Rectangle())
                                    }
                                    if active {
                                        Button(
                                            reader.bookmark == nil ? "书签" : "已加书签",
                                            systemImage: reader.bookmark == nil ? "plus" : "bookmark.fill"
                                        ) {
                                            reader.toggleBookmark()
                                        }.font(.callout).foregroundStyle(.secondary)
                                    } else if reader.notes.contains(where: {
                                        $0.kind == "bookmark" && $0.locator.chapterIndex == item.id
                                    }) {
                                        Image(systemName: "bookmark.fill").foregroundStyle(accent)
                                    }
                                }
                            }.id(item.id)
                        }
                    }.buttonStyle(.plain)
                }.onAppear {
                    if !reader.title && reader.chapter > 3 { proxy.scrollTo(reader.chapter, anchor: .center) }
                }
            }
        }
        private var overview: some View {
            ScrollView {
                if outline.isEmpty {
                    ProgressView().padding()
                } else {
                    Text(outline).lineSpacing(5).textSelection(.enabled)
                }
            }.frame(maxWidth: .infinity).task {
                do {
                    let through = reader.title ? reader.book.progress?.locator : reader.visibleEnd
                    guard let through else {
                        outline = "开始阅读后，可查看已读章节的大纲。"
                        return
                    }
                    outline = try await reader.api.ai(.characters, book: reader.book.id, through: through)
                    if outline.isEmpty { outline = "暂无大纲" }
                } catch { outline = error.localizedDescription }
            }
        }
        private var searchResults: some View {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 14) {
                    if searching {
                        ProgressView()
                    } else if hits.isEmpty {
                        Text("没有匹配的正文或批注").foregroundStyle(.secondary)
                    }
                    ForEach(hits) { hit in
                        Button {
                            if let point = hit.locator { reader.go(point) }
                        } label: {
                            VStack(alignment: .leading, spacing: 6) {
                                Text(hit.title).bold()
                                Text(hit.snippet ?? "").lineLimit(3).foregroundStyle(.secondary)
                            }
                        }.buttonStyle(.plain)
                        Divider()
                    }
                }.frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
#endif
