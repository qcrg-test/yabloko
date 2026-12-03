<script lang="ts" module>
  export type PointEntry = { id: number; title: string; task_id?: number; delta: number; created_at: number };
  export type PointHistory = { items: PointEntry[]; next_before?: number };
  export type Reward = { id: number; name: string; price: number; stock: number };
  export type Redemption = { id: number; reward_id: number; price: number; code: string; created_at: number };
</script>

<script lang="ts">
  import type { Account } from './AccountPicker.svelte';
  import { eventPeriod, kazanTimeZone, type CalendarEvent } from './calendar';
  import TaskLink from './TaskLink.svelte';
  import CompletionBadges from './CompletionBadges.svelte';
  import Icon from './Icon.svelte';
  let { account, balance, events, redemptions, rewards, history, labels, busy, open, more, contribution }: {
    account: Account; balance: number; events: CalendarEvent[]; redemptions: Redemption[]; rewards: Reward[];
    history?: PointHistory; labels: Record<string, string>; busy: boolean;
    open: (id: number) => void; more: () => void; contribution: () => void;
  } = $props();
  const date = new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, dateStyle: 'medium', timeStyle: 'short' });
  const number = new Intl.NumberFormat('ru-RU');
  const signed = new Intl.NumberFormat('ru-RU', { signDisplay: 'always' });
  const personal = $derived(events.filter((event) => !!event.participation).sort((a, b) => b.starts_at - a.starts_at));
  const rewardNames = $derived(new Map(rewards.map((reward) => [reward.id, reward.name])));
</script>

<section class="panel profile-header">
  <span class="brand-icon"><Icon name="user" /></span>
  <div class="profile-name"><h2>{account.name}</h2><p class="subtle">{account.district ? `${account.district} район` : 'Казань'}</p></div>
  <span class="badge teal">Баланс · {number.format(balance)} баллов</span>
  <button onclick={contribution}>Мой вклад</button>
</section>
<div class="profile-grid">
  <section class="stack">
    <h2>Мои задания и проверки</h2>
    {#each personal as event (event.id)}
      <TaskLink href={`#task/${event.id}`}>
        <div class="card-top">
          <h3>{event.title}</h3>
          <div class="actions">
            {#if event.status === 'COMPLETED'}<CompletionBadges published={event.impact_published} />
            {:else}
              <span class="badge {event.status === 'CANCELLED' ? 'danger' : event.participation === 'REWARDED' ? 'success' : ''}">
                {event.status === 'CANCELLED' ? 'Отменено' : labels[event.participation ?? ''] ?? labels[event.status] ?? event.status}
              </span>
            {/if}
          </div>
        </div>
        <p class="metadata">{eventPeriod(event)} · {event.location}</p>
        {#if event.status === 'COMPLETED' && event.participation}<p class="subtle">{labels[event.participation]}</p>{/if}
      </TaskLink>
    {:else}
      <p class="inset">У вас пока нет записей на задания.</p>
    {/each}
  </section>
  <div class="stack">
    <section class="panel">
      <h2>Полученные награды</h2>
      <ul class="profile-list">
        {#each redemptions as item (item.id)}
          <li><div><strong>{rewardNames.get(item.reward_id) ?? 'Награда'}</strong>
            <p class="subtle">{date.format(item.created_at * 1000)}</p></div>
            <code class="badge">{item.code}</code>
          </li>
        {:else}<li class="subtle">У вас пока нет промокодов.</li>{/each}
      </ul>
    </section>
    <section class="panel">
      <h2>История баллов</h2>
      <ul class="profile-list">
        {#each history?.items ?? [] as entry (entry.id)}
          <li>
            <div>
              {#if entry.task_id}
                <button class="status-link" onclick={() => open(entry.task_id!)} disabled={busy}>{entry.title}</button>
              {:else}<strong>Обмен · {entry.title}</strong>{/if}
              <p class="subtle">{date.format(entry.created_at * 1000)}</p>
            </div>
            <span class="badge {entry.delta > 0 ? 'success' : ''}">{signed.format(entry.delta)}</span>
          </li>
        {:else}<li class="subtle">{history ? 'Операций пока нет.' : 'Загружаем историю…'}</li>{/each}
      </ul>
      {#if history?.next_before}<button onclick={more} disabled={busy}>Показать ещё</button>{/if}
    </section>
  </div>
</div>

<style>
  .profile-header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
  .profile-header h2, .profile-header p { margin: 0; }
  .profile-name { flex: 1; }
  .profile-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; align-items: start; margin-top: 20px; }
  .profile-grid section + section { margin-top: 0; }
  .profile-list { list-style: none; padding: 0; margin: 4px 0 0; }
  .profile-list li { display: flex; justify-content: space-between; align-items: start; gap: 10px; padding: 10px 0; border-top: 1px solid var(--line-soft); }
  .profile-list li p { margin: .15rem 0 0; font-size: .82rem; }
  .profile-list .status-link { padding: 0; min-height: 0; }
  @media (max-width: 760px) { .profile-grid { grid-template-columns: minmax(0, 1fr); } }
</style>
