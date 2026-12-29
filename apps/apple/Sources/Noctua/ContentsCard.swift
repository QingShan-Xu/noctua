#if os(macOS)
    import KubaiIcons
    import SwiftUI

    struct ContentsCard: View {
        @Bindable var reader: Reader
        @State private var query = ""
        @State private var tab = "目录"
        @State private var hits: [Hit] = []
        @State private var outline = ""
        @State private var searching = false
        @Environment(\.colorScheme) private var scheme
        private var accent: Color { Color.jadeInk }

        var body: some View {
            VStack(spacing: 0) {
                HStack {
                    Text("目录与检索")
                        .font(.system(size: 14.5, weight: .semibold))
                    Spacer()
                    Button {
                        reader.panel = nil
                    } label: {
                        NoctuaIcon(name: .x, size: 12.5, strokeWidth: 1.9, color: .secondary, label: "关闭")
                            .frame(width: 24, height: 24)
                            .background(.primary.opacity(0.06), in: Circle())
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 16)
                .padding(.top, 14)
                .padding(.bottom, 10)

                HStack(spacing: 7) {
                    NoctuaIcon(name: .search, size: 13, strokeWidth: 1.75, color: .secondary)
                    TextField("搜索本书正文与批注", text: $query)
                        .textFieldStyle(.plain)
                        .font(.system(size: 13))
                    if !query.isEmpty {
                        Button {
                            query = ""
                        } label: {
                            NoctuaIcon(name: .circleX, size: 13.5, strokeWidth: 1.75, color: .secondary, label: "清除搜索")
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 10)
                .frame(height: 31)
                .background(NoctuaTheme.surfaceElevated(scheme), in: RoundedRectangle(cornerRadius: 8))
                .overlay(
                    RoundedRectangle(cornerRadius: 8)
                        .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                )
                .padding(.horizontal, 16)

                Button {
                    reader.showTitle()
                } label: {
                    HStack(spacing: 12) {
                        Cover(book: reader.book, width: 38)
                        VStack(alignment: .leading, spacing: 3) {
                            Text(reader.book.title)
                                .font(.system(size: 14, weight: .semibold))
                                .lineLimit(1)
                            Text("\(reader.book.author) · \(reader.toc.count) 章")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                        Spacer()
                        NoctuaIcon(name: .chevronRight, size: 12.5, strokeWidth: 1.8, color: .secondary)
                    }
                    .padding(10)
                    .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 10))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10)
                            .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 10))
                }
                .buttonStyle(.plain)
                .padding(.horizontal, 16)
                .padding(.top, 12)

                if query.isEmpty {
                    Picker("查看", selection: $tab) {
                        Text("目录").tag("目录")
                        Text("AI 大纲").tag("AI 大纲")
                    }
                    .labelsHidden()
                    .pickerStyle(.segmented)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)

                    Divider().opacity(0.6)

                    if tab == "目录" { chapters } else { overview }
                } else {
                    Divider().opacity(0.6).padding(.top, 12)
                    searchResults
                }
            }
            .font(.system(size: 13.5))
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
                    LazyVStack(spacing: 2) {
                        Button {
                            reader.showTitle()
                        } label: {
                            HStack {
                                Text("扉页")
                                    .fontWeight(reader.title ? .semibold : .regular)
                                Spacer()
                            }
                            .padding(.horizontal, 12)
                            .frame(height: 36)
                            .foregroundStyle(reader.title ? accent : .primary)
                            .background(
                                reader.title ? Color.jade.opacity(0.11) : .clear,
                                in: RoundedRectangle(cornerRadius: 8))
                            .contentShape(RoundedRectangle(cornerRadius: 8))
                        }

                        ForEach(reader.toc) { item in
                            let active = !reader.title && item.id == reader.chapter
                            let hasBookmark = reader.notes.contains(where: {
                                $0.kind == "bookmark" && $0.locator.chapterIndex == item.id
                            })
                            HStack(spacing: 8) {
                                Button {
                                    reader.go(Locator(chapterIndex: item.id))
                                } label: {
                                    HStack(spacing: 8) {
                                        Capsule()
                                            .fill(active ? accent : .clear)
                                            .frame(width: 2.5, height: 16)
                                        VStack(alignment: .leading, spacing: 2) {
                                            Text(item.title)
                                                .fontWeight(active ? .semibold : .regular)
                                                .lineLimit(2)
                                            if active {
                                                Text("当前读到")
                                                    .font(.caption2)
                                                    .foregroundStyle(accent)
                                            }
                                        }
                                        Spacer(minLength: 4)
                                        if let words = item.wordCount, words > 0, !active {
                                            Text("\(words) 字")
                                                .font(.caption2.monospacedDigit())
                                                .foregroundStyle(.tertiary)
                                        }
                                    }
                                    .frame(maxWidth: .infinity, minHeight: active ? 46 : 36, alignment: .leading)
                                    .foregroundStyle(active ? accent : .primary)
                                    .contentShape(Rectangle())
                                }

                                if active {
                                    Button {
                                        reader.toggleBookmark()
                                    } label: {
                                        NoctuaIcon(
                                            name: .bookmark, size: 13, strokeWidth: 1.75,
                                            variant: reader.bookmark == nil ? .outline : .fill,
                                            color: reader.bookmark == nil ? .secondary : accent)
                                    }
                                    .help(reader.bookmark == nil ? "添加书签" : "移除书签")
                                } else if hasBookmark {
                                    NoctuaIcon(name: .bookmark, size: 12, variant: .fill, color: accent)
                                }
                            }
                            .padding(.horizontal, 10)
                            .background(
                                active ? Color.jade.opacity(0.1) : .clear,
                                in: RoundedRectangle(cornerRadius: 8))
                            .id(item.id)
                        }
                    }
                    .buttonStyle(.plain)
                    .padding(10)
                }
                .onAppear {
                    if !reader.title && reader.chapter > 3 { proxy.scrollTo(reader.chapter, anchor: .center) }
                }
            }
        }

        private var overview: some View {
            ScrollView {
                VStack(alignment: .leading, spacing: 10) {
                    if outline.isEmpty {
                        HStack(spacing: 8) {
                            ProgressView().controlSize(.small)
                            Text("正在梳理已读内容…").font(.callout).foregroundStyle(.secondary)
                        }
                        .padding(.top, 12)
                    } else {
                        Text(outline)
                            .font(.callout)
                            .lineSpacing(5)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
                .padding(16)
            }
            .frame(maxWidth: .infinity)
            .task {
                do {
                    let through = reader.title ? reader.book.progress?.locator : reader.visibleEnd
                    guard let through else {
                        outline = "开始阅读后，可查看已读章节的防剧透大纲。"
                        return
                    }
                    outline = try await reader.api.ai(.characters, book: reader.book.id, through: through)
                    if outline.isEmpty { outline = "暂无大纲" }
                } catch { outline = error.localizedDescription }
            }
        }

        private var searchResults: some View {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 10) {
                    if searching {
                        ProgressView().controlSize(.small).padding(.top, 8)
                    } else if hits.isEmpty {
                        Text("没有匹配的正文或批注")
                            .font(.callout)
                            .foregroundStyle(.secondary)
                            .padding(.top, 8)
                    }
                    ForEach(hits) { hit in
                        Button {
                            if let point = hit.locator { reader.go(point) }
                        } label: {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(hit.title).font(.callout.weight(.semibold))
                                Text(hit.snippet ?? "")
                                    .font(.caption)
                                    .lineLimit(3)
                                    .foregroundStyle(.secondary)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(10)
                            .background(.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 8))
                            .contentShape(RoundedRectangle(cornerRadius: 8))
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(14)
            }
        }
    }
#endif
