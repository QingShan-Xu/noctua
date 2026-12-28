import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

// Run only the bundled, trusted examples with fixture hosts.
function call(id, input, host = {}) {
  const url = new URL(`./examples/${id}/main.js`, import.meta.url);
  const source = readFileSync(url, "utf8");
  return structuredClone(runInNewContext(source + "\nrun(input, host)", { input, host }));
}

test("OPDS search encodes the query and maps author records", () => {
  const result = call("opds-public-catalog", { query: "A & B" }, {
    getJSON(url) {
      assert.equal(url, "https://catalog.example/search?q=A%20%26%20B");
      return { publications: [{
        metadata: { title: "Fixture", author: [{ name: "test" }] },
        links: [{ rel: "self", href: "https://catalog.example/item/1" }],
      }] };
    },
  });
  assert.deepEqual(result, [{
    title: "Fixture", authors: ["test"], book_url: "https://catalog.example/item/1", description: "",
  }]);
});

test("metadata normalizes Atom fields and rejects invalid IDs", () => {
  const result = call("arxiv-metadata", { id: "2601.01234v2" }, {
    getAtom(url) {
      assert.equal(url, "https://papers.test/api/query?id_list=2601.01234v2");
      return { entries: [{ title: "Line\nbreak", authors: [], summary: " Text " }] };
    },
  });
  assert.equal(result.title, "Line break");
  assert.equal(result.description, "Text");
  assert.throws(() => call("arxiv-metadata", { id: "?" }), /Invalid preprint/);
});

test("cleanup preserves verse and paragraph boundaries", () => {
  const text = "山\r\n水\n\n月";
  assert.equal(call("cjk-editorial-purify", { kind: "paragraph", text }), "山水\n\n月");
  assert.equal(call("cjk-editorial-purify", { kind: "verse", text }), text);
});

test("speech hands a bounded rate to the host", () => {
  const result = call("local-kokoro-tts", { text: "  Read  ", speed: 20 }, {
    synthesizeLocal: request => request,
  });
  assert.deepEqual(result, { engine: "kokoro", text: "Read", speed: 2 });
});

test("daily note quotes every selected line", () => {
  const result = call("obsidian-daily-notes", {
    book_title: "Book", selected_text: "First\nSecond", note_markdown: "Note",
  }, { appendMarkdown: (target, text) => ({ target, text }) });
  assert.deepEqual(result, { target: "daily-note", text: "\n### Book\n\n> First\n> Second\n\nNote\n" });
});
