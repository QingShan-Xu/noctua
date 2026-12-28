import CoreText
import SwiftUI

enum Paper: String, CaseIterable, Codable {
    case white = "晴空白"
    case ivory = "象牙黄"
    case sage = "松烟绿"
    case slate = "静谧灰"
    case night = "深邃黑"
    var colors: (Int, Int) {
        switch self {
        case .white: (0xFDFDFB, 0x1A1A1A)
        case .ivory: (0xF5F1E8, 0x23201B)
        case .sage: (0xE3F0E3, 0x1E2A20)
        case .slate: (0x252629, 0xCFCFD4)
        case .night: (0x000000, 0xC4C4C8)
        }
    }
    // The desk and the page form a pair. Mobile and exported quotes use the flat swatches.
    var desktopColors: (desk: Int, sheet: Int) {
        switch self {
        case .white: (0xF4F5F7, 0xFFFFFF)
        case .ivory: (0xECE6DA, 0xF7F3EA)
        case .sage: (0xD7E7D7, 0xE6F2E6)
        case .slate: (0x1F2024, 0x26272B)
        case .night: (0x18181A, 0x121214)
        }
    }
    var desk: Color { Color(hex: desktopColors.desk) }
    var sheet: Color { Color(hex: desktopColors.sheet) }
    var backdrop: Color { Color(hex: colors.0) }
    var ink: Color { Color(hex: colors.1) }
    var dark: Bool { self == .night || self == .slate }
}

enum Highlight: String, CaseIterable {
    case amber, rose, sage, sky, violet
    var label: String {
        switch self {
        case .amber: "琥珀"
        case .rose: "珊瑚"
        case .sage: "松绿"
        case .sky: "雾蓝"
        case .violet: "暮紫"
        }
    }
    var color: Color {
        switch self {
        case .amber: Color(hex: 0xe8ad45)
        case .rose: Color(hex: 0xe27e71)
        case .sage: Color(hex: 0x53a18b)
        case .sky: Color(hex: 0x74a5d8)
        case .violet: Color(hex: 0xa18ac9)
        }
    }
}
enum Stroke: String, CaseIterable {
    case multiply, underline, wave
    var label: String {
        switch self {
        case .multiply: "马克笔底色"
        case .underline: "实线下划线"
        case .wave: "波浪线"
        }
    }
    static func wavePath(width: CGFloat) -> Path {
        var path = Path()
        path.move(to: .zero)
        for x in stride(from: CGFloat.zero, to: width, by: 4) {
            let h: CGFloat = Int(x / 4).isMultiple(of: 2) ? 2.7 : -2.7
            path.addQuadCurve(to: .init(x: min(width, x + 4), y: 0), control: .init(x: x + 2, y: h))
        }
        return path
    }
}

struct Typography: Equatable, Codable {
    #if os(macOS)
        var size = 19
        var mode = "双栏"
    #else
        var size = 21
        var mode = "单栏"
    #endif
    var margin = 1
    var leading = 1
    var face = "宋体"
    var indent = true
    private var horizontalFace: String?
    var vertical: Bool { face == "竖排" }
    var scrolling: Bool { mode == "滚动" && !vertical }
    func dual(at width: CGFloat) -> Bool { mode == "双栏" && width >= 640 && !vertical }

    mutating func nextLayout() {
        if vertical {
            face = horizontalFace ?? "宋体"
            mode = "双栏"
        } else if scrolling {
            horizontalFace = face
            face = "竖排"
        } else {
            mode = mode == "双栏" ? "滚动" : "双栏"
        }
    }
    var font: CTFont {
        CTFontCreateWithName(
            (face == "黑体" ? "PingFangSC-Regular" : "STSongti-SC-Regular") as CFString, CGFloat(size), nil)
    }
}

extension String {
    // Core locators count Unicode scalars. Swift Characters and Core Text UTF-16 indices differ.
    func slice(_ range: Range<Int>) -> String {
        let scalars = unicodeScalars
        return String(scalars.dropFirst(max(0, range.lowerBound)).prefix(range.count))
    }
    func span(at offset: Int, paragraph: Bool = false) -> Range<Int> {
        let chars = Array(unicodeScalars)
        guard chars.indices.contains(offset) else { return 0..<0 }
        let stop: Set<Unicode.Scalar> = Set((paragraph ? "\n" : "。！？!?.\n").unicodeScalars)
        var start = offset
        var end = offset
        while start > 0 && !stop.contains(chars[start - 1]) { start -= 1 }
        while end < chars.count {
            let c = chars[end]
            end += 1
            if stop.contains(c) { break }
        }
        while start < end && chars[start].properties.isWhitespace { start += 1 }
        while end > start && chars[end - 1].properties.isWhitespace { end -= 1 }
        return start..<end
    }
}

