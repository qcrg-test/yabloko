<script lang="ts" module>
  export type Notice = { id: number; task_id: number; kind: string; title: string; body: string; created_at: number; read: boolean };
  export type Inbox = { items: Notice[]; unread: number; next_before?: number };
</script>

<script lang="ts">
  import Icon from './Icon.svelte';
  import { kazanTimeZone } from './Calendar.svelte';
  let { inbox, full = false, openTask, mark, markAll, openAll, loadMore }: {
    inbox?: Inbox; full?: boolean; openTask: (item: Notice) => void; mark: (item: Notice) => void;
    markAll: () => void; openAll?: () => void; loadMore?: () => void;
  } = $props();
  let open = $state(false);
  const date = new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, dateStyle: 'medium', timeStyle: 'short' });
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape') open = false; }} />

{#snippet content(items: Notice[])}
  <div class="page-heading">
    {#if !full}<h2>Уведомления</h2>{/if}
    {#if inbox?.unread}<button onclick={markAll}>Прочитать все</button>{/if}
  </div>
  <ul class="notification-list">
    {#each items as item (item.id)}
      <li class:unread={!item.read}>
        <button class="notice-title" onclick={() => { open = false; openTask(item); }}>{item.title}</button>
        {#if item.body}<p>{item.body}</p>{/if}
        <p class="subtle">
          <time datetime={new Date(item.created_at * 1000).toISOString()}>{date.format(item.created_at * 1000)}</time>
          {#if !item.read}<span> · Новое</span>{/if}
        </p>
        {#if !item.read}<button onclick={() => mark(item)}>Отметить прочитанным</button>{/if}
      </li>
    {:else}
      <li class="subtle">{inbox ? 'Уведомлений пока нет.' : 'Загружаем уведомления…'}</li>
    {/each}
  </ul>
{/snippet}

{#if full}
  <section class="panel inbox">
    {@render content(inbox?.items ?? [])}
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
  .inbox { max-width: 760px; }
  .notification-list { list-style: none; margin: 0 0 10px; padding: 0; }
  .notification-list li { padding: 8px; border-bottom: 1px solid var(--line-soft); overflow-wrap: anywhere; }
  .notification-list li.unread { background: var(--inset); }
  .notice-title { background: transparent; padding-left: 0; border-color: transparent; color: var(--primary); text-align: left; }
</style>
