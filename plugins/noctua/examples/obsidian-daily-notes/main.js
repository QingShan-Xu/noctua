function run(input, host) {
  const title = input.book_title.trim().replace(/\s+/g, " ");
  const quote = input.selected_text.trim().split(/\r\n?|\n/).map(line => "> " + line).join("\n");
  const note = (input.note_markdown || "").trim();
  const body = ["### " + title, quote, note].filter(Boolean).join("\n\n");
  return host.appendMarkdown("daily-note", "\n" + body + "\n");
}
