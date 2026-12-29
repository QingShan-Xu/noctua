import ImageIO
import SwiftUI
import UniformTypeIdentifiers

#if os(macOS)
    import AppKit
#endif

extension Color {
    init(hex: Int) {
        self.init(
            .sRGB, red: Double(hex >> 16 & 255) / 255, green: Double(hex >> 8 & 255) / 255,
            blue: Double(hex & 255) / 255)
    }
    #if os(macOS)
        static let jade = Color(
            nsColor: NSColor(name: nil) { appearance in
                if appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua {
                    return NSColor(srgbRed: 0x00 / 255.0, green: 0x99 / 255.0, blue: 0xFF / 255.0, alpha: 1)
                }
                return NSColor(srgbRed: 0x00 / 255.0, green: 0x7A / 255.0, blue: 0xFF / 255.0, alpha: 1)
            })
        static let jadeInk = Color(
            nsColor: NSColor(name: nil) { appearance in
                if appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua {
                    return NSColor(srgbRed: 0x33 / 255.0, green: 0xAD / 255.0, blue: 0xFF / 255.0, alpha: 1)
                }
                return NSColor(srgbRed: 0x00 / 255.0, green: 0x70 / 255.0, blue: 0xEB / 255.0, alpha: 1)
            })
    #else
        static let jade = Color(hex: 0x0088FF)
        static let jadeInk = Color(hex: 0x0088FF)
    #endif
}

extension Book {
    var ambient: Color {
        if title == "东坡文选" && author == "苏轼" { return Color(hex: 0x649587) }
        if let ambientColor,
            let rgb = Int(ambientColor.trimmingCharacters(in: CharacterSet(charactersIn: "#")), radix: 16)
        {
            return Color(hex: rgb)
        }
        return .jade
    }

    var primaryFormat: String {
        files?.first?.format.uppercased() ?? "EPUB"
    }

    var formats: [String] {
        var seen = Set<String>()
        return (files ?? []).map { $0.format.uppercased() }.filter { seen.insert($0).inserted }
    }

