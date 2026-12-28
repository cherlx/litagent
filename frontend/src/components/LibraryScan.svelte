<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import ThemeSeg from "./ThemeSeg.svelte";
  import type { Theme } from "../lib/theme";
  import type { ScanProgress } from "../lib/library";

  export let version: string;
  export let theme: Theme;
  export let scan: ScanProgress | null;
  export let onTheme: (t: Theme) => void;
  export let onCancel: () => void;

  $: total = scan?.total || 0;
  $: cur = scan?.cur || 0;
  $: pct = total > 0 ? Math.min(100, Math.round((cur / total) * 100)) : 0;
  $: rootPath = scan?.rootPath || "";
</script>

<section class="fullscreen">
  <div class="fs-top">
    <div class="brand">
      <span class="brand-mark"><Icon name="book" /></span>litagent
      {#if version}<span class="ver">{version}</span>{/if}
    </div>
    <ThemeSeg {theme} {onTheme} />
  </div>
  <div class="fs-main">
    <div class="scan-card">
      <div class="scan-glyph"><Icon name="library" size={28} /></div>
      <h2>Сканирую библиотеку:</h2>
      <div class="scan-path">{rootPath || "…"}</div>
      <div class="progress"><i style="width: {pct}%"></i></div>
      <div class="scan-line">
        <span>{total > 0 ? `Прочитано ${cur} из ${total}` : "Поиск файлов…"}</span>
        <span>найдено книг: {scan?.found ?? 0}</span>
      </div>
      <div class="scan-file">{scan?.file || "…"}</div>
      <button type="button" class="btn" on:click={onCancel}>Отменить</button>
    </div>
  </div>
  <div class="fs-foot">Читаются названия, авторы и обложки — файлы книг не изменяются</div>
</section>
