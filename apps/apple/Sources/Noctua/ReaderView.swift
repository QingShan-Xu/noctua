import KubaiIcons
import SwiftUI

struct ReaderView: View {
    @Bindable var reader: Reader
    @FocusState private var focused: Bool
    @Environment(Library.self) private var library
    var body: some View {
        Group {
            #if os(macOS)
                ReadingDesk(reader: reader)
            #else
                mobile
            #endif
        }
        .overlay {
            Color.orange.opacity(reader.warmth * 0.17).overlay(.black.opacity(reader.dim * 0.52))
                .ignoresSafeArea()
                .allowsHitTesting(false)
        }
        .environment(\.colorScheme, reader.paper.dark ? .dark : .light)
        .focusable().focused($focused).focusEffectDisabled()
        .onAppear { focused = true }
        .onChange(of: reader.sheet) {
            if reader.sheet == nil {
                focused = true
                reader.clearSelection()
            }
        }
        .onChange(of: library.palette) { if !library.palette { focused = true } }
        .onChange(of: reader.panel) { if reader.panel == nil { focused = true } }
        .onKeyPress(.rightArrow) {
            if reader.panel != nil { return .ignored }
            reader.turn(1)
            return .handled
        }
        .onKeyPress(.leftArrow) {
            if reader.panel != nil { return .ignored }
            reader.turn(-1)
            return .handled
        }
        .onKeyPress(.space) {
            if reader.panel != nil { return .ignored }
            reader.turn(1)
            return .handled
        }
        .onKeyPress(.escape) {
            reader.escape()
            return .handled
        }
        #if os(iOS)
            .inspector(isPresented: $reader.inspector) {
                NotesPanel(reader: reader).inspectorColumnWidth(min: 250, ideal: 304, max: 410)
            }
        #endif
        .sheet(item: $reader.sheet) { sheet in
            switch sheet {
            case .quote: QuoteSheet(quote: reader.selected, book: reader.book)
            case .note: NoteSheet(reader: reader)
            case .ask: AskSheet(reader: reader)
            case .dictionary: DictionarySheet(text: reader.selected)
            }
        }
    }
    #if os(iOS)
        private var mobile: some View {
            ZStack {
                reader.paper.backdrop.ignoresSafeArea()
                if reader.title {
                    TitlePage(reader: reader)
                } else {
                    GeometryReader { geo in
                        ZStack {
                            if reader.style.scrolling {
                                ScrollingProse(reader: reader)
                            } else {
                                Prose(reader: reader, leaf: reader.leaf)
                                    .id(reader.page).transition(.opacity)
                                    .animation(.easeOut(duration: 0.14), value: reader.page)
                            }
                            if !reader.hud {
                                VStack {
                                    Text(reader.chapterName).lineLimit(1).frame(
                                        maxWidth: .infinity, alignment: .leading)
                                    Spacer()
                                    Text("\(reader.page+1)  /  \(reader.pages.leaves.count)").monospacedDigit().frame(
                                        maxWidth: .infinity, alignment: .trailing)
                                }
                                .font(.system(size: 13, weight: .medium))
                                .foregroundStyle(reader.paper.ink.opacity(0.52)).padding(.horizontal, 36).padding(
                                    .vertical, 22
                                )
                                .allowsHitTesting(false)
                            }
                            if reader.hud { HUD(reader: reader).transition(.opacity) }
                            if reader.selection != nil && reader.sheet == nil {
                                SelectionMenu(reader: reader)
                                    .fixedSize().scaleEffect(min(1, (geo.size.width - 20) / 450))
                                    .position(
                                        x: geo.size.width / 2, y: min(geo.size.height - 74, max(74, reader.menuY)))
                            }
                            SpeechPlayer(reader: reader, bottom: reader.hud ? 100 : 32)
                        }
                        .onChange(of: geo.size, initial: true) { _, size in reader.reflow(size) }
                        .animation(.easeInOut(duration: 0.18), value: reader.hud)
                    }
                }
            }
        }
    #endif
}

struct SpeechPlayer: View {
    @Bindable var reader: Reader
    let bottom: CGFloat
    var body: some View {
        if reader.speaking {
            VStack {
                Spacer()
                HStack(spacing: 18) {
                    NoctuaIcon(name: .audioLines, size: 16, strokeWidth: 1.8, color: .primary, isActive: !reader.paused)
                    Text(reader.chapterName).lineLimit(1)
                    Button {
                        reader.pause()
                    } label: {
                        NoctuaIcon(
                            name: reader.paused ? .play : .pause, size: 15, variant: .fill,
                            color: .primary, label: reader.paused ? "继续" : "暂停")
                    }
                    Button {
                        reader.stopSpeaking()
                    } label: {
                        NoctuaIcon(name: .stop, size: 14.5, variant: .fill, color: .primary, label: "停止")
                    }
                }.buttonStyle(.plain).padding(.horizontal, 22).frame(height: 46)
                    .glass(Capsule()).padding(.bottom, bottom)
                    .task {
                        while reader.speaking && !Task.isCancelled {
                            try? await Task.sleep(for: .seconds(1))
                            reader.pollSpeech()
                        }
                    }
            }
        }
    }
}

