<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";
  import { dismissToast, toasts } from "../lib/toasts";
</script>

<div class="toasts" aria-live="polite">
  {#each $toasts as t (t.id)}
    <div class="toast {t.kind}" role="status">
      <Icon name={t.kind === "ok" ? "check" : t.kind === "err" ? "alert" : "info"} />
      <span>{t.msg}</span>
      <button
        type="button"
        class="toast-x"
        aria-label="Закрыть уведомление"
        use:tip={"Закрыть уведомление"}
        on:click={() => dismissToast(t.id)}
      ><Icon name="x" size={12} /></button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    right: 18px;
    bottom: 18px;
    z-index: 80;
    display: flex;
    flex-direction: column;
    gap: 8px;
    align-items: flex-end;
    pointer-events: none;
  }
  .toast {
    display: flex;
    align-items: center;
    gap: 9px;
    max-width: 430px;
    padding: 10px 10px 10px 14px;
    border-radius: 11px;
    background: var(--surface);
    border: 1px solid var(--border);
    box-shadow: 0 10px 30px rgba(0, 0, 0, .16);
    font-size: 13px;
    pointer-events: auto;
    animation: toastIn .18s ease-out;
  }
  .toast.ok :global(svg:first-child) { color: var(--ok); }
  .toast.err :global(svg:first-child) { color: var(--danger); }
  .toast.info :global(svg:first-child) { color: var(--accent); }
  .toast-x {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--muted);
    flex: none;
  }
  .toast-x:hover { background: var(--surface-2); color: var(--text); }
  @keyframes toastIn { from { opacity: 0; transform: translateY(8px); } to { opacity: 1; transform: none; } }
</style>
