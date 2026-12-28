function run(input, host) {
  const url = "https://catalog.example/search?q=" + encodeURIComponent(input.query);
  const feed = host.getJSON(url);
  return feed.publications.map(publication => {
    const meta = publication.metadata;
    const authors = [].concat(meta.author || []);
    const link = publication.links.find(link => link.rel === "self");
    return {
      title: meta.title,
      authors: authors.map(author => typeof author === "string" ? author : author.name),
      book_url: link ? link.href : meta.identifier,
      description: meta.description || ""
    };
  });
}
