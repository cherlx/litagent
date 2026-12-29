<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { EventsOff, EventsOn } from "../../wailsjs/runtime/runtime";
  import {
    LibraryChangeRoot,
    LibraryConvert,
    LibraryConvertCancel,
    LibraryDelete,
    LibraryDeleteFiles,
    LibraryImport,
    LibraryImportCancel,
    LibraryPickFiles,
    LibraryPickImportFolder,
    LibraryRefresh,
    LibraryRescan,
    LibraryReveal,
    LibraryScanCancel,
    LibrarySetPrefs,
    LibraryState,
  } from "../../wailsjs/go/main/App";
  import Icon from "../lib/Icon.svelte";
  import LibraryRail from "./LibraryRail.svelte";
  import LibraryTopbar from "./LibraryTopbar.svelte";
  import LibraryEmpty from "./LibraryEmpty.svelte";
  import LibraryScan from "./LibraryScan.svelte";
  import LibraryImportView from "./LibraryImport.svelte";
  import BookCover from "./BookCover.svelte";
  import ConvertDialog from "./ConvertDialog.svelte";
  import DeleteDialog from "./DeleteDialog.svelte";
  import { tip } from "../lib/tooltip";
  import { pushToast } from "../lib/toasts";
  import type { Theme } from "../lib/theme";
  import {
    SLICES,
    authorOf,
    clearCoverCache,
    fb2Path,
    fmtDate,
    fmtLabel,
    fmtSize,
    formatLabels,
    formatPath,
    formatSort,
    initials,
    isBookSlice,
    isProcessed,
    needsConvert,
    norm,
    parseSort,
    plural,
    primaryPath,
    processedTip,
    SORT_DEFAULT_DIR,
    sortBooks,
    type ConvertDone,
    type ConvertPhase,
    type ConvertProgress,
    type ConvertResult,
    type ConvertStatus,
    type DeleteChoice,
    type ImportDone,
    type ImportProgress,
    type LibBook,
    type LibStats,
    type ScanDone,
    type ScanProgress,
    type SliceKey,
    type SortDir,
    type SortKey,
  } from "../lib/library";

  export let active = true;
  export let version = "";
  export let theme: Theme;
  export let modalOpen = false;
  export let onTheme: (t: Theme) => void;
  export let onHelp: () => void;
  export let onOpenBook: (path: string, action: "open" | "preview" | "check") => void;
  export let onSelectionChange: (count: number) => void;

  let ready = false;
  let filtersLoaded = false;
  let root = "";
  let books: LibBook[] = [];
  let stats: LibStats = {
    total: 0, authors: 0, series: 0, fb2: 0, epub: 0, needConvert: 0,
    noCover: 0, warned: 0, processed: 0, readErrors: 0, size: 0,
  };

  let viewMode: "grid" | "list" = "grid";
  let sortKey: SortKey = "title";
  let sortDir: SortDir = "asc";
  let slice: SliceKey = "all";
  let search = "";
  let filterAuthor: string | null = null;
  let filterSeries: string | null = null;
  let selected: string[] = [];
  let showLimit = 120;

  let scanning: ScanProgress | null = null;
  let importing: ImportProgress | null = null;
  let openingFiles = false;
  let searchInput: HTMLInputElement | null = null;

  let convert: {
    books: LibBook[];
    phase: ConvertPhase;
    statuses: Record<string, ConvertStatus>;
    results: ConvertResult[];
    cancelled: boolean;
  } | null = null;

  let del: { books: LibBook[]; busy: boolean } | null = null;
  let deletingAll = false;

  let ctx: { book: LibBook; left: number; top: number } | null = null;
  let wasActive = false;
  let winW = 1280;
  let reloadSeq = 0;
  let syncing = false;
  let syncTimer: ReturnType<typeof setTimeout> | null = null;

  type ColDef = { key: string; label: string; w: number; min: number; resizable: boolean; hideNarrow?: boolean };
  const DEFAULT_COLS: ColDef[] = [
    { key: "num", label: "№", w: 34, min: 26, resizable: false },
    { key: "pick", label: "", w: 30, min: 24, resizable: false },
    { key: "thumb", label: "", w: 44, min: 36, resizable: false },
    { key: "title", label: "Название", w: 300, min: 150, resizable: true },
    { key: "author", label: "Автор", w: 150, min: 90, resizable: true },
    { key: "series", label: "Серия", w: 120, min: 90, resizable: true, hideNarrow: true },
    { key: "format", label: "Формат", w: 88, min: 68, resizable: true },
    { key: "processed", label: "Обработано", w: 112, min: 80, resizable: true },
    { key: "lang", label: "Язык", w: 44, min: 36, resizable: true, hideNarrow: true },
    { key: "size", label: "Размер", w: 62, min: 52, resizable: true, hideNarrow: true },
    { key: "modified", label: "Изменён", w: 86, min: 72, resizable: true },
    { key: "actions", label: "", w: 34, min: 30, resizable: false },
  ];
  const COLS_KEY = "litagent.libCols.v2";

  function clamp(v: number, lo: number, hi: number): number {
    return Math.max(lo, Math.min(hi, v));
  }
  function loadCols(): ColDef[] {
    const base = DEFAULT_COLS.map((c) => ({ ...c }));
    try {
      if (typeof localStorage === "undefined") return base;
      const raw = localStorage.getItem(COLS_KEY);
      if (!raw) return base;
      const obj = JSON.parse(raw) as Record<string, number>;
      for (const c of base) {
        const v = obj[c.key];
        if (typeof v === "number" && Number.isFinite(v)) c.w = clamp(v, c.min, c.min * 8);
      }
    } catch {
      // ignore broken/missing storage
    }
    return base;
  }
  function saveCols(): void {
    try {
      if (typeof localStorage === "undefined") return;
      const obj: Record<string, number> = {};
      for (const c of cols) obj[c.key] = Math.round(c.w * 10) / 10;
      localStorage.setItem(COLS_KEY, JSON.stringify(obj));
    } catch {
      // ignore storage errors
    }
  }

  let cols: ColDef[] = loadCols();
  let resizing: {
    key: string;
    nextKey: string;
    startX: number;
    w: number;
    nextW: number;
    totalPx: number;
    sumW: number;
  } | null = null;

  $: narrow = winW < 1180;
  $: activeCols = cols.filter((c) => !(narrow && c.hideNarrow));
  $: sumWeights = activeCols.reduce((s, c) => s + c.w, 0);
  $: gridTemplate = activeCols.map((c) => `${c.w}fr`).join(" ");

  function applyColWeights(leftKey: string, rightKey: string, newLeft: number): void {
    const left = cols.find((c) => c.key === leftKey);
    const right = cols.find((c) => c.key === rightKey);
    if (!left || !right) return;
    const pair = left.w + right.w;
    const minL = Math.min(left.min, pair * 0.5);
    const minR = Math.min(right.min, pair * 0.5);
    const wl = clamp(newLeft, minL, pair - minR);
    const wr = pair - wl;
    cols = cols.map((c) => (c.key === leftKey ? { ...c, w: wl } : c.key === rightKey ? { ...c, w: wr } : c));
  }

  function startResize(e: PointerEvent, key: string): void {
    e.preventDefault();
    e.stopPropagation();
    const idx = activeCols.findIndex((c) => c.key === key);
    if (idx < 0 || idx >= activeCols.length - 1) return;
    const left = activeCols[idx];
    const right = activeCols[idx + 1];
    const head = (e.currentTarget as HTMLElement).closest(".bl-head") as HTMLElement | null;
    const totalPx = head ? Math.max(100, head.clientWidth - 24) : 900;
    resizing = {
      key,
      nextKey: right.key,
      startX: e.clientX,
      w: left.w,
      nextW: right.w,
      totalPx,
      sumW: sumWeights,
    };
  }
  function onResizeMove(e: PointerEvent): void {
    if (!resizing) return;
    const scale = resizing.totalPx / resizing.sumW;
    const delta = (e.clientX - resizing.startX) / scale;
    applyColWeights(resizing.key, resizing.nextKey, resizing.w + delta);
  }
  function endResize(): void {
    if (!resizing) return;
    resizing = null;
    saveCols();
  }
  function resetColumn(key: string): void {
    const def = DEFAULT_COLS.find((c) => c.key === key);
    if (!def) return;
    cols = cols.map((c) => (c.key === key ? { ...c, w: def.w } : c));
    saveCols();
  }
  function onResizerKey(e: KeyboardEvent, key: string): void {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    const idx = activeCols.findIndex((c) => c.key === key);
    if (idx < 0 || idx >= activeCols.length - 1) return;
    const left = activeCols[idx];
    const right = activeCols[idx + 1];
    const step = 20;
    applyColWeights(key, right.key, left.w + (e.key === "ArrowRight" ? step : -step));
    saveCols();
  }

  function errorText(e: unknown): string {
    return e instanceof Error ? e.message : String(e);
  }

  async function reloadState(applyPrefs = false): Promise<void> {
    const seq = ++reloadSeq;
    try {
      const st = await LibraryState();
      if (seq !== reloadSeq) return; // a newer reload has started
      root = st.root || "";
      books = st.books || [];
      stats = st.stats || stats;
      if (applyPrefs || !filtersLoaded) {
        viewMode = st.view === "list" ? "list" : "grid";
        const sp = parseSort(st.sort);
        sortKey = sp.key;
        sortDir = sp.dir;
        filtersLoaded = true;
      }
      const ids = new Set(books.map((b) => b.id));
      selected = selected.filter((id) => ids.has(id));
    } catch (e) {
      if (seq !== reloadSeq) return;
      pushToast("Не удалось загрузить библиотеку: " + errorText(e), "err");
    }
  }

  // syncNow quietly rescans the library (exports, external edits) and reloads
  // the cached state. Used when returning from the editor and on window focus.
  async function syncNow(): Promise<void> {
    if (!ready || syncing) return;
    syncing = true;
    try {
      await LibraryRefresh();
    } catch {
      // reloadState below still shows the cached list
    } finally {
      syncing = false;
    }
    await reloadState();
  }

  function scheduleSync(): void {
    if (syncTimer) clearTimeout(syncTimer);
    syncTimer = setTimeout(() => {
      syncTimer = null;
      if (active && ready && document.visibilityState === "visible" && !scanning && !importing && !convert && !del && !openingFiles) {
        void syncNow();
      }
    }, 350);
  }

  function onVisibilityChange(): void {
    if (document.visibilityState === "visible") scheduleSync();
  }

  function persistPrefs(): void {
    LibrarySetPrefs(viewMode, formatSort({ key: sortKey, dir: sortDir })).catch(() => {});
  }

  function setViewMode(v: "grid" | "list"): void {
    viewMode = v;
    persistPrefs();
  }
  function setSort(v: SortKey): void {
    if (v !== sortKey) {
      sortKey = v;
      sortDir = SORT_DEFAULT_DIR[v];
    }
    persistPrefs();
  }
  function toggleSortDir(): void {
    sortDir = sortDir === "asc" ? "desc" : "asc";
    persistPrefs();
  }
  function sortByColumn(v: SortKey): void {
    if (v === sortKey) {
      sortDir = sortDir === "asc" ? "desc" : "asc";
    } else {
      sortKey = v;
      sortDir = SORT_DEFAULT_DIR[v];
    }
    persistPrefs();
  }
  function onSearchChange(v: string): void {
    search = v;
  }

  /* ---------- сканирование и импорт ---------- */

  function scanPlaceholder(path: string): ScanProgress {
    return { rootPath: path, path: "", file: "", cur: 0, total: 0, found: 0 };
  }
  function importPlaceholder(paths: string[]): ImportProgress {
    return { index: 0, done: 0, total: paths.length, path: "", title: "", status: "" };
  }

  async function startScan(): Promise<void> {
    if (scanning || importing) return;
    scanning = scanPlaceholder(root);
    try {
      await LibraryRescan();
    } catch (e) {
      scanning = null;
      pushToast(errorText(e), "err");
    }
  }

  async function pickFiles(): Promise<void> {
    if (openingFiles || scanning || importing) return;
    openingFiles = true;
    try {
      const paths = await LibraryPickFiles();
      if (paths && paths.length) await startImport(paths);
    } catch (e) {
      pushToast(errorText(e), "err");
    } finally {
      openingFiles = false;
    }
  }

  async function pickImportFolder(): Promise<void> {
    if (openingFiles || scanning || importing) return;
    openingFiles = true;
    try {
      const p = await LibraryPickImportFolder();
      if (p) await startImport([p]);
    } catch (e) {
      pushToast(errorText(e), "err");
    } finally {
      openingFiles = false;
    }
  }

  async function startImport(paths: string[]): Promise<void> {
    if (!paths.length) return;
    if (scanning || importing) {
      pushToast("Дождитесь окончания текущей операции", "info");
      return;
    }
    importing = importPlaceholder(paths);
    try {
      await LibraryImport(paths);
    } catch (e) {
      importing = null;
      pushToast(errorText(e), "err");
    }
  }

  async function cancelImport(): Promise<void> {
    try {
      await LibraryImportCancel();
    } catch (e) {
      pushToast(errorText(e), "err");
    }
  }

  async function cancelScan(): Promise<void> {
    try {
      await LibraryScanCancel();
    } catch (e) {
      pushToast(errorText(e), "err");
    }
  }

  async function changeRoot(): Promise<void> {
    if (scanning || importing) return;
    try {
      const next = await LibraryChangeRoot();
      if (!next) return;
      root = next;
      books = [];
      selected = [];
      filterAuthor = null;
      filterSeries = null;
      slice = "all";
      clearCoverCache();
      await reloadState();
      await startScan();
    } catch (e) {
      pushToast(errorText(e), "err");
    }
  }

  async function reveal(path: string): Promise<void> {
    try {
      await LibraryReveal(path);
    } catch (e) {
      pushToast(errorText(e), "err");
    }
  }

  /* ---------- поиск, сортировка, срезы ---------- */

  function buildAuthors(list: LibBook[]): { name: string; books: LibBook[] }[] {
    const map = new Map<string, LibBook[]>();
    for (const e of list) {
      const name = authorOf(e);
      const arr = map.get(name);
      if (arr) arr.push(e);
      else map.set(name, [e]);
    }
    return Array.from(map.entries())
      .sort((a, b) => a[0].localeCompare(b[0], "ru"))
      .map(([name, books]) => ({ name, books }));
  }

  function buildSeries(list: LibBook[]): { name: string; books: LibBook[]; authors: string[] }[] {
    const map = new Map<string, LibBook[]>();
    for (const e of list) {
      if (!e.series) continue;
      const arr = map.get(e.series);
      if (arr) arr.push(e);
      else map.set(e.series, [e]);
    }
    return Array.from(map.entries())
      .sort((a, b) => a[0].localeCompare(b[0], "ru"))
      .map(([name, books]) => {
        const sorted = books.slice().sort((x, y) => (Number(x.seriesNum) || 0) - (Number(y.seriesNum) || 0));
        const authors: string[] = [];
        for (const b of sorted) {
          const a = authorOf(b);
          if (!authors.includes(a)) authors.push(a);
        }
        return { name, books: sorted, authors };
      });
  }

  $: authorsAll = buildAuthors(books);
  $: seriesAll = buildSeries(books);
  $: bookMode = isBookSlice(slice) || !!filterAuthor || !!filterSeries;

  function bookVisible(b: LibBook, sl: SliceKey, fa: string | null, fs: string | null, query: string): boolean {
    if (sl === "need-convert" && !needsConvert(b)) return false;
    if (sl === "no-cover" && b.hasCover) return false;
    if (sl === "warned" && !(b.warnings && b.warnings.length)) return false;
    if (sl === "processed" && !isProcessed(b)) return false;
    if (sl === "unprocessed" && isProcessed(b)) return false;
    if (fa && authorOf(b) !== fa) return false;
    if (fs && b.series !== fs) return false;
    if (query) {
      const hay = norm(b.title + " " + authorOf(b) + " " + (b.series || ""));
      if (!hay.includes(query)) return false;
    }
    return true;
  }

  // Columns with a data sort key; №, checkbox, cover and actions are not sortable.
  const SORTABLE_COLS: Record<string, SortKey> = {
    title: "title",
    author: "author",
    series: "series",
    format: "format",
    processed: "processed",
    lang: "lang",
    size: "size",
    modified: "mtime",
  };

  $: q = norm(search);
  $: visible = sortBooks(books.filter((b) => bookVisible(b, slice, filterAuthor, filterSeries, q)), sortKey, sortDir);
  $: limitKey = [slice, filterAuthor, filterSeries, search, sortKey, sortDir, viewMode].join("|");
  let lastLimitKey = "";
  $: if (limitKey !== lastLimitKey) {
    lastLimitKey = limitKey;
    showLimit = 120;
  }
  $: shownBooks = visible.slice(0, showLimit);

  $: filteredAuthors = authorsAll.filter((a) => !q || norm(a.name).includes(q));
  $: filteredSeries = seriesAll.filter((s) => !q || norm(s.name).includes(q));

  $: topTitle = filterAuthor || filterSeries || SLICES[slice].title;

  $: topSub = (() => {
    if (filterAuthor) return "Книги автора";
    if (filterSeries) return "Книги серии";
    switch (slice) {
      case "authors":
        return `${stats.authors} ${plural(stats.authors, ["автор", "автора", "авторов"])} · ${stats.total} ${plural(stats.total, ["книга", "книги", "книг"])}`;
      case "series":
        return `${stats.series} ${plural(stats.series, ["серия", "серии", "серий"])} · ${stats.total} ${plural(stats.total, ["книга", "книги", "книг"])}`;
      case "storage":
        return `${stats.total} ${plural(stats.total, ["книга", "книги", "книг"])} · ${fmtSize(stats.size)} · путь и импорт`;
      case "need-convert":
        return `Книги с FB2, у которых ещё нет EPUB: ${stats.needConvert}`;
      case "no-cover":
        return `Книги без обложки: ${stats.noCover}`;
      case "warned":
        return `Книги с замечаниями проверки: ${stats.warned}`;
      case "processed":
        return `Обработано в litagent (есть EPUB с меткой litagent:processed): ${stats.processed}`;
      case "unprocessed":
        return `Ещё не проходили через litagent: ${stats.total - stats.processed}`;
      default:
        return `${stats.total} ${plural(stats.total, ["книга", "книги", "книг"])} · ${stats.authors} ${plural(stats.authors, ["автор", "автора", "авторов"])} · ${stats.series} ${plural(stats.series, ["серия", "серии", "серий"])}`;
    }
  })();

  function goSlice(s: SliceKey): void {
    slice = s;
    search = "";
    filterAuthor = null;
    filterSeries = null;
    closeCtx();
  }
  function openAuthor(name: string): void {
    slice = "all";
    filterAuthor = name;
    filterSeries = null;
    search = "";
    closeCtx();
  }
  function openSeries(name: string): void {
    slice = "all";
    filterSeries = name;
    filterAuthor = null;
    search = "";
    closeCtx();
  }
  function resetFilters(): void {
    slice = "all";
    search = "";
    filterAuthor = null;
    filterSeries = null;
    closeCtx();
  }

  /* ---------- выделение ---------- */

  function isPicked(id: string): boolean {
    return selected.includes(id);
  }
  function toggleSelect(id: string, event?: Event): void {
    if (event) event.stopPropagation();
    if (selected.includes(id)) selected = selected.filter((x) => x !== id);
    else selected = [...selected, id];
    closeCtx();
  }
  function clearSelection(): void {
    selected = [];
  }
  function selectAllVisible(): void {
    const have = new Set(selected);
    const add = visible.filter((e) => !have.has(e.id)).map((e) => e.id);
    selected = [...selected, ...add];
  }
  $: selectedBooks = books.filter((b) => selected.includes(b.id));
  $: selectedCount = selectedBooks.length;
  $: selectedConvertible = selectedBooks.filter(needsConvert);
  $: selectedRemaining = visible.filter((b) => !selected.includes(b.id)).length;
  $: onSelectionChange(selectedConvertible.length);

  function openConvert(list: LibBook[]): void {
    const only = list.filter(needsConvert);
    if (!only.length) return;
    closeCtx();
    convert = {
      books: only,
      phase: "setup",
      statuses: {},
      results: [],
      cancelled: false,
    };
  }
  export function convertSelected(): void {
    if (selectedConvertible.length === 0) return;
    openConvert(selectedConvertible);
  }
  async function startConvert(): Promise<void> {
    if (!convert) return;
    const paths = convert.books.map(fb2Path).filter(Boolean);
    convert.statuses = {};
    convert.results = [];
    convert.cancelled = false;
    convert.phase = "progress";
    convert = convert;
    try {
      await LibraryConvert(paths);
    } catch (e) {
      pushToast(errorText(e), "err");
      if (convert) {
        convert.phase = "setup";
        convert = convert;
      }
    }
  }
  async function cancelConvert(): Promise<void> {
    try {
      await LibraryConvertCancel();
    } catch (e) {
      pushToast(errorText(e), "err");
    }
  }
  function closeConvert(): void {
    if (convert?.phase === "progress") return;
    convert = null;
  }
  async function revealConvertResult(): Promise<void> {
    const out = convert?.results.find((r) => r.status === "done" && r.outPath)?.outPath;
    if (out) await reveal(out);
  }

  /* ---------- удаление ---------- */

  function askDelete(list: LibBook[]): void {
    if (!list.length || deletingAll || scanning || importing || convert || del) return;
    closeCtx();
    del = { books: [...list], busy: false };
  }
  function pushBooksDeleted(deleted: number, errors: string[]): void {
    if (errors.length) {
      pushToast(`Удалено книг: ${deleted}, ошибок: ${errors.length}. ${errors[0]}`, "err");
    } else {
      pushToast(`Удалено книг: ${deleted}`, "ok");
    }
  }
  // deleteSelectedCompletely is the quick bulk action: every selected book is
  // removed with all its formats and its folder, without the format dialog.
  async function deleteSelectedCompletely(): Promise<void> {
    if (!selectedBooks.length || deletingAll || scanning || importing || convert || del) return;
    const targets = [...selectedBooks];
    deletingAll = true;
    try {
      const res = await LibraryDelete(targets.map((b) => b.path));
      clearCoverCache();
      await reloadState();
      pushBooksDeleted(res.deleted || 0, res.errors || []);
    } catch (e) {
      pushToast("Не удалось удалить: " + errorText(e), "err");
    } finally {
      deletingAll = false;
    }
  }
  async function confirmDelete(choice: DeleteChoice): Promise<void> {
    if (!del || del.busy) return;
    const targets = del.books;
    del = { ...del, busy: true };
    try {
      if (choice.mode === "formats") {
        const res = await LibraryDeleteFiles(targets.map((b) => b.path), choice.kinds);
        const errors = res.errors || [];
        del = null;
        clearCoverCache();
        await reloadState();
        if (errors.length) {
          pushToast(`Удалено файлов: ${res.deleted || 0}, ошибок: ${errors.length}. ${errors[0]}`, "err");
        } else {
          let msg = `Удалено файлов: ${res.deleted || 0}`;
          if (res.booksRemoved) msg += `, карточек удалено: ${res.booksRemoved}`;
          pushToast(msg, "ok");
        }
      } else {
        const res = await LibraryDelete(targets.map((b) => b.path));
        del = null;
        clearCoverCache();
        await reloadState();
        pushBooksDeleted(res.deleted || 0, res.errors || []);
      }
    } catch (e) {
      if (del) del = { ...del, busy: false };
      pushToast("Не удалось удалить: " + errorText(e), "err");
    }
  }
  function closeDelete(): void {
    if (del?.busy) return;
    del = null;
  }

  /* ---------- контекстное меню ---------- */

  function openCtx(event: MouseEvent, book: LibBook): void {
    event.stopPropagation();
    const r = (event.currentTarget as HTMLElement).getBoundingClientRect();
    const mw = 248;
    const extra = needsConvert(book) ? 34 : 0;
    const mh = 334 + extra;
    let left = Math.min(r.right - mw + 6, window.innerWidth - mw - 8);
    left = Math.max(8, left);
    let top = r.bottom + 6;
    if (top + mh > window.innerHeight - 8) top = Math.max(8, r.top - mh - 6);
    ctx = { book, left: Math.round(left), top: Math.round(top) };
  }
  function closeCtx(): void {
    ctx = null;
  }
  function ctxAction(action: "open" | "preview" | "convert" | "check" | "reveal" | "select" | "open-fb2" | "delete", event?: MouseEvent): void {
    if (event) event.stopPropagation();
    if (!ctx) return;
    const b = ctx.book;
    closeCtx();
    if (action === "open" || action === "preview") onOpenBook(primaryPath(b), action);
    else if (action === "open-fb2") onOpenBook(fb2Path(b), "open");
    else if (action === "check") onOpenBook(formatPath(b, "epub") || primaryPath(b), "check");
    else if (action === "convert") openConvert([b]);
    else if (action === "reveal") reveal(b.path);
    else if (action === "select") toggleSelect(b.id);
    else if (action === "delete") askDelete([b]);
  }

  /* ---------- клавиатура ---------- */

  function isTyping(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    if (!el || !el.tagName) return false;
    return el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable;
  }

  function onKeydown(e: KeyboardEvent): void {
    if (!active || modalOpen) return;
    if (e.key === "Escape") {
      if (del) {
        closeDelete();
        e.preventDefault();
        return;
      }
      if (convert) {
        if (convert.phase === "progress") cancelConvert();
        else closeConvert();
        e.preventDefault();
        return;
      }
      if (ctx) {
        closeCtx();
        e.preventDefault();
        return;
      }
      if (selected.length) {
        clearSelection();
        e.preventDefault();
      }
      return;
    }
    if (convert || del) return;
    if (e.key === "/" && !isTyping(e.target)) {
      e.preventDefault();
      searchInput?.focus();
      searchInput?.select();
    }
  }

  /* ---------- методы для App / палитры ---------- */

  export function addFiles(): void {
    pickFiles();
  }
  export function addFolder(): void {
    pickImportFolder();
  }
  export function rescan(): void {
    startScan();
  }
  export function setViewModeSpec(v: "grid" | "list"): void {
    setViewMode(v);
  }
  export function setSliceSpec(s: SliceKey): void {
    goSlice(s);
  }
  export function importPaths(paths: string[]): void {
    startImport(paths);
  }

  /* ---------- жизненный цикл ---------- */

  onMount(async () => {
    winW = window.innerWidth;
    EventsOn("library:scan", (p: ScanProgress) => {
      scanning = p;
    });
    EventsOn("library:scan:done", (d: ScanDone) => {
      scanning = null;
      reloadState();
      if (d.error) {
        pushToast("Ошибка сканирования: " + d.error, "err");
        return;
      }
      if (d.cancelled) {
        pushToast("Сканирование отменено", "info");
        return;
      }
    });
    EventsOn("library:import", (p: ImportProgress) => {
      importing = {
        index: p.index, done: p.done, total: p.total, path: p.path,
        title: p.title, status: p.status, error: p.error,
      };
    });
    EventsOn("library:import:done", async (d: ImportDone) => {
      importing = null;
      clearCoverCache();
      await reloadState();
      if (d.error) {
        pushToast("Ошибка импорта: " + d.error, "err");
        return;
      }
      const parts: string[] = [];
      if (d.added) parts.push(`новых книг: ${d.added}`);
      if (d.formats) parts.push(`добавлено форматов: ${d.formats}`);
      if (d.skipped) parts.push(`дубликатов пропущено: ${d.skipped}`);
      if (d.errors) parts.push(`ошибок: ${d.errors}`);
      if (d.cancelled) {
        pushToast("Импорт отменён" + (parts.length ? " — " + parts.join(", ") : ""), "info");
      } else {
        pushToast(parts.length ? "Импорт завершён — " + parts.join(", ") : "Новых книг нет", d.errors ? "err" : "ok");
      }
    });
    EventsOn("library:convert", (p: ConvertProgress) => {
      if (!convert) return;
      convert.statuses = {
        ...convert.statuses,
        [p.path]: { status: p.status, error: p.error, outPath: p.outPath },
      };
      convert = convert;
    });
    EventsOn("library:changed", () => {
      reloadState();
    });
    EventsOn("library:convert:done", (d: ConvertDone) => {
      if (!convert) return;
      const statuses = { ...convert.statuses };
      for (const r of d.results || []) {
        if (r.status === "done" || r.status === "error" || r.status === "skipped") {
          statuses[r.path] = { status: r.status, error: r.error, outPath: r.outPath };
        }
      }
      convert.statuses = statuses;
      convert.results = d.results || [];
      convert.cancelled = d.cancelled;
      convert.phase = "done";
      convert = convert;
      selected = [];
      clearCoverCache();
      reloadState();
      const converted = (d.results || []).filter((r) => r.status === "done").length;
      const failed = (d.results || []).filter((r) => r.status === "error").length;
      if (d.cancelled) pushToast("Конвертация отменена" + (converted ? ` · готово ${converted}` : ""), "info");
      else if (failed) pushToast(`Конвертация завершена: готово ${converted}, ошибок ${failed}`, "err");
      else pushToast(`Конвертация завершена: готово ${converted}`, "ok");
    });
    window.addEventListener("focus", scheduleSync);
    document.addEventListener("visibilitychange", onVisibilityChange);
    await reloadState(true);
    ready = true;
    await startScan();
  });

  onDestroy(() => {
    window.removeEventListener("focus", scheduleSync);
    document.removeEventListener("visibilitychange", onVisibilityChange);
    if (syncTimer) clearTimeout(syncTimer);
    EventsOff("library:scan", "library:scan:done", "library:import", "library:import:done", "library:convert", "library:convert:done", "library:changed");
  });

  $: if (active && !wasActive) {
    wasActive = true;
    if (ready) {
      selected = [];
      onSelectionChange(0);
      syncNow();
    }
  } else if (!active) {
    wasActive = false;
  }

  /* ---------- вспомогательные для разметки ---------- */

  function warnTip(e: LibBook): string {
    if (e.err) return "Ошибка чтения: " + e.err;
    const w = e.warnings || [];
    return w.length ? "Замечания проверки: " + w.join(" · ") : "";
  }
  function hasWarn(e: LibBook): boolean {
    return !!(e.err || (e.warnings && e.warnings.length));
  }
  function seriesRange(list: LibBook[]): string {
    const nums = list.map((b) => b.seriesNum).filter(Boolean);
    if (!nums.length) return "";
    return nums.length > 1 ? `№ ${nums[0]}–${nums[nums.length - 1]}` : `№ ${nums[0]}`;
  }
  function groupAuthors(list: { name: string; books: LibBook[] }[]): { letter: string; items: { name: string; books: LibBook[] }[] }[] {
    const groups = new Map<string, { name: string; books: LibBook[] }[]>();
    for (const a of list) {
      const letter = (a.name[0] || "?").toUpperCase();
      const arr = groups.get(letter);
      if (arr) arr.push(a);
      else groups.set(letter, [a]);
    }
    return Array.from(groups.entries())
      .sort((a, b) => a[0].localeCompare(b[0], "ru"))
      .map(([letter, items]) => ({ letter, items }));
  }
  function formatsJoined(b: LibBook): string {
    return formatLabels(b).join(" + ") || "—";
  }
