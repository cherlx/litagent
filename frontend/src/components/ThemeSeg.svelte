<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";
  import type { Theme } from "../lib/theme";

  export let theme: Theme;
  export let onTheme: (t: Theme) => void;

  const opts: { value: Theme; icon: string; label: string; tip: string }[] = [
    { value: "auto", icon: "monitor", label: "Тема: как в системе", tip: "Тема как в системе" },
    { value: "light", icon: "sun", label: "Светлая тема", tip: "Светлая тема «Бумага»" },
    { value: "dark", icon: "moon", label: "Тёмная тема", tip: "Тёмная тема" },
  ];
</script>

<div class="theme-seg">
  {#each opts as o (o.value)}
    <button
      type="button"
      aria-pressed={theme === o.value}
      aria-label={o.label}
      use:tip={o.tip}
      on:click={() => onTheme(o.value)}
    >
      <Icon name={o.icon} size={15} />
    </button>
  {/each}
</div>
