import KubaiIcons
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
                                        NoctuaIcon(name: .highlighter, size: 16.5, color: .white)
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
                Button {
                    Task {
                        do { try await saveFile(png(card, scale: 2), "Noctua.png") } catch {
                            self.error = error.localizedDescription
                        }
                    }
                } label: {
                    HStack(spacing: 6) {
                        NoctuaIcon(name: .download, size: 14, color: .white)
                        Text("保存图片")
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
    @Environment(\.colorScheme) private var scheme
    @State private var quote: Annotation?
    @State private var bookFilter: String?
    @State private var colorFilter: Highlight?
    @State private var onlyWithNotes = false

    private var allHighlights: [Annotation] {
        library.notes.filter { $0.kind != "bookmark" }
    }

    private var booksWithNotes: [Book] {
        let ids = Set(allHighlights.map(\.bookId))
        return library.books.filter { ids.contains($0.id) }
    }

    var filtered: [Annotation] {
        allHighlights.filter { n in
            if let bookFilter, n.bookId != bookFilter { return false }
            if let colorFilter, (Highlight(rawValue: n.styleColor ?? "") ?? .amber) != colorFilter {
                return false
            }
            if onlyWithNotes && (n.noteMarkdown?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true) {
                return false
            }
            return library.query.isEmpty
                || [n.bookTitle, n.selectedText, n.noteMarkdown].compactMap { $0 }.joined()
                    .localizedCaseInsensitiveContains(library.query)
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            #if os(macOS)
                filterBar
                Divider()
            #endif

            ScrollView {
                LazyVStack(alignment: .leading, spacing: 14) {
                    ForEach(filtered) { note in
                        if let book = library.books.first(where: { $0.id == note.bookId }) {
                            ThoughtEntryCard(
                                note: note,
                                book: book,
                                onOpen: { library.perform { try await library.open(book, at: note.locator) } },
                                onQuote: { quote = note },
                                onDelete: { library.deleteAnnotation(note) }
                            )
                        }
                    }
                }
                .padding(.horizontal, 26)
                .padding(.vertical, 20)
                .frame(maxWidth: 920)
                .frame(maxWidth: .infinity)
            }
            .overlay {
                if filtered.isEmpty {
                    ContentUnavailableView {
                        Label {
                            Text(allHighlights.isEmpty ? "还没有思绪" : "没有符合筛选条件的笔记")
                        } icon: {
                            NoctuaIcon(name: .quote, size: 26, strokeWidth: 1.5, color: .secondary)
                        }
                    } description: {
                        Text(allHighlights.isEmpty ? "在书页上划线或写想法后，会自动汇集在这里。" : "尝试切换筛选条件或清除搜索关键词。")
                    } actions: {
                        if !allHighlights.isEmpty {
                            Button("重置筛选") {
                                bookFilter = nil
                                colorFilter = nil
                                onlyWithNotes = false
                                library.query = ""
                            }
                            .buttonStyle(.bordered)
                        }
                    }
                }
            }
        }
        .sheet(item: $quote) { entry in
            if let book = library.books.first(where: { $0.id == entry.bookId }) {
                QuoteSheet(quote: entry.selectedText ?? "", book: book)
            }
        }
    }

    #if os(macOS)
        private var filterBar: some View {
            HStack(spacing: 12) {
                HStack(spacing: 6) {
                    NoctuaIcon(name: .library, size: 13.5, strokeWidth: 1.7, color: .secondary)
                    Menu {
                        Button("全部图书") { bookFilter = nil }
                        if !booksWithNotes.isEmpty {
                            Divider()
                            ForEach(booksWithNotes) { book in
                                Button(book.title) { bookFilter = book.id }
                            }
                        }
                    } label: {
                        Text(bookFilter.flatMap { id in library.books.first { $0.id == id }?.title } ?? "全部图书")
                            .font(.callout)
                    }
                    .menuStyle(.borderlessButton)
                    .fixedSize()
                }
                .padding(.horizontal, 10)
                .frame(height: 28)
                .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 7))
                .overlay(
                    RoundedRectangle(cornerRadius: 7)
                        .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                )

                Divider().frame(height: 14)

                HStack(spacing: 6) {
                    Button {
                        colorFilter = nil
                    } label: {
                        Text("全部")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(colorFilter == nil ? Color.white : .secondary)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(
                                colorFilter == nil ? Color.jade : Color.primary.opacity(0.06),
                                in: Capsule())
                    }
                    .buttonStyle(.plain)

                    ForEach(Highlight.allCases, id: \.self) { color in
                        Button {
                            colorFilter = colorFilter == color ? nil : color
                        } label: {
                            Circle()
                                .fill(color.color)
                                .frame(width: 14, height: 14)
                                .padding(2.5)
                                .overlay(
                                    Circle().stroke(
                                        colorFilter == color ? Color.primary.opacity(0.65) : .clear,
                                        lineWidth: 1.5))
                        }
                        .buttonStyle(.plain)
                        .help(color.label)
                    }
                }

                Divider().frame(height: 14)

                Toggle("仅看有想法", isOn: $onlyWithNotes)
                    .toggleStyle(.checkbox)
                    .font(.callout)

                Spacer()

                Text("共 \(filtered.count) 条")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
            .padding(.horizontal, 26)
            .padding(.vertical, 10)
            .background(NoctuaTheme.sidebar(scheme))
        }
    #endif
}

