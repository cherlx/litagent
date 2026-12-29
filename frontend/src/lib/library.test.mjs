import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const dir = path.dirname(fileURLToPath(import.meta.url));
let src = fs.readFileSync(path.join(dir, "library.ts"), "utf8");
// The only value import in library.ts is a Wails binding; stub it so the pure
// helpers can be transpiled and tested in plain Node.
src = src.replace(/^import \{ LibraryCover \}.*$/m, 'const LibraryCover = async (_id: string) => "";');
const js = ts.transpileModule(src, {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
}).outputText;
const mod = await import("data:text/javascript;base64," + Buffer.from(js, "utf8").toString("base64"));
const {
  parseSort, formatSort, SORT_DEFAULT_DIR, sortBooks, formatSortKey, processedSortKey,
  isSortKey, norm, plural, authorOf, hasFormat, formatOf, formatPath, fb2Path, primaryPath,
  needsConvert, fmtLabel, formatLabels, isProcessed, processedTip, fmtSize, fmtDate,
  fmtDateTime, initials, sliceCount, isBookSlice,
} = mod;

const book = (over) => ({
  id: "id-" + over.title,
  title: "",
  authors: [],
  series: "",
  seriesNum: "",
  lang: "",
  size: 0,
  modTime: 0,
  processed: "",
  processedVer: "",
  processedDate: "",
  formats: [],
  ...over,
});

const books = [
  book({
    title: "Бета", authors: ["Иванов"], series: "Серия A", seriesNum: "2", lang: "ru",
    size: 200, modTime: 100, formats: [{ format: "fb2" }],
  }),
  book({
    title: "Альфа", authors: ["Петров"], series: "Серия A", seriesNum: "1", lang: "en",
    size: 100, modTime: 300, processed: "v1;2026-01-01", processedVer: "v1",
    processedDate: "2026-01-01", formats: [{ format: "epub" }, { format: "fb2" }],
  }),
  book({
    title: "Гамма", authors: ["Иванов"], series: "", lang: "", size: 300, modTime: 200,
    formats: [{ format: "epub" }],
  }),
];
const titles = (list) => list.map((b) => b.title);

test("parseSort and formatSort round-trip with defaults", () => {
  assert.deepEqual(parseSort("size"), { key: "size", dir: "desc" });
  assert.deepEqual(parseSort("size:asc"), { key: "size", dir: "asc" });
  assert.deepEqual(parseSort("title"), { key: "title", dir: "asc" });
  assert.deepEqual(parseSort("processed"), { key: "processed", dir: "desc" });
  assert.deepEqual(parseSort("lang:desc"), { key: "lang", dir: "desc" });
  assert.deepEqual(parseSort("format:asc"), { key: "format", dir: "asc" });
  assert.deepEqual(parseSort(""), { key: "title", dir: "asc" });
  assert.deepEqual(parseSort("bogus:desc"), { key: "title", dir: "asc" });
  assert.deepEqual(parseSort("bogus"), { key: "title", dir: "asc" });
  assert.equal(formatSort({ key: "mtime", dir: "desc" }), "mtime:desc");
  assert.equal(formatSort({ key: "format", dir: "asc" }), "format:asc");
  for (const key of Object.keys(SORT_DEFAULT_DIR)) {
    const round = parseSort(formatSort({ key, dir: SORT_DEFAULT_DIR[key] }));
    assert.deepEqual(round, { key, dir: SORT_DEFAULT_DIR[key] });
  }
});

test("sortBooks: title and author, both directions, ties by title", () => {
  assert.deepEqual(titles(sortBooks(books, "title", "asc")), ["Альфа", "Бета", "Гамма"]);
  assert.deepEqual(titles(sortBooks(books, "title", "desc")), ["Гамма", "Бета", "Альфа"]);
  assert.deepEqual(titles(sortBooks(books, "author", "asc")), ["Бета", "Гамма", "Альфа"]);
  assert.deepEqual(titles(sortBooks(books, "author", "desc")), ["Альфа", "Бета", "Гамма"]);
});

test("sortBooks: series sorts by name then series number", () => {
  assert.deepEqual(titles(sortBooks(books, "series", "asc")), ["Альфа", "Бета", "Гамма"]);
  assert.deepEqual(titles(sortBooks(books, "series", "desc")), ["Гамма", "Бета", "Альфа"]);
});

test("sortBooks: format, processed, lang", () => {
  assert.equal(formatSortKey(books[0]), "fb2");
  assert.equal(formatSortKey(books[1]), "epub+fb2");
  assert.equal(formatSortKey(books[2]), "epub");
  assert.deepEqual(titles(sortBooks(books, "format", "asc")), ["Гамма", "Альфа", "Бета"]);
  assert.deepEqual(titles(sortBooks(books, "format", "desc")), ["Бета", "Альфа", "Гамма"]);

  assert.equal(processedSortKey(books[0]), "0");
  assert.ok(processedSortKey(books[1]).startsWith("1|2026-01-01|"));
  assert.deepEqual(titles(sortBooks(books, "processed", "desc")), ["Альфа", "Бета", "Гамма"]);
  assert.deepEqual(titles(sortBooks(books, "processed", "asc")), ["Бета", "Гамма", "Альфа"]);

  assert.deepEqual(titles(sortBooks(books, "lang", "asc")), ["Гамма", "Альфа", "Бета"]);
  assert.deepEqual(titles(sortBooks(books, "lang", "desc")), ["Бета", "Альфа", "Гамма"]);
});

