<script lang="ts" module>
  export type Notice = { id: number; task_id: number; kind: string; title: string; body: string; created_at: number; read: boolean };
  export type Inbox = { items: Notice[]; unread: number; next_before?: number };
</script>

<script lang="ts">
  import Icon from './Icon.svelte';
  import { kazanTimeZone, kazanDay } from './calendar';
  let { inbox, full = false, openTask, mark, markAll, openAll, loadMore }: {
    inbox?: Inbox; full?: boolean; openTask: (item: Notice) => void; mark: (item: Notice) => void;
    markAll: () => void; openAll?: () => void; loadMore?: () => void;
  } = $props();
  let open = $state(false);
  let unreadOnly = $state(false);
  const items = $derived(inbox?.items ?? []);
  const visible = $derived(unreadOnly ? items.filter((item) => !item.read) : items);
  const today = kazanDay(Date.now() / 1000);
  const yesterday = kazanDay(Date.now() / 1000 - 86400);
  const dayLabel = new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, dateStyle: 'long' });
  function dayTitle(item: Notice) {
    const day = kazanDay(item.created_at);
    if (day === today) return 'Сегодня';
    if (day === yesterday) return 'Вчера';
    return dayLabel.format(item.created_at * 1000);
  }
  function noticeIcon(kind: string) {
    if (kind === 'POINTS_EARNED') return 'gift';
    if (kind.startsWith('REPORT_')) return 'check';
    return 'calendar';
  }

  const date = new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, dateStyle: 'medium', timeStyle: 'short' });
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape') open = false; }} />

{#snippet content(items: Notice[])}
  <div class="page-heading">
    {#if !full}<h2>Уведомления</h2><span class="badge info">Новых: {inbox?.unread ?? 0}</span>{/if}
    {#if inbox?.unread}<button onclick={markAll}>Прочитать все</button>{/if}
  </div>
  <ul class="notification-list">
    {#each items as item, i (item.id)}
      {#if i === 0 || kazanDay(items[i-1].created_at) !== kazanDay(item.created_at)}
        <li class="notification-day"><strong>{dayTitle(item)}</strong></li>
      {/if}
      <li class:unread={!item.read} class="notification-row">
        <span class="notice-icon"><Icon name={noticeIcon(item.kind)} size={18} /></span>
        <div>
          <button class="notice-title" onclick={() => { open = false; openTask(item); }}>{item.title}</button>
          {#if item.body}<p>{item.body}</p>{/if}
          <p class="subtle">
            <time datetime={new Date(item.created_at * 1000).toISOString()}>{date.format(item.created_at * 1000)}</time>
            {#if !item.read}<span> · Новое</span>{/if}
          </p>
          {#if !item.read}<button class="read-one" onclick={() => mark(item)}>Отметить прочитанным</button>{/if}
        </div>
      </li>
    {:else}
      <li class="subtle">{inbox ? (full && unreadOnly ? 'Новых уведомлений в списке нет.' : 'Уведомлений пока нет.') : 'Загружаем уведомления…'}</li>
    {/each}
  </ul>
{/snippet}

{#if full}
  <section class="panel inbox">
    <div class="actions notice-filters" aria-label="Фильтр уведомлений">
      <button aria-pressed={!unreadOnly} onclick={() => { unreadOnly = false; }}>Все</button>
      <button aria-pressed={unreadOnly} onclick={() => { unreadOnly = true; }}>Новые ({inbox?.unread ?? 0})</button>
    </div>
    {@render content(visible)}
    {#if inbox?.next_before}<button onclick={loadMore}>Показать ещё</button>{/if}
  </section>
{:else}
  <div class="notification-menu">
    <button class="bell" onclick={() => { open = !open; }} aria-expanded={open}
      aria-label={`Уведомления, непрочитанных: ${inbox?.unread ?? 0}`}>
      <Icon name="bell" />
      {#if inbox?.unread}<span class="badge">{inbox.unread > 99 ? '99+' : inbox.unread}</span>{/if}
    </button>
    {#if open}
      <div class="panel notification-popover">
        {@render content(inbox?.items.slice(0, 5) ?? [])}
        <button onclick={() => { open = false; openAll?.(); }}>Все уведомления</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .notification-menu { position: relative; }
  .bell { display: flex; align-items: center; gap: 5px; }
  .notification-popover { position: absolute; z-index: 8; top: calc(100% + 6px); right: 0; width: min(365px, calc(100vw - 32px)); max-height: 65dvh; overflow-y: auto; }
  @media (max-width: 600px) { .notification-popover { position: fixed; top: 108px; right: 16px; } }
  .inbox { max-width: 760px; }
  .notification-list { list-style: none; margin: 0 0 10px; padding: 0; }
  .notification-list li { padding: 8px; border-bottom: 1px solid var(--line-soft); overflow-wrap: anywhere; }
  .notification-list li.unread { background: var(--inset); }
  .notice-filters { padding: 4px; background: var(--inset); border-radius: var(--radius); margin-bottom: 12px; }
  .notice-filters button { flex: 1; border-color: transparent; }
  .notification-day { color: var(--muted); font-size: .82rem; }
  .notification-row { display: grid; grid-template-columns: 35px minmax(0, 1fr); gap: 8px; }
  .notice-icon { display: grid; place-items: center; border-radius: var(--radius); aspect-ratio: 1; background: var(--info-bg); color: var(--info-ink); }
  .read-one { font-size: .78rem; min-height: 34px; }
  .notice-title { background: transparent; padding-left: 0; border-color: transparent; color: var(--primary); text-align: left; }
</style>