#if os(iOS)
    struct TitlePage: View {
        @Bindable var reader: Reader
        var body: some View {
            GeometryReader { geo in
                let width = min(240, geo.size.height * 0.31, geo.size.width * 0.54)
                ZStack {
                    RadialGradient(
                        colors: [reader.book.ambient.opacity(0.24), .clear], center: UnitPoint(x: 0.5, y: 0.4),
                        startRadius: 10, endRadius: width * 1.85)
                    VStack(spacing: 14) {
                        Cover(book: reader.book, width: width).padding(.bottom, 20)
                        Text(reader.book.title).font(.system(size: 34, weight: .semibold, design: .serif))
                            .lineLimit(2)
                            .multilineTextAlignment(.center)
                        Text(reader.book.author).font(.title3)
                        Text("\(reader.toc.count) 章    ·    \(reader.toc.reduce(0){$0+($1.wordCount ?? 0)}) 字")
                            .foregroundStyle(.secondary)
                        Button {
                            reader.begin()
                        } label: {
                            HStack(spacing: 14) {
                                Text(reader.book.progress == nil ? "开始阅读" : "继续阅读")
                                NoctuaIcon(name: .arrowRight, size: 16, color: .white)
                            }.padding(.horizontal, 16)
                        }.buttonStyle(.borderedProminent).buttonBorderShape(.capsule).controlSize(.large)
                            .padding(.top, 17)
                    }.foregroundStyle(reader.paper.ink).padding(.horizontal, 45)
                }
                .overlay(alignment: .topLeading) {
                    Button {
                        Task { await reader.library.close() }
                    } label: {
                        NoctuaIcon(name: .chevronLeft, size: 16, color: reader.paper.ink, label: "返回")
                    }
                        .buttonStyle(.plain).frame(
                            width: 38, height: 38
                        ).glass(Circle()).padding(23)
                }
                .contentShape(Rectangle()).gesture(
                    DragGesture(minimumDistance: 45).onEnded {
                        if abs($0.translation.width) > 50 { reader.begin() }
                    })
            }
        }
    }

#endif

struct ScrollingProse: View {
    @Bindable var reader: Reader
    @State private var scroll = ScrollPosition()
    var body: some View {
        ScrollView {
            LazyVStack(spacing: 0) {
                ForEach(reader.pages.leaves.indices, id: \.self) { i in
                    Prose(reader: reader, leaf: reader.pages.leaves[i]).frame(
                        height: reader.pages.size.height
                    ).id(i)
                }
                if reader.chapter + 1 < reader.toc.count {
                    Button {
                        reader.turn(1)
                    } label: {
                        HStack(spacing: 6) {
                            Text("下一章")
                            NoctuaIcon(name: .arrowRight, size: 14, color: reader.paper.ink)
                        }
                    }.padding(30)
                }
            }.scrollTargetLayout()
        }
        #if os(iOS)
            .contentMargins(.vertical, 68, for: .scrollContent)
        #endif
        .scrollPosition($scroll)
        .onChange(of: reader.scrollTarget, initial: true) { scroll.scrollTo(y: reader.scrollY) }
        .onScrollPhaseChange { _, phase, context in
            if phase == .idle {
                let geometry = context.geometry
                reader.scrolled(to: max(0, geometry.contentOffset.y + geometry.contentInsets.top))
            }
        }
    }
}