private struct ThoughtEntryCard: View {
    @Environment(\.colorScheme) private var scheme
    let note: Annotation
    let book: Book
    let onOpen: () -> Void
    let onQuote: () -> Void
    let onDelete: () -> Void
    @State private var hovered = false

    var body: some View {
        HStack(alignment: .top, spacing: 16) {
            Cover(book: book, width: 46)
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 8) {
                    Text(book.title)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.secondary)
                    Text("·")
                        .foregroundStyle(.tertiary)
                    Text(book.author)
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                    Spacer()
                    HStack(spacing: 12) {
                        Button(action: onOpen) {
                            HStack(spacing: 4) {
                                NoctuaIcon(name: .cornerDownRight, size: 12, color: .secondary)
                                Text("原文")
                            }
                        }
                        Button(action: onQuote) {
                            HStack(spacing: 4) {
                                NoctuaIcon(name: .export, size: 12, color: .secondary)
                                Text("书摘")
                            }
                        }
                        Button(role: .destructive, action: onDelete) {
                            HStack(spacing: 4) {
                                NoctuaIcon(name: .trash, size: 12, color: .secondary)
                                Text("删除")
                            }
                        }
                    }
                    .font(.caption)
                    .buttonStyle(.plain)
                    .foregroundStyle(.secondary)
                    .opacity(hovered ? 1 : 0.45)
                }

                Text(note.selectedText ?? "")
                    .font(.custom("STSongti-SC-Regular", size: 17))
                    .lineSpacing(6)
                    .lineLimit(5)
                    .padding(.leading, 11)
                    .overlay(alignment: .leading) {
                        Capsule()
                            .fill((Highlight(rawValue: note.styleColor ?? "") ?? .amber).color)
                            .frame(width: 3)
                    }

                if let thought = note.noteMarkdown, !thought.isEmpty {
                    Text(thought)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineSpacing(4)
                        .padding(.top, 2)
                }
            }
        }
        .padding(16)
        .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 12))
        .overlay(
            RoundedRectangle(cornerRadius: 12)
                .strokeBorder(
                    hovered ? NoctuaTheme.hairlineStrong(scheme) : NoctuaTheme.hairline(scheme),
                    lineWidth: 0.75)
        )
        .contentShape(RoundedRectangle(cornerRadius: 12))
        .onHover { hovered = $0 }
        .onTapGesture(perform: onOpen)
    }
}
