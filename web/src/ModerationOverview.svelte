<script lang="ts" module>
  export type ReviewStats = {
    pending_audit: number; semantic_publications: number; auto_publications: number; auto_rejections: number;
    days: { date: string; automatic: number; human: number }[];
    sources?: { source: string; count: number }[];
  };
</script>

<script lang="ts">
  let { stats, total, waiting, unavailable, open }: {
    stats: ReviewStats; total: number; waiting: number; unavailable: number; open: () => void;
  } = $props();
  const dayFormat = new Intl.DateTimeFormat('ru-RU', { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC' });
  const sourceNames: Record<string, string> = { RULE: 'Правила · L0', SEMANTIC: 'Аналоги · L1', AGENT: 'Агенты · L2', HUMAN: 'Модератор' };
  const sourceOrder: Readonly<Record<string, number>> = { HUMAN: 1, RULE: 2, SEMANTIC: 3, AGENT: 4 };
  const orderedSources = $derived([...(stats.sources ?? [])].sort((a, b) =>
    (sourceOrder[a.source] ?? 0) - (sourceOrder[b.source] ?? 0)));
  const max = $derived(Math.max(1, ...stats.days.flatMap((day) => [day.automatic, day.human])));
</script>

{#if unavailable}
  <section class="inset review-alert">
    <div><h2>Проверки, требующие внимания</h2><p>Автоматическая проверка не завершилась у {unavailable} заявок в очереди. Решение может принять модератор.</p></div>
    <button onclick={open}>Перейти в очередь</button>
  </section>
{/if}
<section class="stats moderation-stats" aria-label="Показатели модерации">
  {#each [
    [total, 'Заявок в работе и истории'], [stats.auto_publications, 'Автосогласований'],
    [stats.auto_rejections, 'Автоотклонений'], [waiting, 'В очереди'],
    [stats.semantic_publications, 'Автопубликаций L1'], [stats.pending_audit, 'Ожидают аудита'],
  ] as [value, label]}
    <div class="card stat"><strong>{value}</strong><span>{label}</span></div>
  {/each}
</section>
<section class="panel decision-trend">
  <h2>Решения за последние 7 дней</h2>
  <div class="actions"><span class="badge info">Автоматические</span><span class="badge teal">Ручные</span></div>
  <ul>
    {#each stats.days as day (day.date)}
      {@const date = dayFormat.format(new Date(`${day.date}T00:00:00Z`))}
      <li><time datetime={day.date}>{date}</time>
        <div class="trend-lines">
          <div class="actions"><meter min="0" max={max} value={day.automatic} aria-label={`Автоматические решения · ${date}`}></meter><span>{day.automatic}</span></div>
          <div class="actions"><meter class="human" min="0" max={max} value={day.human} aria-label={`Ручные решения · ${date}`}></meter><span>{day.human}</span></div>
        </div>
      </li>
    {/each}
  </ul>
</section>

{#if orderedSources.length}
  <section class="panel source-counts">
    <h2>Распределение по контурам</h2>
    <dl>{#each orderedSources as item (item.source)}
      <div><dt>{sourceNames[item.source] ?? item.source}</dt><dd>{item.count}</dd></div>
    {/each}</dl>
  </section>
{/if}

<style>
  .source-counts { max-width: 760px; margin-bottom: 20px; }
  .source-counts dl { display: flex; flex-wrap: wrap; gap: 12px 24px; }
  .source-counts dd { margin: 0; font-size: 1.15rem; color: var(--primary); font-weight: 650; }
  .review-alert { display: flex; justify-content: space-between; align-items: start; flex-wrap: wrap; gap: 8px; background: var(--warning-bg); color: var(--warning-ink); margin-bottom: 16px; }
  .review-alert p { margin: 0; }
  .moderation-stats { grid-template-columns: repeat(auto-fit, minmax(min(100%, 130px), 1fr)); margin-bottom: 16px; }
  .decision-trend { max-width: 760px; margin-bottom: 24px; }
  ul { list-style: none; padding: 0; margin-bottom: 0; }
  li { display: grid; grid-template-columns: 90px minmax(0, 1fr); align-items: center; gap: 8px; padding: 6px 0; border-top: 1px solid var(--line-soft); }
  li time { color: var(--muted); font-size: .83rem; }
  .trend-lines meter { flex: 1; min-width: 0; height: 8px; appearance: none; }
  .trend-lines span { min-width: 1.7rem; text-align: end; font: .78rem ui-monospace, monospace; }
  meter::-webkit-meter-bar { border: 0; background: var(--inset); }
  meter::-webkit-meter-optimum-value { background: var(--primary); }
  meter.human::-webkit-meter-optimum-value { background: var(--teal-ink); }
  meter::-moz-meter-bar { background: var(--primary); }
  meter.human::-moz-meter-bar { background: var(--teal-ink); }
</style>
