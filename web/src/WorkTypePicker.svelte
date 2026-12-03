<script lang="ts">
  import type { WorkType } from './workTypes';
  let { types, category = '', selected = $bindable([]), required = false }: {
    types: WorkType[]; category?: string; selected?: number[]; required?: boolean;
  } = $props();
  const options = $derived(category ? types.filter((type) => type.category === category) : types);
  function toggle(id: number, checked: boolean) {
    selected = checked ? [...selected, id] : selected.filter((item) => item !== id);
  }
</script>

<fieldset class="work-type-picker">
  <legend>Типы предполагаемых работ {#if required}<span class="required-mark" aria-hidden="true">*</span>{/if}</legend>
  <div class="work-type-list">
    {#each options as type (type.id)}
      <label><input type="checkbox" checked={selected.includes(type.id)}
        aria-label={category ? type.name : type.name + ' · ' + type.category}
        onchange={(e) => toggle(type.id, e.currentTarget.checked)} />{type.name}</label>
    {:else}
      <small class="subtle">Для этой категории нет доступных типов работ.</small>
    {/each}
  </div>
</fieldset>

<style>
  .work-type-picker { min-width: 0; border: 0; padding: 0; margin: 0; }
  .work-type-picker legend { margin-bottom: 6px; font-size: .88rem; font-weight: 700; }
  .work-type-list { display: grid; gap: 5px; max-height: 12rem; overflow: auto; }
  .work-type-list label { display: flex; align-items: start; gap: 6px; font-size: .8rem; }
  .work-type-list input { margin-top: .2em; flex: none; }
</style>
