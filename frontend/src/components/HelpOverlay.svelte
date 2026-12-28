<script lang="ts">
  export let onClose: () => void;
  export let mode: "library" | "editor" = "editor";
</script>

<div class="overlay">
  <button type="button" class="overlay-back" aria-label="Закрыть шпаргалку" on:click={onClose}></button>
  <div class="modal help-card" role="dialog" aria-modal="true" aria-label="Горячие клавиши">
    <h2>Горячие клавиши</h2>
    <p class="sub">{mode === "library" ? "Подсказки, чтобы быстрее работать с библиотекой." : "Подсказки, чтобы быстрее работать с книгой."}</p>
    <div class="keys">
      {#if mode === "library"}
        <div class="keyrow"><span>Поиск по библиотеке</span><span class="kk"><kbd>/</kbd></span></div>
        <div class="keyrow"><span>Команды библиотеки</span><span class="kk"><kbd>Ctrl</kbd><kbd>K</kbd></span></div>
        <div class="keyrow"><span>Открыть книгу FB2/EPUB в редакторе</span><span class="kk"><kbd>Ctrl</kbd><kbd>O</kbd></span></div>
        <div class="keyrow"><span>Снять выделение / закрыть меню или окно</span><span class="kk"><kbd>Esc</kbd></span></div>
        <div class="keyrow"><span>Эта шпаргалка</span><span class="kk"><kbd>?</kbd></span></div>
      {:else}
        <div class="keyrow"><span>Открыть FB2/EPUB</span><span class="kk"><kbd>Ctrl</kbd><kbd>O</kbd></span></div>
        <div class="keyrow"><span>Собрать EPUB</span><span class="kk"><kbd>Ctrl</kbd><kbd>E</kbd></span></div>
        <div class="keyrow"><span>Команды редактора</span><span class="kk"><kbd>Ctrl</kbd><kbd>K</kbd></span></div>
        <div class="keyrow">
          <span>Разделы: Правки / Превью / Обложка / Метаданные</span>
          <span class="kk"><kbd>1</kbd><kbd>2</kbd><kbd>3</kbd><kbd>4</kbd></span>
        </div>
        <div class="keyrow"><span>Поиск по правкам (в разделе «Правки»)</span><span class="kk"><kbd>/</kbd></span></div>
        <div class="keyrow"><span>Вернуться в библиотеку</span><span class="kk"><kbd>Ctrl</kbd><kbd>K</kbd> → «Библиотека»</span></div>
        <div class="keyrow"><span>Эта шпаргалка</span><span class="kk"><kbd>?</kbd></span></div>
        <div class="keyrow"><span>Закрыть окно</span><span class="kk"><kbd>Esc</kbd></span></div>
      {/if}
    </div>
  </div>
</div>

<style>
  .help-card { width: min(520px, 100%); padding: 22px 24px 20px; }
  .help-card h2 { margin: 0 0 4px; font-size: 18px; letter-spacing: -.01em; }
  .sub { color: var(--muted); font-size: 12.5px; margin: 0 0 14px; }
  .keys { display: flex; flex-direction: column; }
  .keyrow {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    padding: 7px 0;
    border-bottom: 1px dashed var(--border);
    font-size: 13px;
  }
  .keyrow:last-child { border-bottom: 0; }
  .kk { display: inline-flex; gap: 4px; align-items: center; flex: none; }
</style>
