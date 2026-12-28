function run(input, host) {
  const id = String(input.id).trim();
  if (!/^([0-9]{4}\.[0-9]{4,5}|[a-z-]+(\.[A-Z]{2})?\/[0-9]{7})(v[1-9][0-9]*)?$/.test(id)) {
    throw new Error("Invalid preprint identifier");
  }
  const feed = host.getAtom("https://papers.test/api/query?id_list=" + encodeURIComponent(id));
  const entry = feed.entries[0];
  if (!entry) return null;
  return {
    title: entry.title.replace(/\s+/g, " ").trim(),
    authors: entry.authors.map(author => author.name),
    description: entry.summary.trim(),
    language: entry.language || "",
    custom_meta: { arxiv: id }
  };
}
