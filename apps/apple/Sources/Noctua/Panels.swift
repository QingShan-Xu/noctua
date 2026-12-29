import KubaiIcons
import SwiftUI

#if os(macOS)
    struct AppearancePopover: View {
        @Bindable var reader: Reader

        var body: some View {
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 12) {
                    HStack {
                        Text("纸面与光线")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Spacer()
                        Button {
                            reader.paper = reader.paper.dark ? .white : .night
                        } label: {
                            HStack(spacing: 5) {
                                NoctuaIcon(
                                    name: reader.paper.dark ? .sun : .moon, size: 13, strokeWidth: 1.75,
                                    color: .primary)
                                Text(reader.paper.dark ? "浅色" : "深色")
                            }
                        }
                        .buttonStyle(.borderless)
                        .font(.caption.weight(.medium))
                    }

                    HStack(spacing: 0) {
                        ForEach(Paper.allCases, id: \.self) { paper in
                            Button {
                                reader.paper = paper
                            } label: {
                                VStack(spacing: 6) {
                                    Circle()
                                        .fill(paper.backdrop)
                                        .frame(width: 34, height: 34)
                                        .overlay(Circle().stroke(.primary.opacity(0.16), lineWidth: 0.7))
                                        .overlay {
                                            if reader.paper == paper {
                                                NoctuaIcon(name: .check, size: 13, strokeWidth: 2.2, color: paper.ink)
                                            }
                                        }
                                        .padding(2.5)
                                        .overlay(
                                            Circle().stroke(
                                                reader.paper == paper ? Color.jade : .clear, lineWidth: 2))
                                    Text(paper.rawValue)
                                        .font(.system(size: 11))
                                        .foregroundStyle(reader.paper == paper ? .primary : .secondary)
                                }
                                .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    VStack(spacing: 8) {
                        HStack(spacing: 8) {
                            NoctuaIcon(name: .sunDim, size: 13, strokeWidth: 1.7, color: .secondary)
                            Slider(
                                value: Binding(get: { 1 - reader.dim }, set: { reader.dim = 1 - $0 }),
                                in: 0...1)
                            NoctuaIcon(name: .sun, size: 13.5, strokeWidth: 1.7, color: .secondary)
                        }
                        HStack(spacing: 8) {
                            NoctuaIcon(name: .snowflake, size: 13, strokeWidth: 1.7, color: .secondary)
                            Slider(value: $reader.warmth, in: 0...1)
                            NoctuaIcon(name: .sunHorizon, size: 13.5, strokeWidth: 1.7, color: .secondary)
                        }
                    }
                }

                Divider()

                VStack(alignment: .leading, spacing: 11) {
                    Text("排版与布局")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(.secondary)

                    HStack {
                        Text("字号").font(.callout)
                        Spacer()
                        HStack(spacing: 12) {
                            Button {
                                reader.style.size -= 1
                            } label: {
                                NoctuaIcon(name: .minus, size: 13, strokeWidth: 1.9, color: .primary, label: "减小")
                            }
                            .disabled(reader.style.size <= 13)
                            Text("\(reader.style.size)")
                                .font(.callout.monospacedDigit())
                                .frame(width: 28)
                            Button {
                                reader.style.size += 1
                            } label: {
                                NoctuaIcon(name: .plus, size: 13, strokeWidth: 1.9, color: .primary, label: "增大")
                            }
                            .disabled(reader.style.size >= 36)
                        }
                        .buttonStyle(.plain)
                        .padding(.horizontal, 12)
                        .frame(height: 28)
                        .background(.primary.opacity(0.06), in: Capsule())
                    }

                    row("字体") {
                        Picker("字体", selection: $reader.style.face) {
                            ForEach(["宋体", "黑体", "竖排"], id: \.self) { Text($0) }
                        }
                        .labelsHidden()
                        .pickerStyle(.segmented)
                        .frame(width: 196)
                    }

                    row("布局") {
                        Picker("布局", selection: $reader.style.mode) {
                            ForEach(["单栏", "双栏", "滚动"], id: \.self) { Text($0) }
                        }
                        .labelsHidden()
                        .pickerStyle(.segmented)
                        .frame(width: 196)
                    }
                    .disabled(reader.style.vertical)

                    row("页边距") {
                        Picker("页边距", selection: $reader.style.margin) {
                            ForEach(["小", "中", "大"].indices, id: \.self) { i in
                                Text(["小", "中", "大"][i]).tag(i)
                            }
                        }
                        .labelsHidden()
                        .pickerStyle(.segmented)
                        .frame(width: 196)
                    }

                    row("行距") {
                        Picker("行距", selection: $reader.style.leading) {
                            ForEach(["紧", "适", "松"].indices, id: \.self) { i in
                                Text(["紧", "适", "松"][i]).tag(i)
                            }
                        }
                        .labelsHidden()
                        .pickerStyle(.segmented)
                        .frame(width: 196)
                    }

                    HStack {
                        Text("首行缩进").font(.callout)
                        Spacer()
                        Toggle("首行缩进", isOn: $reader.style.indent)
                            .toggleStyle(.switch)
                            .controlSize(.small)
                            .labelsHidden()
                    }
                }
            }
            .padding(18)
            .frame(width: 326)
        }

        private func row<Control: View>(_ label: String, @ViewBuilder control: () -> Control) -> some View {
            HStack {
                Text(label).font(.callout)
                Spacer()
                control()
            }
        }
    }

    struct ProgressPopover: View {
        @Bindable var reader: Reader
        @State private var percent = 0.0

        var body: some View {
            VStack(alignment: .leading, spacing: 14) {
                TimelineView(.periodic(from: .now, by: 1)) { clock in
                    let seconds =
                        Int(clock.date.timeIntervalSince(reader.started ?? clock.date))
                        + (reader.library.stats?.totalSeconds ?? 0)
                    HStack(spacing: 0) {
                        metric("阅读进度", value: "\(Int(percent))%")
                        Divider().frame(height: 26)
                        metric("阅读时长", value: "\(seconds / 60) 分")
                        Divider().frame(height: 26)
                        metric("本书笔记", value: "\(reader.notes.filter { $0.kind != "bookmark" }.count)")
                    }
                    .padding(.vertical, 8)
                    .background(.quaternary.opacity(0.45), in: RoundedRectangle(cornerRadius: 10))
                }

                VStack(alignment: .leading, spacing: 4) {
                    Text(reader.runningTitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Slider(value: $percent, in: 0...100) {
                        Text("阅读进度")
                    } onEditingChanged: { editing in
                        if !editing { reader.jump(percent) }
                    }
                    .labelsHidden()
                    .onAppear { percent = reader.position.percent }
                }

                HStack {
                    Button {
                        if let anchor = reader.anchor { reader.go(anchor) }
                    } label: {
                        HStack(spacing: 5) {
                            NoctuaIcon(name: .undo2, size: 13, strokeWidth: 1.75, color: .primary)
                            Text("回到上次读到")
                        }
                    }
                    .foregroundStyle(.primary)
                    .disabled(reader.anchor == nil)
                    Spacer()
                    Text("\(reader.page + 1) / \(reader.pages.leaves.count) 页")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                }
            }
            .padding(18)
            .frame(width: 320)
        }

        private func metric(_ label: String, value: String) -> some View {
            VStack(spacing: 3) {
                Text(value)
                    .font(.system(size: 15, weight: .semibold).monospacedDigit())
                Text(label)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity)
        }
    }
#endif

struct ReaderPanel: View {
    @Bindable var reader: Reader
    let item: Panel
    @State private var section = "目录"
    @State private var query = ""
    @State private var hits: [Hit] = []
    @State private var outline = ""
    @State private var percent = 0.0
    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            switch item {
            case .toc: contents
            case .ask: AskSheet(reader: reader)
            case .notes: NotesPanel(reader: reader)
            case .progress: progress
            case .paper: paper
            case .type: typography
            }
        }.padding(22).frame(width: item == .toc ? 390 : 356).buttonStyle(.automatic)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 20))
    }
    private var contents: some View {
        VStack(spacing: 12) {
            Picker("目录", selection: $section) {
                ForEach(["搜本书", "目录", "AI 大纲"], id: \.self) { Text($0) }
            }.labelsHidden().pickerStyle(.segmented)
            switch section {
            case "目录":
                ScrollViewReader { proxy in
                    List(reader.toc) { chapter in
                        HStack {
                            Button {
                                reader.go(Locator(chapterIndex: chapter.id))
                            } label: {
                                HStack {
                                    Text(chapter.title)
                                    Spacer()
                                    if chapter.id == reader.chapter {
                                        Text("当前读到").font(.caption).foregroundStyle(Color.jade)
                                    }
                                }.contentShape(Rectangle())
                            }.buttonStyle(.plain)
                            if chapter.id == reader.chapter {
                                Button {
                                    reader.toggleBookmark()
                                } label: {
                                    NoctuaIcon(
                                        name: .bookmark, size: 14, strokeWidth: 1.75,
                                        variant: reader.bookmark == nil ? .outline : .fill,
                                        color: reader.bookmark == nil ? .secondary : Color.jade,
                                        label: "书签")
                                }
                                .buttonStyle(.borderless)
                            }
                        }.padding(.vertical, 7).id(chapter.id)
                    }.listStyle(.plain).onAppear { proxy.scrollTo(reader.chapter, anchor: .center) }
                }
            case "搜本书":
                TextField("搜索正文和批注", text: $query).textFieldStyle(.roundedBorder)
                List(hits) { hit in
                    Button {
                        if let point = hit.locator { reader.go(point) }
                    } label: {
                        VStack(alignment: .leading) {
                            Text(hit.title).bold()
                            Text(hit.snippet ?? "").lineLimit(3)
                        }
                    }.buttonStyle(.plain)
                }.task(id: query) {
                    do {
                        try await Task.sleep(for: .milliseconds(180))
                        let all = try await reader.api.search(query, book: reader.book.id)
                        try Task.checkCancellation()
                        hits = all.filter { $0.locator != nil && $0.bookId == reader.book.id }
                    } catch { if !Task.isCancelled { reader.library.message = error.localizedDescription } }
                }
            default:
                ScrollView {
                    if outline.isEmpty {
                        ProgressView().padding()
                    } else {
                        Text(outline).lineSpacing(5).textSelection(.enabled)
                    }
                }.frame(maxWidth: .infinity)
                    .task {
                        do {
                            outline = try await reader.api.ai(
                                .characters, book: reader.book.id, through: reader.visibleEnd)
                        } catch { outline = error.localizedDescription }
                    }
            }
        }.frame(height: 330)
    }
    private var progress: some View {
        Group {
            TimelineView(.periodic(from: .now, by: 1)) { clock in
                let seconds =
                    Int(clock.date.timeIntervalSince(reader.started ?? clock.date))
                    + (reader.library.stats?.totalSeconds ?? 0)
                HStack {
                    metric("阅读进度", value: "\(Int(percent))%")
                    Spacer()
                    metric("阅读时长", value: "\(seconds/60) 分")
                    Spacer()
                    metric("笔记数", value: "\(reader.notes.count)")
                }
            }
            Slider(value: $percent, in: 0...100) {
                Text("阅读进度")
            } onEditingChanged: { editing in
                if !editing { reader.jump(percent) }
            }.labelsHidden().onAppear { percent = reader.position.percent }
            Button {
                if let anchor = reader.anchor { reader.go(anchor) }
            } label: {
                HStack(spacing: 5) {
                    NoctuaIcon(name: .undo2, size: 13.5, strokeWidth: 1.75, color: .primary)
                    Text("回到上次读到")
                }
            }.disabled(reader.anchor == nil)
        }
    }
    private func metric(_ label: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label).foregroundStyle(.secondary).font(.callout)
            Text(value).font(.title2.weight(.medium)).monospacedDigit()
        }
    }
    private var paper: some View {
        Group {
            HStack {
                Text("纸面与亮度").font(.headline)
                Spacer()
                Button {
                    reader.paper = reader.paper.dark ? .white : .night
                } label: {
                    HStack(spacing: 5) {
                        NoctuaIcon(name: reader.paper.dark ? .sun : .moon, size: 14, color: .primary)
                        Text(reader.paper.dark ? "切换浅色" : "切换深色")
                    }
                }.buttonStyle(.borderless)
            }
            HStack {
                NoctuaIcon(name: .sunDim, size: 14, color: .secondary)
                Slider(value: Binding(get: { 1 - reader.dim }, set: { reader.dim = 1 - $0 }), in: 0...1)
                NoctuaIcon(name: .sun, size: 14.5, color: .secondary)
            }
            HStack {
                NoctuaIcon(name: .snowflake, size: 14, color: .secondary)
                Slider(value: $reader.warmth, in: 0...1)
                NoctuaIcon(name: .sunHorizon, size: 14.5, color: .secondary)
            }
            Divider()
            HStack(spacing: 0) {
                ForEach(Paper.allCases, id: \.self) { paper in
                    Button {
                        reader.paper = paper
                    } label: {
                        VStack(spacing: 9) {
                            Circle().fill(paper.backdrop).frame(width: 39, height: 39)
                                .overlay(Circle().stroke(.primary.opacity(0.15), lineWidth: 0.7))
                                .overlay {
                                    if reader.paper == paper {
                                        NoctuaIcon(name: .check, size: 14, strokeWidth: 2.2, color: paper.ink)
                                    }
                                }
                                .padding(3).overlay(
                                    Circle().stroke(reader.paper == paper ? Color.jade : .clear, lineWidth: 2))
                            Text(paper.rawValue).font(.caption)
                        }.frame(maxWidth: .infinity)
                    }.buttonStyle(.plain)
                }
            }
        }
    }
    private var typography: some View {
        Group {
            HStack {
                Text("字号")
                Spacer()
                HStack(spacing: 15) {
                    Button {
                        reader.style.size -= 1
                    } label: {
                        NoctuaIcon(name: .minus, size: 14, strokeWidth: 1.9, color: .primary, label: "减小")
                    }.disabled(reader.style.size <= 13)
                    Text("\(reader.style.size)").monospacedDigit().frame(width: 32)
                    Button {
                        reader.style.size += 1
                    } label: {
                        NoctuaIcon(name: .plus, size: 14, strokeWidth: 1.9, color: .primary, label: "增大")
                    }.disabled(reader.style.size >= 36)
                }.buttonStyle(.plain).padding(.horizontal, 14).frame(height: 30)
                    .background(.primary.opacity(0.06), in: Capsule())
            }
            segments("页边距", ["小", "中", "大"], $reader.style.margin)
            segments("行距", ["紧", "适", "松"], $reader.style.leading)
            HStack {
                Text("字体")
                Spacer()
                Picker("字体", selection: $reader.style.face) {
                    ForEach(["宋体", "黑体", "竖排"], id: \.self) { Text($0) }
                }
                .labelsHidden().pickerStyle(.segmented).frame(width: 218)
            }
            HStack {
                Text("首行缩进")
                Spacer()
                Toggle("首行缩进", isOn: $reader.style.indent).toggleStyle(.switch).labelsHidden()
            }
            HStack {
                Text("布局")
                Spacer()
                Picker("布局", selection: $reader.style.mode) {
                    ForEach(["单栏", "双栏", "滚动"], id: \.self) { Text($0) }
                }
                .labelsHidden().pickerStyle(.segmented).frame(width: 218)
            }.disabled(reader.style.vertical)
        }
    }
    private func segments(_ label: String, _ values: [String], _ selection: Binding<Int>) -> some View {
        HStack {
            Text(label)
            Spacer()
            Picker(label, selection: selection) {
                ForEach(values.indices, id: \.self) { Text(values[$0]).tag($0) }
            }
            .labelsHidden().pickerStyle(.segmented).frame(width: 218)
        }
    }
}

