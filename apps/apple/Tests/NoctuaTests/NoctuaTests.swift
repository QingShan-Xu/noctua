import Foundation
import SwiftUI
import Testing

@testable import Noctua

@Test func opticalPairs() {
    let expected = [
        (0xfdfdfb, 0x1a1a1a), (0xf5f1e8, 0x23201b), (0xe3f0e3, 0x1e2a20), (0x252629, 0xcfcfd4),
        (0, 0xc4c4c8),
    ]
    #expect(Paper.allCases.count == expected.count)
    for (paper, pair) in zip(Paper.allCases, expected) {
        #expect(paper.colors.0 == pair.0)
        #expect(paper.colors.1 == pair.1)
    }
}
@Test func coordinateSpace() {
    let s = "月🌕e\u{301}。江上清风！\n下一段。"
    let spot = s.span(at: 6)
    #expect(spot == 5..<10)
    #expect(s.slice(spot) == "江上清风！")
    #expect(s.slice(s.span(at: 2, paragraph: true)) == "月🌕e\u{301}。江上清风！")
    #expect(s.slice(0..<4) == "月🌕e\u{301}")
    #expect(s.span(at: 99).isEmpty)
}
@Test(arguments: ["单栏", "双栏", "滚动", "竖排"])
func pagination(mode: String) throws {
    var style = Typography()
    if mode == "竖排" { style.face = mode } else { style.mode = mode }
    let original = String(repeating: "清风徐来，水波不兴。月🌕e\u{301} and two words.\n", count: 80)
    let bounds = CGSize(width: 1050, height: 645)
    let pages = Pages(text: original, size: bounds, style: style)
    #expect(pages.leaves.count > 1)
    let flattened = pages.leaves.flatMap(\.runs)
    #expect(flattened.map(\.text).joined() == original.replacingOccurrences(of: "\n", with: ""))
    for run in flattened {
        #expect(run.frame.maxY <= bounds.height + 1)
        #expect(run.frame.minY >= 0)
        #expect(run.frame.minX >= 0 && run.frame.maxX < bounds.width)
        #expect(original.slice(run.range) == run.text)
        #expect(run.rect(run.range) != nil)
    }
    for (index, leaf) in pages.leaves.enumerated() {
        #expect(pages.page(at: leaf.start) == index)
        #expect(pages.page(at: leaf.end - 1) == index)
    }
    if mode == "双栏" {
        #expect(pages.leaves[0].runs.contains { $0.origin.x > bounds.width / 2 })
    } else if mode == "竖排" {
        #expect(flattened[0].origin.x > pages.leaves[0].runs.last!.origin.x)
    }
}
@Test func serverCredentialsStayOnTrustedTransport() throws {
    for address in [
        "http://reader.example", "https://user@reader.example", "https://reader.example/?query",
        "file:book", "",
    ] {
        #expect(throws: ServiceError.self) { try NoctuaAPI(address: address, token: "fixture") }
    }
    let api = try NoctuaAPI(address: "https://reader.example/prefix", token: "")
    #expect(api.base.path == "/prefix")
}
@Test func decodesOmittedFields() throws {
    let input = Data(
        #"{"id":"test","title":"Book","updated_at":2,"progress":{"locator":{"chapter_index":0},"percent":0}}"#
            .utf8)
    let book = try NoctuaAPI.decode(Book.self, input)
    #expect(book.progress?.locator.offset == 0)
    #expect(book.authors == nil)
}
@Test func bundledTexts() throws {
    for (edition, count) in zip(Edition.all, [61, 1, 3]) {
        let text = try edition.text()
        #expect(text.split(separator: "\n").filter { $0.hasPrefix("# ") }.count == count)
    }
}

