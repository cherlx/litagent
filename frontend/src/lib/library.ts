import { LibraryCover } from "../../wailsjs/go/main/App";
import type { library, main } from "../../wailsjs/go/models";

export type LibBook = library.Book;
export type LibFormat = library.Format;
export type LibStats = library.Stats;
export type LibState = main.LibraryStateView;

export type ScanProgress = {
  rootPath: string;
  path: string;
  file: string;
  cur: number;
  total: number;
  found: number;
};

export type ScanDone = {
  added: number;
  removed: number;
  updated: number;
  errors: number;
  cancelled: boolean;
  error?: string;
};

export type ImportProgress = {
  index: number;
  done: number;
  total: number;
  path: string;
  title: string;
  status: string;
  error?: string;
};

export type ImportResult = {
  path: string;
  title: string;
  status: string;
  error?: string;
  bookDir?: string;
};

export type ImportDone = {
  results: ImportResult[];
  added: number;
  formats: number;
  skipped: number;
  errors: number;
  cancelled: boolean;
  error?: string;
};

export type ConvertProgress = {
  done: number;
  total: number;
  index: number;
  path: string;
  title: string;
  status: string;
  outPath?: string;
  error?: string;
};

export type ConvertResult = {
  path: string;
  title: string;
  status: string;
  outPath?: string;
  error?: string;
};

export type ConvertDone = {
  results: ConvertResult[];
  cancelled: boolean;
};

export type ConvertPhase = "setup" | "progress" | "done";
export type ConvertStatus = { status: string; error?: string; outPath?: string };

export type SliceKey =
  | "all"
  | "authors"
  | "series"
  | "storage"
  | "need-convert"
  | "no-cover"
  | "warned"
  | "processed"
  | "unprocessed";

export type SortKey = "title" | "author" | "series" | "format" | "processed" | "lang" | "size" | "mtime" | "added";
export type SortDir = "asc" | "desc";
export type SortSpec = { key: SortKey; dir: SortDir };

export const SORT_KEYS: SortKey[] = ["title", "author", "series", "format", "processed", "lang", "size", "mtime", "added"];

export const SORT_DEFAULT_DIR: Record<SortKey, SortDir> = {
  title: "asc",
  author: "asc",
  series: "asc",
  format: "asc",
  processed: "desc",
  lang: "asc",
  size: "desc",
  mtime: "desc",
  added: "desc",
};

export function isSortKey(s: string): s is SortKey {
  return (SORT_KEYS as string[]).includes(s);
}

/** Parses a persisted sort value ("size" or "size:asc" / "size:desc"). */
export function parseSort(raw: string | null | undefined): SortSpec {
  const parts = String(raw || "").split(":");
  if (!isSortKey(parts[0])) return { key: "title", dir: SORT_DEFAULT_DIR.title };
  const key = parts[0];
  const dir: SortDir = parts[1] === "asc" || parts[1] === "desc" ? parts[1] : SORT_DEFAULT_DIR[key];
  return { key, dir };
}

/** Serializes sort state for LibrarySetPrefs. */
export function formatSort(spec: SortSpec): string {
  return `${spec.key}:${spec.dir}`;
}

export type DeleteChoice = { mode: "all" | "formats"; kinds: string[] };

export const SLICES: Record<SliceKey, { title: string; icon: string; tip: string }> = {
  all: { title: "Все книги", icon: "library", tip: "Все книги в библиотеке" },
  authors: { title: "Авторы", icon: "users", tip: "Книги по авторам" },
  series: { title: "Серии", icon: "bookmark", tip: "Книги по сериям" },
  storage: { title: "Хранилище", icon: "folder", tip: "Папка библиотеки: где лежат книги, как добавить ещё и сменить расположение" },
  "need-convert": { title: "Нужна конвертация", icon: "convert", tip: "Книги с FB2, у которых ещё нет EPUB" },
  "no-cover": { title: "Без обложки", icon: "image", tip: "Книги, для которых не найдено обложки" },
  warned: { title: "С замечаниями", icon: "alert", tip: "Книги с замечаниями проверки разметки" },
  processed: { title: "Обработано", icon: "check-circle", tip: "Обработано в litagent: EPUB собран или исправлен нашим приложением (в файле есть метка litagent:processed)" },
  unprocessed: { title: "Не обработано", icon: "x", tip: "Книги без метки litagent — ещё не проходили через litagent" },
};

export function norm(s: string): string {
  return String(s || "").toLowerCase().replace(/ё/g, "е").trim();
}

export function plural(n: number, forms: [string, string, string]): string {
  const a = Math.abs(n) % 100;
  const b = a % 10;
  if (a > 10 && a < 20) return forms[2];
  if (b > 1 && b < 5) return forms[1];
  if (b === 1) return forms[0];
  return forms[2];
}

export function authorOf(e: LibBook): string {
  const list = Array.isArray(e.authors) ? e.authors.filter(Boolean) : [];
  return list.length ? list.join(", ") : "Без автора";
}

export function hasFormat(b: LibBook, format: string): boolean {
  return (b.formats || []).some((f) => f.format === format);
}

export function formatOf(b: LibBook, format: string): LibFormat | undefined {
  return (b.formats || []).find((f) => f.format === format);
}

export function formatPath(b: LibBook, format: string): string {
  return formatOf(b, format)?.path || "";
}

export function fb2Path(b: LibBook): string {
  return formatPath(b, "fb2");
}

