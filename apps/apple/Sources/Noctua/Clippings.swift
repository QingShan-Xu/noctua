import SwiftUI

#if os(macOS)
    import CoreServices
#endif

struct SelectionMenu: View {
    @Bindable var reader: Reader
    var body: some View {
        GlassGroup {
            VStack(spacing: 12) {
                HStack(spacing: 0) {
                    action("复制") {
                        copyText(reader.selected)
                        reader.clearSelection()
                    }
                    action("划线") {
                        reader.editing.toggle()
                        if reader.editing { reader.saveMark() }
                    }
                    action("写想法") { reader.sheet = .note }
                    action("书摘") {
                        reader.previewingQuote = false
                        reader.sheet = .quote
                    }
                    #if os(macOS)
                        .onHover { reader.previewingQuote = $0 }
                    #endif
                    action("查词") { reader.sheet = .dictionary }
                    action("AI 问书") {
                        reader.question = ""
                        reader.sheet = .ask
                    }
                    action("听当前") { reader.speak() }
                }.padding(.horizontal, 9).frame(height: 47).glass(Capsule(), dark: true)
                if reader.editing {
                    HStack(spacing: 14) {
                        ForEach(Stroke.allCases, id: \.self) { mode in
                            Button {
                                reader.stroke = mode
                                reader.saveMark()
                            } label: {
                                ZStack {
                                    if mode == .multiply {
                                        Image(systemName: "highlighter").font(.system(size: 17))
                                    } else {
                                        Text("A").font(.system(size: 16, design: .serif)).offset(y: -3)
                                        if mode == .wave {
                                            Stroke.wavePath(width: 16).stroke(lineWidth: 1.5).frame(
                                                width: 16, height: 2
                                            ).offset(y: 9)
                                        } else {
                                            Rectangle().frame(width: 16, height: 1.5).offset(y: 8)
                                        }
                                    }
                                }.frame(width: 34, height: 34).background(
                                    reader.stroke == mode ? Color.white.opacity(0.24) : .clear, in: Circle())
                            }.accessibilityLabel(mode.label).help(mode.label)
                        }
                        Divider().frame(height: 22)
                        ForEach(Highlight.allCases, id: \.self) { highlight in
                            Button {
                                reader.color = highlight
                                reader.saveMark()
                            } label: {
                                Circle().fill(highlight.color).frame(width: 23, height: 23).padding(3)
                                    .overlay(
                                        Circle().stroke(
                                            reader.color == highlight ? Color.white : .clear, lineWidth: 1.6))
                            }.accessibilityLabel(highlight.label).help(highlight.label)
                        }
                    }.padding(.horizontal, 18).frame(height: 54).glass(Capsule(), dark: true).transition(
                        .opacity.combined(with: .scale(scale: 0.96)))
                }
            }
        }.buttonStyle(.plain).foregroundStyle(.white).shadow(
            color: .black.opacity(0.12), radius: 8, y: 4)

    }
    private func action(_ label: String, perform: @escaping () -> Void) -> some View {
        Button(action: perform) {
            Text(label).font(.system(size: 14, weight: .medium)).padding(.horizontal, 13).frame(
                height: 39
            )
            .contentShape(Rectangle())
        }
    }
}

struct DictionarySheet: View {
    let text: String
    @State private var term = ""
    @Environment(\.dismiss) private var dismiss
    private var definition: String {
        #if os(macOS)
            let range = CFRange(location: 0, length: term.utf16.count)
            if !term.isEmpty, let value = DCSCopyTextDefinition(nil, term as CFString, range) {
                return value.takeRetainedValue() as String
            }
        #endif
        return "请选择单个词语，或使用系统词典查询。"
    }
    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            TextField("查词", text: $term).textFieldStyle(.roundedBorder)
            ScrollView {
                Text(definition).lineSpacing(5).textSelection(.enabled).frame(
                    maxWidth: .infinity, alignment: .leading)
            }
            HStack {
                #if os(macOS)
                    Button("在词典中打开") {
                        if let url = URL(
                            string: "dict:///"
                                + (term.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? ""))
                        {
                            NSWorkspace.shared.open(url)
                        }
                    }
                #endif
                Spacer()
                Button("完成") { dismiss() }
            }
        }.padding(22).frame(idealWidth: 430, idealHeight: 300).onAppear { term = text }
    }
}

struct NoteSheet: View {
    let reader: Reader
    @Environment(\.dismiss) var dismiss
    @State private var note = ""
    @FocusState private var editing: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("写想法").font(.title2.bold())
            Text(reader.selected).font(.custom("Songti SC", size: 18)).lineSpacing(6).lineLimit(5)
                .padding(.leading, 14).overlay(alignment: .leading) {
                    Capsule().fill(reader.color.color).frame(width: 3)
                }
            Divider()
            TextEditor(text: $note).scrollContentBackground(.hidden).font(.body).focused($editing).frame(
                minHeight: 125)
            HStack {
                Spacer()
                Button("取消", role: .cancel) { dismiss() }.keyboardShortcut(.cancelAction)
                Button("保存") {
                    reader.saveMark("note", note: note)
                    dismiss()
                }
                .keyboardShortcut(.defaultAction).disabled(
                    note.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }.padding(26).frame(idealWidth: 470, idealHeight: 355).onAppear { editing = true }
    }
}