#if os(macOS)
    @Test @MainActor func quoteExportUsesRetinaScale() throws {
        let book = Book(id: "test", title: "Book")
        for paper in [Paper.white, .sage, .night] {
            let card = QuotePrint(
                quote: "水光接天。", book: book, date: Date(timeIntervalSince1970: 0), paper: paper)
            let data = try png(card, scale: 2)
            let source = try #require(CGImageSourceCreateWithData(data as CFData, nil))
            let image = try #require(CGImageSourceCreateImageAtIndex(source, 0, nil))
            #expect(image.width == 832)
            #expect(image.height == 982)
        }
    }

    @Test(
        .enabled(
            if: GoCoreManager.binary("noctua-tools") != nil && GoCoreManager.binary("noctua-core") != nil,
            "Run scripts/build-app.sh to include Go integration."))
    @MainActor func realCore() async throws {
        let core = GoCoreManager()
        let api = try await core.connect(ServerSettings(), capture: true)
        defer { core.stop() }
        try await Edition.seed(api, core: core)
        try await Edition.seed(api, core: core)
        let books = try await api.books()
        #expect(books.count == 3)
        let shelf = try #require(try NoctuaAPI.decode([Shelf].self, await core.tool("list")).first)
        #expect(shelf.name == "文学经典")
        #expect(books.allSatisfy { $0.collections == [shelf.id] && $0.coverHash != nil })
        let book = try #require(books.first { $0.title == "东坡文选" })
        let toc = try await api.toc(book.id)
        #expect(toc.map(\.title) == ["赤壁赋", "记承天寺夜游", "超然台记"])
        let chapter = try await api.chapter(book.id, 0)
        #expect(chapter.text?.contains("清风徐来") == true)
        let point = Locator(chapterIndex: 0, charOffset: 22)
        _ = try await api.save(Position(locator: point, percent: 2), book: book.id)
        let modified = try await api.books()
        #expect(modified.first { $0.id == book.id }?.progress?.locator.offset == 22)
        var mark = try await api.save(
            Annotation(
                bookId: book.id, kind: "highlight", locator: point, styleColor: "sage", styleMode: "wave",
                selectedText: "清风徐来"))
        mark.styleMode = "underline"
        _ = try await api.save(mark)
        let notes = try await api.notes()
        #expect(notes.count == 1)
        #expect(notes.first?.styleMode == "underline")
        let hits = try await api.search("清风", book: book.id)
        #expect(hits.contains { $0.kind == "passage" })
        #expect(hits.contains { $0.kind == "annotation" })
        let stats = try await api.stats()
        #expect(stats.annotationCount == 1)
        let data = try await api.request("api/v1/thoughts/export", query: ["format": "md"])
        #expect(String(decoding: data, as: UTF8.self).contains("清风徐来"))
        for feed in ["opds", "opds/v2"] {
            let response = try await api.request(feed)
            #expect(!response.isEmpty)
        }
        let result: PreviewResult = try await api.send(
            "purify/preview", Rule(pattern: "foo", replacement: "bar", text: "foo"))
        #expect(result.after == "bar")
        let imported = try await api.upload(Data("A quiet first sentence.".utf8), name: "Example.txt")
        let converted: Book = try await api.send(
            "books/" + imported.id + "/convert", [String: String]())
        #expect(converted.files?.contains { $0.format == "EPUB" } == true)
        let url = try #require(core.directory)
        let vault = url.appending(path: "vault")
        try await core.tool("sync", ["backend": "Obsidian", "endpoint": vault.path])
        let content = try String(
            contentsOf: vault.appending(path: "Noctua-" + book.id + ".md"), encoding: .utf8)
        #expect(content.contains("清风徐来"))
        let _: Entry = try await api.send(
            "sources", ["kind": "rss", "base_url": "https://news.example", "name": "Fixture"])
        let sourceData = Data(
            #"[{"bookSourceName":"Example","bookSourceUrl":"https://reader.example"}]"#.utf8)
        _ = try await api.request("api/v1/sources/import-legado", "POST", body: sourceData)
        let sources: [Entry] = try await api.get("sources")
        #expect(sources.count == 2)
        let _: Entry = try await api.send(
            "purify", Rule(name: "Fixture", pattern: "foo", replacement: "bar"))
        let rules: [Entry] = try await api.get("purify")
        #expect(rules.count == 1)
        for action in AIAction.allCases {
            do {
                _ = try await api.ai(
                    action, book: book.id, through: Locator(chapterIndex: 0, charOffset: 0), question: "test",
                    selection: "test")
                Issue.record("The empty reading boundary must be rejected.")
            } catch let error as ServiceError {
                #expect(error.message.contains("422"))
            }
        }
        let library = Library()
        library.capture = url
        let session = Reader(book: book, toc: toc, api: api, library: library)
        try await session.load(Locator(chapterIndex: 0))
        session.reflow(CGSize(width: 840, height: 610))
        session.turn(1)
        let offset = session.offset
        #expect(offset > 0)
        session.style.size = 25
        #expect(session.offset == offset)
        session.select(session.text.span(at: offset), y: 130)
        for (style, color) in [(Stroke.multiply, Highlight.amber), (.underline, .rose), (.wave, .sky)] {
            session.stroke = style
            session.color = color
            session.saveMark()
        }
        await session.finish()
        let persisted = try await api.notes()
        #expect(persisted.count == 2)
        #expect(persisted.first?.styleMode == "wave")
        #expect(persisted.first?.styleColor == "sky")
        let final = try await api.books()
        #expect(final.first { $0.id == book.id }?.progress?.locator.offset == offset)
        #expect(library.message == nil)
        core.stop()
        #expect(!FileManager.default.fileExists(atPath: url.path))
    }
#endif

#if os(macOS)
    @Test func desktopSurfaces() {
        let pairs = [
            (0xF4F5F7, 0xFFFFFF), (0xECE6DA, 0xF7F3EA), (0xD7E7D7, 0xE6F2E6),
            (0x1F2024, 0x26272B), (0x18181A, 0x121214),
        ]
        #expect(Paper.allCases.count == pairs.count)
        for (paper, expected) in zip(Paper.allCases, pairs) {
            #expect(paper.desktopColors.desk == expected.0)
            #expect(paper.desktopColors.sheet == expected.1)
        }
    }

    @Test func desktopLayoutCycle() {
        var style = Typography()
        #expect(style.dual(at: 667))
        #expect(!style.dual(at: 410))
        style.nextLayout()
        #expect(style.scrolling)
        style.nextLayout()
        #expect(style.vertical && !style.scrolling)
        style.nextLayout()
        #expect(style.dual(at: 1029))
    }

    @Test(arguments: [
        CGSize(width: 667, height: 523), CGSize(width: 1029, height: 708),
        CGSize(width: 1250, height: 940),
    ])
    func desktopSpreadBounds(size: CGSize) throws {
        let text = try Edition.all[2].text()
        for margin in [0, 1, 2] {
            var style = Typography()
            style.margin = margin
            let pages = Pages(text: text, size: size, style: style)
            let first = try #require(pages.leaves.first)
            let right = try #require(first.runs.first { $0.origin.x > size.width / 2 })
            let left = try #require(first.runs.first)
            #expect(left.origin.y == right.origin.y)
            #expect(
                first.hit(.init(x: right.frame.midX, y: right.frame.midY)).map(right.range.contains) == true
            )
            for line in pages.leaves.flatMap(\.runs) {
                #expect(line.frame.minY > 55)
                #expect(line.frame.maxY < size.height - 55)
                #expect(line.frame.maxX < size.width / 2 - 8 || line.frame.minX > size.width / 2 + 8)
            }
        }
    }
#endif