struct TextRun {
    let text: String
    let range: Range<Int>
    let origin: CGPoint
    let line: CTLine
    let vertical: Bool
    let em: CGFloat
    var printable: String {
        guard vertical else { return text }
        return Self.verticalPunctuation[text] ?? text
    }
    private static let verticalPunctuation = [
        "，": "︐", "。": "︒", "、": "︑", "！": "︕", "？": "︖", "：": "︓", "；": "︔", "“": "﹁", "”": "﹂",
        "《": "︽", "》": "︾",
        "（": "︵", "）": "︶",
    ]
    var width: CGFloat { CGFloat(CTLineGetTypographicBounds(line, nil, nil, nil)) }
    var frame: CGRect {
        CGRect(origin: origin, size: CGSize(width: vertical ? em : width, height: em * 1.22))
    }
    func offset(at point: CGPoint) -> Int {
        if vertical { return range.lowerBound }
        let index = CTLineGetStringIndexForPosition(line, CGPoint(x: point.x - origin.x, y: 0))
        let units = text.utf16.prefix(max(0, index))
        return min(
            range.upperBound - 1,
            range.lowerBound + String(decoding: units, as: UTF16.self).unicodeScalars.count)
    }
    func rect(_ selection: Range<Int>) -> CGRect? {
        guard range.overlaps(selection) else { return nil }
        if vertical { return frame }
        func x(_ offset: Int) -> CGFloat {
            let prefix = String(text.unicodeScalars.prefix(max(0, offset - range.lowerBound)))
            return CTLineGetOffsetForStringIndex(line, prefix.utf16.count, nil)
        }
        let start = x(selection.lowerBound)
        let end = x(selection.upperBound)
        return CGRect(
            x: origin.x + min(start, end), y: origin.y, width: abs(end - start), height: frame.height)
    }
}

struct Leaf {
    var runs: [TextRun] = []
    var start: Int { runs.first?.range.lowerBound ?? 0 }
    var end: Int { runs.last?.range.upperBound ?? 0 }
    func hit(_ point: CGPoint) -> Int? {
        runs.first { $0.frame.insetBy(dx: -1, dy: -2).contains(point) }?.offset(at: point)
    }
}

struct Pages {
    var leaves = [Leaf()]
    var size = CGSize.zero
    var edge: CGFloat = 0
    init() {}
    func page(at offset: Int) -> Int { leaves.lastIndex { $0.start <= offset } ?? 0 }

    init(text: String, size: CGSize, style: Typography) {
        self.size = size
        let em = CGFloat(style.size)
        let font = style.font
        let step = [1.53, 1.83, 2.1][style.leading] * em
        let dual = style.dual(at: size.width)
        let outside = min(size.width * 0.061, 72) + CGFloat(style.margin - 1) * 17
        let gutter = dual ? size.width * 0.082 : 0
        let column = (size.width - gutter) / (dual ? 2 : 1)
        let inset = dual ? outside : min(column * 0.16, CGFloat(30 + style.margin * 22))
        let limit = CGFloat(860 - style.margin * 120)
        let width = max(3 * em, min(column - inset * (dual ? 1 : 2), limit))
        let top: CGFloat = style.scrolling ? 0 : min(90, max(65, size.height * 0.113))
        let bottom = size.height - top
        let left = dual ? outside : (column - width) / 2
        edge = left
        let attrs: [NSAttributedString.Key: Any] = [.font: font]
        var y = top
        var x = size.width - left - em
        var number = 0
        var base = 0
        func newColumn() {
            number += 1
            if !dual || number.isMultiple(of: 2) { leaves.append(Leaf()) }
            y = top
            x = size.width - left - em
        }
        func append(_ text: String, at point: CGPoint, start: Int) {
            let line = CTLineCreateWithAttributedString(
                NSAttributedString(string: text, attributes: attrs))
            let range = start..<start + text.unicodeScalars.count
            leaves[leaves.count - 1].runs.append(
                TextRun(
                    text: text, range: range, origin: point, line: line, vertical: style.vertical, em: em))
        }

        for part in text.split(separator: "\n", omittingEmptySubsequences: false) {
            defer { base += part.unicodeScalars.count + 1 }
            guard !part.isEmpty else { continue }
            if style.vertical {
                if x < left { newColumn() }
                y = top + (style.indent ? 2 * em : 0)
                var index = base
                for glyph in part {
                    if y + em * 1.2 > bottom {
                        x -= step
                        y = top
                    }
                    if x < left { newColumn() }
                    append(String(glyph), at: .init(x: x, y: y), start: index)
                    index += glyph.unicodeScalars.count
                    y += em * 1.18
                }
                x -= step
                continue
            }
            let paragraph = NSAttributedString(string: String(part), attributes: attrs)
            let breaker = CTTypesetterCreateWithAttributedString(paragraph)
            var unit = 0
            var cursor = base
            while unit < paragraph.length {
                if y + em * 1.25 > bottom { newColumn() }
                let indent = unit == 0 && style.indent ? 2 * em : 0
                let length = max(1, CTTypesetterSuggestLineBreak(breaker, unit, Double(width - indent)))
                let fragment = paragraph.attributedSubstring(from: NSRange(location: unit, length: length))
                    .string
                let shift = dual && !number.isMultiple(of: 2) ? width + gutter : 0
                append(fragment, at: .init(x: left + indent + shift, y: y), start: cursor)
                cursor += fragment.unicodeScalars.count
                unit += length
                y += step
            }
            y += em * 0.57
        }
    }
}
