#if os(macOS)
    import KubaiIcons
    import SwiftUI

    struct BookInspector: View {
        @Environment(Library.self) private var library
        @Environment(\.colorScheme) private var scheme
        @State private var converting = false
        @State private var expanded = false
        @State private var confirmingDelete = false

        var body: some View {
            Group {
                if let book = library.selectedBook {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 18) {
                            header(book)
                            metrics(book)
                            if let synopsis = book.synopsis {
                                synopsisSection(synopsis)
                            }
                            editionsSection(book)
                            if library.core.hasTools && !library.shelves.isEmpty {
                                shelvesSection(book)
                            }
                            notesSection(book)
                            Divider().overlay(NoctuaTheme.hairline(scheme))
                            HStack {
                                Button(role: .destructive) {
                                    confirmingDelete = true
                                } label: {
                                    HStack(spacing: 5) {
                                        NoctuaIcon(name: .trash, size: 13.5, strokeWidth: 1.7, color: Color(hex: 0xFF453A))
                                        Text("删除图书")
                                    }
                                }
                                .buttonStyle(.borderless)
                                .foregroundStyle(Color(hex: 0xFF453A))
                                .font(.callout)
                                Spacer()
                                Button {
                                    library.space = .studio
                                } label: {
                                    HStack(spacing: 5) {
                                        NoctuaIcon(name: .sliders, size: 13, strokeWidth: 1.7, color: .secondary)
                                        Text("工作台")
                                    }
                                }
                                .buttonStyle(.borderless)
                                .font(.callout)
                                .foregroundStyle(.secondary)
                            }
                        }
                        .padding(16)
                    }
                    .confirmationDialog(
                        "确定将《\(book.title)》从书库中移除？",
                        isPresented: $confirmingDelete,
                        titleVisibility: .visible
                    ) {
                        Button("删除图书", role: .destructive) { library.deleteBook(book) }
                        Button("取消", role: .cancel) {}
                    } message: {
                        Text("将移除本书的文件记录与相关笔记，操作不可撤销。")
                    }
                    .onChange(of: book.id) { expanded = false }
                } else {
                    VStack(spacing: 16) {
                        ContentUnavailableView {
                            Label {
                                Text("书库概览")
                            } icon: {
                                NoctuaIcon(name: .library, size: 26, strokeWidth: 1.5, color: .secondary)
                            }
                        } description: {
                            Text("点选任意图书查看版本、书架归属与笔记详情。")
                        } actions: {
                            Button("导入图书…") { library.importing = true }
                                .buttonStyle(NoctuaPrimaryButtonStyle())
                        }
                    }
                    .padding()
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(NoctuaTheme.inspector(scheme))
        }

        private func header(_ book: Book) -> some View {
            VStack(alignment: .leading, spacing: 14) {
                HStack(alignment: .center, spacing: 12) {
                    Cover(book: book, width: 60)
                        .shadow(color: .black.opacity(scheme == .dark ? 0.42 : 0.14), radius: 8, y: 4)
                    VStack(alignment: .leading, spacing: 4) {
                        Text(book.title)
                            .font(.system(size: 16, weight: .semibold, design: .serif))
                            .lineLimit(2)
                        Text(book.author)
                            .font(.callout)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                        Text(book.progress == nil ? "尚未开始阅读" : "已读 \(Int(book.percent))%")
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(book.percent > 0 ? Color.jadeInk : .secondary)
                            .padding(.top, 2)
                    }
                    Spacer(minLength: 0)
                }

                HStack(spacing: 8) {
                    Button {
                        library.perform { try await library.open(book) }
                    } label: {
                        HStack(spacing: 6) {
                            NoctuaIcon(
                                name: .bookOpen, size: 13.5, strokeWidth: 1.85,
                                color: scheme == .dark ? Color.white.opacity(0.92) : Color(hex: 0x1A1A1A))
                            Text(book.percent > 0 ? "继续阅读" : "开始阅读")
                        }
                        .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))

                    Button {
                        library.perform { try await library.open(book, title: true) }
                    } label: {
                        NoctuaIcon(
                            name: .bookText, size: 13.5, strokeWidth: 1.7,
                            color: scheme == .dark ? .white.opacity(0.86) : Color(hex: 0x1A1A1A),
                            label: "扉页")
                    }
                    .buttonStyle(NoctuaCircleIconButtonStyle(size: 28))
                    .help("查看扉页")
                }
            }
        }

        private func metrics(_ book: Book) -> some View {
            let bookNotes = library.notes(for: book.id).count
            return HStack(spacing: 0) {
                metricCell("进度", value: "\(Int(book.percent))%")
                Divider().frame(height: 22).overlay(NoctuaTheme.hairline(scheme))
                metricCell("格式", value: book.primaryFormat)
                Divider().frame(height: 22).overlay(NoctuaTheme.hairline(scheme))
                metricCell("笔记", value: "\(bookNotes)")
            }
            .padding(.vertical, 9)
            .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 10))
            .overlay(
                RoundedRectangle(cornerRadius: 10)
                    .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
            )
        }

        private func metricCell(_ title: String, value: String) -> some View {
            VStack(spacing: 2) {
                Text(value)
                    .font(.system(size: 13.5, weight: .semibold).monospacedDigit())
                    .lineLimit(1)
                Text(title)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity)
        }

        private func synopsisSection(_ text: String) -> some View {
            VStack(alignment: .leading, spacing: 6) {
                sectionTitle("简介")
                Text(text)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineSpacing(4)
                    .lineLimit(expanded ? nil : 4)
                    .textSelection(.enabled)
                if text.count > 90 {
                    Button(expanded ? "收起" : "展开全文") { expanded.toggle() }
                        .buttonStyle(.plain)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(Color.jadeInk)
                }
            }
        }

        private func editionsSection(_ book: Book) -> some View {
            let formats = book.formats.isEmpty ? [book.primaryFormat] : book.formats
            return VStack(alignment: .leading, spacing: 8) {
                sectionTitle("格式与版本")
                HStack(spacing: 6) {
                    ForEach(formats, id: \.self) { fmt in
                        Text(fmt)
                            .font(.system(size: 11, weight: .semibold, design: .monospaced))
                            .foregroundStyle(.primary.opacity(0.88))
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(NoctuaTheme.surfaceElevated(scheme), in: RoundedRectangle(cornerRadius: 6))
                            .overlay(
                                RoundedRectangle(cornerRadius: 6)
                                    .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                            )
                    }
                    Spacer()
                    if !formats.contains("EPUB") {
                        Button {
                            converting = true
                            library.perform {
                                defer { converting = false }
                                try await library.convertBook(book)
                            }
                        } label: {
                            if converting {
                                ProgressView().controlSize(.mini)
                            } else {
                                HStack(spacing: 5) {
                                    NoctuaIcon(
                                        name: .sync, size: 12.5, strokeWidth: 1.75,
                                        color: scheme == .dark ? .white.opacity(0.88) : Color(hex: 0x1A1A1A))
                                    Text("转为 EPUB")
                                }
                            }
                        }
                        .buttonStyle(NoctuaSecondaryButtonStyle(compact: true))
                        .disabled(converting)
                    }
                }
            }
        }

        private func shelvesSection(_ book: Book) -> some View {
            VStack(alignment: .leading, spacing: 8) {
                sectionTitle("所属书架")
                VStack(spacing: 5) {
                    ForEach(library.shelves) { shelf in
                        let inside = book.collections?.contains(shelf.id) == true
                        Button {
                            library.change(
                                inside ? "remove" : "add",
                                fields: ["collection": shelf.id, "book": book.id])
                        } label: {
                            HStack(spacing: 8) {
                                NoctuaIcon(
                                    name: inside ? .circleCheck : .circle,
                                    size: 14.5, strokeWidth: 1.75,
                                    color: inside ? Color.jadeInk : .secondary)
                                Text(shelf.name)
                                    .font(.callout)
                                    .foregroundStyle(.primary)
                                Spacer()
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 7)
                            .background(
                                inside ? NoctuaTheme.surfaceElevated(scheme) : NoctuaTheme.surface(scheme),
                                in: RoundedRectangle(cornerRadius: 8)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: 8)
                                    .strokeBorder(
                                        inside ? Color.jade.opacity(0.35) : NoctuaTheme.hairline(scheme),
                                        lineWidth: 0.75)
                            )
                            .contentShape(RoundedRectangle(cornerRadius: 8))
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }

        private func notesSection(_ book: Book) -> some View {
            let items = library.notes(for: book.id)
            return VStack(alignment: .leading, spacing: 8) {
                HStack {
                    sectionTitle("近期笔记")
                    Spacer()
                    if !items.isEmpty {
                        Button("全部 \(items.count) 条") {
                            library.space = .thoughts
                        }
                        .buttonStyle(.plain)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(Color.jadeInk)
                    }
                }
                if items.isEmpty {
                    Text("在阅读页划词或批注后，会在这里同步显示。")
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                } else {
                    VStack(spacing: 8) {
                        ForEach(items.prefix(3)) { note in
                            Button {
                                library.perform { try await library.open(book, at: note.locator) }
                            } label: {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(note.selectedText ?? "")
                                        .font(.callout)
                                        .lineLimit(2)
                                        .foregroundStyle(.primary)
                                    if let thought = note.noteMarkdown, !thought.isEmpty {
                                        Text(thought)
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                            .lineLimit(2)
                                    }
                                }
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(.leading, 10)
                                .padding(.vertical, 7)
                                .padding(.trailing, 8)
                                .overlay(alignment: .leading) {
                                    Capsule()
                                        .fill((Highlight(rawValue: note.styleColor ?? "") ?? .amber).color)
                                        .frame(width: 2.5)
                                        .padding(.vertical, 5)
                                        .padding(.leading, 3)
                                }
                                .background(NoctuaTheme.surface(scheme), in: RoundedRectangle(cornerRadius: 8))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 8)
                                        .strokeBorder(NoctuaTheme.hairline(scheme), lineWidth: 0.75)
                                )
                                .contentShape(RoundedRectangle(cornerRadius: 8))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
        }

        private func sectionTitle(_ title: String) -> some View {
            Text(title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
        }
    }
#endif