struct NotesPanel: View {
    @Bindable var reader: Reader
    @State private var quoteNote: Annotation?

    private var highlights: [Annotation] {
        reader.notes.filter { $0.kind != "bookmark" }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("本书笔记")
                    .font(.system(size: 14.5, weight: .semibold))
                if !highlights.isEmpty {
                    Text("\(highlights.count)")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1)
                        .background(.primary.opacity(0.06), in: Capsule())
                }
                Spacer()
                Button {
                    reader.inspector = false
                    reader.panel = nil
                } label: {
                    NoctuaIcon(name: .x, size: 12.5, strokeWidth: 1.9, color: .secondary, label: "关闭")
                        .frame(width: 24, height: 24)
                        .background(.primary.opacity(0.06), in: Circle())
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)

            Divider().opacity(0.6)

            if highlights.isEmpty {
                ContentUnavailableView {
                    Label {
                        Text("暂无笔记")
                    } icon: {
                        NoctuaIcon(name: .highlighter, size: 26, strokeWidth: 1.5, color: .secondary)
                    }
                } description: {
                    Text("点按或拖选正文，添加划线与想法。")
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 16) {
                        ForEach(reader.toc) { chapter in
                            let entries = highlights.filter { $0.locator.chapterIndex == chapter.id }
                            if !entries.isEmpty {
                                VStack(alignment: .leading, spacing: 8) {
                                    Text(chapter.title)
                                        .font(.caption.weight(.semibold))
                                        .foregroundStyle(.secondary)
                                        .padding(.horizontal, 4)

                                    ForEach(entries) { note in
                                        NoteRowCard(
                                            note: note,
                                            onJump: { reader.go(note.locator) },
                                            onQuote: { quoteNote = note },
                                            onDelete: { reader.library.deleteAnnotation(note) }
                                        )
                                    }
                                }
                            }
                        }
                    }
                    .padding(14)
                }
            }
        }
        .sheet(item: $quoteNote) { note in
            QuoteSheet(quote: note.selectedText ?? "", book: reader.book)
        }
    }
}

