<script lang="ts">
  import Icon from './Icon.svelte';
  let { back }: { back: () => void } = $props();
</script>

<button type="button" class="back-button" aria-label="Назад" onclick={back}>
  <Icon name="arrow-left" size={20} />
  <span>Назад</span>
</button>

<style>
  .back-button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    padding: 8px 12px;
    border-color: transparent;
    background: transparent;
    color: var(--ink);
    font-size: 15px;
    font-weight: 600;
    line-height: 1.25;
  }
  .back-button:hover { border-color: var(--line); background: var(--inset); }
</style>