/** Primary file for opening: EPUB when present, otherwise FB2. */
export function primaryPath(b: LibBook): string {
  return formatPath(b, "epub") || formatPath(b, "fb2");
}

export function needsConvert(b: LibBook): boolean {
  return hasFormat(b, "fb2") && !hasFormat(b, "epub");
}

export function fmtLabel(format: string): string {
  return format === "epub" ? "EPUB" : format === "fb2" ? "FB2" : format.toUpperCase();
}

export function formatLabels(b: LibBook): string[] {
  return (b.formats || []).map((f) => fmtLabel(f.format));
}

/** Stable sort key for the Format column: format names, alphabetically. */
export function formatSortKey(b: LibBook): string {
  return formatLabels(b)
    .slice()
    .sort((x, y) => x.localeCompare(y, "ru"))
    .join("+")
    .toLowerCase();
}

/** Sort key for the Processed column: processed (1) sorts above raw (0). */
export function processedSortKey(b: LibBook): string {
  if (!isProcessed(b)) return "0";
  const f = (b.formats || []).find((x) => x.processed || x.processedVer);
  const date = b.processedDate || f?.processedDate || "";
  const ver = b.processedVer || f?.processedVer || "";
  return `1|${date}|${ver}`;
}

export function isProcessed(b: LibBook): boolean {
  if (b.processed || b.processedVer) return true;
  return (b.formats || []).some((f) => !!(f.processed || f.processedVer));
}

export function processedTip(b: LibBook): string {
  const f = (b.formats || []).find((x) => x.processed || x.processedVer);
  const ver = b.processedVer || f?.processedVer || "litagent";
  const date = b.processedDate || f?.processedDate || "";
  return date ? `Обработано в litagent ${ver} · ${date}` : `Обработано в litagent ${ver}`;
}

/** Sorts library books by a column key and direction; ties fall back to title/id. */
export function sortBooks(list: LibBook[], key: SortKey, dir: SortDir): LibBook[] {
  const sign = dir === "asc" ? 1 : -1;
  const arr = list.slice();
  arr.sort((a, b) => {
    let c = 0;
    switch (key) {
      case "author":
        c = authorOf(a).localeCompare(authorOf(b), "ru");
        break;
      case "series":
        c = (a.series || "яяя").localeCompare(b.series || "яяя", "ru") ||
          (Number(a.seriesNum) || 0) - (Number(b.seriesNum) || 0);
        break;
      case "format":
        c = formatSortKey(a).localeCompare(formatSortKey(b), "ru");
        break;
      case "processed":
        c = processedSortKey(a).localeCompare(processedSortKey(b), "ru");
        break;
      case "lang":
        c = (a.lang || "").localeCompare(b.lang || "", "ru");
        break;
      case "size":
        c = (Number(a.size) || 0) - (Number(b.size) || 0);
        break;
      case "mtime":
      case "added":
        c = (Number(a.modTime) || 0) - (Number(b.modTime) || 0);
        break;
      default:
        c = a.title.localeCompare(b.title, "ru");
    }
    if (c !== 0) return c * sign;
    return a.title.localeCompare(b.title, "ru") || a.id.localeCompare(b.id);
  });
  return arr;
}

export function fmtSize(bytes: number): string {
  if (!bytes || bytes < 0) return "—";
  if (bytes >= 1024 * 1024) return (bytes / 1024 / 1024).toFixed(1).replace(".", ",") + " МБ";
  return Math.max(1, Math.round(bytes / 1024)) + " КБ";
}

function pad2(n: number): string {
  return n < 10 ? "0" + n : String(n);
}

export function fmtDate(unixSeconds: number): string {
  if (!unixSeconds) return "—";
  const d = new Date(unixSeconds * 1000);
  return `${pad2(d.getDate())}.${pad2(d.getMonth() + 1)}.${d.getFullYear()}`;
}

export function fmtDateTime(unixSeconds: number): string {
  if (!unixSeconds) return "—";
  const d = new Date(unixSeconds * 1000);
  return `${fmtDate(unixSeconds)} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function initials(name: string): string {
  const parts = String(name || "").replace(/,/g, " ").split(/\s+/).filter(Boolean);
  if (!parts.length) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[1][0]).toUpperCase();
}

export function sliceCount(key: SliceKey, stats: LibStats): number | null {
  switch (key) {
    case "all": return stats.total;
    case "authors": return stats.authors;
    case "series": return stats.series;
    case "storage": return null;
    case "need-convert": return stats.needConvert;
    case "no-cover": return stats.noCover;
    case "warned": return stats.warned;
    case "processed": return stats.processed;
    case "unprocessed": return stats.total - stats.processed;
  }
}

export function isBookSlice(key: SliceKey): boolean {
  return key === "all" || key === "need-convert" || key === "no-cover" || key === "warned" || key === "processed" || key === "unprocessed";
}

const coverCache = new Map<string, string>();

export async function loadCover(e: LibBook): Promise<string> {
  if (!e.hasCover) return "";
  const key = `${e.id}:${e.thumbKey}`;
  const cached = coverCache.get(key);
  if (cached !== undefined) return cached;
  try {
    const uri = await LibraryCover(e.id);
    coverCache.set(key, uri || "");
    return uri || "";
  } catch {
    coverCache.set(key, "");
    return "";
  }
}

export function clearCoverCache(): void {
  coverCache.clear();
}
