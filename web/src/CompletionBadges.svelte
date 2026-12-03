<script lang="ts">
  import ImpactBadge from './ImpactBadge.svelte';
  let { published = false }: { published?: boolean } = $props();
</script>

<span class="completion-badges">
  {#if published}<ImpactBadge />{/if}
  <span class="badge">Завершено</span>
</span>

<style>
  .completion-badges { display: inline-flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 6px; margin-inline-start: auto; }
</style>
