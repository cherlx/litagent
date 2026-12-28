<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import ThemeSeg from "./ThemeSeg.svelte";
  import { tip } from "../lib/tooltip";
  import type { Theme } from "../lib/theme";

  export let loading: boolean;
  export let version: string;
  export let theme: Theme;
  export let onOpen: () => void;
  export let onTheme: (t: Theme) => void;
</script>

<section class="empty-screen">
  <div class="empty-top">
    <div class="brand">
      <span class="brand-mark"><Icon name="book" /></span>litagent
      {#if version}<span class="ver">{version}</span>{/if}
    </div>
    <ThemeSeg {theme} {onTheme} />
  </div>
  <div class="empty-main">
    <div class="empty-drop">
      <div class="empty-glyph"><Icon name="book" size={30} /></div>
      <h1>Чистый EPUB из FB2 и EPUB</h1>
      <p class="lead">
        Типографика, оглавление, сноски и проверка EPUBCheck —<br />книга собирается без встроенных стилей и шрифтов.
      </p>
      <button
        type="button"
        class="btn btn-primary btn-lg"
        disabled={loading}
        use:tip={"Выбрать книгу .fb2 или .epub на диске · Ctrl+O"}
        on:click={onOpen}
      >
        <Icon name="folder-open" />{loading ? "Открытие…" : "Открыть FB2/EPUB…"}<kbd>Ctrl O</kbd>
      </button>
      <p class="hint">или перетащите файл в окно</p>
      <ol class="steps">
        <li><span class="n">1</span>Откройте файл</li>
        <li><span class="n">2</span>Проверьте правки</li>
        <li><span class="n">3</span>Соберите EPUB</li>
      </ol>
    </div>
  </div>
  <div class="empty-foot">Работает офлайн · один .exe · без установки</div>
</section>

<style>
  .empty-screen {
    height: 100vh;
    display: flex;
    flex-direction: column;
    background:
      radial-gradient(900px 420px at 50% -8%, var(--accent-soft), transparent 65%),
      var(--bg);
  }
  .empty-top { display: flex; justify-content: space-between; align-items: center; padding: 18px 24px; }
  .empty-main { flex: 1; display: flex; align-items: center; justify-content: center; padding: 16px 24px; }
  .empty-drop {
    width: min(640px, 100%);
    text-align: center;
    padding: 42px 32px 34px;
    background: var(--surface);
    border: 1.5px dashed var(--border);
    border-radius: 22px;
    box-shadow: var(--shadow);
  }
  .empty-glyph {
    width: 68px;
    height: 68px;
    border-radius: 19px;
    background: var(--accent-soft);
    color: var(--accent);
    display: grid;
    place-items: center;
    margin: 0 auto 16px;
  }
  h1 { font-size: 26px; letter-spacing: -.02em; margin: 0 0 8px; font-weight: 720; }
  .lead { color: var(--muted); max-width: 450px; margin: 0 auto 22px; font-size: 14.5px; line-height: 1.55; }
  .hint { color: var(--muted); font-size: 12.5px; margin: 12px 0 0; }
  .steps { display: flex; gap: 8px; justify-content: center; list-style: none; padding: 0; margin: 26px 0 0; flex-wrap: wrap; }
  .steps li {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 12.5px;
    color: var(--muted);
    background: var(--bg);
    border: 1px solid var(--border);
    padding: 5px 12px 5px 6px;
    border-radius: 999px;
  }
  .steps .n {
    width: 19px;
    height: 19px;
    border-radius: 50%;
    background: var(--accent-soft);
    color: var(--accent);
    display: grid;
    place-items: center;
    font-size: 11px;
    font-weight: 700;
  }
  .empty-foot { padding: 14px; text-align: center; color: var(--muted); font-size: 12px; }
</style>
