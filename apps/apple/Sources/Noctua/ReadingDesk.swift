#if os(macOS)
    import SwiftUI

    struct ReadingDesk: View {
        @Bindable var reader: Reader

        var body: some View {
            GeometryReader { geo in
                let width = min(1250, geo.size.width * 0.804)
                let lower = min(52, geo.size.height * 0.057)
                let upper = min(66, max(52, geo.size.height * 0.08))
                let size = CGSize(width: width, height: geo.size.height - upper - lower)
                ZStack {
                    reader.paper.desk.ignoresSafeArea()
                    VStack(spacing: 0) {
                        topBar.frame(width: width, height: upper)
                        ZStack {
                            if reader.title {
                                TitleSpread(reader: reader)
                            } else {
                                DesktopProse(reader: reader)
                            }
                        }
                        .animation(.easeInOut(duration: 0.22), value: reader.title)
                        .frame(width: width, height: size.height)
                        .background(reader.paper.sheet)
                        .clipShape(RoundedRectangle(cornerRadius: 16))
                        .shadow(color: .black.opacity(reader.paper.dark ? 0.11 : 0.043), radius: 25, y: 8)
                        .padding(.bottom, lower)
                    }
                    if let panel = reader.panel {
                        Color.black.opacity(0.088).ignoresSafeArea().onTapGesture { reader.panel = nil }
                        panelView(panel, size: size, upper: upper)
                            .transition(.opacity.combined(with: .scale(scale: 0.98, anchor: .trailing)))
                    }
                    ReaderRail(reader: reader)
                        .offset(x: width / 2 + 42, y: (upper - lower) / 2)
                }
                .animation(.easeOut(duration: 0.16), value: reader.panel)
            }
            .ignoresSafeArea(.container, edges: .top)
        }

        private var topBar: some View {
            HStack(spacing: 15) {
                Button {
                    reader.showTitle()
                } label: {
                    Label(reader.book.title, systemImage: "book.closed.fill")
                        .font(.system(size: 15, weight: .medium)).lineLimit(1)
                }.help("查看扉页")
                if reader.title {
                    Label("已在书架", systemImage: "checkmark").font(.callout)
                } else {
                    Button {
                        reader.toggleBookmark()
                    } label: {
                        Label(
                            reader.bookmark == nil ? "加书签" : "已有书签",
                            systemImage: reader.bookmark == nil ? "bookmark" : "bookmark.fill")
                    }.font(.callout).help(reader.bookmark == nil ? "添加书签" : "移除书签")
                }
                Spacer()
                DesktopLinks()
            }.buttonStyle(.plain).foregroundStyle(reader.paper.ink.opacity(0.70))
                .frame(height: 44)
        }

        private func panelView(_ panel: Panel, size: CGSize, upper: CGFloat) -> some View {
            let tall = [Panel.toc, .notes, .ask].contains(panel)
            let alignment: Alignment = tall ? .trailing : .bottomTrailing
            return Group {
                switch panel {
                case .toc: ContentsCard(reader: reader)
                case .notes: NotesPanel(reader: reader)
                case .ask: AskSheet(reader: reader)
                default: ReaderPanel(reader: reader, item: panel)
                }
            }
            .frame(width: tall ? min(394, size.width * 0.54) : 356, height: tall ? size.height : nil)
            .background(reader.paper.dark ? Color(hex: 0x292A2D) : .white)
            .clipShape(RoundedRectangle(cornerRadius: 16))
            .shadow(color: .black.opacity(0.16), radius: 27, y: 6)
            .frame(width: size.width, height: size.height, alignment: alignment)
            .padding(.top, upper)
            .frame(maxHeight: .infinity, alignment: .top)
        }
    }

    private struct ReaderRail: View {
        @Bindable var reader: Reader
        private var layoutName: String {
            if reader.style.vertical { return "切换到双栏" }
            if reader.style.scrolling { return "切换到典籍竖排" }
            return reader.style.mode == "双栏" ? "切换到单栏滚动" : "切换到双栏"
        }
        var body: some View {
            GlassGroup {
                VStack(spacing: 18) {
                    control("目录", "line.3.horizontal", .toc) { reader.openPanel(.toc) }
                    control("AI 问书", nil, .ask) {
                        if reader.title && reader.panel != .ask {
                            reader.library.perform {
                                try await reader.beginIfNeeded()
                                reader.openPanel(.ask)
                            }
                        } else {
                            reader.openPanel(.ask)
                        }
                    }
                    control("本书笔记", "pencil.line", .notes) { reader.openPanel(.notes) }
                    control("听书", reader.speaking ? "waveform" : "headphones") {
                        reader.panel = nil
                        if reader.speaking {
                            reader.pause()
                            return
                        }
                        reader.library.perform {
                            try await reader.beginIfNeeded()
                            reader.speak()
                        }
                    }
                    control(
                        layoutName,
                        reader.style.vertical
                            ? "rectangle.split.3x1"
                            : reader.style.scrolling ? "text.justify" : "rectangle.split.2x1"
                    ) {
                        reader.cycleLayout()
                        if reader.title { reader.begin() }
                    }
                    control("排版", nil, .type) { reader.openPanel(.type) }
                    control("纸面与深浅色", reader.paper.dark ? "sun.max" : "moon", .paper) {
                        reader.openPanel(.paper)
                    }.contextMenu {
                        Button(reader.paper.dark ? "切换浅色" : "切换深色") {
                            reader.paper = reader.paper.dark ? .white : .night
                        }
                        Divider()
                        ForEach(Paper.allCases, id: \.self) { paper in
                            Button(paper.rawValue) { reader.paper = paper }
                        }
                    }
                }
            }
        }

        private func control(
            _ label: String, _ symbol: String?, _ panel: Panel? = nil,
            action: @escaping () -> Void
        ) -> some View {
            let active = panel == nil ? (label == "听书" && reader.speaking) : reader.panel == panel
            return Button(action: action) {
                Group {
                    if let symbol {
                        Image(systemName: symbol).font(.system(size: 18))
                    } else if panel == .type {
                        Text(verbatim: "A").font(.system(size: 20))
                    } else {
                        Text(verbatim: "AI").font(.system(size: 17, weight: .medium, design: .rounded))
                    }
                }
                .foregroundStyle(
                    active ? (reader.paper.dark ? .mint : Color.jade) : reader.paper.ink.opacity(0.64)
                )
                .frame(width: 44, height: 44).contentShape(Circle())
            }
            .buttonStyle(.plain).help(label).accessibilityLabel(label)
            .modifier(RailGlass(paper: reader.paper))
        }
    }

    private struct RailGlass: ViewModifier {
        let paper: Paper
        @State private var hovered = false
        func body(content: Content) -> some View {
            Group {
                if #available(macOS 26, *) {
                    content.glassEffect(.regular, in: .circle)
                } else {
                    content.background(.ultraThinMaterial, in: Circle())
                }
            }
            .background(paper.sheet, in: Circle())
            .shadow(color: .black.opacity(hovered ? 0.12 : 0.042), radius: 9, y: 3)
            .scaleEffect(hovered ? 1.06 : 1)
            .animation(.easeOut(duration: 0.14), value: hovered)
            .onHover { hovered = $0 }
        }
    }

    private struct DesktopProse: View {
        @Bindable var reader: Reader
        var body: some View {
            GeometryReader { geo in
                let scrolling = reader.style.scrolling
                let size = CGSize(width: geo.size.width, height: geo.size.height - (scrolling ? 134 : 0))
                let edge = reader.pages.edge
                ZStack {
                    if scrolling {
                        ScrollingProse(reader: reader).padding(.vertical, 67)
                    } else {
                        Prose(reader: reader, leaf: reader.leaf)
                            .id(reader.page).transition(.opacity)
                            .animation(.easeOut(duration: 0.14), value: reader.page)
                    }
                    VStack(alignment: .leading, spacing: 0) {
                        Button(reader.runningTitle) { reader.openPanel(.toc) }
                            .buttonStyle(.plain).lineLimit(1).help("目录")
                            .font(.system(size: 13, weight: .medium)).foregroundStyle(
                                reader.paper.ink.opacity(0.61))
                        Spacer()
                        HStack {
                            PageButton(label: "上一页", forward: false) { reader.turn(-1) }
                            Spacer()
                            Button("\(reader.page + 1) / \(reader.pages.leaves.count)") {
                                reader.openPanel(.progress)
                            }
                            .font(.callout.monospacedDigit()).buttonStyle(.plain).help("阅读进度")
                            .foregroundStyle(reader.paper.ink.opacity(0.48))
                            Spacer()
                            PageButton(label: "下一页") { reader.turn(1) }
                        }.foregroundStyle(reader.paper.ink.opacity(0.67))
                    }
                    .padding(.horizontal, edge).padding(.top, 31).padding(.bottom, 22)
                    if reader.selection != nil && reader.sheet == nil {
                        if reader.previewingQuote && reader.style.dual(at: geo.size.width)
                            && reader.selected.count <= 85
                        {
                            QuotePreview(reader: reader, size: geo.size).allowsHitTesting(false)
                                .transition(.opacity)
                        }
                        SelectionMenu(reader: reader).fixedSize()
                            .background {
                                if reader.editing && !scrolling && !reader.style.vertical {
                                    reader.paper.sheet.padding(.horizontal, -6).blur(radius: 1).allowsHitTesting(
                                        false)
                                }
                            }
                            .position(
                                x: min(geo.size.width - 240, max(240, reader.menuX)),
                                y: min(geo.size.height - 75, max(75, reader.menuY + (scrolling ? 67 : 0))))
                    }
                    SpeechPlayer(reader: reader, bottom: 72)
                }
                .animation(.easeOut(duration: 0.14), value: reader.previewingQuote)
                .onChange(of: size, initial: true) { _, size in reader.reflow(size) }
            }
        }
    }

    // On a wide spread the other leaf can hold a live preview while the selection stays visible.
    private struct QuotePreview: View {
        let reader: Reader
        let size: CGSize
        var body: some View {
            let width = size.width / 2
            let scale = min(1, (width - 76) / 416, (size.height - 128) / 540)
            ZStack {
                reader.paper.sheet
                QuotePrint(quote: reader.selected, book: reader.book, date: Date(), paper: .white)
                    .fixedSize().clipShape(RoundedRectangle(cornerRadius: 9))
                    .shadow(color: .black.opacity(0.13), radius: 23, y: 6)
                    .scaleEffect(scale)
            }
            .frame(width: width, height: size.height - 124)
            .position(x: reader.menuX < width ? width * 1.5 : width / 2, y: size.height / 2)
        }
    }

    private struct PageButton: View {
        let label: String
        var forward = true
        let turn: () -> Void
        @State private var hovered = false
        var body: some View {
            Button(action: turn) {
                HStack(spacing: 5) {
                    if !forward { arrow }
                    Text(label)
                    if forward { arrow }
                }.font(.system(size: 13)).padding(.horizontal, 12).frame(height: 29)
                    .background(.primary.opacity(hovered ? 0.06 : 0.008), in: Capsule())
                    .overlay(Capsule().strokeBorder(.primary.opacity(0.14), lineWidth: 0.8))
                    .contentShape(Capsule())
            }.buttonStyle(.plain).onHover { hovered = $0 }
        }
        private var arrow: some View {
            Image(systemName: forward ? "chevron.right" : "chevron.left").font(
                .system(size: 10, weight: .medium))
        }
    }

    private struct TitleSpread: View {
        @Bindable var reader: Reader
        @State private var excerpt = ""
        var body: some View {
            GeometryReader { geo in
                let edge = geo.size.width * 0.06
                let width = min(205, geo.size.height * 0.273, geo.size.width * 0.18)
                let progress = reader.started == nil ? reader.book.percent : reader.position.percent
                HStack(alignment: .top, spacing: geo.size.width * 0.08) {
                    VStack(spacing: 0) {
                        Cover(book: reader.book, width: width).padding(.bottom, 25)
                        Text(reader.book.title).font(.system(size: 24, weight: .semibold, design: .serif))
                            .lineLimit(2).multilineTextAlignment(.center)
                        Text(reader.book.author).font(.system(size: 15)).foregroundStyle(.secondary).padding(
                            .top, 11)
                        HStack(spacing: 13) {
                            Text("\(reader.toc.count) 章")
                            Divider().frame(height: 12)
                            Text("\(reader.toc.reduce(0) { $0 + ($1.wordCount ?? 0) }) 字")
                            Divider().frame(height: 12)
                            Text("已读 \(Int(progress))%")
                        }.foregroundStyle(.secondary).font(.system(size: 13)).padding(.top, 29)
                        ProgressView(value: min(100, max(0, progress)), total: 100)
                            .frame(maxWidth: 213).controlSize(.small).padding(.top, 13)
                    }.frame(maxWidth: .infinity)
                    ScrollView {
                        VStack(alignment: .leading, spacing: 22) {
                            Text(summary == nil ? "开篇试读" : "内容简介").font(.system(size: 14, weight: .medium))
                                .foregroundStyle(reader.paper.ink.opacity(0.61))
                            Text(summary ?? excerpt).font(.system(size: geo.size.width < 840 ? 16 : 18))
                                .lineSpacing(geo.size.height < 610 ? 6 : 11).textSelection(.enabled)
                        }.frame(maxWidth: .infinity, alignment: .leading)
                    }.scrollBounceBehavior(.basedOnSize).frame(maxWidth: .infinity)
                }
                .padding(.horizontal, edge).padding(.top, geo.size.height * 0.095).padding(.bottom, 66)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                .overlay(alignment: .bottomTrailing) {
                    PageButton(label: progress > 0 ? "继续阅读" : "开始阅读") { reader.begin() }
                        .padding(.trailing, edge).padding(.bottom, 22)
                }
                .foregroundStyle(reader.paper.ink)
                .simultaneousGesture(
                    DragGesture(minimumDistance: 50).onEnded {
                        if abs($0.translation.width) > abs($0.translation.height) { reader.begin() }
                    }
                )
                .task(id: reader.book.id) {
                    guard summary == nil else { return }
                    do {
                        let first = try await reader.api.chapter(reader.book.id, 0)
                        excerpt = String((first.text ?? reader.chapterName).prefix(320))
                    } catch { excerpt = reader.chapterName }
                }
            }
        }
        private var summary: String? {
            if let text = reader.book.description, !text.isEmpty { return text }
            switch (reader.book.title, reader.book.author) {
            case ("东坡文选", "苏轼"):
                return
                    "一叶小舟，一庭月色，一座旧台。苏轼笔下的山水，常从这样寻常的地方展开。\n\n在黄州，他与客泛舟赤壁，听洞箫声随江水远去。又在一个月夜披衣出门，去承天寺找张怀民。两个人在庭院里慢慢走，看竹柏的影子如水中藻荇。\n\n《超然台记》把时光拨回密州。登台四望，眼前有风雨山川，也有满园蔬果。所谓“凡物皆有可观”，便是从这些日子里写出来的。"
            case ("逍遥游", "庄子"):
                return
                    "北冥有鱼，化而为鸟。大鹏乘风而上，飞往南冥；蜩与学鸠在榆枋之间振翅，想不通何必远行九万里。\n\n《庄子》内篇从这幅奇景开卷。大与小，长与短，有用与无用，在一个个寓言里换了位置。"
            case ("Pride and Prejudice", "Jane Austen"):
                return
                    "A new tenant has taken Netherfield Park, and Mrs Bennet has five daughters to marry. At the first local assembly, Elizabeth Bennet overhears a remark that gives her good reason to dislike the wealthy Mr Darcy.\n\nIn drawing rooms and on country walks, Jane Austen follows two sharp observers who have misread each other."
            default: return nil
            }
        }
    }
#endif
