<script lang="ts" module>
  export type Stats = {
    balance: number; earned: number; spent: number; completed: number; rewards: number; time_seconds: number; xp: number;
    categories: { category: string; completed: number; xp: number; time_seconds: number }[];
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
  let { stats, name, rank, rewards, leaders }: { stats: Stats; name: string; rank?: number; rewards: () => void; leaders: () => void } = $props();
  const numberFormat = new Intl.NumberFormat('ru-RU');
</script>

<section class="panel contribution-profile">
  <span class="brand-icon"><Icon name="user" /></span>
  <div><h2>{name}</h2><p class="subtle">1 балл за подтверждённое участие = 1 XP</p></div>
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
    <p class="subtle">Опыт сохраняется при обмене баллов.</p>
  </article>
</section>
<section>
  <h2>Личная статистика</h2>
  <div class="stats">
    <article class="stat"><strong>{numberFormat.format(stats.completed)}</strong><span>Завершено заданий</span></article>
    <article class="stat"><strong>{numberFormat.format(stats.rewards)}</strong><span>Получено наград</span></article>
    <article class="stat"><strong>{numberFormat.format(stats.earned)}</strong><span>Заработано баллов</span></article>
    <article class="stat"><strong>{numberFormat.format(stats.spent)}</strong><span>Потрачено баллов</span></article>
    <article class="stat"><strong>{formatDuration(stats.time_seconds)}</strong><span>Подтверждённое время по QR</span></article>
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
              <span class="subtle">Заданий: {activity.completed} · {formatDuration(activity.time_seconds)} · {activity.xp} XP</span>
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

<style>
  .contribution-profile { display: flex; align-items: center; gap: 12px; }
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