</script>

<svelte:window
  bind:innerWidth={winW}
  on:keydown={onKeydown}
  on:click={() => closeCtx()}
  on:pointermove={onResizeMove}
  on:pointerup={endResize}
/>

<div class="library-root" class:library-hidden={!active}>
  {#if !ready}
    <section class="fullscreen">
      <div class="fs-main">
        <div class="scan-card">
          <div class="scan-glyph"><Icon name="library" size={28} /></div>
          <h2>Загрузка библиотеки…</h2>
          <div class="scan-line"><span><span class="spinner"></span></span></div>
        </div>
      </div>
    </section>
  {:else if scanning}
    <LibraryScan {version} {theme} scan={scanning} {onTheme} onCancel={cancelScan} />
  {:else if importing}
    <LibraryImportView {version} {theme} progress={importing} {onTheme} onCancel={cancelImport} />
  {:else if books.length === 0}
    <LibraryEmpty {version} {theme} {root} busy={openingFiles} {onTheme} onAddFiles={pickFiles} onAddFolder={pickImportFolder} />
  {:else}
    <div class="shell">
      <LibraryRail
        {version}
        {stats}
        {slice}
        {filterAuthor}
        {filterSeries}
        {theme}
        onSlice={goSlice}
        {onTheme}
        {onHelp}
      />
      <div class="workspace-main">
        <LibraryTopbar
          title={topTitle}
          subtitle={topSub}
          {search}
          sort={sortKey}
          {sortDir}
          {viewMode}
          showBooksControls={bookMode}
          scanning={!!scanning}
          bind:searchInput
          onSearch={onSearchChange}
          onSort={setSort}
          onSortDir={toggleSortDir}
          onViewMode={setViewMode}
          onRescan={startScan}
          onAddFiles={pickFiles}
          onAddFolder={pickImportFolder}
        />

        {#if selectedCount > 0}
          <div class="select-bar">
            Выбрано: <b>{selectedCount}</b>
            <span class="sep">· к конвертации: {selectedConvertible.length}</span>
            <span class="spacer"></span>
            {#if selectedRemaining > 0}
              <button type="button" class="link" use:tip={"Выбрать все книги в текущем списке"} on:click={selectAllVisible}>
                Выбрать все ({selectedCount + selectedRemaining})
              </button>
            {/if}
            <button type="button" class="link" use:tip={"Снять выделение (Esc)"} on:click={clearSelection}>Снять выбор</button>
            <button
              type="button"
              class="btn btn-sm btn-danger-ghost"
              disabled={deletingAll}
              use:tip={"Удалить выбранные книги или файлы выбранных форматов…"}
              on:click={() => askDelete(selectedBooks)}
            >
              <Icon name="trash" size={14} />Удалить{selectedCount > 1 ? ` (${selectedCount})` : ""}
            </button>
            <button
              type="button"
              class="btn btn-sm btn-danger"
              disabled={deletingAll}
              use:tip={"Удалить все выбранные книги целиком: все форматы и папки, в корзину Windows"}
              on:click={deleteSelectedCompletely}
            >
              {#if deletingAll}
                <span class="spinner" style="width:12px;height:12px"></span>Удаление…
              {:else}
                <Icon name="trash" size={14} />Удалить все
              {/if}
            </button>
            <button
              type="button"
              class="btn btn-sm btn-primary"
              disabled={deletingAll || selectedConvertible.length === 0}
              use:tip={selectedConvertible.length > 0 ? "Сконвертировать выбранные книги в EPUB в их папки" : "Среди выбранных нет книг, которым нужна конвертация"}
              on:click={convertSelected}
            >
              <Icon name="convert" size={14} />Конвертировать в EPUB{selectedConvertible.length ? ` (${selectedConvertible.length})` : ""}
            </button>
          </div>
        {/if}

        <main class="lib-content">
          {#if slice === "authors"}
            <div class="result-head">
              <span class="count">{filteredAuthors.length} {plural(filteredAuthors.length, ["автор", "автора", "авторов"])}</span>
            </div>
            {#if filteredAuthors.length === 0}
              <div class="no-results">
                <div class="nr-ico"><Icon name="users" size={24} /></div>
                <h3>Авторы не найдены</h3>
                {#if search}<button type="button" class="btn" on:click={() => (search = "")}>Очистить поиск</button>{/if}
              </div>
            {:else}
              {#each groupAuthors(filteredAuthors) as group (group.letter)}
                <div class="letter-head">{group.letter}</div>
                <div class="author-grid">
                  {#each group.items as a (a.name)}
                    <button type="button" class="author-tile" use:tip={"Открыть книги автора: " + a.name} on:click={() => openAuthor(a.name)}>
                      <span class="avatar">{initials(a.name)}</span>
                      <span>
                        <span class="a-name" style="display:block">{a.name}</span>
                        <span class="a-count">{a.books.length} {plural(a.books.length, ["книга", "книги", "книг"])}</span>
                      </span>
                    </button>
                  {/each}
                </div>
              {/each}
            {/if}
          {:else if slice === "series"}
            <div class="result-head">
              <span class="count">{filteredSeries.length} {plural(filteredSeries.length, ["серия", "серии", "серий"])}</span>
            </div>
            {#if filteredSeries.length === 0}
              <div class="no-results">
                <div class="nr-ico"><Icon name="bookmark" size={24} /></div>
                <h3>Серии не найдены</h3>
                {#if search}<button type="button" class="btn" on:click={() => (search = "")}>Очистить поиск</button>{/if}
              </div>
            {:else}
              <div class="series-list">
                {#each filteredSeries as s (s.name)}
                  <button type="button" class="series-row" use:tip={"Открыть книги серии: " + s.name} on:click={() => openSeries(s.name)}>
                    <span class="series-ico"><Icon name="bookmark" size={18} /></span>
                    <span>
                      <span class="s-name" style="display:block">{s.name}</span>
                      <span class="s-meta">{s.authors.join(", ")}{#if seriesRange(s.books)} · {seriesRange(s.books)}{/if}</span>
                    </span>
                    <span class="s-count chip">{s.books.length} {plural(s.books.length, ["книга", "книги", "книг"])}</span>
                  </button>
                {/each}
              </div>
            {/if}
          {:else if slice === "storage"}
            <div class="result-head">
              <span class="count">Хранилище библиотеки</span>
              <span>книги разложены по авторам: Автор\Название (id)\…</span>
            </div>
            <div class="folder-list">
              <div class="folder-card">
                <span class="folder-ico"><Icon name="folder" size={22} /></span>
                <div class="folder-main">
                  <div class="folder-name">Библиотека litagent</div>
                  <div class="folder-path">{root}</div>
                  <div class="folder-stats">
                    <span class="chip">{stats.total} {plural(stats.total, ["книга", "книги", "книг"])}</span>
                    <span class="chip">{stats.authors} {plural(stats.authors, ["автор", "автора", "авторов"])}</span>
                    <span class="chip ok">{stats.epub} EPUB</span>
                    <span class="chip warn">{stats.fb2} FB2</span>
                    <span class="chip">{fmtSize(stats.size)}</span>
                  </div>
                </div>
                <div class="folder-actions">
                  <button type="button" class="btn btn-sm" use:tip={"Открыть папку библиотеки в проводнике"} on:click={() => reveal(root)}>
                    <Icon name="folder-open" size={14} />Проводник
                  </button>
                  <button type="button" class="btn btn-sm" use:tip={"Добавить файлы .fb2 и .epub копированием в библиотеку"} on:click={pickFiles}>
                    <Icon name="plus" size={14} />Добавить файлы…
                  </button>
                  <button type="button" class="btn btn-sm" use:tip={"Выбрать пустую папку или существующую библиотеку litagent"} on:click={changeRoot}>
                    Выбрать другую папку…
                  </button>
                </div>
              </div>
              <div class="storage-note">
                <Icon name="info" size={15} />
                <span>
                  Каждая книга лежит в папке <code>Автор\Название (id)\</code> вместе со всеми форматами, <code>metadata.opf</code> и <code>cover.jpg</code>.
                  Импорт копирует файлы и не изменяет оригиналы. Список обновляется сам после экспорта и конвертации, при возврате из редактора и при возврате в окно; «Обновить» — для принудительной сверки с диском.
                </span>
              </div>
            </div>
          {:else}
            <div class="result-head">
              <span class="count">{visible.length} {plural(visible.length, ["книга", "книги", "книг"])}</span>
              {#if filterAuthor}
                <span class="filter-chip">Автор: {filterAuthor}<button type="button" aria-label="Убрать фильтр" use:tip={"Убрать фильтр"} on:click={() => (filterAuthor = null)}><Icon name="x" size={12} /></button></span>
              {/if}
              {#if filterSeries}
                <span class="filter-chip">Серия: {filterSeries}<button type="button" aria-label="Убрать фильтр" use:tip={"Убрать фильтр"} on:click={() => (filterSeries = null)}><Icon name="x" size={12} /></button></span>
              {/if}
              {#if slice !== "all" && !filterAuthor && !filterSeries}
                <span class="filter-chip">{SLICES[slice].title}<button type="button" aria-label="Убрать фильтр" use:tip={"Убрать фильтр"} on:click={() => (slice = "all")}><Icon name="x" size={12} /></button></span>
              {/if}
              {#if search}
                <span class="filter-chip">Поиск: &lt;{search}&gt;<button type="button" aria-label="Очистить поиск" use:tip={"Очистить поиск"} on:click={() => (search = "")}><Icon name="x" size={12} /></button></span>
              {/if}
            </div>

            {#if visible.length === 0}
              <div class="no-results">
                <div class="nr-ico"><Icon name="search" size={24} /></div>
                <h3>Ничего не найдено</h3>
                <div>Попробуйте изменить запрос или снять фильтры.</div>
                <button type="button" class="btn" on:click={resetFilters}>Сбросить фильтры</button>
              </div>
            {:else if viewMode === "list"}
              <div class="book-list" class:narrow>
                <div class="bl-head" style="grid-template-columns: {gridTemplate}">
                  {#each activeCols as col, idx (col.key)}
                    {@const sk = SORTABLE_COLS[col.key]}
                    <span class="h-{col.key}" class:num={col.key === "size" || col.key === "num"}>
                      {#if sk}
                        <button
                          type="button"
                          class="col-sort"
                          class:active={sortKey === sk}
                          aria-label={`Сортировать по колонке «${col.label}»`}
                          use:tip={sortKey === sk
                            ? `Сортировка по «${col.label}»: ${sortDir === "asc" ? "по возрастанию" : "по убыванию"} · клик — сменить направление`
                            : `Сортировать по колонке «${col.label}»`}
                          on:click={() => sortByColumn(sk)}
                        >
                          <span>{col.label}</span>
                          {#if sortKey === sk}
                            <span class="sort-ind" aria-hidden="true">{sortDir === "asc" ? "▲" : "▼"}</span>
                          {/if}
                        </button>
                      {:else}
                        {col.label}
                      {/if}
                      {#if col.resizable && idx < activeCols.length - 1}
                        <span
                          class="col-resizer"
                          role="separator"
                          aria-orientation="vertical"
                          aria-label={`Изменить ширину колонки ${col.label}`}
                          use:tip={`Потяните, чтобы изменить ширину колонки «${col.label}» · двойной клик — сбросить`}
                          on:pointerdown={(e) => startResize(e, col.key)}
                          on:dblclick|stopPropagation={() => resetColumn(col.key)}
                          on:keydown={(e) => onResizerKey(e, col.key)}
                        ></span>
                      {/if}
                    </span>
                  {/each}
                </div>
                {#each shownBooks as b, idx (b.id)}
                  <div
                    class="bl-row"
                    class:picked={isPicked(b.id)}
                    style="grid-template-columns: {gridTemplate}"
                    role="button"
                    tabindex="0"
                    use:tip={"Открыть в редакторе: " + b.title}
                    on:click={() => onOpenBook(primaryPath(b), "open")}
                    on:keydown={(e) => { if (e.key === "Enter") onOpenBook(primaryPath(b), "open"); }}
                  >
                    <div class="bl-cell num bl-num" data-book-number={idx + 1}>{idx + 1}</div>
                    <label class="pick" use:tip={isPicked(b.id) ? "Снять выделение" : "Выбрать книгу"} on:click|stopPropagation>
                      <input
                        type="checkbox"
                        checked={isPicked(b.id)}
                        aria-label={"Выбрать книгу " + b.title}
                        on:change={() => toggleSelect(b.id)}
                        on:click|stopPropagation
                      />
                    </label>
                    <div class="thumb"><BookCover entry={b} mini /></div>
                    <div class="bl-title">
                      <div>{b.title}</div>
                      <div class="bl-sub">
                        {#if b.series}{b.series}{#if b.seriesNum} · №{b.seriesNum}{/if} · {/if}{formatsJoined(b)}{#if hasWarn(b)} · {b.err ? "ошибка чтения" : `замечаний: ${b.warnings?.length || 0}`}{/if}
                      </div>
                    </div>
                    <div class="bl-cell muted" use:tip={authorOf(b)}>{authorOf(b)}</div>
                    <div class="bl-cell muted c-series">{b.series || "—"}</div>
                    <div class="bl-cell">
                      <span class="fmt-list">
                        {#each b.formats as f (f.path)}
                          <span class="fmt fmt-{f.format}">{fmtLabel(f.format)}</span>
                        {/each}
                      </span>
                    </div>
                    <div class="bl-cell c-proc">
                      {#if isProcessed(b)}
                        <span class="chip ok" use:tip={processedTip(b)}><Icon name="check" size={12} />{b.processedVer || "litagent"}</span>
                      {:else}
                        <span class="muted" use:tip={"Не обработано в litagent"}>—</span>
                      {/if}
                    </div>
                    <div class="bl-cell muted c-lang">{b.lang || "—"}</div>
                    <div class="bl-cell num c-size">{fmtSize(b.size)}</div>
                    <div class="bl-cell muted">{fmtDate(b.modTime)}</div>
                    <button type="button" class="icon-btn" aria-label="Действия с книгой" use:tip={"Открыть меню действий"} on:click={(e) => openCtx(e, b)}>
                      <Icon name="more" />
                    </button>
                  </div>
                {/each}
              </div>
            {:else}
              <div class="book-grid" class:has-selection={selectedCount > 0}>
                {#each shownBooks as b (b.id)}
                  <article
                    class="book-card"
                    class:picked={isPicked(b.id)}
                    tabindex="0"
                    role="button"
                    aria-label={`${b.title}, ${authorOf(b)}. Открыть в редакторе`}
                    use:tip={"Открыть в редакторе: " + b.title}
                    on:click={() => onOpenBook(primaryPath(b), "open")}
                    on:keydown={(e) => { if (e.key === "Enter") onOpenBook(primaryPath(b), "open"); }}
                  >
                    <div class="cover-wrap">
                      <BookCover entry={b} />
                      <div class="cover-badges">
                        {#if isProcessed(b)}
                          <span class="proc-badge" use:tip={processedTip(b)}><Icon name="check" size={12} /></span>
                        {/if}
                        {#each b.formats as f (f.path)}
                          <span class="fmt fmt-{f.format}">{fmtLabel(f.format)}</span>
                        {/each}
                      </div>
                      <label class="pick" use:tip={isPicked(b.id) ? "Снять выделение" : "Выбрать книгу"} on:click|stopPropagation>
                        <input
                          type="checkbox"
                          checked={isPicked(b.id)}
                          aria-label={"Выбрать книгу " + b.title}
                          on:change={() => toggleSelect(b.id)}
                          on:click|stopPropagation
                        />
                      </label>
                      {#if hasWarn(b)}
                        <span class="flag" class:err={!!b.err} use:tip={warnTip(b)}><Icon name="alert" size={12} /></span>
                      {/if}
                      <div class="cover-actions" on:click|stopPropagation>
                        <button type="button" class="primary" aria-label="Открыть в редакторе" use:tip={"Открыть в редакторе"} on:click={() => onOpenBook(primaryPath(b), "open")}>
                          <Icon name="arrow-up-right" size={15} />
                        </button>
                        {#if needsConvert(b)}
                          <button type="button" aria-label="Конвертировать в EPUB" use:tip={"Конвертировать в EPUB"} on:click={() => openConvert([b])}>
                            <Icon name="convert" size={15} />
                          </button>
                        {/if}
                        <button type="button" aria-label="Действия с книгой" use:tip={"Открыть меню действий"} on:click={(e) => openCtx(e, b)}>
                          <Icon name="more" size={15} />
                        </button>
                      </div>
                    </div>
                    <div class="b-title">{b.title}</div>
                    <div class="b-author">{authorOf(b)}</div>
                    {#if b.series}
                      <div class="b-series">{b.series}{#if b.seriesNum} · №{b.seriesNum}{/if}</div>
                    {/if}
                  </article>
                {/each}
              </div>
            {/if}
            {#if shownBooks.length < visible.length}
              <div class="show-more">
                <button type="button" class="btn btn-sm" on:click={() => (showLimit += 120)}>
                  Показать ещё ({visible.length - shownBooks.length})
                </button>
              </div>
            {/if}
          {/if}
        </main>
      </div>
    </div>
  {/if}

  {#if ctx}
    <div class="ctx-menu" style="left: {ctx.left}px; top: {ctx.top}px" role="menu" on:click|stopPropagation>
      <button type="button" class="ctx-item" on:click={(e) => ctxAction("open", e)}><Icon name="arrow-up-right" size={15} />Открыть в редакторе</button>
      <button type="button" class="ctx-item" on:click={(e) => ctxAction("preview", e)}><Icon name="eye" size={15} />Читать (Превью)</button>
      {#if fb2Path(ctx.book) && formatPath(ctx.book, "epub")}
        <button type="button" class="ctx-item" on:click={(e) => ctxAction("open-fb2", e)}><Icon name="doc" size={15} />Открыть FB2 в редакторе</button>
      {/if}
      {#if needsConvert(ctx.book)}
        <button type="button" class="ctx-item" on:click={(e) => ctxAction("convert", e)}><Icon name="convert" size={15} />Конвертировать в EPUB</button>
      {/if}
      {#if formatPath(ctx.book, "epub")}
        <button type="button" class="ctx-item" on:click={(e) => ctxAction("check", e)}><Icon name="shield" size={15} />Проверить EPUBCheck…</button>
      {/if}
      <button type="button" class="ctx-item" on:click={(e) => ctxAction("reveal", e)}><Icon name="folder-open" size={15} />Показать в проводнике</button>
      <button type="button" class="ctx-item danger" on:click={(e) => ctxAction("delete", e)}><Icon name="trash" size={15} />Удалить…</button>
      <div class="ctx-sep"></div>
      <button type="button" class="ctx-item" on:click={(e) => ctxAction("select", e)}>
        <Icon name={isPicked(ctx.book.id) ? "x" : "check"} size={15} />{isPicked(ctx.book.id) ? "Снять выделение" : "Выбрать книгу"}
      </button>
    </div>
  {/if}

  {#if convert}
    <ConvertDialog
      books={convert.books}
      phase={convert.phase}
      statuses={convert.statuses}
      results={convert.results}
      cancelled={convert.cancelled}
      onStart={startConvert}
      onClose={closeConvert}
      onCancel={cancelConvert}
      onReveal={revealConvertResult}
    />
  {/if}

  {#if del}
    <DeleteDialog books={del.books} busy={del.busy} onCancel={closeDelete} onConfirm={(choice) => confirmDelete(choice)} />
  {/if}
</div>