test("sortBooks: size, mtime, added, and numeric ties", () => {
  assert.deepEqual(titles(sortBooks(books, "size", "asc")), ["Альфа", "Бета", "Гамма"]);
  assert.deepEqual(titles(sortBooks(books, "size", "desc")), ["Гамма", "Бета", "Альфа"]);
  assert.deepEqual(titles(sortBooks(books, "mtime", "desc")), ["Альфа", "Гамма", "Бета"]);
  assert.deepEqual(titles(sortBooks(books, "mtime", "asc")), ["Бета", "Гамма", "Альфа"]);
  assert.deepEqual(titles(sortBooks(books, "added", "desc")), ["Альфа", "Гамма", "Бета"]);
  // Equal keys fall back to the title (always ascending) regardless of direction.
  const tie = [
    book({ title: "Яблоко", authors: ["Автор"], size: 10 }),
    book({ title: "Арбуз", authors: ["Автор"], size: 10 }),
  ];
  assert.deepEqual(titles(sortBooks(tie, "author", "asc")), ["Арбуз", "Яблоко"]);
  assert.deepEqual(titles(sortBooks(tie, "author", "desc")), ["Арбуз", "Яблоко"]);
  // Input list is not mutated.
  const snapshot = titles(books);
  sortBooks(books, "size", "asc");
  assert.deepEqual(titles(books), snapshot);
});

test("library helpers: text, plural, authors and formats", () => {
  assert.equal(norm("  ЁЛКА "), "елка");
  assert.equal(norm(""), "");
  assert.equal(plural(1, ["книга", "книги", "книг"]), "книга");
  assert.equal(plural(3, ["книга", "книги", "книг"]), "книги");
  assert.equal(plural(11, ["книга", "книги", "книг"]), "книг");
  assert.equal(plural(22, ["книга", "книги", "книг"]), "книги");
  assert.equal(authorOf(books[0]), "Иванов");
  assert.equal(authorOf(book({ authors: ["Петров", "Иванов"] })), "Петров, Иванов");
  assert.equal(authorOf(book({ authors: [] })), "Без автора");

  assert.equal(isSortKey("size"), true);
  assert.equal(isSortKey("bogus"), false);
  assert.equal(hasFormat(books[1], "epub"), true);
  assert.equal(hasFormat(books[0], "epub"), false);
  assert.equal(formatOf(books[0], "fb2").format, "fb2");
  assert.equal(formatOf(books[0], "epub"), undefined);
  const withPaths = book({
    title: "Пути",
    formats: [{ format: "epub", path: "E.epub" }, { format: "fb2", path: "F.fb2" }],
  });
  assert.equal(formatPath(withPaths, "fb2"), "F.fb2");
  assert.equal(fb2Path(withPaths), "F.fb2");
  assert.equal(primaryPath(withPaths), "E.epub");
  assert.equal(primaryPath(books[0]), "");
  assert.equal(needsConvert(books[0]), true);
  assert.equal(needsConvert(books[1]), false);
  assert.equal(fmtLabel("fb2"), "FB2");
  assert.equal(fmtLabel("epub"), "EPUB");
  assert.equal(fmtLabel("pdf"), "PDF");
  assert.deepEqual(formatLabels(books[1]), ["EPUB", "FB2"]);
});

test("library helpers: processed state, size, dates, initials and slices", () => {
  assert.equal(isProcessed(books[0]), false);
  assert.equal(isProcessed(books[1]), true);
  assert.match(processedTip(books[1]), /^Обработано в litagent v1 · 2026-01-01$/);
  assert.equal(fmtSize(0), "—");
  assert.equal(fmtSize(-1), "—");
  assert.equal(fmtSize(100), "1 КБ");
  assert.equal(fmtSize(1024 * 1024 * 2.5), "2,5 МБ");

  const local = new Date(2026, 0, 5, 9, 7, 0).getTime() / 1000;
  assert.equal(fmtDate(0), "—");
  assert.equal(fmtDateTime(0), "—");
  assert.equal(fmtDate(local), "05.01.2026");
  assert.equal(fmtDateTime(local), "05.01.2026 09:07");
  assert.equal(initials(""), "?");
  assert.equal(initials("Пушкин"), "ПУ");
  assert.equal(initials("Лев Николаевич Толстой"), "ЛН");

  const stats = { total: 10, authors: 4, series: 2, needConvert: 3, noCover: 1, warned: 5, processed: 6 };
  assert.equal(sliceCount("all", stats), 10);
  assert.equal(sliceCount("authors", stats), 4);
  assert.equal(sliceCount("series", stats), 2);
  assert.equal(sliceCount("storage", stats), null);
  assert.equal(sliceCount("need-convert", stats), 3);
  assert.equal(sliceCount("no-cover", stats), 1);
  assert.equal(sliceCount("warned", stats), 5);
  assert.equal(sliceCount("processed", stats), 6);
  assert.equal(sliceCount("unprocessed", stats), 4);
  assert.equal(isBookSlice("all"), true);
  assert.equal(isBookSlice("authors"), false);
  assert.equal(isBookSlice("unprocessed"), true);
});
