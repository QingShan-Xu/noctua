import SwiftUI
import UniformTypeIdentifiers

#if os(macOS)
    @MainActor
    final class AppDelegate: NSObject, NSApplicationDelegate {
        weak var library: Library?
        private var ready = false
        func applicationDidFinishLaunching(_ notification: Notification) {
            NSApp.setActivationPolicy(.regular)
            NSApp.activate(ignoringOtherApps: true)
        }
        func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
        func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
            guard !ready, let session = library?.reader else { return .terminateNow }
            Task {
                await session.finish()
                ready = true
                sender.reply(toApplicationShouldTerminate: true)
            }
            return .terminateLater
        }
        func applicationWillTerminate(_ notification: Notification) { GoCoreManager.shared.stop() }
    }
#endif

@main
struct NoctuaApp: App {
    @State private var library = Library()
    #if os(macOS)
        @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    #endif
    var body: some Scene {
        #if os(macOS)
            Window("Noctua", id: "main") {
                RootView().environment(library).frame(minWidth: 860, minHeight: 600)
                    .onAppear { delegate.library = library }
            }
            .defaultSize(width: 1320, height: 840)
            .windowToolbarStyle(.unified)
            .commands {
                CommandGroup(after: .newItem) {
                    Button("导入图书…") { library.importing = true }.keyboardShortcut("o")
                    Button("搜索与命令…") { library.palette.toggle() }.keyboardShortcut("k")
                }
                CommandGroup(after: .sidebar) {
                    Button(library.showInspector ? "隐藏图书详情" : "显示图书详情") {
                        library.showInspector.toggle()
                    }.keyboardShortcut("i", modifiers: [.command, .option])
                    Divider()
                    Button("网格视图") { library.layout = .grid }.keyboardShortcut("1")
                    Button("列表视图") { library.layout = .list }.keyboardShortcut("2")
                }
            }
            Settings { Studio(embedded: false).environment(library).frame(width: 780, height: 640) }
        #else
            WindowGroup { RootView().environment(library) }
        #endif
    }
}

struct RootView: View {
    @Environment(Library.self) private var library
    @State private var targeted = false
    var body: some View {
        @Bindable var lib = library
        ZStack {
            Group {
                if let session = library.reader {
                    ReaderView(reader: session).id(session.book.id)

                } else {
                    Shelves()
                }
            }.disabled(library.palette)
            if library.palette {
                Palette().transition(.scale(scale: 0.97).combined(with: .opacity)).zIndex(2)
            }
            if library.loading {
                ProgressView("正在打开书库…").padding(30).glass(RoundedRectangle(cornerRadius: 24))
            }
        }
        .tint(.jade)
        .preferredColorScheme(
            library.reader.map { $0.paper.dark ? .dark : .light }
                ?? (ProcessInfo.processInfo.environment["NOCTUA_CAPTURE_DARK"] == "1" ? .dark : nil)
        )
        #if os(macOS)
            .onChange(of: library.reader == nil) { _, closed in
                if closed {
                    let forceDark = ProcessInfo.processInfo.environment["NOCTUA_CAPTURE_DARK"] == "1"
                    DispatchQueue.main.async {
                        for window in NSApp.windows {
                            window.appearance = forceDark ? NSAppearance(named: .darkAqua) : nil
                        }
                    }
                }
            }
        #endif
        .transaction { if library.capture != nil { $0.disablesAnimations = true } }
        .overlay {
            if targeted {
                RoundedRectangle(cornerRadius: 20).strokeBorder(Color.jade, lineWidth: 4).allowsHitTesting(
                    false)
            }
        }
        .onDrop(of: [.fileURL], isTargeted: $targeted) { providers in
            for provider in providers {
                _ = provider.loadObject(ofClass: URL.self) { url, _ in
                    guard let url, url.isFileURL else { return }
                    Task { @MainActor in library.importBooks([url]) }
                }
            }
            return true
        }
        .fileImporter(
            isPresented: $lib.importing,
            allowedContentTypes: [.epub, .plainText, .pdf, UTType(filenameExtension: "md") ?? .text],
            allowsMultipleSelection: true
        ) { result in
            do { library.importBooks(try result.get()) } catch {
                library.message = error.localizedDescription
            }
        }
        .alert(
            "Noctua",
            isPresented: Binding(
                get: { library.message != nil }, set: { if !$0 { library.message = nil } })
        ) {
            Button("好", role: .cancel) {}
        } message: {
            Text(library.message ?? "")
        }
        .sheet(isPresented: $lib.studio) {
            #if os(macOS)
                Studio(embedded: false).frame(width: 780, height: 640)
            #else
                Studio(embedded: false)
            #endif
        }
        .task {
            await library.start()
            #if os(macOS)
                if let capture = library.capture { await Showcase.run(library, to: capture) }
            #endif
        }
    }
}
