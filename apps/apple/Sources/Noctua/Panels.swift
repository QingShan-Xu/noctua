import SwiftUI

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
                                Button("书签", systemImage: reader.bookmark == nil ? "bookmark" : "bookmark.fill") {
                                    reader.toggleBookmark()
                                }
                                .buttonStyle(.borderless).labelStyle(.iconOnly)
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
            Button("回到上次读到", systemImage: "arrow.uturn.backward") {
                if let anchor = reader.anchor { reader.go(anchor) }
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
                Button(
                    reader.paper.dark ? "切换浅色" : "切换深色", systemImage: reader.paper.dark ? "sun.max" : "moon"
                ) {
                    reader.paper = reader.paper.dark ? .white : .night
                }.buttonStyle(.borderless)
            }
            HStack {
                Image(systemName: "sun.min")
                Slider(value: Binding(get: { 1 - reader.dim }, set: { reader.dim = 1 - $0 }), in: 0...1)
                Image(systemName: "sun.max")
            }
            HStack {
                Image(systemName: "snowflake")
                Slider(value: $reader.warmth, in: 0...1)
                Image(systemName: "sun.horizon")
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
                                        Image(systemName: "checkmark").bold().foregroundStyle(paper.ink)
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
                    Button("减小", systemImage: "minus") { reader.style.size -= 1 }.disabled(
                        reader.style.size <= 13)
                    Text("\(reader.style.size)").monospacedDigit().frame(width: 32)
                    Button("增大", systemImage: "plus") { reader.style.size += 1 }.disabled(
                        reader.style.size >= 36)
                }.labelStyle(.iconOnly).buttonStyle(.plain).padding(.horizontal, 14).frame(height: 30)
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
    var body: some View {
        VStack(alignment: .leading) {
            HStack {
                Text("本书笔记").font(.title2.bold())
                Spacer()
                Button("关闭", systemImage: "xmark.circle.fill") {
                    reader.inspector = false
                    reader.panel = nil
                }.buttonStyle(.plain)
                    .labelStyle(.iconOnly)
            }.padding()
            if reader.notes.isEmpty {
                ContentUnavailableView(
                    "暂无笔记", systemImage: "square.and.pencil", description: Text("点按正文，记录想法。"))
            } else {
                List {
                    ForEach(reader.toc) { chapter in
                        let entries = reader.notes.filter { $0.locator.chapterIndex == chapter.id }
                        if !entries.isEmpty {
                            Section(chapter.title) {
                                ForEach(entries) { note in
                                    Button {
                                        reader.go(note.locator)
                                    } label: {
                                        HStack(alignment: .top) {
                                            Circle().fill((Highlight(rawValue: note.styleColor ?? "") ?? .amber).color)
                                                .frame(width: 8, height: 8).padding(.top, 6)
                                            VStack(alignment: .leading, spacing: 6) {
                                                Text(note.selectedText ?? "").lineLimit(4)
                                                if let body = note.noteMarkdown {
                                                    Text(body).foregroundStyle(.secondary)
                                                }
                                            }
                                        }.lineSpacing(3).padding(.vertical, 8)
                                    }.buttonStyle(.plain)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

struct AskSheet: View {
    @Bindable var reader: Reader
    @State private var action = AIAction.ask
    @State private var answer = ""
    @State private var waiting = false
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack {
                Label("AI 问书", systemImage: "sparkles").font(.title2.bold())
                Spacer()
                Button("完成") { if reader.panel == .ask { reader.panel = nil } else { dismiss() } }
            }
            Text("只引用当前页及之前的内容 · " + reader.chapterName).foregroundStyle(.secondary)
            Picker("操作", selection: $action) {
                ForEach(AIAction.allCases, id: \.self) { item in
                    if item != .gloss || reader.selection != nil { Text(item.label).tag(item) }
                }
            }.pickerStyle(.segmented).labelsHidden()
            if !reader.selected.isEmpty { Text(reader.selected).lineLimit(3).font(.body.italic()) }
            if action == .ask {
                TextField("想了解什么？", text: $reader.question).textFieldStyle(.roundedBorder).onSubmit(submit)
            }
            ScrollView {
                if waiting {
                    ProgressView().padding()
                } else {
                    Text(answer).textSelection(.enabled).lineSpacing(5).frame(
                        maxWidth: .infinity, alignment: .leading)
                }
            }.frame(minHeight: 100)
            Button("发送", systemImage: "arrow.up.circle.fill", action: submit).buttonStyle(
                .borderedProminent
            ).disabled(
                waiting)
        }.padding(26).frame(idealWidth: 490, idealHeight: 415)
    }
    func submit() {
        guard !waiting, action != .ask || !reader.question.isEmpty else { return }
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
