import AVFoundation
import SwiftUI

enum Panel: String, CaseIterable {
    case toc = "目录"
    case ask = "AI 问书"
    case notes = "笔记"
    case progress = "进度"
    case paper = "纸面"
    case type = "排版"
    var icon: String {
        switch self {
        case .toc: "line.3.horizontal"
        case .ask: "sparkles"
        case .notes: "square.and.pencil"
        case .progress: "circle.lefthalf.filled"
        case .paper: "sun.max"
        case .type: "textformat.size"
        }
    }
}
enum ReaderSheet: String, Identifiable {
    case note, quote, ask, dictionary
    var id: String { rawValue }
}

@MainActor @Observable
final class Reader {
    let book: Book
    let toc: [Chapter]
    let api: NoctuaAPI
    unowned let library: Library
    var title = true
    var hud = false
    var inspector = false
    var panel: Panel?
    var sheet: ReaderSheet?
    var paper = Paper.white {
        didSet {
            if library.capture == nil { UserDefaults.standard.set(paper.rawValue, forKey: "paper") }
        }
    }
    var style = Typography() {
        didSet {
            if library.capture == nil {
                UserDefaults.standard.set(try? JSONEncoder().encode(style), forKey: "typography")
            }
            reflow(pages.size)
        }
    }
    var dim = 0.0
    var warmth = 0.0
    var chapter = 0
    var text = ""
    var pages = Pages()
    var page = 0
    var offset = 0
    var scrollTarget = 0
    private var scrollEnd: Int?
    var anchor: Locator?
    var selection: Range<Int>?
    var menuY: CGFloat = 0
    var menuX: CGFloat = 0
    var editing = false
    var previewingQuote = false
    var color = Highlight.amber
    var stroke = Stroke.multiply
    var question = ""
    var speaking = false
    var paused = false
    var started: Date?
    private var revision = 0
    private var writes: Task<Void, Never>?
    private var locationWrite: Task<Void, Never>?
    private let speaker = AVSpeechSynthesizer()

    init(book: Book, toc: [Chapter], api: NoctuaAPI, library: Library) {
        self.book = book
        self.toc = toc
        self.api = api
        self.library = library
        if library.capture == nil {
            paper = Paper(rawValue: UserDefaults.standard.string(forKey: "paper") ?? "") ?? .white
            if let data = UserDefaults.standard.data(forKey: "typography"),
                let saved = try? JSONDecoder().decode(Typography.self, from: data)
            {
                style = saved
            }
        }
        anchor = book.progress?.locator
    }
    var chapterName: String { toc[chapter].title }
    var runningTitle: String {
        if chapterName.hasPrefix("第") || chapterName.lowercased().hasPrefix("chapter") {
            return chapterName
        }
        return "第 \(chapter + 1) 章 · " + chapterName
    }
    func showTitle() {
        stopSpeaking()
        panel = nil
        hud = false
        clearSelection()
        title = true
    }
    func openPanel(_ item: Panel) {
        clearSelection()
        if panel == item {
            panel = nil
            return
        }
        if item == .ask { question = "" }
        panel = item
    }
    func beginIfNeeded() async throws {
        if title {
            try await load(
                started == nil ? book.progress?.locator ?? Locator(chapterIndex: 0) : position.locator)
        }
    }
    func cycleLayout() {
        clearSelection()
        panel = nil
        var next = style
        next.nextLayout()
        style = next
    }
    var notes: [Annotation] { library.notes.filter { $0.bookId == book.id } }
    var currentNotes: [Annotation] { notes.filter { $0.locator.chapterIndex == chapter } }
    var selected: String { selection.map { text.slice($0) } ?? "" }
    var leaf: Leaf { pages.leaves[page] }
    var position: Position {
        let local = min(1, Double(offset) / Double(max(1, text.unicodeScalars.count)))
        let total = (Double(chapter) + local) / Double(toc.count)
        return Position(
            locator: Locator(
                chapterIndex: chapter, charOffset: offset, progression: local, totalProgression: total),
            percent: total * 100)
    }
    var visibleEnd: Locator {
        Locator(
            chapterIndex: chapter,
            charOffset: min(
                text.unicodeScalars.count, max(scrollEnd ?? leaf.end, selection?.upperBound ?? 0)))
    }
    var bookmark: Annotation? {
        currentNotes.first { $0.kind == "bookmark" && pages.page(at: $0.locator.offset) == page }
    }