    var synopsis: String? {
        if let text = description, !text.isEmpty { return text }
        switch (title, author) {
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

@MainActor
func png<V: View>(_ view: V, scale: CGFloat) throws -> Data {
    let renderer = ImageRenderer(content: view)
    renderer.scale = scale
    let data = NSMutableData()
    guard let image = renderer.cgImage,
        let destination = CGImageDestinationCreateWithData(data, UTType.png.identifier as CFString, 1, nil)
    else { throw ServiceError("图像生成失败") }
    CGImageDestinationAddImage(destination, image, nil)
    guard CGImageDestinationFinalize(destination) else { throw ServiceError("图像写入失败") }
    return data as Data
}

struct Edition: Sendable {
    let file, name, author, language: String
    // Public domain texts. English text from the plain-text transcription of edition 1342.
    static let all = [
        Edition(file: "austen", name: "Pride and Prejudice", author: "Jane Austen", language: "en"),
        Edition(file: "wander", name: "逍遥游", author: "庄子", language: "zh"),
        Edition(file: "dongpo", name: "东坡文选", author: "苏轼", language: "zh"),
    ]

    func text() throws -> String {
        let path = "Books/\(file).txt"
        if let local = Bundle.main.resourceURL?.appending(path: path),
            FileManager.default.fileExists(atPath: local.path)
        {
            return try String(contentsOf: local, encoding: .utf8)
        }
        guard let resource = Bundle.module.url(forResource: file, withExtension: "txt", subdirectory: "Books")
        else { throw ServiceError("找不到初始书籍。") }
        return try String(contentsOf: resource, encoding: .utf8)
    }

    @MainActor
    static func seed(_ api: NoctuaAPI, core: GoCoreManager) async throws {
        guard let directory = core.directory else { return }
        let marker = directory.appending(path: "editions-ready")
        if FileManager.default.fileExists(atPath: marker.path) { return }
        let existing = try await api.books()
        let pending = directory.appending(path: "editions-pending")
        if existing.isEmpty || FileManager.default.fileExists(atPath: pending.path) {
            try Data().write(to: pending)
            var shelf: Shelf?
            if core.hasTools {
                let groups = try NoctuaAPI.decode([Shelf].self, await core.tool("list"))
                shelf = groups.first { $0.name == "文学经典" }
                if shelf == nil {
                    shelf = try NoctuaAPI.decode(Shelf.self, await core.tool("create", ["name": "文学经典"]))
                }
            }
            for edition in all {
                let book: Book
                if let match = existing.first(where: { $0.title == edition.name && $0.author == edition.author }) {
                    book = match
                } else if core.hasTools {
                    let cover = try png(Jacket(edition: edition).frame(width: 300, height: 450), scale: 3)
                    let data = try await core.tool(
                        "edition",
                        [
                            "name": edition.name, "author": edition.author, "language": edition.language,
                            "text": try edition.text(), "cover": cover.base64EncodedString(),
                        ])
                    book = try await api.upload(data, name: edition.file + ".epub")
                } else {
                    // A standalone development server can still import a structured text edition.
                    let lines = try edition.text().split(separator: "\n").map { line in
                        line.hasPrefix("# ") ? "<h1>\(line.dropFirst(2))</h1>" : "<p>\(line)</p>"
                    }
                    let html =
                        "<html><head><title>\(edition.name)</title><meta name=\"author\" content=\"\(edition.author)\"></head><body>"
                        + lines.joined() + "</body></html>"
                    let upload = try await api.upload(Data(html.utf8), name: edition.file + ".html")
                    book = try await api.send("books/" + upload.id, ["tags": ["文学经典"]], method: "PATCH")
                }
                if let shelf { try await core.tool("add", ["collection": shelf.id, "book": book.id]) }
            }
            try FileManager.default.removeItem(at: pending)
        }
        try Data().write(to: marker)
    }
}

// Original jackets use a 300 × 450 point printing grid. The same artwork travels
// with the EPUB, so the catalog and exported files share the cover.
struct Jacket: View {
    let edition: Edition
    var body: some View {
        Canvas { gc, size in
            gc.scaleBy(x: size.width / 300, y: size.height / 450)
            if edition.file == "austen" { garden(&gc) } else { landscape(&gc, moon: edition.file == "wander") }
        }
        .accessibilityLabel(edition.name)
    }

    private func landscape(_ gc: inout GraphicsContext, moon: Bool) {
        let cream = Color(hex: 0xf7efd9)
        let ink = Color(hex: moon ? 0xe7c891 : 0x172f30)
        let sky =
            moon
            ? [Color(hex: 0x101f3c), Color(hex: 0x33577a), Color(hex: 0x91abb2)]
            : [Color(hex: 0xf7f3e7), Color(hex: 0xe1e3d5), Color(hex: 0x92aaa1)]
        gc.fill(
            Path(CGRect(x: 0, y: 0, width: 300, height: 450)),
            with: .linearGradient(Gradient(colors: sky), startPoint: .zero, endPoint: CGPoint(x: 0, y: 450)))
        let disc = moon ? CGRect(x: 130, y: 80, width: 115, height: 115) : CGRect(x: 59, y: 150, width: 46, height: 46)
        gc.fill(Path(ellipseIn: disc), with: .color(moon ? Color(hex: 0xf1d8a9) : Color(hex: 0xc0533e)))
        if moon {
            for i in 0..<80 {
                let x = CGFloat((i * 47) % 298)
                let y = CGFloat((i * i * 13) % 276)
                gc.fill(Path(ellipseIn: CGRect(x: x, y: y, width: 1.4, height: 1.4)), with: .color(cream.opacity(0.5)))
            }
            for i in 0..<32 {
                var line = Path()
                for x in 0...150 {
                    let y =
                        310 + Double(i) * 5.6 + sin(Double(x) / 25 + Double(i) * 0.09) * 22 + cos(Double(x) / 12) * 6
                    let pt = CGPoint(x: Double(x) * 2, y: y)
                    if x == 0 { line.move(to: pt) } else { line.addLine(to: pt) }
                }
                line.addLine(to: CGPoint(x: 300, y: 460))
                line.addLine(to: CGPoint(x: 0, y: 460))
                gc.fill(line, with: .color(Color(hex: 0x152c4b)))
                gc.stroke(line, with: .color(ink.opacity(0.77)), lineWidth: 0.85)
            }
            var wing = Path()
            wing.move(to: .init(x: 35, y: 272))
            wing.addQuadCurve(to: .init(x: 154, y: 212), control: .init(x: 99, y: 263))
            wing.addQuadCurve(to: .init(x: 271, y: 121), control: .init(x: 199, y: 197))
            wing.addQuadCurve(to: .init(x: 164, y: 222), control: .init(x: 247, y: 204))
            wing.addQuadCurve(to: .init(x: 113, y: 249), control: .init(x: 144, y: 240))
            wing.addQuadCurve(to: .init(x: 127, y: 233), control: .init(x: 131, y: 240))
            wing.closeSubpath()
            gc.fill(wing, with: .color(Color(hex: 0x0b1d32)))
        } else {
            let hills = [0x9eb4a8, 0x789992, 0x467570, 0x204f4e, 0x123b3b]
            for (i, color) in hills.enumerated() {
                let right = i % 2 == 0
                var p = Path()
                p.move(to: CGPoint(x: 0, y: 450))
                for x in 0...300 {
                    let f = Double(right ? 300 - x : x) / 300
                    let j = Double(i)
                    let rim = sin(f * 13 + j) * 14 + cos(f * 33 + j) * 6 + sin(f * 72) * 3 + sin(f * 470) * 1.9
                    let y = 196 + j * 36 + f * 122 + rim
                    p.addLine(to: CGPoint(x: Double(x), y: y))
                }
                p.addLine(to: CGPoint(x: 300, y: 450))
                gc.fill(
                    p,
                    with: .linearGradient(
                        Gradient(colors: [Color(hex: color), i < 3 ? cream.opacity(0.64) : Color(hex: color)]),
                        startPoint: .init(x: 0, y: 210 + 36 * i), endPoint: .init(x: 0, y: 297 + 36 * i)))
            }
            for i in 0...44 {
                let y = CGFloat(i) * 1.96 + 308
                let w = CGFloat((i * 17) % 65 + 6)
                gc.fill(
                    Path(CGRect(x: 175 - w / 2 + sin(CGFloat(i) * 3) * 35, y: y, width: w, height: 0.9)),
                    with: .color(cream.opacity(0.54)))
            }
            var boat = Path()
            boat.move(to: .init(x: 135, y: 357))
            boat.addQuadCurve(to: .init(x: 202, y: 354), control: .init(x: 166, y: 362))
            boat.addQuadCurve(to: .init(x: 135, y: 357), control: .init(x: 178, y: 374))
            gc.fill(boat, with: .color(ink))
            var sail = Path()
            sail.move(to: .init(x: 173, y: 352))
            sail.addLine(to: .init(x: 172, y: 313))
            sail.addQuadCurve(to: .init(x: 149, y: 353), control: .init(x: 152, y: 325))
            sail.closeSubpath()
            gc.fill(sail, with: .color(cream))
            gc.stroke(Path(CGRect(x: 173, y: 311, width: 0.65, height: 48)), with: .color(ink), lineWidth: 0.9)
        }
        let x: CGFloat = moon ? 60 : 236
        for (i, c) in edition.name.enumerated() {
            gc.draw(
                Text(String(c)).font(.custom("Songti SC Bold", size: 43)).foregroundColor(ink),
                at: CGPoint(x: x, y: 63 + CGFloat(i) * 47))
        }
        let ax = x + (moon ? 40 : -40)
        for (i, c) in edition.author.enumerated() {
            gc.draw(
                Text(String(c)).font(.custom("Songti SC", size: 17)).foregroundColor(ink),
                at: CGPoint(x: ax, y: 53 + CGFloat(i) * 21))
        }
        gc.fill(
            Path(roundedRect: CGRect(x: ax - 8, y: 95, width: 16, height: 18), cornerRadius: 2),
            with: .color(Color(hex: 0xb04432)))
        gc.draw(Text("集").font(.custom("Songti SC", size: 13)).foregroundColor(cream), at: CGPoint(x: ax, y: 104))
        let caption = moon ? "FREE AND EASY WANDERING" : "SELECTED PROSE OF SU SHI"
        gc.draw(
            Text(caption).font(.custom("Baskerville", size: 10)).tracking(2).foregroundColor(cream),
            at: .init(x: 150, y: 419))
    }

    private func garden(_ gc: inout GraphicsContext) {
        let gold = Color(hex: 0xe7c28c)
        let ivory = Color(hex: 0xffeed5)
        gc.fill(Path(CGRect(x: 0, y: 0, width: 300, height: 450)), with: .color(Color(hex: 0x602938)))
        for inset in [13.0, 18.0] {
            gc.stroke(
                Path(CGRect(x: inset, y: inset, width: 300 - inset * 2, height: 450 - inset * 2)), with: .color(gold),
                lineWidth: 1)
        }
        for bottom in [false, true] {
            var garden = gc
            if bottom {
                garden.translateBy(x: 300, y: 450)
                garden.rotate(by: .degrees(180))
            }
            for mirror in [false, true] {
                var stem = garden
                if mirror {
                    stem.translateBy(x: 300, y: 0)
                    stem.scaleBy(x: -1, y: 1)
                }
                var branch = Path()
                branch.move(to: CGPoint(x: 24, y: 150))
                branch.addQuadCurve(to: .init(x: 153, y: 31), control: .init(x: 41, y: 41))
                stem.stroke(branch, with: .color(gold), lineWidth: 1.6)
                for i in 0...14 {
                    let t = Double(i) / 14
                    let a = 1 - t
                    var bud = stem
                    bud.translateBy(x: 24 * a * a + 82 * t * a + 153 * t * t, y: 150 * a * a + 82 * t * a + 31 * t * t)
                    bud.rotate(by: .degrees(t * 68 - 68 + (i % 2 == 0 ? -58 : 58)))
                    var leaf = Path()
                    leaf.move(to: .zero)
                    leaf.addQuadCurve(to: .init(x: 27, y: 0), control: .init(x: 13, y: -11))
                    leaf.addQuadCurve(to: .zero, control: .init(x: 14, y: 8))
                    bud.fill(leaf, with: .color(i % 2 == 0 ? gold : Color(hex: 0xa4ae83)))
                }
                for (x, y) in [(71, 75), (111, 67), (48, 124)] {
                    var flower = stem
                    flower.translateBy(x: CGFloat(x), y: CGFloat(y))
                    for _ in 0..<6 {
                        flower.rotate(by: .degrees(60))
                        flower.fill(
                            Path(ellipseIn: CGRect(x: -6, y: -17, width: 12, height: 17)),
                            with: .color(Color(hex: 0xe8a394)))
                    }
                    flower.fill(Path(ellipseIn: CGRect(x: -4, y: -4, width: 8, height: 8)), with: .color(ivory))
                }
            }
        }
        for (text, y, size) in [
            ("Pride", 158.0, 54.0), ("and", 201, 31), ("Prejudice", 245, 51), ("JANE AUSTEN", 303, 16),
        ] {
            gc.draw(
                Text(text).font(.custom(text == "and" ? "Baskerville-Italic" : "Baskerville", size: size))
                    .tracking(size == 16 ? 3 : 0).foregroundColor(text == "and" ? gold : ivory),
                at: CGPoint(x: 150, y: y))
        }
    }
}
