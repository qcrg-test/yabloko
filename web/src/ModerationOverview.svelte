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
  const dayFormat = new Intl.DateTimeFormat('ru-RU', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' });
  const weekdayFormat = new Intl.DateTimeFormat('ru-RU', { weekday: 'short', timeZone: 'UTC' });
  const dateFormat = new Intl.DateTimeFormat('ru-RU', { day: '2-digit', month: '2-digit', timeZone: 'UTC' });
  const series = [
    { key: 'automatic', label: 'Автоматические' },
    { key: 'human', label: 'Ручные' },
  ] as const;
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
<section class="panel decision-trend" aria-labelledby="decision-trend-heading">
  <header class="trend-heading">
    <h2 id="decision-trend-heading">Решения за последние 7 дней</h2>
    <ul class="trend-legend" aria-label="Типы решений">
      {#each series as item (item.key)}
        <li class={item.key}>{item.label}</li>
      {/each}
    </ul>
  </header>
  <ul class="trend-chart" role="list">
    {#each stats.days as day (day.date)}
      {@const date = new Date(`${day.date}T00:00:00Z`)}
      <li class="trend-day">
        <time datetime={day.date}>
          <span class="trend-accessible">{dayFormat.format(date)}</span>
          <span aria-hidden="true"><strong>{weekdayFormat.format(date)}</strong>{dateFormat.format(date)}</span>
        </time>
        <div class="trend-plot">
          {#each series as item (item.key)}
            {@const value = day[item.key]}
            <div class="trend-series {item.key}" class:zero={value === 0} style:--bar-height={`${value / max * 100}%`}>
              <span class="trend-bar" aria-hidden="true"></span>
              <span class="trend-value"><span class="trend-accessible">{item.label}:</span> {value}</span>
            </div>
          {/each}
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
  .trend-heading { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: .5rem 1rem; }
  .trend-heading h2 { margin: 0; }
  .trend-legend, .trend-chart { list-style: none; padding: 0; margin: 0; }
  .trend-legend { display: flex; flex-wrap: wrap; gap: .35rem 1rem; color: var(--muted); font-size: .8rem; }
  .trend-legend li { display: flex; align-items: center; gap: .4rem; }
  .trend-legend li::before { content: ''; inline-size: .65rem; block-size: .65rem; border-radius: .2rem; background: var(--series-color); }
  .automatic { --series-color: var(--primary); }
  .human { --series-color: var(--teal-ink); }
  .trend-chart {
    --plot-height: clamp(6rem, 20vw, 10rem);
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: clamp(.1rem, 1.5vw, .75rem);
    position: relative;
    margin-top: 1.75rem;
  }
  .trend-chart::before {
    content: '';
    position: absolute;
    inset-inline: 0;
    inset-block-start: 0;
    block-size: var(--plot-height);
    background: repeating-linear-gradient(to top, var(--line-soft) 0 1px, transparent 1px 25%);
    border-block-start: 1px solid var(--line-soft);
    pointer-events: none;
  }
  .trend-day { display: grid; grid-template-areas: "plot" "date"; gap: .45rem; min-width: 0; }
  .trend-day time { grid-area: date; text-align: center; font-size: .72rem; color: var(--muted); font-variant-numeric: tabular-nums; }
  .trend-day time strong { display: block; color: var(--ink); text-transform: capitalize; }
  .trend-plot {
    grid-area: plot;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1.5rem));
    justify-content: center;
    gap: .25rem;
    block-size: var(--plot-height);
  }
  .trend-series { position: relative; min-width: 0; }
  .trend-bar {
    position: absolute;
    inset-inline: 0;
    inset-block-end: 0;
    block-size: var(--bar-height);
    border-radius: .35rem .35rem 0 0;
    background: var(--series-color);
  }
  .trend-value {
    position: absolute;
    inset-inline: 0;
    inset-block-end: calc(var(--bar-height) + .1rem);
    display: block;
    text-align: center;
    color: var(--series-color);
    font-size: .72rem;
    font-weight: 650;
    font-variant-numeric: tabular-nums;
  }
  .zero .trend-value { color: var(--muted); font-weight: 400; }
  .trend-accessible { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (max-width: 440px) {
    .trend-chart { gap: .2rem; }
    .trend-plot { gap: .15rem; }
    .trend-value { font-size: .65rem; }
  }
</style>