    func load(_ locator: Locator, last: Bool = false) async throws {
        let index = locator.chapterIndex
        guard toc.indices.contains(index) else { throw ServiceError("找不到章节。") }
        revision += 1
        let current = revision
        let content = try await api.chapter(book.id, index)
        guard revision == current else { return }
        chapter = index
        text = content.text ?? ""
        offset = min(text.unicodeScalars.count, locator.offset)
        if let progress = locator.progression, locator.charOffset == nil {
            offset = Int(min(1, max(0, progress)) * Double(text.unicodeScalars.count))
        }
        title = false
        if started == nil { started = Date() }
        stopSpeaking()
        clearSelection()
        panel = nil
        reflow(pages.size)
        if last {
            page = pages.leaves.count - 1
            offset = leaf.start
            requestScroll()
        }
        saveProgress()
    }
    func begin() {
        library.perform { [self] in try await beginIfNeeded() }
    }
    func reflow(_ size: CGSize) {
        guard size.width > 30 && size.height > 100 else { return }
        pages = Pages(text: text, size: size, style: style)
        page = pages.page(at: offset)
        requestScroll()
    }
    func go(_ locator: Locator, keepAnchor: Bool = true) {
        if keepAnchor && !title { anchor = position.locator }
        if locator.chapterIndex == chapter, !title, locator.charOffset != nil {
            offset = min(locator.offset, text.unicodeScalars.count)
            page = pages.page(at: offset)
            requestScroll()
            clearSelection()
            panel = nil
            saveProgress()
        } else {
            library.perform { [self] in try await load(locator) }
        }
    }
    private func requestScroll() {
        scrollEnd = nil
        if style.scrolling { scrollTarget += 1 }
    }
    var scrollY: CGFloat {
        let y = leaf.runs.last(where: { $0.range.lowerBound <= offset })?.origin.y ?? 0
        return CGFloat(page) * pages.size.height + y
    }
    func scrolled(to y: CGFloat) {
        guard style.scrolling, pages.size.height > 0, y.isFinite else { return }
        let height = pages.size.height
        let i = min(pages.leaves.count - 1, max(0, Int(y / height)))
        let local = y - CGFloat(i) * height
        let start =
            pages.leaves[i].runs.last(where: { $0.origin.y <= local })?.range.lowerBound
            ?? pages.leaves[i].start
        #if os(macOS)
            let endY = y + height
        #else
            let endY = max(0, y + height - 68)
        #endif
        let endPage = min(pages.leaves.count - 1, Int(endY / height))
        let rows = pages.leaves[endPage].runs
        scrollEnd =
            rows.last(where: { $0.frame.maxY <= endY - CGFloat(endPage) * height })?.range.upperBound
            ?? pages.leaves[endPage].start
        if start != offset {
            clearSelection()
            page = i
            offset = start
            saveProgress()
        }
    }
    func jump(_ value: Double) {
        let spot = min(Double(toc.count), max(0, value / 100 * Double(toc.count)))
        let index = min(toc.count - 1, Int(spot))
        go(Locator(chapterIndex: index, progression: spot - Double(index)))
    }
    func selectPage(_ index: Int) {
        guard pages.leaves.indices.contains(index), index != page else { return }
        clearSelection()
        page = index
        offset = leaf.start
        requestScroll()
        saveProgress()
    }
    func turn(_ direction: Int) {
        if panel != nil { return }
        if title {
            if direction > 0 { begin() }
            return
        }
        if pages.leaves.indices.contains(page + direction) {
            selectPage(page + direction)
        } else if toc.indices.contains(chapter + direction) {
            let next = Locator(chapterIndex: chapter + direction)
            library.perform { [self] in try await load(next, last: direction < 0) }
        } else if direction < 0 {
            showTitle()
        } else {
            offset = text.unicodeScalars.count
            saveProgress()
            #if os(macOS)
                panel = .progress
            #else
                hud = true
            #endif
        }
    }
    func escape() {
        if sheet != nil {
            sheet = nil
        } else if selection != nil {
            clearSelection()
        } else if panel != nil {
            panel = nil
        } else if inspector {
            inspector = false
        } else if hud {
            hud = false
        } else {
            Task { await library.close() }
        }
    }