struct Prose: View {
    let reader: Reader
    let leaf: Leaf
    @State private var drag: Range<Int>?
    var body: some View {
        let marks = reader.currentNotes
        let selected = drag ?? reader.selection
        let ink = reader.paper.ink
        let font = Font(reader.style.font)
        Canvas { gc, size in
            for run in leaf.runs {
                for n in marks where n.kind != "bookmark" {
                    let start = n.locator.offset
                    let end = n.endLocator?.offset ?? start + (n.selectedText?.unicodeScalars.count ?? 0)
                    guard end > start, let rect = run.rect(start..<end) else { continue }
                    let color = (Highlight(rawValue: n.styleColor ?? "") ?? .amber).color
                    let style = Stroke(rawValue: n.styleMode ?? "") ?? .multiply
                    if style == .multiply {
                        var layer = gc
                        layer.blendMode = reader.paper.dark ? .screen : .multiply
                        layer.fill(
                            Path(roundedRect: rect.insetBy(dx: -1, dy: 0), cornerRadius: 2),
                            with: .color(color.opacity(0.45)))
                    } else {
                        var layer = gc
                        let length = run.vertical ? run.em * 1.18 : rect.width
                        if run.vertical {
                            layer.translateBy(x: rect.maxX + 2, y: rect.minY)
                            layer.rotate(by: .degrees(90))
                        } else {
                            layer.translateBy(x: rect.minX, y: rect.maxY + 1)
                        }
                        let path =
                            style == .wave
                            ? Stroke.wavePath(width: length)
                            : Path(CGRect(x: 0, y: 0, width: length, height: 1))
                        layer.stroke(path, with: .color(color), lineWidth: style == .wave ? 1.8 : 1)
                    }
                }
                if let selected, let rect = run.rect(selected), !reader.editing {
                    gc.fill(Path(rect), with: .color(.accentColor.opacity(0.19)))
                }
                gc.draw(
                    Text(verbatim: run.printable).font(font).foregroundColor(ink), at: run.origin,
                    anchor: .topLeading)
            }
        }
        .accessibilityLabel(leaf.runs.map(\.text).joined())
        .contentShape(Rectangle())
        .onTapGesture(count: 2) { point in tap(point, paragraph: true) }
        .onTapGesture { point in tap(point, paragraph: false) }
        .simultaneousGesture(
            DragGesture(minimumDistance: 6)
                .onChanged { gesture in
                    guard let a = leaf.hit(gesture.startLocation), let b = leaf.hit(gesture.location) else {
                        return
                    }
                    drag = min(a, b)..<max(a, b) + 1
                }.onEnded { gesture in
                    if let drag {
                        reader.select(drag, y: gesture.location.y)
                        self.drag = nil
                    } else if abs(gesture.translation.width) > 70 && !reader.style.scrolling {
                        reader.turn(gesture.translation.width < 0 ? 1 : -1)
                    }
                })
    }
    private func tap(_ point: CGPoint, paragraph: Bool) {
        if reader.selection != nil {
            reader.clearSelection()
            return
        }
        guard let start = leaf.hit(point) else {
            #if os(iOS)
                reader.hud.toggle()
            #endif
            return
        }
        reader.select(reader.text.span(at: start, paragraph: paragraph), y: point.y)
    }
}

#if os(iOS)
    struct HUD: View {
        @Bindable var reader: Reader
        var body: some View {
            GlassGroup {
                ZStack {
                    VStack(spacing: 0) {
                        HStack(spacing: 18) {
                            Button {
                                Task { await reader.library.close() }
                            } label: {
                                NoctuaIcon(name: .chevronLeft, size: 16, color: reader.paper.ink, label: "返回")
                            }
                            Divider().frame(height: 18)
                            Text(reader.chapterName).font(.headline).lineLimit(1)
                            Button {
                                reader.toggleBookmark()
                            } label: {
                                NoctuaIcon(
                                    name: .bookmark, size: 16,
                                    variant: reader.bookmark == nil ? .outline : .fill,
                                    color: reader.bookmark == nil ? reader.paper.ink : Color.jade,
                                    label: "书签")
                            }
                        }.foregroundStyle(reader.paper.ink).padding(.horizontal, 21)
                            .frame(height: 46)
                            .glass(Capsule())
                        Spacer()
                        HStack(spacing: 8) {
                            ForEach(Panel.allCases.filter { $0 != .ask }, id: \.self) { item in
                                Button {
                                    if item == .notes { reader.inspector.toggle() } else { reader.panel = item }
                                } label: {
                                    VStack(spacing: 4) {
                                        Image(systemName: item.icon).font(.system(size: 17)).frame(height: 21)
                                        Text(item.rawValue).font(.caption)
                                    }.frame(width: 54, height: 48).contentShape(Rectangle())
                                }
                                .foregroundStyle(
                                    reader.panel == item || (item == .notes && reader.inspector)
                                        ? Color.jade : reader.paper.ink
                                )
                                .popover(
                                    isPresented: Binding(
                                        get: { reader.panel == item },
                                        set: { if !$0 && reader.panel == item { reader.panel = nil } }), arrowEdge: .top
                                ) {
                                    ReaderPanel(reader: reader, item: item)
                                }
                            }
                        }.padding(.horizontal, 14).padding(.vertical, 7).glass(Capsule())
                    }.padding(.vertical, 18)
                    VStack(spacing: 12) {
                        Button {
                            reader.question = ""
                            reader.sheet = .ask
                        } label: {
                            Text("AI").font(.system(size: 16, weight: .medium, design: .rounded)).frame(
                                width: 44, height: 44
                            ).contentShape(Circle())
                        }.glass(Circle()).help("AI 问书")
                        Button {
                            reader.speak()
                        } label: {
                            Text("听").font(.system(size: 17, weight: .medium)).frame(width: 44, height: 44)
                                .contentShape(
                                    Circle())
                        }.glass(Circle()).help("朗读")
                    }.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing).padding(
                        .bottom, 25
                    )
                    .padding(.trailing, 24)
                }
            }.buttonStyle(.plain)
        }
    }
#endif
