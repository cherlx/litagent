<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import BookCover from "./BookCover.svelte";
  import { tip } from "../lib/tooltip";
  import { authorOf, fb2Path, needsConvert, type ConvertPhase, type ConvertResult, type ConvertStatus, type LibBook } from "../lib/library";

  export let books: LibBook[];
  export let phase: ConvertPhase;
  export let statuses: Record<string, ConvertStatus>;
  export let results: ConvertResult[];
  export let cancelled: boolean;
  export let onStart: () => void;
  export let onClose: () => void;
  export let onCancel: () => void;
  export let onReveal: () => void;

  $: convertible = books.filter(needsConvert);
  $: finished = books.filter((b) => {
    const s = statuses[fb2Path(b)]?.status;
    return s === "done" || s === "skipped" || s === "error";
  }).length;
  $: pct = books.length ? Math.round((finished / books.length) * 100) : 100;
  $: active = books.find((b) => statuses[fb2Path(b)]?.status === "converting") || null;
  $: doneCount = results.filter((r) => r.status === "done").length;
  $: skippedCount = results.filter((r) => r.status === "skipped").length;
  $: errorCount = results.filter((r) => r.status === "error").length;
  $: doneOut = results.find((r) => r.status === "done" && r.outPath)?.outPath || "";

  function stateFor(b: LibBook): { label: string; cls: string; spinner: boolean } {
    if (!needsConvert(b)) return { label: "EPUB уже есть — пропустим", cls: "", spinner: false };
    const st = statuses[fb2Path(b)];
    if (!st) {
      if (phase === "done" && cancelled) return { label: "отменено", cls: "", spinner: false };
      return { label: "ожидает", cls: "", spinner: false };
    }
    if (phase === "done" && cancelled && st.status === "converting") {
      return { label: "отменено", cls: "", spinner: false };
    }
    if (st.status === "converting") return { label: "конвертируется…", cls: "", spinner: true };
    if (st.status === "done") return { label: "готово", cls: "ok", spinner: false };
    if (st.status === "error") return { label: "ошибка", cls: "err", spinner: false };
    if (st.status === "skipped") return { label: "EPUB уже есть — пропустим", cls: "", spinner: false };
    return { label: st.status, cls: "", spinner: false };
  }
</script>

<div class="overlay">
  <button type="button" class="overlay-back" aria-label="Закрыть конвертацию" on:click={phase === "progress" ? onCancel : onClose}></button>
  <div class="modal convert-modal" role="dialog" aria-modal="true" aria-label="Конвертация в EPUB">
    {#if phase === "setup"}
      <div class="cm-head">
        <div class="cm-ico"><Icon name="convert" size={20} /></div>
        <div>
          <h2>Конвертировать в EPUB</h2>
          <p>FB2 будет приведён в порядок по правилам litagent и собран в чистый EPUB 3.3. Исходные файлы не изменяются.</p>
        </div>
      </div>
      <div class="cm-body">
        {#each books as b (b.id)}
          <div class="cm-book">
            <div class="thumb"><BookCover entry={b} mini /></div>
            <div class="cb-txt">
              <div class="cb-title">{b.title}</div>
              <div class="cb-sub">{authorOf(b)}</div>
            </div>
            {#if needsConvert(b)}
              <span class="fmt fmt-fb2">FB2</span>
            {:else}
              <span class="cb-state">EPUB уже есть — пропустим</span>
            {/if}
          </div>
        {/each}
      </div>
      <div class="cm-options">
        <div class="cm-info">
          <Icon name="info" size={15} />
          <span>EPUB сохранится <b>в папку книги</b> — рядом с исходным FB2 — и станет вторым форматом этой книги. Имя файла — только название книги. Существующие EPUB не перезаписываются.</span>
        </div>
      </div>
      <div class="cm-foot">
        <button type="button" class="btn" on:click={onClose}>Отмена</button>
        <button type="button" class="btn btn-primary" disabled={convertible.length === 0} on:click={onStart}>
          <Icon name="convert" size={15} />Конвертировать{convertible.length > 1 ? ` (${convertible.length})` : ""}
        </button>
      </div>
    {:else if phase === "progress"}
      <div class="cm-head">
        <div class="cm-ico"><Icon name="convert" size={20} /></div>
        <div>
          <h2>Конвертация в EPUB</h2>
          <p>FB2 → чистый EPUB 3.3 по правилам litagent.</p>
        </div>
      </div>
      <div class="cm-progress">
        <div class="progress"><i style="width: {pct}%"></i></div>
        <div class="pline">
          <span>{active ? `Конвертируется: ${active.title}` : "Завершение…"}</span>
          <span>{finished} из {books.length} · {pct}%</span>
        </div>
      </div>
      <div class="cm-fixed-list">
        {#each books as b (b.id)}
          {@const st = stateFor(b)}
          <div class="cm-book">
            <div class="thumb"><BookCover entry={b} mini /></div>
            <div class="cb-txt">
              <div class="cb-title">{b.title}</div>
              <div class="cb-sub">{authorOf(b)}</div>
            </div>
            <span class="cb-state {st.cls}">
              {#if st.spinner}<span class="spinner" style="width:12px;height:12px"></span>{/if}
              {#if st.label === "готово"}<Icon name="check" size={14} />{/if}
              {st.label}
            </span>
          </div>
        {/each}
      </div>
      <div class="cm-foot">
        <span class="spacer"></span>
        <button type="button" class="btn" on:click={onCancel}>Отменить</button>
      </div>
    {:else}
      <div class="cm-head">
        <div class="cm-ico ok"><Icon name="check" size={20} /></div>
        <div>
          <h2>{cancelled ? "Конвертация отменена" : "Конвертация завершена"}</h2>
          <p>
            {#if cancelled}
              Успели сконвертировать {doneCount} {doneCount === 1 ? "книгу" : "книг"}.
            {:else}
              Сконвертировано {doneCount}{#if skippedCount > 0} · пропущено {skippedCount}{/if}{#if errorCount > 0} · ошибок {errorCount}{/if}.
            {/if}
          </p>
        </div>
      </div>
      <div class="cm-fixed-list">
        {#each books as b (b.id)}
          {@const st = stateFor(b)}
          <div class="cm-book">
            <div class="thumb"><BookCover entry={b} mini /></div>
            <div class="cb-txt">
              <div class="cb-title">{b.title}</div>
              <div class="cb-sub">{authorOf(b)}</div>
            </div>
            <span class="cb-state {st.cls}" use:tip={statuses[fb2Path(b)]?.error || ""}>
              {#if st.cls === "ok"}<Icon name="check" size={14} />{/if}
              {st.label}
            </span>
          </div>
        {/each}
      </div>
      <div class="cm-result-note">
        {#if doneCount > 0}
          EPUB сохранён в папку книги рядом с исходным FB2 и добавлен как второй формат.
          Книги с меткой <code>litagent:processed</code> отмечены как «Обработано».
        {:else}
          Новых EPUB не создано.
        {/if}
      </div>
      <div class="cm-foot">
        <span class="spacer"></span>
        <button type="button" class="btn" disabled={!doneOut} use:tip={doneOut ? "Показать результат в проводнике" : "Нет сконвертированных файлов"} on:click={onReveal}>
          <Icon name="folder-open" size={15} />Показать в проводнике
        </button>
        <button type="button" class="btn btn-primary" on:click={onClose}>Закрыть</button>
      </div>
    {/if}
  </div>
</div>
