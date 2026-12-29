import type { Page } from "@playwright/test";

export type MockFormat = "fb2" | "epub";

export type MockBook = ReturnType<typeof mockBook>;

export type MockConfig = {
  version?: string;
  view?: "grid" | "list";
  sort?: string;
  books?: MockBook[];
  loadResult?: any;
  metadata?: any;
  exportPath?: string;
  reportPath?: string;
  deleteResult?: { deleted: number; errors: string[] };
  deleteFilesResult?: { deleted: number; booksRemoved: number; errors: string[] };
};

/** mockBook builds a library book payload accepted by the Svelte frontend. */
export function mockBook(id: string, title: string, author: string, formats: MockFormat[] = ["fb2"]) {
  const dir = `${author}\\${title} (${id})`;
  const base = 1700000000 + Number(id.replace(/\D/g, "")) * 86400;
  const fmt = (format: MockFormat, i: number) => ({
    format,
    path: `${dir}\\${title}.${format}`,
    size: (i + 1) * 1024 * 1024,
    modTime: base,
    processed: "",
    processedVer: "",
    processedDate: "",
    warnings: [],
    err: "",
  });
  return {
    id,
    num: 0,
    path: dir,
    authorDir: author,
    title,
    authors: [author],
    series: "",
    seriesNum: "",
    lang: "ru",
    isbn: "",
    hasCover: false,
    thumbKey: "",
    processed: "",
    processedVer: "",
    processedDate: "",
    warnings: [] as string[],
    err: "",
    formats: formats.map(fmt),
    size: formats.length * 1024 * 1024,
    modTime: base,
  };
}

/** loadResult returns a compact editor payload for the given book. */
export function mockLoadResult(book: MockBook, opts: { saved?: boolean } = {}) {
  const enabled = !opts.saved;
  return {
    path: book.formats[0]?.path || `${book.path}\\${book.title}.fb2`,
    name: book.title,
    meta: { title: book.title, author: book.authors[0], lang: "ru", sections: 1, hasCover: false },
    rules: [
      { id: "quotes", name: "Кавычки-ёлочки «…»", category: "typography", level: "B", count: 1, enabled },
      { id: "mixed-script", name: "Латиница вместо кириллицы в слове", category: "spelling", level: "B", count: 1, enabled: true },
      { id: "nbsp-prep", name: "Неразрывный пробел в предлогах", category: "typography", level: "B", count: 0, enabled: true },
    ],
    findings: [
      { ruleId: "quotes", section: "Глава 1", context: 'Он сказал "да"', afterContext: "Он сказал «да»", before: '"да"', after: "«да»" },
    ],
    total: enabled ? 2 : 1,
    truncated: false,
    guardRejected: 0,
    profile: "ru",
    processed: "",
    warnings: [],
    ruleSetSaved: !!opts.saved,
  };
}

/**
 * installMock installs a fake Wails bridge (window.go / window.runtime) before
 * the app loads. Calls are recorded in window.__E2E__.calls so tests can check
 * which backend method received which arguments, and in which order.
 */
