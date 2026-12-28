<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import { loadCover, type LibBook } from "../lib/library";

  export let entry: LibBook;
  export let mini = false;

  let uri = "";
  let lastKey = "";
  let failed = false;

  $: {
    const key = entry.hasCover ? `${entry.id}:${entry.thumbKey}` : "";
    if (key !== lastKey) {
      lastKey = key;
      uri = "";
      failed = false;
      if (key) {
        const want = key;
        loadCover(entry).then((u) => {
          if (lastKey !== want) return;
          uri = u;
          if (!u) failed = true;
        });
      }
    }
  }
</script>

{#if entry.hasCover && uri}
  <div class="cover" class:mini>
    <img src={uri} alt="" loading="lazy" />
  </div>
{:else if entry.hasCover && !failed}
  <div class="cover cover-loading" class:mini aria-hidden="true"></div>
{:else}
  <div class="cover-placeholder" class:mini>
    <span class="ph-ico"><Icon name="image" size={mini ? 12 : 18} /></span>
    {#if !mini}
      <span class="ph-title">{entry.title}</span>
      <span>{entry.err ? "Ошибка чтения" : "Нет обложки"}</span>
    {/if}
  </div>
{/if}
