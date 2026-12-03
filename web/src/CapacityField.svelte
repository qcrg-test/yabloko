<script lang="ts">
  import RequiredMark from './RequiredMark.svelte';
  let { capacity = $bindable(0), occupied = 0 }: { capacity?: number; occupied?: number } = $props();
  let limit = $state<number | undefined>();
  const minimum = $derived(Math.max(1, occupied));
</script>

<label>Максимальное количество участников
  <select value={capacity === 0 ? 'unlimited' : 'limited'} onchange={(e) => {
    capacity = e.currentTarget.value === 'unlimited' ? 0 : (limit || Math.max(minimum, 20));
  }}>
    <option value="unlimited">Без ограничения</option>
    <option value="limited">Ограничить места</option>
  </select>
</label>
{#if capacity !== 0}
  <label><span>Лимит участников <RequiredMark /></span>
    <input type="number" min={minimum} step="1" value={capacity} required aria-required="true"
      oninput={(e) => { limit = e.currentTarget.valueAsNumber; capacity = limit; }} />
  </label>
{/if}
{#if occupied}<p class="subtle">Занято мест: {occupied}</p>{/if}