private struct NoteRowCard: View {
    @Environment(\.colorScheme) private var scheme
    let note: Annotation
    let onJump: () -> Void
    let onQuote: () -> Void
    let onDelete: () -> Void
    @State private var hovered = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(note.selectedText ?? "")
                .font(.system(size: 13.5))
                .lineSpacing(4)
                .lineLimit(4)
                .foregroundStyle(.primary)
            if let body = note.noteMarkdown, !body.isEmpty {
                Text(body)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineSpacing(3)
            }
            if hovered {
                HStack(spacing: 12) {
                    Button(action: onJump) {
                        HStack(spacing: 4) {
                            NoctuaIcon(name: .cornerDownRight, size: 11.5, color: .secondary)
                            Text("跳转")
                        }
                    }
                    Button(action: onQuote) {
                        HStack(spacing: 4) {
                            NoctuaIcon(name: .export, size: 11.5, color: .secondary)
                            Text("书摘")
                        }
                    }
                    Spacer()
                    Button(role: .destructive, action: onDelete) {
                        HStack(spacing: 4) {
                            NoctuaIcon(name: .trash, size: 11.5, color: .secondary)
                            Text("删除")
                        }
                    }
                }
                .font(.caption2)
                .buttonStyle(.plain)
                .foregroundStyle(.secondary)
                .padding(.top, 2)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.leading, 12)
        .padding(.trailing, 10)
        .padding(.vertical, 9)
        .overlay(alignment: .leading) {
            Capsule()
                .fill((Highlight(rawValue: note.styleColor ?? "") ?? .amber).color)
                .frame(width: 3)
                .padding(.vertical, 6)
                .padding(.leading, 4)
        }
        .background(
            hovered ? NoctuaTheme.surfaceElevated(scheme) : NoctuaTheme.surface(scheme),
            in: RoundedRectangle(cornerRadius: 10)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
        )
        .contentShape(RoundedRectangle(cornerRadius: 10))
        .onHover { hovered = $0 }
        .onTapGesture(perform: onJump)
    }
}

