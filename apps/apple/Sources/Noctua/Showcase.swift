#if os(macOS)
    import AppKit
    import ScreenCaptureKit
    import UniformTypeIdentifiers
    import SwiftUI
    import WebKit

    @MainActor
    enum Showcase {
        // A locked display may not provide a screen stream. Capture only our own
        // live AppKit frames, including titlebar and attached sheets, at backing scale.
        private static func backingImage(_ window: NSWindow) async throws -> CGImage {
            // WebKit renders in its own process. Read its live surface at the actual window coordinates.
            var surface: (NSImage, NSRect)?
            if let web = PluginReview.webView, let owner = web.window {
                let rect = owner.convertToScreen(web.convert(web.bounds, to: nil))
                let image = try await web.takeSnapshot(configuration: nil)
                surface = (image, rect.offsetBy(dx: -window.frame.minX, dy: -window.frame.minY))
            }
            guard let root = window.contentView?.superview,
                let rep = root.bitmapImageRepForCachingDisplay(in: root.bounds)
            else { throw ServiceError("Missing frame") }
            root.layoutSubtreeIfNeeded()
            root.displayIfNeeded()
            root.cacheDisplay(in: root.bounds, to: rep)
            if let context = NSGraphicsContext(bitmapImageRep: rep) {
                NSGraphicsContext.saveGraphicsState()
                NSGraphicsContext.current = context
                // Some native controls use separate compositing surfaces.
                func captureGlass(_ view: NSView) {
                    if #available(macOS 26.0, *), let glass = view as? NSGlassEffectView,
                        let hosted = glass.contentView, hosted.bounds.height > root.bounds.height / 2,
                        let content = hosted.bitmapImageRepForCachingDisplay(in: hosted.bounds)
                    {
                        hosted.cacheDisplay(in: hosted.bounds, to: content)
                        let frame = hosted.convert(hosted.bounds, to: root)
                        content.draw(
                            in: frame, from: .zero, operation: .sourceOver, fraction: 1, respectFlipped: false,
                            hints: nil)
                    }
                    if let table = view as? NSTableView {
                        for row in 0..<table.numberOfRows {
                            guard let cell = table.view(atColumn: 0, row: row, makeIfNecessary: false),
                                let bitmap = cell.bitmapImageRepForCachingDisplay(in: cell.bounds)
                            else { continue }
                            cell.cacheDisplay(in: cell.bounds, to: bitmap)
                            bitmap.draw(
                                in: cell.convert(cell.bounds, to: root), from: .zero, operation: .sourceOver,
                                fraction: 1, respectFlipped: false, hints: nil)
                        }
                    }
                    for child in view.subviews where !child.isHidden { captureGlass(child) }
                }
                captureGlass(root)
                for child in NSApp.windows.reversed()
                where child !== window && child.isVisible && child.frame.intersects(window.frame) {
                    guard let view = child.contentView,
                        let image = view.bitmapImageRepForCachingDisplay(in: view.bounds)
                    else { continue }
                    view.cacheDisplay(in: view.bounds, to: image)
                    let rect = child.frame.offsetBy(dx: -window.frame.minX, dy: -window.frame.minY)
                    image.draw(
                        in: rect, from: .zero, operation: .sourceOver, fraction: 1, respectFlipped: false,
                        hints: nil)
                }
                if let (image, rect) = surface {
                    image.draw(in: rect, from: .zero, operation: .sourceOver, fraction: 1)
                }
                context.cgContext.setBlendMode(.destinationOver)
                context.cgContext.setFillColor(window.backgroundColor.cgColor)
                context.cgContext.fill(root.bounds)
                NSGraphicsContext.restoreGraphicsState()
            }
            guard let image = rep.cgImage else { throw ServiceError("Could not read frame") }
            return image
        }

        private static func screenshot(_ window: NSWindow) async throws -> CGImage {
            let content = try await SCShareableContent.currentProcess
            guard let target = content.windows.first(where: { $0.windowID == window.windowNumber }) else {
                throw ServiceError("No app window")
            }
            if target.frame.width < window.frame.width * 0.8 {
                return try await backingImage(window)
            }
            let filter = SCContentFilter(desktopIndependentWindow: target)
            let config = SCStreamConfiguration()
            config.width = Int(target.frame.width * window.backingScaleFactor)
            config.height = Int(target.frame.height * window.backingScaleFactor)
            config.ignoreShadowsSingleWindow = true
            config.includeChildWindows = true
            config.showsCursor = false
            if #available(macOS 26.0, *) {
                let configuration = SCScreenshotConfiguration()
                configuration.includeChildWindows = true
                configuration.ignoreShadows = true
                configuration.showsCursor = false
                configuration.width = config.width
                configuration.height = config.height
                let capture = try await SCScreenshotManager.captureScreenshot(
                    contentFilter: filter, configuration: configuration)
                guard let result = capture.sdrImage else { throw ServiceError("Empty window") }
                return result
            } else {
                return try await SCScreenshotManager.captureImage(
                    contentFilter: filter, configuration: config)
            }
        }

        static func run(_ library: Library, to folder: URL) async {
            do {
                guard
                    let window = NSApp.mainWindow
                        ?? NSApp.windows.first(where: { $0.isVisible && $0.canBecomeMain }),
                    let api = library.api
                else { throw ServiceError(library.message ?? "Missing main window or library") }
                try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
                let forceDark = ProcessInfo.processInfo.environment["NOCTUA_CAPTURE_DARK"] == "1"
                if forceDark {
                    NSApp.appearance = NSAppearance(named: .darkAqua)
                    window.appearance = NSAppearance(named: .darkAqua)
                }
                window.setContentSize(NSSize(width: 1280, height: 820))
                window.center()
                window.makeKeyAndOrderFront(nil)
                NSApp.activate(ignoringOtherApps: true)
                var stream = true
                func shot(_ name: String, in extra: URL? = nil) async throws {
                    window.makeKeyAndOrderFront(nil)
                    try await Task.sleep(for: .milliseconds(830))
                    let file = (extra ?? folder).appending(path: name + ".png")
                    let image: CGImage
                    if stream {
                        do { image = try await screenshot(window) } catch {
                            stream = false
                            print("Using AppKit window backing views:", error.localizedDescription)
                            image = try await backingImage(window)
                        }
                    } else {
                        image = try await backingImage(window)
                    }
                    guard
                        let dest = CGImageDestinationCreateWithURL(
                            file as CFURL, UTType.png.identifier as CFString, 1, nil)
                    else { throw ServiceError("PNG destination") }
                    CGImageDestinationAddImage(dest, image, nil)
                    guard CGImageDestinationFinalize(dest) else { throw ServiceError("PNG capture failed") }
                    print(name)
                }
                if ProcessInfo.processInfo.environment["NOCTUA_REVIEW_STEPS"] != nil {
                    try await PluginReview.run(library, shot: { try await shot($0) })
                    await library.close()
                    NSApp.terminate(nil)
                    return
                }
                guard let book = library.books.first(where: { $0.title == "东坡文选" }) else {
                    throw ServiceError("Missing sample")
                }
                let first = try await api.chapter(book.id, 0)
                let length = first.text?.unicodeScalars.count ?? 0
                let resume = Position(
                    locator: Locator(
                        chapterIndex: 0, charOffset: length / 2, progression: 0.5, totalProgression: 1 / 6),
                    percent: 100 / 6)
                _ = try await api.save(resume, book: book.id)
                try await library.refresh()
                library.selectedBookID = book.id
                library.showInspector = true
                try await shot("01-apple-reading-now")
                if let extra = ProcessInfo.processInfo.environment["NOCTUA_CAPTURE_EXTRAS"] {
                    let path = URL(filePath: extra)
                    try FileManager.default.createDirectory(at: path, withIntermediateDirectories: true)
                    library.space = .library
                    library.layout = .list
                    try await shot("library-list", in: path)
                    library.space = .studio
                    try await shot("studio", in: path)
                    library.layout = .grid
                    library.space = .now
                }
                // Start a new pass through the sample, independent of the shelf's resume location.
                _ = try await api.save(
                    Position(locator: Locator(chapterIndex: 0, charOffset: 0), percent: 0), book: book.id)
                try await library.refresh()
                guard let sample = library.books.first(where: { $0.id == book.id }) else {
                    throw ServiceError("Missing edition")
                }
                try await library.open(sample, title: true)
                guard let r = library.reader else { throw ServiceError("Missing reader") }
                r.paper = .night
                try await shot("02-apple-title-spread-dark")
                r.paper = .white
                try await r.load(Locator(chapterIndex: 0))
                try await shot("03-apple-reader-dual-light")
                r.paper = .night
                try await shot("04-apple-reader-dual-dark")
                r.paper = .sage
                try await shot("05-apple-reader-sage-mist")
                let darkMode = ProcessInfo.processInfo.environment["NOCTUA_CAPTURE_DARK"] == "1"
                r.paper = darkMode ? .night : .white
                r.openPanel(.toc)
                try await shot("06-apple-reader-toc-popover")
                r.panel = nil
                func select(_ phrase: String) throws {
                    guard let match = r.text.range(of: phrase) else { throw ServiceError("Missing quote") }
                    let start = r.text[..<match.lowerBound].unicodeScalars.count
                    let range = start..<start + phrase.unicodeScalars.count
                    let y = r.leaf.runs.first(where: { $0.range.overlaps(range) })?.origin.y ?? 150
                    r.select(range, y: y)
                }
                try select("清风徐来，水波不兴。")
                r.saveMark("note", note: "风与水之间，留了一整夜的静。")
                await r.flush()
                r.clearSelection()
                try select("举酒属客，诵明月之诗，歌窈窕之章。")
                r.stroke = .underline
                r.color = .sage
                r.saveMark()
                await r.flush()
                r.clearSelection()
                try select("白露横江，水光接天。纵一苇之所如，凌万顷之茫然。")
                r.stroke = .wave
                r.color = .rose
                r.saveMark()
                await r.flush()
                r.editing = true
                r.previewingQuote = true
                try await shot("07-apple-reader-highlight-strokes")
                r.previewingQuote = false
                if let extra = ProcessInfo.processInfo.environment["NOCTUA_CAPTURE_EXTRAS"] {
                    let path = URL(filePath: extra)
                    try FileManager.default.createDirectory(at: path, withIntermediateDirectories: true)
                    r.sheet = .quote
                    try await shot("calendar", in: path)
                    r.sheet = nil
                    try await Task.sleep(for: .milliseconds(470))
                    window.setContentSize(NSSize(width: 830, height: 610))
                    for panel in [Panel.type, .paper, .notes, .ask, .progress] {
                        r.openPanel(panel)
                        try await shot(String(describing: panel), in: path)
                    }
                    r.cycleLayout()
                    try await shot("scroll", in: path)
                    r.cycleLayout()
                    try await shot("vertical", in: path)
                    r.cycleLayout()
                    try await shot("dual", in: path)
                    r.showTitle()
                    try await shot("title", in: path)
                    window.setContentSize(NSSize(width: 1280, height: 820))
                }
                await library.close()
                library.space = .thoughts
                library.palette = true
                try await shot("08-apple-thoughts-and-cmdk")
            } catch { print("Capture failed:", error.localizedDescription) }
            NSApp.terminate(nil)
        }
    }
#endif