export async function installMock(page: Page, config: MockConfig = {}): Promise<void> {
  const initial = {
    version: config.version ?? "2026.12.29",
    view: config.view ?? "list",
    sort: config.sort ?? "title:asc",
    books: config.books ?? [],
    loadResult: config.loadResult ?? null,
    metadata: config.metadata ?? null,
    exportPath: config.exportPath ?? "C:\\Library\\Экспорт.epub",
    reportPath: config.reportPath ?? "C:\\Library\\report.md",
    deleteResult: config.deleteResult ?? null,
    deleteFilesResult: config.deleteFilesResult ?? null,
  };
  await page.addInitScript((seed) => {
    const clone = <T>(v: T): T => (v === undefined ? v : JSON.parse(JSON.stringify(v)));
    const state: any = clone(seed);
    const calls: { method: string; args: any[] }[] = [];
    const listeners = new Map<string, Set<(data: any) => void>>();
    const record = (method: string, args: any[]) => calls.push({ method, args: clone(args) });
    const emit = (name: string, data?: any) => {
      listeners.get(name)?.forEach((cb) => cb(data));
    };
    const snapshot = () => ({
      root: "C:\\Library",
      books: clone(state.books),
      stats: {
        total: state.books.length,
        authors: new Set(state.books.map((b: any) => b.authors[0] || "")).size,
        series: 0,
        fb2: state.books.filter((b: any) => b.formats.some((f: any) => f.format === "fb2")).length,
        epub: state.books.filter((b: any) => b.formats.some((f: any) => f.format === "epub")).length,
        needConvert: state.books.filter((b: any) => b.formats.some((f: any) => f.format === "fb2") && !b.formats.some((f: any) => f.format === "epub")).length,
        noCover: state.books.length,
        warned: 0,
        processed: 0,
        readErrors: 0,
        size: state.books.reduce((n: number, b: any) => n + b.size, 0),
      },
      view: state.view,
      sort: state.sort,
    });
    const loadResult = () => clone(state.loadResult);
    const applyEnabled = (enabled: string[]) => {
      const r = loadResult();
      if (!r) return r;
      const on = new Set(enabled);
      r.rules = r.rules.map((x: any) => ({ ...x, enabled: on.has(x.id) }));
      r.ruleSetSaved = r.rules.some((x: any) => !x.enabled);
      r.total = r.rules.filter((x: any) => x.enabled).reduce((n: number, x: any) => n + x.count, 0);
      r.findings = r.findings.filter((f: any) => on.has(f.ruleId));
      state.loadResult = r;
      return clone(r);
    };

    const App: Record<string, (...args: any[]) => any> = {
      Version: async () => { record("Version", []); return state.version; },
      LibraryState: async () => { record("LibraryState", []); return snapshot(); },
      LibrarySetPrefs: async (view: string, sort: string) => {
        record("LibrarySetPrefs", [view, sort]);
        state.view = view;
        state.sort = sort;
      },
      LibraryRescan: async () => {
        record("LibraryRescan", []);
        setTimeout(() => emit("library:scan:done", { added: 0, removed: 0, updated: 0, errors: 0, cancelled: false }), 0);
      },
      LibraryScanCancel: async () => { record("LibraryScanCancel", []); },
      LibraryRefresh: async () => { record("LibraryRefresh", []); return false; },
      LibraryPickFiles: async () => { record("LibraryPickFiles", []); return []; },
      LibraryPickImportFolder: async () => { record("LibraryPickImportFolder", []); return ""; },
      LibraryCover: async (id: string) => { record("LibraryCover", [id]); return ""; },
      LibraryReveal: async (path: string) => { record("LibraryReveal", [path]); },
      LibraryChangeRoot: async () => { record("LibraryChangeRoot", []); return ""; },
      LibraryDelete: async (paths: string[]) => {
        record("LibraryDelete", [paths]);
        if (state.deleteResult) return clone(state.deleteResult);
        const before = state.books.length;
        state.books = state.books.filter((b: any) => !paths.includes(b.path));
        return { deleted: before - state.books.length, errors: [] };
      },
      LibraryDeleteFiles: async (paths: string[], kinds: string[]) => {
        record("LibraryDeleteFiles", [paths, kinds]);
        if (state.deleteFilesResult) return clone(state.deleteFilesResult);
        let deleted = 0;
        let booksRemoved = 0;
        const remove = new Set(kinds);
        for (const b of [...state.books]) {
          if (!paths.includes(b.path)) continue;
          const kept = b.formats.filter((f: any) => !remove.has(f.format));
          deleted += b.formats.length - kept.length;
          if (kept.length === 0) {
            state.books = state.books.filter((x: any) => x.id !== b.id);
            booksRemoved++;
          } else {
            b.formats = kept;
            b.size = kept.reduce((n: number, f: any) => n + f.size, 0);
          }
        }
        return { deleted, booksRemoved, errors: [] };
      },
      Open: async () => { record("Open", []); return loadResult(); },
      OpenPath: async (path: string) => { record("OpenPath", [path]); return loadResult(); },
      Reload: async (enabled: string[]) => { record("Reload", [enabled]); return applyEnabled(enabled); },
      ResetRuleSet: async () => {
        record("ResetRuleSet", []);
        const r = loadResult();
        if (!r) return null;
        return applyEnabled(r.rules.map((x: any) => x.id));
      },
      GetMetadata: async () => { record("GetMetadata", []); return clone(state.metadata); },
      SetMetadata: async (meta: any) => { record("SetMetadata", [meta]); state.metadata = clone(meta); },
      CleanTitleTags: async (title: string) => { record("CleanTitleTags", [title]); return title.replace(/\s*[\[{][^\]}]*[\]}]\s*/g, " ").trim(); },
      Export: async () => { record("Export", []); return state.exportPath; },
      ExportReport: async () => { record("ExportReport", []); return state.reportPath; },
      PreviewInfo: async () => {
        record("PreviewInfo", []);
        return { pageCount: 1, toc: [], page: { index: 0, title: "Глава 1", html: "<p>Текст главы.</p>" } };
      },
      PreviewPage: async (n: number) => { record("PreviewPage", [n]); return { index: n, title: "Глава 1", html: "<p>Текст главы.</p>" }; },
      CoverInfo: async () => {
        record("CoverInfo", []);
        return { hasOriginal: false, originalDataUri: "", templateCount: 0, wallpaperDir: "", applied: false, plateEnabled: true };
      },
      SetCoverPlate: async (v: boolean) => { record("SetCoverPlate", [v]); },
      ApplyCover: async () => { record("ApplyCover", []); },
      ClearCover: async () => { record("ClearCover", []); },
      CheckEPUB: async (p: string) => { record("CheckEPUB", [p]); return p; },
    };

    (window as any).__E2E__ = { calls, state, emit, snapshot };
    (window as any).go = { main: { App } };
    (window as any).runtime = {
      EventsOnMultiple: (name: string, cb: (data: any) => void) => {
        if (!listeners.has(name)) listeners.set(name, new Set());
        listeners.get(name)!.add(cb);
        return () => listeners.get(name)?.delete(cb);
      },
      EventsOff: (...names: string[]) => { names.forEach((n) => listeners.delete(n)); },
      EventsOffAll: () => listeners.clear(),
      EventsEmit: (name: string, data?: any) => emit(name, data),
      OnFileDrop: () => {},
      OnFileDropOff: () => {},
      WindowSetDarkTheme: () => {},
      WindowSetLightTheme: () => {},
      WindowSetSystemDefaultTheme: () => {},
    };
  }, initial);
}

/** getCalls returns all backend calls recorded by the fake bridge. */
export async function getCalls(page: Page): Promise<{ method: string; args: any[] }[]> {
  return page.evaluate(() => (window as any).__E2E__.calls);
}

/** callsOf returns recorded calls of one backend method. */
export async function callsOf(page: Page, method: string): Promise<any[][]> {
  const calls = await getCalls(page);
  return calls.filter((c) => c.method === method).map((c) => c.args);
}
