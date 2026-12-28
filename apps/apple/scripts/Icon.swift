import AppKit

let destination = URL(filePath: CommandLine.arguments[1])
for size in [16, 32, 128, 256, 512] {
    for scale in 1...2 {
        let pixels = size * scale
        let rep = NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8, samplesPerPixel: 4,
            hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        NSGraphicsContext.saveGraphicsState()
        let context = NSGraphicsContext(bitmapImageRep: rep)!
        NSGraphicsContext.current = context
        context.cgContext.scaleBy(x: CGFloat(pixels) / 1024, y: CGFloat(pixels) / 1024)
        let tile = NSBezierPath(roundedRect: NSRect(x: 88, y: 88, width: 848, height: 848), xRadius: 193, yRadius: 193)
        NSGradient(
            starting: NSColor(srgbRed: 0.05, green: 0.20, blue: 0.22, alpha: 1),
            ending: NSColor(srgbRed: 0.17, green: 0.48, blue: 0.43, alpha: 1))!.draw(in: tile, angle: 65)
        NSColor(srgbRed: 0.95, green: 0.78, blue: 0.49, alpha: 1).setFill()
        NSBezierPath(ovalIn: NSRect(x: 419, y: 597, width: 186, height: 186)).fill()
        NSColor(srgbRed: 0.99, green: 0.98, blue: 0.91, alpha: 1).setFill()
        for _ in 0...1 {
            let page = NSBezierPath()
            page.move(to: .init(x: 487, y: 259))
            page.curve(
                to: .init(x: 231, y: 365), controlPoint1: .init(x: 427, y: 324), controlPoint2: .init(x: 320, y: 359))
            page.line(to: .init(x: 231, y: 632))
            page.curve(
                to: .init(x: 487, y: 494), controlPoint1: .init(x: 327, y: 621), controlPoint2: .init(x: 451, y: 582))
            page.close()
            page.fill()
            context.cgContext.translateBy(x: 1024, y: 0)
            context.cgContext.scaleBy(x: -1, y: 1)
        }
        NSGraphicsContext.restoreGraphicsState()
        let name = "icon_\(size)x\(size)" + (scale == 1 ? "" : "@2x") + ".png"
        try rep.representation(using: .png, properties: [:])!.write(to: destination.appending(path: name))
    }
}
