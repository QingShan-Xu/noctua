#if os(macOS)
    import KubaiIcons
    import SwiftUI

    struct ReadingDesk: View {
        @Bindable var reader: Reader

        private var drawerPanel: Panel? {
            switch reader.panel {
            case .toc, .notes, .ask: reader.panel
            default: nil
            }
        }

        var body: some View {
            GeometryReader { geo in
                let hasDrawer = drawerPanel != nil
                let outerX = max(18, min(36, geo.size.width * 0.028))
                let railWidth: CGFloat = 52
                let drawerWidth: CGFloat = hasDrawer ? min(344, max(284, geo.size.width * 0.27)) : 0
                let gap: CGFloat = 14
                let reserved = outerX * 2 + railWidth + gap + (hasDrawer ? drawerWidth + gap : 0)
                let sheetWidth = min(1240, max(440, geo.size.width - reserved))
                let sheetHeight = max(360, geo.size.height - 28)

                ZStack {
                    reader.paper.desk.ignoresSafeArea()

                    HStack(alignment: .center, spacing: gap) {
                        ZStack {
                            if reader.title {
                                TitleSpread(reader: reader)
                            } else {
                                DesktopProse(reader: reader)
                            }
                        }
                        .animation(.easeInOut(duration: 0.2), value: reader.title)
                        .frame(width: sheetWidth, height: sheetHeight)
                        .background(reader.paper.sheet)
                        .overlay {
                            if !reader.title && reader.style.dual(at: sheetWidth) {
                                ZStack {
                                    Rectangle()
                                        .fill(
                                            LinearGradient(
                                                colors: [
                                                    .clear,
                                                    Color.black.opacity(reader.paper.dark ? 0.38 : 0.045),
                                                    .clear,
                                                ],
                                                startPoint: .leading,
                                                endPoint: .trailing
                                            )
                                        )
                                        .frame(width: 28)
                                    Rectangle()
                                        .fill(
                                            reader.paper.dark
                                                ? Color.white.opacity(0.045)
                                                : Color.black.opacity(0.05)
                                        )
                                        .frame(width: 0.75)
                                }
                                .allowsHitTesting(false)
                            }
                        }
                        .clipShape(RoundedRectangle(cornerRadius: 14))
                        .overlay(
                            RoundedRectangle(cornerRadius: 14)
                                .strokeBorder(
                                    reader.paper.ink.opacity(reader.paper.dark ? 0.09 : 0.07),
                                    lineWidth: 0.75)
                        )
                        .shadow(
                            color: .black.opacity(reader.paper.dark ? 0.22 : 0.055),
                            radius: 18,
                            y: 6)

                        if let panel = drawerPanel {
                            drawerView(panel)
                                .frame(width: drawerWidth, height: sheetHeight)
                                .background(reader.paper.dark ? Color(hex: 0x111111) : Color.white)
                                .clipShape(RoundedRectangle(cornerRadius: 14))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 14)
                                        .strokeBorder(
                                            reader.paper.dark
                                                ? Color.white.opacity(0.11)
                                                : Color.black.opacity(0.08),
                                            lineWidth: 0.75)
                                )
                                .shadow(
                                    color: .black.opacity(reader.paper.dark ? 0.42 : 0.07),
                                    radius: 18,
                                    y: 6)
                                .transition(.move(edge: .trailing).combined(with: .opacity))
                        }

                        ReaderRail(reader: reader)
                            .frame(width: railWidth)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .padding(.vertical, 14)
                }
                .animation(.snappy(duration: 0.22, extraBounce: 0), value: drawerPanel)
            }
            .navigationTitle(reader.book.title)
            .navigationSubtitle(reader.title ? "扉页 · \(reader.book.author)" : reader.chapterName)
            .toolbarBackgroundVisibility(.hidden, for: .windowToolbar)
            .toolbar { readerToolbar }
        }

        @ToolbarContentBuilder
        private var readerToolbar: some ToolbarContent {
            ToolbarItem(placement: .navigation) {
                Button {
                    Task { await reader.library.close() }
                } label: {
                    NoctuaIcon(
                        name: .chevronLeft, size: 15, strokeWidth: 1.85,
                        color: reader.paper.ink.opacity(0.85), label: "返回书库")
                }
                .help("返回书库  Esc")
            }

            ToolbarItemGroup(placement: .primaryAction) {
                if !reader.title {
                    Button {
                        reader.showTitle()
                    } label: {
                        NoctuaIcon(
                            name: .bookText, size: 15, strokeWidth: 1.7,
                            color: reader.paper.ink.opacity(0.82), label: "扉页")
                    }
                    .help("查看扉页")

                    Button {
                        reader.openPanel(.progress)
                    } label: {
                        Text("\(reader.page + 1)/\(reader.pages.leaves.count) · \(Int(reader.position.percent))%")
                            .font(.system(size: 12, weight: .medium).monospacedDigit())
                    }
                    .help("阅读进度与跳转")
                    .popover(
                        isPresented: Binding(
                            get: { reader.panel == .progress },
                            set: { if !$0 && reader.panel == .progress { reader.panel = nil } }),
                        arrowEdge: .bottom
                    ) {
                        ProgressPopover(reader: reader)
                    }

                    Button {
                        reader.toggleBookmark()
                    } label: {
                        NoctuaIcon(
                            name: .bookmark, size: 15, strokeWidth: 1.75,
                            variant: reader.bookmark == nil ? .outline : .fill,
                            color: reader.bookmark == nil ? reader.paper.ink.opacity(0.78) : Color.jade,
                            label: reader.bookmark == nil ? "加书签" : "移除书签")
                    }
                    .help(reader.bookmark == nil ? "添加书签" : "移除当前页书签")
                }

                Button {
                    reader.library.palette = true
                } label: {
                    NoctuaIcon(
                        name: .search, size: 15, strokeWidth: 1.8,
                        color: reader.paper.ink.opacity(0.82), label: "搜索与命令")
                }
                .help("搜索与命令面板  ⌘K")
            }
        }

        @ViewBuilder
        private func drawerView(_ panel: Panel) -> some View {
            switch panel {
            case .toc:
                ContentsCard(reader: reader)
            case .notes:
                NotesPanel(reader: reader)
            case .ask:
                AskSheet(reader: reader, embedded: true)
            default:
                EmptyView()
            }
        }
    }

    private struct ReaderRail: View {
        @Bindable var reader: Reader

        private var layoutName: String {
            if reader.style.vertical { return "竖排（点按切换双栏）" }
            if reader.style.scrolling { return "滚动（点按切换竖排）" }
            return reader.style.mode == "双栏" ? "双栏（点按切换滚动）" : "单栏（点按切换双栏）"
        }

        private var layoutIcon: KubaiLineName {
            if reader.style.vertical { return .columns }
            if reader.style.scrolling { return .alignJustify }
            return .bookOpen
        }

        private var appearanceOpen: Binding<Bool> {
            Binding(
                get: { reader.panel == .type || reader.panel == .paper },
                set: { if !$0 && (reader.panel == .type || reader.panel == .paper) { reader.panel = nil } })
        }

        var body: some View {
            VStack(spacing: 4) {
                railButton(
                    label: "目录与搜索",
                    icon: .tableOfContents,
                    active: reader.panel == .toc
                ) { reader.openPanel(.toc) }

                railButton(
                    label: "AI 问书",
                    icon: .sparkles,
                    active: reader.panel == .ask
                ) {
                    if reader.title && reader.panel != .ask {
                        reader.library.perform {
                            try await reader.beginIfNeeded()
                            reader.openPanel(.ask)
                        }
                    } else {
                        reader.openPanel(.ask)
                    }
                }

                railButton(
                    label: "本书笔记",
                    icon: .highlighter,
                    active: reader.panel == .notes,
                    badge: reader.notes.filter { $0.kind != "bookmark" }.count
                ) { reader.openPanel(.notes) }

                Divider()
                    .frame(width: 22)
                    .padding(.vertical, 3)

                railButton(
                    label: reader.speaking ? "暂停听书" : "开始听书",
                    icon: reader.speaking ? .audioLines : .headphones,
                    active: reader.speaking
                ) {
                    if reader.speaking {
                        reader.pause()
                        return
                    }
                    reader.library.perform {
                        try await reader.beginIfNeeded()
                        reader.speak()
                    }
                }

                railButton(
                    label: layoutName,
                    icon: layoutIcon,
                    active: false
                ) {
                    reader.cycleLayout()
                    if reader.title { reader.begin() }
                }

                railTextButton(
                    label: "外观与排版 (Aa)",
                    text: "Aa",
                    active: reader.panel == .type || reader.panel == .paper
                ) {
                    if reader.panel == .type || reader.panel == .paper {
                        reader.panel = nil
                    } else {
                        reader.openPanel(.type)
                    }
                }
                .popover(isPresented: appearanceOpen, arrowEdge: .leading) {
                    AppearancePopover(reader: reader)
                }
                .contextMenu {
                    Button(reader.paper.dark ? "切换浅色纸面" : "切换深色纸面") {
                        reader.paper = reader.paper.dark ? .white : .night
                    }
                    Divider()
                    ForEach(Paper.allCases, id: \.self) { paper in
                        Button(paper.rawValue) { reader.paper = paper }
                    }
                }
            }
            .padding(.vertical, 8)
            .padding(.horizontal, 5)
            .background(
                reader.paper.dark ? Color(hex: 0x141416) : Color.white.opacity(0.94),
                in: RoundedRectangle(cornerRadius: 22)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 22)
                    .strokeBorder(
                        reader.paper.dark ? Color.white.opacity(0.11) : Color.black.opacity(0.08),
                        lineWidth: 0.75)
            )
            .shadow(color: .black.opacity(reader.paper.dark ? 0.38 : 0.06), radius: 14, y: 4)
        }

        private func railButton(
            label: String, icon: KubaiLineName, active: Bool, badge: Int = 0,
            action: @escaping () -> Void
        ) -> some View {
            RailItemButton(
                label: label, active: active, dark: reader.paper.dark, ink: reader.paper.ink, badge: badge,
                action: action
            ) { hovered, tint in
                NoctuaIcon(
                    name: icon, size: 16.5, strokeWidth: active ? 1.85 : 1.65,
                    color: tint, isActive: hovered || active)
            }
        }

        private func railTextButton(
            label: String, text: String, active: Bool,
            action: @escaping () -> Void
        ) -> some View {
            RailItemButton(
                label: label, active: active, dark: reader.paper.dark, ink: reader.paper.ink, badge: 0,
                action: action
            ) { _, tint in
                Text(verbatim: text)
                    .font(.system(size: 14, weight: .semibold, design: .serif))
                    .foregroundStyle(tint)
            }
        }
    }

    private struct RailItemButton<Icon: View>: View {
        let label: String
        let active: Bool
        let dark: Bool
        let ink: Color
        let badge: Int
        let action: () -> Void
        @ViewBuilder var icon: (_ hovered: Bool, _ tint: Color) -> Icon
        @State private var hovered = false

        var body: some View {
            let tint: Color = active
                ? (dark ? Color.jadeInk : Color.jade)
                : ink.opacity(hovered ? 0.94 : 0.62)
            Button(action: action) {
                ZStack(alignment: .topTrailing) {
                    icon(hovered, tint)
                        .frame(width: 38, height: 38)
                        .background(
                            active
                                ? Color.jade.opacity(dark ? 0.18 : 0.12)
                                : (hovered ? ink.opacity(0.07) : .clear),
                            in: RoundedRectangle(cornerRadius: 12)
                        )
                        .contentShape(RoundedRectangle(cornerRadius: 12))

                    if badge > 0 && !active {
                        Text("\(min(badge, 99))")
                            .font(.system(size: 9, weight: .bold).monospacedDigit())
                            .foregroundStyle(.white)
                            .padding(.horizontal, 4)
                            .padding(.vertical, 1)
                            .background(Color.jade, in: Capsule())
                            .offset(x: -2, y: 2)
                    }
                }
            }
            .buttonStyle(.plain)
            .help(label)
            .accessibilityLabel(label)
            .onHover { hovered = $0 }
        }
    }

    private struct DesktopProse: View {
        @Bindable var reader: Reader
        var body: some View {
            GeometryReader { geo in
                let scrolling = reader.style.scrolling
                let size = CGSize(width: geo.size.width, height: geo.size.height - (scrolling ? 128 : 0))
                let edge = reader.pages.edge
                ZStack {
                    if scrolling {
                        ScrollingProse(reader: reader).padding(.vertical, 64)
                    } else {
                        Prose(reader: reader, leaf: reader.leaf)
                            .id(reader.page).transition(.opacity)
                            .animation(.easeOut(duration: 0.14), value: reader.page)
                    }
                    VStack(alignment: .leading, spacing: 0) {
                        HStack {
                            Button(reader.runningTitle) { reader.openPanel(.toc) }
                                .buttonStyle(.plain).lineLimit(1).help("打开目录")
                                .font(.system(size: 12.5, weight: .medium))
                                .foregroundStyle(reader.paper.ink.opacity(0.5))
                            Spacer()
                            if reader.bookmark != nil {
                                NoctuaIcon(name: .bookmark, size: 12.5, variant: .fill, color: Color.jade)
                            }
                        }
                        Spacer()
                        HStack {
                            PageButton(label: "上一页", forward: false, ink: reader.paper.ink.opacity(0.64)) {
                                reader.turn(-1)
                            }
                            Spacer()
                            Button("\(reader.page + 1) / \(reader.pages.leaves.count)") {
                                reader.openPanel(.progress)
                            }
                            .font(.caption.monospacedDigit()).buttonStyle(.plain).help("阅读进度")
                            .foregroundStyle(reader.paper.ink.opacity(0.45))
                            Spacer()
                            PageButton(label: "下一页", ink: reader.paper.ink.opacity(0.64)) {
                                reader.turn(1)
                            }
                        }.foregroundStyle(reader.paper.ink.opacity(0.64))
                    }
                    .padding(.horizontal, edge).padding(.top, 26).padding(.bottom, 18)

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
                                y: min(geo.size.height - 75, max(75, reader.menuY + (scrolling ? 64 : 0))))
                    }
                    SpeechPlayer(reader: reader, bottom: 68)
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
        let ink: Color
        let turn: () -> Void
        @State private var hovered = false
        var body: some View {
            Button(action: turn) {
                HStack(spacing: 5) {
                    if !forward { arrow }
                    Text(label)
                    if forward { arrow }
                }
                .font(.system(size: 12.5))
                .padding(.horizontal, 11)
                .frame(height: 27)
                .background(.primary.opacity(hovered ? 0.07 : 0.015), in: Capsule())
                .overlay(Capsule().strokeBorder(.primary.opacity(hovered ? 0.2 : 0.12), lineWidth: 0.75))
                .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .onHover { hovered = $0 }
        }
        private var arrow: some View {
            NoctuaIcon(
                name: forward ? .chevronRight : .chevronLeft, size: 11.5, strokeWidth: 1.9,
                color: ink)
        }
    }

    private struct TitleSpread: View {
        @Bindable var reader: Reader
        @State private var excerpt = ""
        var body: some View {
            GeometryReader { geo in
                let edge = geo.size.width * 0.065
                let width = min(198, geo.size.height * 0.28, geo.size.width * 0.19)
                let progress = reader.started == nil ? reader.book.percent : reader.position.percent
                ZStack(alignment: .top) {
                    RadialGradient(
                        colors: [
                            reader.book.ambient.opacity(reader.paper.dark ? 0.22 : 0.09),
                            reader.book.ambient.opacity(reader.paper.dark ? 0.06 : 0.02),
                            .clear,
                        ],
                        center: UnitPoint(x: 0.28, y: 0.22),
                        startRadius: 20,
                        endRadius: max(geo.size.width * 0.56, 360)
                    )
                    .allowsHitTesting(false)

                    HStack(alignment: .top, spacing: geo.size.width * 0.072) {
                        VStack(spacing: 0) {
                            Cover(book: reader.book, width: width)
                                .shadow(
                                    color: .black.opacity(reader.paper.dark ? 0.5 : 0.16),
                                    radius: 22, y: 10
                                )
                                .padding(.bottom, 22)
                            Text(reader.book.title)
                                .font(.system(size: 25, weight: .bold, design: .serif))
                                .lineLimit(2)
                                .multilineTextAlignment(.center)
                            Text(reader.book.author)
                                .font(.system(size: 14.5))
                                .foregroundStyle(.secondary)
                                .padding(.top, 8)
                            HStack(spacing: 12) {
                                Text(reader.book.primaryFormat)
                                    .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                                    .padding(.horizontal, 7)
                                    .padding(.vertical, 2.5)
                                    .background(reader.paper.ink.opacity(0.08), in: Capsule())
                                Text("\(reader.toc.count) 章")
                                Divider().frame(height: 11)
                                Text("\(reader.toc.reduce(0) { $0 + ($1.wordCount ?? 0) }) 字")
                                Divider().frame(height: 11)
                                Text("已读 \(Int(progress))%")
                            }
                            .foregroundStyle(.secondary)
                            .font(.system(size: 12).monospacedDigit())
                            .padding(.top, 20)

                            Capsule()
                                .fill(reader.paper.ink.opacity(0.12))
                                .frame(width: 208, height: 3.5)
                                .overlay(alignment: .leading) {
                                    Capsule()
                                        .fill(Color.jade)
                                        .frame(width: progress > 0 ? max(6, 208 * min(100, progress) / 100) : 0, height: 3.5)
                                }
                                .padding(.top, 12)

                            HStack(spacing: 10) {
                                Button {
                                    reader.begin()
                                } label: {
                                    HStack(spacing: 7) {
                                        NoctuaIcon(
                                            name: .bookOpen, size: 14.5, strokeWidth: 1.9,
                                            color: reader.paper.dark ? Color(hex: 0x0A0A0B) : .white)
                                        Text(progress > 0 ? "继续阅读" : "开始阅读")
                                    }
                                    .padding(.horizontal, 12)
                                }
                                .buttonStyle(NoctuaPrimaryButtonStyle())

                                Button {
                                    reader.openPanel(.toc)
                                } label: {
                                    NoctuaIcon(
                                        name: .tableOfContents, size: 15, strokeWidth: 1.75,
                                        color: reader.paper.ink.opacity(0.85), label: "目录")
                                }
                                .buttonStyle(NoctuaCircleIconButtonStyle())
                                .help("查看完整目录")
                            }
                            .padding(.top, 20)
                        }
                        .frame(maxWidth: .infinity)

                        ScrollView {
                            VStack(alignment: .leading, spacing: 24) {
                                VStack(alignment: .leading, spacing: 14) {
                                    Text(reader.book.synopsis == nil ? "开篇试读" : "内容简介")
                                        .font(.system(size: 12.5, weight: .semibold))
                                        .foregroundStyle(reader.paper.ink.opacity(0.55))
                                    Text(reader.book.synopsis ?? excerpt)
                                        .font(.system(size: geo.size.width < 820 ? 15 : 16.5))
                                        .lineSpacing(geo.size.height < 610 ? 6 : 9)
                                        .textSelection(.enabled)
                                }

                                if !reader.toc.isEmpty {
                                    VStack(alignment: .leading, spacing: 8) {
                                        HStack {
                                            Text("章节目录")
                                                .font(.system(size: 12.5, weight: .semibold))
                                                .foregroundStyle(reader.paper.ink.opacity(0.55))
                                            Spacer()
                                            if reader.toc.count > 4 {
                                                Button("全部 \(reader.toc.count) 章") {
                                                    reader.openPanel(.toc)
                                                }
                                                .buttonStyle(.plain)
                                                .font(.caption)
                                                .foregroundStyle(Color.jadeInk)
                                            }
                                        }
                                        VStack(spacing: 4) {
                                            ForEach(reader.toc.prefix(4)) { item in
                                                Button {
                                                    reader.go(Locator(chapterIndex: item.id))
                                                } label: {
                                                    HStack(spacing: 10) {
                                                        Text(String(format: "%02d", item.id + 1))
                                                            .font(.caption.monospacedDigit())
                                                            .foregroundStyle(reader.paper.ink.opacity(0.42))
                                                            .frame(width: 22, alignment: .leading)
                                                        Text(item.title)
                                                            .font(.system(size: 13.5, weight: .medium))
                                                            .lineLimit(1)
                                                        Spacer()
                                                        if let words = item.wordCount, words > 0 {
                                                            Text("\(words) 字")
                                                                .font(.caption2.monospacedDigit())
                                                                .foregroundStyle(reader.paper.ink.opacity(0.42))
                                                        }
                                                        NoctuaIcon(
                                                            name: .chevronRight, size: 12, strokeWidth: 1.7,
                                                            color: reader.paper.ink.opacity(0.38))
                                                    }
                                                    .padding(.horizontal, 12)
                                                    .frame(height: 36)
                                                    .background(
                                                        reader.paper.ink.opacity(reader.paper.dark ? 0.045 : 0.035),
                                                        in: RoundedRectangle(cornerRadius: 8)
                                                    )
                                                    .overlay(
                                                        RoundedRectangle(cornerRadius: 8)
                                                            .strokeBorder(reader.paper.ink.opacity(0.07), lineWidth: 0.75)
                                                    )
                                                    .contentShape(RoundedRectangle(cornerRadius: 8))
                                                }
                                                .buttonStyle(.plain)
                                            }
                                        }
                                    }
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                        .scrollBounceBehavior(.basedOnSize)
                        .frame(maxWidth: .infinity)
                    }
                    .padding(.horizontal, edge)
                    .padding(.top, geo.size.height * 0.09)
                    .padding(.bottom, 48)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                .foregroundStyle(reader.paper.ink)
                .simultaneousGesture(
                    DragGesture(minimumDistance: 50).onEnded {
                        if abs($0.translation.width) > abs($0.translation.height) { reader.begin() }
                    }
                )
                .task(id: reader.book.id) {
                    guard reader.book.synopsis == nil else { return }
                    do {
                        let first = try await reader.api.chapter(reader.book.id, 0)
                        excerpt = String((first.text ?? reader.chapterName).prefix(320))
                    } catch { excerpt = reader.chapterName }
                }
            }
        }
    }
#endif