    func saveProgress() {
        let value = position
        let previous = locationWrite
        locationWrite = Task { [self] in
            await previous?.value
            do {
                let saved = try await api.save(value, book: book.id)
                if let i = library.books.firstIndex(where: { $0.id == book.id }) {
                    library.books[i].progress = saved
                }
            } catch { library.message = error.localizedDescription }
        }
    }
    func finish() async {
        revision += 1
        stopSpeaking()
        await locationWrite?.value
        await writes?.value
        if let started {
            self.started = nil
            do { try await api.record(book.id, since: started) } catch {
                library.message = error.localizedDescription
            }
        }
    }
    func clearSelection() {
        selection = nil
        editing = false
        previewingQuote = false
    }
    func select(_ range: Range<Int>, y: CGFloat) {
        guard !range.isEmpty else { return }
        selection = range
        editing = false
        hud = false
        let fragments = leaf.runs.filter { $0.range.overlaps(range) }
        if style.dual(at: pages.size.width), let run = fragments.first {
            menuX = pages.size.width * (run.origin.x < pages.size.width / 2 ? 0.265 : 0.735)
        } else {
            menuX = pages.size.width / 2
        }
        let top = style.scrolling ? y : fragments.first?.frame.minY ?? y
        let bottom = style.scrolling ? y : fragments.last?.frame.maxY ?? y
        menuY = top > pages.size.height - bottom ? top - 63 : bottom + 63
        if let mark = matching("highlight", range) {
            color = Highlight(rawValue: mark.styleColor ?? "") ?? .amber
            stroke = Stroke(rawValue: mark.styleMode ?? "") ?? .multiply
        }
    }
    func matching(_ kind: String, _ range: Range<Int>) -> Annotation? {
        currentNotes.first {
            $0.kind == kind && $0.locator.offset == range.lowerBound
                && $0.endLocator?.offset == range.upperBound
        }
    }
    func saveMark(_ kind: String = "highlight", note: String? = nil) {
        let range = kind == "bookmark" ? offset..<offset : (selection ?? 0..<0)
        guard kind == "bookmark" || !range.isEmpty else { return }
        let quote = kind == "bookmark" ? chapterName : text.slice(range)
        let start = Locator(
            chapterIndex: chapter, charOffset: range.lowerBound, quote: .init(exact: quote))
        let end = Locator(chapterIndex: chapter, charOffset: range.upperBound)
        var mark = Annotation(
            bookId: book.id, bookTitle: book.title, kind: kind, locator: start, endLocator: end,
            styleColor: color.rawValue,
            styleMode: stroke.rawValue, selectedText: quote, noteMarkdown: note)
        let previous = writes
        writes = Task { [self] in
            await previous?.value
            do {
                if kind == "highlight",
                    let old = library.notes.first(where: {
                        $0.bookId == book.id && $0.kind == kind && $0.locator.chapterIndex == start.chapterIndex
                            && $0.locator.offset == start.offset && $0.endLocator?.offset == end.offset
                    })
                {
                    mark.id = old.id
                }
                var saved = try await api.save(mark)
                saved.bookTitle = book.title
                library.notes.removeAll { $0.id == saved.id }
                library.notes.insert(saved, at: 0)
            } catch { library.message = error.localizedDescription }
        }
    }
    func flush() async { await writes?.value }
    func toggleBookmark() {
        if let bookmark {
            library.perform { [self] in
                _ = try await api.request("api/v1/annotations/" + bookmark.id, "DELETE")
                library.notes.removeAll { $0.id == bookmark.id }
            }
        } else {
            saveMark("bookmark")
        }
    }
    func speak() {
        stopSpeaking()
        let words = selection == nil ? text.slice(offset..<text.unicodeScalars.count) : selected
        let utterance = AVSpeechUtterance(string: words)
        utterance.voice = AVSpeechSynthesisVoice(
            language: words.unicodeScalars.contains(where: { $0.value >= 0x4e00 && $0.value <= 0x9fff })
                ? "zh-CN" : "en-US")
        speaker.speak(utterance)
        clearSelection()
        speaking = true
    }
    func pause() {
        if paused { _ = speaker.continueSpeaking() } else { _ = speaker.pauseSpeaking(at: .immediate) }
        paused.toggle()
    }
    func pollSpeech() { if !speaker.isSpeaking && !paused { speaking = false } }
    func stopSpeaking() {
        speaker.stopSpeaking(at: .immediate)
        speaking = false
        paused = false
    }
}