struct QuotePrint: View {
    let quote: String
    let book: Book
    let date: Date
    let paper: Paper
    var displayQuote: String {
        let sentences = quote.split(separator: "。")
        if quote.hasSuffix("。"), sentences.count == 2, sentences.allSatisfy({ $0.count <= 13 }) {
            return sentences.joined(separator: "。\n") + "。"
        }
        return quote
    }
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .lastTextBaseline, spacing: 14) {
                Text(date.formatted(.dateTime.day(.twoDigits).locale(Locale(identifier: "en_US"))))
                    .font(.custom("Baskerville", size: 102)).tracking(-4)
                Text("/").font(.system(size: 55, weight: .bold, design: .serif)).foregroundStyle(
                    paper.dark ? Color.white.opacity(0.6) : Color(hex: 0xb8513b))
                Text(
                    date.formatted(.dateTime.month(.wide).year().locale(Locale(identifier: "en_US")))
                        .uppercased()
                )
                .font(.system(size: 11, weight: .semibold)).tracking(1.4)
            }
            Rectangle().fill(paper.ink.opacity(0.23)).frame(height: 0.6)
            Spacer(minLength: 30)
            Text(displayQuote)
                .font(.custom("STSongti-SC-Regular", size: displayQuote.contains("\n") ? 22 : 26))
                .lineSpacing(13)
                .fixedSize(horizontal: false, vertical: true).frame(
                    maxWidth: .infinity, alignment: .leading)
            Spacer(minLength: 40)
            VStack(alignment: .leading, spacing: 8) {
                Text("《\(book.title)》").font(.system(size: 15, weight: .semibold, design: .serif))
                Text(book.author).foregroundStyle(paper.ink.opacity(0.64)).font(.system(size: 13)).padding(
                    .leading, 7)
            }
        }
        .padding(.horizontal, 40).padding(.top, 22).padding(.bottom, 40)
        .frame(width: 416).frame(minHeight: 491)
        .foregroundStyle(paper.ink).background(paper.backdrop)
    }
}

struct QuoteSheet: View {
    let quote: String
    let book: Book
    @Environment(\.dismiss) private var dismiss
    @State private var date = Date()
    @State private var paper = Paper.white
    @State private var error: String?
    var card: some View { QuotePrint(quote: quote, book: book, date: date, paper: paper) }
    var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                card.clipShape(RoundedRectangle(cornerRadius: 7))
                    .shadow(color: .black.opacity(0.15), radius: 14, y: 6).padding(.vertical, 26).padding(
                        .horizontal, 35)
            }.scrollBounceBehavior(.basedOnSize).scrollIndicators(.hidden)
            HStack(spacing: 13) {
                ForEach([Paper.white, .sage, .night], id: \.self) { p in
                    Button {
                        paper = p
                    } label: {
                        Circle().fill(p.backdrop).frame(width: 25, height: 25)
                            .overlay(Circle().stroke(.primary.opacity(0.16), lineWidth: 0.7))
                            .padding(3).overlay(Circle().stroke(paper == p ? Color.jade : .clear, lineWidth: 2))
                    }.help(p.rawValue).accessibilityLabel(p.rawValue).buttonStyle(.plain)
                }
                Spacer()
                Button("关闭") { dismiss() }.keyboardShortcut(.cancelAction)
                Button("保存图片", systemImage: "square.and.arrow.down") {
                    Task {
                        do { try await saveFile(png(card, scale: 2), "Noctua.png") } catch {
                            self.error = error.localizedDescription
                        }
                    }
                }.buttonStyle(.borderedProminent)
            }.frame(width: 416).padding(.bottom, 24)
            if let error { Text(error).foregroundStyle(.secondary) }
        }.frame(width: 496, height: 610)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 22))
    }
}

struct Thoughts: View {
    @Environment(Library.self) private var library
    @State private var quote: Annotation?
    var filtered: [Annotation] {
        library.notes.filter { n in
            library.query.isEmpty
                || [n.bookTitle, n.selectedText, n.noteMarkdown].compactMap { $0 }.joined()
                    .localizedCaseInsensitiveContains(library.query)
        }
    }
    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 26) {
                ForEach(filtered) { note in
                    if let book = library.books.first(where: { $0.id == note.bookId }) {
                        HStack(alignment: .top, spacing: 24) {
                            Cover(book: book, width: 67)
                            VStack(alignment: .leading, spacing: 13) {
                                Text(book.title).foregroundStyle(.secondary)
                                Text(note.selectedText ?? "").font(.custom("STSongti-SC-Regular", size: 20))
                                    .lineSpacing(7).lineLimit(5)
                                    .padding(.leading, 13).overlay(alignment: .leading) {
                                        Capsule().fill((Highlight(rawValue: note.styleColor ?? "") ?? .amber).color)
                                            .frame(width: 3)
                                    }
                                if let thought = note.noteMarkdown { Text(thought).lineSpacing(4) }
                            }
                            Spacer()
                            Button("书摘", systemImage: "square.and.arrow.up") { quote = note }.buttonStyle(.plain)
                                .labelStyle(.iconOnly)
                        }.contentShape(Rectangle()).onTapGesture {
                            library.perform { try await library.open(book, at: note.locator) }
                        }
                        Divider()
                    }
                }
            }.padding(44).frame(maxWidth: 920)
        }
        .overlay {
            if filtered.isEmpty {
                ContentUnavailableView(
                    "还没有思绪", systemImage: "quote.opening", description: Text("在书页上划线，或写下你的想法。"))
            }
        }
        .sheet(item: $quote) { entry in
            if let book = library.books.first(where: { $0.id == entry.bookId }) {
                QuoteSheet(quote: entry.selectedText ?? "", book: book)
            }
        }
    }
}
