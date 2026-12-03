<script lang="ts" module>
  export type RankPeriod = 'month' | 'all';
  export type Board = {
    period: RankPeriod; xp: number; place?: number;
    profile: { enabled: boolean; pseudonym?: string };
    entries: { position: number; pseudonym: string; xp: number }[];
  };
</script>

<script lang="ts">
  import Icon from './Icon.svelte';
  let { board, period, busy, changePeriod, setOptIn }: {
    board?: Board; period: RankPeriod; busy: boolean;
    changePeriod: (period: RankPeriod) => void; setOptIn: (enabled: boolean) => void;
  } = $props();
  const numberFormat = new Intl.NumberFormat('ru-RU');
</script>

<div class="chips" aria-label="Период рейтинга">
  <button aria-pressed={period === 'month'} disabled={busy} onclick={() => changePeriod('month')}>За месяц</button>
  <button aria-pressed={period === 'all'} disabled={busy} onclick={() => changePeriod('all')}>За всё время</button>
</div>

{#if board}
  <section class="panel your-position">
    <div class="brand-icon"><Icon name="rank" /></div>
    <div>
      <h2>{board.place ? `Ваше место · ${board.place}` : 'Ваше место'}</h2>
      <p class="subtle">{board.place
        ? (board.profile.enabled ? board.profile.pseudonym : 'Позиция видна только вам')
        : 'Место появится после подтверждённого участия за этот период.'}</p>
    </div>
    <strong class="points">{numberFormat.format(board.xp)} XP</strong>
  </section>
  <section class="panel">
    <h2>Публичный TOP-10</h2>
    <p class="subtle">Участие добровольное. В рейтинге отображается только присвоенный псевдоним.</p>
    {#if board.entries.length}
      <ol class="leaders">
        {#each board.entries as entry (entry.pseudonym)}
          <li class:own={entry.pseudonym === board.profile.pseudonym}>
            <span class="place">{entry.position}</span>
            <strong>{entry.pseudonym}{entry.pseudonym === board.profile.pseudonym ? ' · Вы' : ''}</strong>
            <span class="points">{numberFormat.format(entry.xp)} XP</span>
          </li>
        {/each}
      </ol>
    {:else}
      <p class="inset">За этот период в публичном рейтинге пока никого нет.</p>
    {/if}
    <button class:primary={!board.profile.enabled} disabled={busy} onclick={() => setOptIn(!board.profile.enabled)}>
      {board.profile.enabled ? 'Скрыть профиль из рейтинга' : 'Участвовать под псевдонимом'}
    </button>
  </section>
{/if}

<style>
  .your-position { display: flex; align-items: center; gap: 12px; }
  .your-position h2, .your-position p { margin: 0; }
  .your-position .points { margin-inline-start: auto; }
  .leaders { margin: 12px 0; padding: 0; list-style: none; }
  .leaders li { display: grid; grid-template-columns: 2rem minmax(0, 1fr) max-content; gap: 8px; align-items: center; padding: 10px 6px; border-top: 1px solid var(--line-soft); overflow-wrap: anywhere; }
  .leaders li.own { background: var(--inset); }
  .place { text-align: center; font-variant-numeric: tabular-nums; color: var(--muted); }
</style>
