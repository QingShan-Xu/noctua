import AVFoundation
import SwiftUI
import Vision

@MainActor func makeAppleSwiftUIHost() throws -> any AppleSwiftUIHost { TitleHost() }

private struct Heading: View {
    var text: String
    var body: some View {
        Text(text).font(.title2.weight(.medium)).lineLimit(1)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

@MainActor private final class TitleHost: NativeView, AppleSwiftUIHost {
    #if os(macOS)
    private let host = NSHostingView(rootView: Heading(text: ""))
    #else
    private let host = UIHostingController(rootView: Heading(text: ""))
    #endif

    override init(frame: CGRect) {
        super.init(frame: frame)
        #if os(macOS)
        let child = host
        #else
        let child = host.view!
        child.backgroundColor = .clear
        #endif
        child.translatesAutoresizingMaskIntoConstraints = false
        addSubview(child)
        NSLayoutConstraint.activate([
            child.leadingAnchor.constraint(equalTo: leadingAnchor),
            child.topAnchor.constraint(equalTo: topAnchor),
            child.trailingAnchor.constraint(equalTo: trailingAnchor),
            child.bottomAnchor.constraint(equalTo: bottomAnchor)
        ])
    }

    required init?(coder: NSCoder) { return nil }
    func setTitle(title: String) { host.rootView = Heading(text: title) }
}

func makeNativeOCR() throws -> any NativeOCR { VisionReader() }

private final class VisionReader: NativeOCR {
    func recognize(image: Data) async throws -> String {
        try Task.checkCancellation()
        let request = VNRecognizeTextRequest()
        request.recognitionLevel = .accurate
        request.recognitionLanguages = ["zh-Hans", "zh-Hant", "en-US"]
        try VNImageRequestHandler(data: image, options: [:]).perform([request])
        try Task.checkCancellation()
        return (request.results ?? []).compactMap { $0.topCandidates(1).first?.string }
            .joined(separator: "\n")
    }
}

@MainActor func makeNativeAudioPlayer() throws -> any NativeAudioPlayer { Narrator() }

@MainActor private final class Narrator: NSObject, NativeAudioPlayer, AVSpeechSynthesizerDelegate {
    private let voice = AVSpeechSynthesizer()
    private var active: AVSpeechUtterance?
    private var completion: (@Sendable (Bool) -> Void)?

    func speak(text: String, rate: Double, done: @escaping @Sendable (Bool) -> Void) throws {
        stop()
        #if os(iOS)
        let audio = AVAudioSession.sharedInstance()
        try audio.setCategory(.playback, mode: .spokenAudio)
        try audio.setActive(true)
        #endif
        let utterance = AVSpeechUtterance(string: text)
        if text.range(of: "\\p{Han}", options: .regularExpression) != nil {
            utterance.voice = AVSpeechSynthesisVoice(language: "zh-CN")
        }
        utterance.rate = AVSpeechUtteranceDefaultSpeechRate * Float(min(2, max(0.5, rate)))
        voice.delegate = self
        completion = done
        active = utterance
        voice.speak(utterance)
    }

    func stop() {
        let previous = completion
        active = nil
        completion = nil
        voice.stopSpeaking(at: .immediate)
        previous?(false)
        #if os(iOS)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        #endif
    }

    nonisolated func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didFinish utterance: AVSpeechUtterance) {
        let id = ObjectIdentifier(utterance)
        Task { @MainActor in
            guard let active = self.active, ObjectIdentifier(active) == id else { return }
            let done = self.completion
            self.active = nil
            self.completion = nil
            done?(true)
        }
    }
}

@MainActor func makeNativeShare() throws -> any NativeShare { ShareSheet() }

@MainActor private final class ShareSheet: NativeShare {
    func share(win: NativeWindow, text: String) throws {
        #if os(macOS)
        guard let view = win.contentView else { throw NativeError.unsupported }
        NSSharingServicePicker(items: [text]).show(relativeTo: view.bounds, of: view, preferredEdge: .minY)
        #else
        let sheet = UIActivityViewController(activityItems: [text], applicationActivities: nil)
        sheet.popoverPresentationController?.sourceView = win.view
        sheet.popoverPresentationController?.sourceRect = win.view.bounds
        win.present(sheet, animated: true)
        #endif
    }
}

@MainActor func makeEInkDisplay() throws -> any EInkDisplay { Retina() }
@MainActor private final class Retina: EInkDisplay {
    func lowRefresh() -> Bool { false }
}
