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

export type SortKey = "title" | "author" | "series" | "mtime" | "added" | "size";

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
