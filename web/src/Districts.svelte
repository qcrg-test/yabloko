<script lang="ts" module>
  export type District = { code: string; name: string; xp: number; completed: number; participants: number; time_seconds: number };
</script>

<script lang="ts">
  import { formatDuration } from './Contribution.svelte';
  let { items }: { items: District[] } = $props();
  const numberFormat = new Intl.NumberFormat('ru-RU');
  const maximum = $derived(Math.max(1, ...items.map((item) => item.xp)));
</script>

<section class="panel district-panel">
  <h2>Подтверждённый вклад за всё время</h2>
  <p class="subtle">Рейтинг учитывает район задания, который указал организатор. XP складывается из начислений за подтверждённые участия.</p>
  {#if items.length}
    <ol class="districts">
      {#each items as item, i (item.code)}
        <li>
          <div class="district-row">
            <span class="rank">{item.xp ? i + 1 : '—'}</span>
            <strong>{item.name}</strong>
            <span class="points">{numberFormat.format(item.xp)} XP</span>
          </div>
          <progress max={maximum} value={item.xp} aria-label={`XP · ${item.name}`}></progress>
          <p class="metadata">Подтверждений: {item.completed} · Жителей: {item.participants} · Время: {formatDuration(item.time_seconds)}</p>
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  .district-panel { max-width: 760px; }
  .districts { list-style: none; padding: 0; margin-bottom: 0; }
  .districts li { padding: 8px 0; border-top: 1px solid var(--line-soft); }
  .district-row { display: grid; grid-template-columns: 1.65rem minmax(0, 1fr) max-content; gap: 8px; align-items: center; }
  .rank { color: var(--muted); text-align: center; }
  progress { display: block; width: 100%; margin-top: 6px; height: 7px; accent-color: var(--teal-ink); }
  .metadata { margin-bottom: 0; }
</style>