struct AskSheet: View {
    @Bindable var reader: Reader
    var embedded = false
    @Environment(\.colorScheme) private var scheme
    @State private var action = AIAction.ask
    @State private var answer = ""
    @State private var waiting = false
    @Environment(\.dismiss) private var dismiss

    private let suggestions = [
        "概括本章的核心主旨与情绪转折",
        "梳理当前已读部分的典故与意象",
        "这段文字在全篇中起到什么作用？",
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                HStack(spacing: 6) {
                    NoctuaIcon(name: .sparkles, size: 15, strokeWidth: 1.75, color: Color.jadeInk)
                    Text("AI 问书")
                }
                .font(.system(size: 14.5, weight: .semibold))
                Spacer()
                Button {
                    if reader.panel == .ask { reader.panel = nil } else { dismiss() }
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

            HStack(spacing: 6) {
                NoctuaIcon(name: .shieldCheck, size: 13, strokeWidth: 1.75, color: Color.jadeInk)
                Text("防剧透边界 · 仅引用当前页及之前（\(reader.chapterName)）")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.jade.opacity(0.09), in: RoundedRectangle(cornerRadius: 8))
            .padding(.horizontal, 16)

            Picker("操作", selection: $action) {
                ForEach(AIAction.allCases, id: \.self) { item in
                    if item != .gloss || reader.selection != nil { Text(item.label).tag(item) }
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .padding(.horizontal, 16)
            .padding(.vertical, 12)

            Divider().opacity(0.6)

            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    if !reader.selected.isEmpty {
                        Text(reader.selected)
                            .font(.callout.italic())
                            .lineLimit(3)
                            .padding(.leading, 10)
                            .padding(.vertical, 6)
                            .overlay(alignment: .leading) {
                                Capsule().fill(Color.jade).frame(width: 2.5)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 8))
                    }

                    if waiting {
                        HStack(spacing: 10) {
                            ProgressView().controlSize(.small)
                            Text("正在基于已读进度思考…")
                                .font(.callout)
                                .foregroundStyle(.secondary)
                        }
                        .padding(.vertical, 12)
                    } else if !answer.isEmpty {
                        VStack(alignment: .leading, spacing: 10) {
                            Text(answer)
                                .font(.callout)
                                .lineSpacing(5)
                                .textSelection(.enabled)
                                .frame(maxWidth: .infinity, alignment: .leading)
                            HStack {
                                Spacer()
                                Button {
                                    copyText(answer)
                                } label: {
                                    HStack(spacing: 4) {
                                        NoctuaIcon(name: .copy, size: 12, color: .secondary)
                                        Text("复制回答")
                                    }
                                }
                                .buttonStyle(.borderless)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            }
                        }
                        .padding(12)
                        .background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 10))
                    } else if action == .ask {
                        VStack(alignment: .leading, spacing: 8) {
                            Text("快捷提问")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            ForEach(suggestions, id: \.self) { prompt in
                                Button {
                                    reader.question = prompt
                                    submit()
                                } label: {
                                    HStack {
                                        Text(prompt)
                                            .font(.callout)
                                            .foregroundStyle(.primary)
                                            .multilineTextAlignment(.leading)
                                        Spacer()
                                        NoctuaIcon(name: .arrowUpRight, size: 12.5, color: .secondary)
                                    }
                                    .padding(.horizontal, 11)
                                    .padding(.vertical, 8)
                                    .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 9))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 9)
                                            .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                                    )
                                    .contentShape(RoundedRectangle(cornerRadius: 9))
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.top, 4)
                    } else {
                        Text(
                            action == .recap
                                ? "基于截至当前页的已读章节，生成 30 秒防剧透前情回顾。"
                                : "梳理当前已读进度中出现的人物、关键线索与章节大纲。"
                        )
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineSpacing(4)
                        .padding(.top, 4)
                    }
                }
                .padding(16)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

            Divider().opacity(0.6)

            Group {
                if action == .ask {
                    HStack(spacing: 8) {
                        TextField("针对已读内容提问…", text: $reader.question)
                            .textFieldStyle(.plain)
                            .font(.callout)
                            .onSubmit(submit)
                        Button(action: submit) {
                            NoctuaIcon(
                                name: .circleArrowUp, size: 21, strokeWidth: 1.75,
                                color: waiting || reader.question.trimmingCharacters(in: .whitespaces).isEmpty
                                    ? Color.secondary.opacity(0.4) : Color.jade,
                                label: "发送")
                        }
                        .buttonStyle(.plain)
                        .disabled(waiting || reader.question.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 10))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10)
                            .strokeBorder(NoctuaTheme.hairlineStrong(scheme), lineWidth: 0.75)
                    )
                } else {
                    Button {
                        submit()
                    } label: {
                        HStack(spacing: 6) {
                            NoctuaIcon(
                                name: .sparkles, size: 14, strokeWidth: 1.85,
                                color: scheme == .dark ? Color(hex: 0x0A0A0B) : .white)
                            Text(action == .recap ? "生成 30 秒回顾" : "提取人物与大纲")
                        }
                        .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(NoctuaPrimaryButtonStyle())
                    .disabled(waiting)
                }
            }
            .padding(14)
        }
        .frame(idealWidth: embedded ? nil : 460, idealHeight: embedded ? nil : 430)
    }

    func submit() {
        guard !waiting, action != .ask || !reader.question.trimmingCharacters(in: .whitespaces).isEmpty else {
            return
        }
        waiting = true
        Task {
            do {
                let question = reader.question + (reader.selected.isEmpty ? "" : "\n" + reader.selected)
                answer = try await reader.api.ai(
                    action, book: reader.book.id, through: reader.visibleEnd, question: question,
                    selection: reader.selected)
            } catch { answer = error.localizedDescription }
            waiting = false
        }
    }
}
