<script lang="ts" module>
  export type Stats = {
    balance: number; earned: number; spent: number; completed: number; rewards: number; time_seconds: number; xp: number;
    categories: { category: string; completed: number; xp: number; time_seconds: number }[];
    months: { month: string; completed: number; xp: number }[];
    level: { number: number; title: string; min_xp: number; next_xp?: number };
    achievements: { id: string; title: string; target: string; earned: boolean }[];
  };

  export function formatDuration(seconds: number) {
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor(seconds % 3600 / 60);
    if (hours) return `${hours} ч ${minutes} мин`;
    if (minutes || !seconds) return `${minutes} мин`;
    return `${seconds} с`;
  }
</script>

<script lang="ts">
  import Icon from './Icon.svelte';
  let { stats, name, district, rank, compact = false, details, rewards, leaders, achievements }: {
    stats: Stats; name: string; district?: string; rank?: number; compact?: boolean; details?: () => void; rewards: () => void; leaders: () => void; achievements: () => void;
  } = $props();
  const numberFormat = new Intl.NumberFormat('ru-RU');
  const shortMonth = new Intl.DateTimeFormat('ru-RU', { month: 'short', timeZone: 'UTC' });
  const monthlyMax = $derived(Math.max(1, ...stats.months.map((month) => month.xp)));
</script>

{#if compact}
<section class="panel compact-contribution">
  <div class="page-heading">
    <div><h2>{name}</h2><p>{district ? `${district} район · ` : ''}Уровень {stats.level.number} · {stats.level.title}</p></div>
    <div class="actions"><button onclick={achievements}>Достижения</button><button onclick={details}>Подробнее о вкладе</button></div>
  </div>
  <div class="contribution-grid">
    <div class="points-card stat balance-tile">
      <span>Текущий баланс</span>
      <strong>{numberFormat.format(stats.balance)} баллов</strong>
      <button onclick={rewards}>В магазин наград</button>
    </div>
    <div class="inset stat">
      <span>Накопленный XP</span>
      <strong>{numberFormat.format(stats.xp)} XP</strong>
      {#if stats.level.next_xp}
        <progress max={stats.level.next_xp - stats.level.min_xp} value={stats.xp - stats.level.min_xp} aria-label="Прогресс до следующего уровня"></progress>
        <span>Следующий уровень · {numberFormat.format(stats.level.next_xp)} XP</span>
      {/if}
    </div>
  </div>
  <div class="compact-facts">
    <div class="stat"><strong>{numberFormat.format(stats.completed)}</strong><span>Выполнено заданий</span></div>
    <div class="stat"><strong>{numberFormat.format(stats.rewards)}</strong><span>Получено наград</span></div>
    <div class="stat"><strong>{rank ?? '—'}</strong><button class="status-link" onclick={leaders}>Место в рейтинге</button></div>
  </div>
</section>
{:else}
<section class="panel contribution-profile">
  <div class="contribution-profile-top">
    <span class="brand-icon"><Icon name="user" /></span>
    <div><h2>{name}</h2>{#if district}<p class="subtle">{district} район</p>{/if}<p class="subtle">Уровень {stats.level.number} · {stats.level.title}</p></div>
    <button onclick={achievements}>Достижения</button>
  </div>
  {#if stats.level.next_xp}
    <p class="subtle">{numberFormat.format(stats.xp)} / {numberFormat.format(stats.level.next_xp)} XP до следующего уровня</p>
    <progress max={stats.level.next_xp - stats.level.min_xp} value={stats.xp - stats.level.min_xp}
      aria-label="Прогресс до следующего уровня"></progress>
  {/if}
</section>
<section class="contribution-grid" aria-label="Баллы и опыт">
  <article class="points-card stat">
    <span>Можно потратить</span>
    <strong>{numberFormat.format(stats.balance)} баллов</strong>
    <button onclick={rewards}>В магазин наград</button>
  </article>
  <article class="stat">
    <span>Накопленный опыт</span>
    <strong>{numberFormat.format(stats.xp)} XP</strong>
    <p class="subtle">1 заработанный балл = 1 XP. Обмен баллов сохраняет XP.</p>
  </article>
</section>
<section>
  <h2>Личная статистика</h2>
  <div class="stats">
    <article class="stat"><strong>{numberFormat.format(stats.completed)}</strong><span>Завершено заданий</span></article>
    <article class="stat"><strong>{numberFormat.format(stats.rewards)}</strong><span>Получено наград</span></article>
    <article class="stat"><strong>{rank ?? '—'}</strong><span>Место за всё время</span><button onclick={leaders}>Лидеры добрых дел</button></article>
  </div>
</section>
<section>
  <h2>Активность по категориям</h2>
  {#if stats.categories.length}
    <div class="panel">
      <ul class="category-list">
        {#each stats.categories as activity (activity.category)}
          <li>
            <div class="category-row">
              <strong>{activity.category}</strong>
              <span class="subtle">Заданий: {activity.completed} · {activity.xp} XP</span>
            </div>
            <progress max={stats.xp} value={activity.xp} aria-label={`Доля XP в категории «${activity.category}»`}></progress>
          </li>
        {/each}
      </ul>
    </div>
  {:else}
    <p class="inset">Категории появятся после первого подтверждённого участия.</p>
  {/if}
</section>

<section>
  <h2>Последние шесть месяцев</h2>
  <div class="panel">
    <ul class="category-list">
      {#each stats.months as month (month.month)}
        <li class="month-chart">
          <time datetime={month.month}>{shortMonth.format(new Date(`${month.month}-01T00:00:00Z`))}</time>
          <progress max={monthlyMax} value={month.xp}
            aria-label={`Начисленный XP за ${month.month}`}></progress>
          <span class="subtle">{month.completed} зад. · {numberFormat.format(month.xp)} XP</span>
        </li>
      {/each}
    </ul>
  </div>
</section>

{/if}

<style>
  .compact-contribution .page-heading { align-items: center; }
  .compact-facts { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; margin-top: 16px; }
  .compact-facts .stat { border-top: 1px solid var(--line-soft); padding-top: 8px; }
  .compact-facts .status-link { padding: 0; min-height: 0; justify-self: start; font-size: .86rem; }
  .compact-facts strong { font-size: 1.3rem; }
  .balance-tile { border-radius: var(--radius); padding: 12px; }
  .balance-tile button { min-height: 34px; }
  .contribution-profile-top { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
  .contribution-profile-top button { margin-inline-start: auto; }
  .contribution-profile-top + p { margin-top: 12px; }
  .month-chart { display: grid; grid-template-columns: 2.8rem minmax(0, 1fr) max-content; gap: 12px; align-items: center; }
  .month-chart progress { margin: 0; }
  .contribution-profile h2, .contribution-profile p { margin: 0; }
  .contribution-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
  .contribution-grid strong { font-size: clamp(1.15rem, 3vw, 1.65rem); }
  .points-card { color: white; background: var(--primary); }
  .points-card span, .points-card strong { color: white; }
  .points-card button { justify-self: start; margin-top: 6px; color: var(--primary); }
  .category-list { list-style: none; padding: 0; margin: 0; display: grid; gap: 12px; }
  .category-row { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 5px 12px; }
  progress { display: block; width: 100%; margin-top: 5px; height: 8px; accent-color: var(--teal-ink); }
</style>
