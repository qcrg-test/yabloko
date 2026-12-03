<script lang="ts" module>
  export type CatalogFilters = {
    query: string; category: string; types: number[]; onlyFree: boolean; notEnrolled: boolean;
    district: string; date: string; minimum?: number; maximum?: number;
  };
  export function emptyCatalogFilters(): CatalogFilters {
    return { query: '', category: '', types: [], onlyFree: false, notEnrolled: false, district: '', date: '' };
  }
</script>

<script lang="ts">
  import WorkTypePicker from './WorkTypePicker.svelte';
  import { retainCompatible, type WorkType } from './workTypes';
  let { filters = $bindable(), categories, workTypes, districts }: {
    filters: CatalogFilters; categories: string[]; workTypes: WorkType[]; districts: {code: string; name: string}[];
  } = $props();
  let open = $state(!window.matchMedia('(max-width: 760px)').matches);
  const count = $derived(Number(!!filters.category) + filters.types.length + Number(filters.onlyFree) + Number(filters.notEnrolled) +
    Number(!!filters.district) + Number(!!filters.date) + Number(!!filters.minimum) + Number(!!filters.maximum));
</script>

<aside class="panel catalog-sidebar" aria-label="Фильтры заданий">
  <label>Поиск заданий
    <input type="search" bind:value={filters.query} placeholder="Название или описание" maxlength="160" />
  </label>
  <details class="filter-details" bind:open>
    <summary>Фильтры {#if count}<span class="badge">{count}</span>{/if}</summary>
    <div class="filter-fields">
      <label>Категория
        <select aria-label="Категория" value={filters.category} onchange={(e) => {
          filters.category = e.currentTarget.value;
          filters.types = retainCompatible(filters.types, workTypes, filters.category);
        }}>
          <option value="">Все категории</option>
          {#each categories as category (category)}<option value={category}>{category}</option>{/each}
        </select>
      </label>
      <WorkTypePicker types={workTypes} category={filters.category} bind:selected={filters.types} />
      <label><span><input type="checkbox" bind:checked={filters.onlyFree} /> Только со свободными местами</span></label>
      <label><span><input type="checkbox" bind:checked={filters.notEnrolled} /> Только без моей записи</span></label>
      <label>Район
        <select bind:value={filters.district}>
          <option value="">Все районы</option>
          {#each districts as district (district.code)}<option value={district.code}>{district.name}</option>{/each}
        </select>
      </label>
      <label>Дата мероприятия <input type="date" bind:value={filters.date} /></label>
      <div class="points-range">
        <label>Баллы от <input type="number" min="1" max="10000" bind:value={filters.minimum} /></label>
        <label>Баллы до <input type="number" min="1" max="10000" bind:value={filters.maximum} /></label>
      </div>
      {#if count || filters.query}<button onclick={() => { filters = emptyCatalogFilters(); }}>Сбросить фильтры</button>{/if}
    </div>
  </details>
</aside>

<style>
  .catalog-sidebar, .filter-fields { display: grid; gap: 12px; }
  .catalog-sidebar input[type='search'], .catalog-sidebar select { width: 100%; }
  .filter-details summary { font-weight: 700; cursor: pointer; margin-bottom: 8px; }
  .points-range { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  @media (max-width: 760px) {
    .catalog-sidebar { padding: 12px; }
    .filter-details:not([open]) summary { margin-bottom: 0; }
  }
</style>
