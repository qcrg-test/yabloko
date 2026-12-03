<script lang="ts" module>
  export type Event = {
    id: number; title: string; category: string; location: string; starts_at: number;
    ends_at: number; status: string; participation?: string; available: boolean;
  };

  // Kazan uses the same IANA rules as Europe/Moscow. Asia/Kazan is not an IANA zone.
  export const kazanTimeZone = 'Europe/Moscow';
  const iso = new Intl.DateTimeFormat('sv-SE', { timeZone: kazanTimeZone, year: 'numeric', month: '2-digit', day: '2-digit' });
  export function kazanDay(seconds: number) { return iso.format(seconds * 1000); }
</script>

<script lang="ts">
  let { events, labels, open }: { events: Event[]; labels: Record<string, string>; open: (id: number) => void } = $props();
  const today = kazanDay(Date.now() / 1000);
  let selected = $state(today);
  let month = $state(today.slice(0, 7));
  let mine = $state(false);
  const weekdays = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
  const heading = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', month: 'long', year: 'numeric' });
  const dateTitle = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', day: 'numeric', month: 'long' });
  const time = new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, hour: '2-digit', minute: '2-digit' });
  const monthDate = $derived(new Date(`${month}-01T00:00:00Z`));
  const shown = $derived(events.filter((event) => mine ? !!event.participation : event.available));
  const days = $derived.by(() => {
    const year = monthDate.getUTCFullYear(), index = monthDate.getUTCMonth();
    const length = new Date(Date.UTC(year, index + 1, 0)).getUTCDate();
    const offset = (monthDate.getUTCDay() + 6) % 7;
    return Array.from({ length: offset + length }, (_, i) => i < offset ? '' : `${month}-${String(i - offset + 1).padStart(2, '0')}`);
  });
  const dayEvents = $derived(shown.filter((event) => onDay(event, selected)));

  function onDay(event: Event, day: string) {
    return kazanDay(event.starts_at) <= day && kazanDay(event.ends_at - 1) >= day;
  }

  function changeMonth(delta: number) {
    const next = new Date(Date.UTC(monthDate.getUTCFullYear(), monthDate.getUTCMonth() + delta, 1));
    month = next.toISOString().slice(0, 7);
    selected = today.startsWith(month) ? today : `${month}-01`;
  }
</script>

<div class="chips" aria-label="Фильтр календаря">
  <button aria-pressed={!mine} onclick={() => { mine = false; }}>Все мероприятия</button>
  <button aria-pressed={mine} onclick={() => { mine = true; }}>Мои мероприятия</button>
</div>
<section class="panel calendar">
  <div class="card-top">
    <button aria-label="Предыдущий месяц" onclick={() => changeMonth(-1)}>‹</button>
    <h2>{heading.format(monthDate)}</h2>
    <button aria-label="Следующий месяц" onclick={() => changeMonth(1)}>›</button>
  </div>
  <div class="days">
    {#each weekdays as name}<span class="subtle">{name}</span>{/each}
    {#each days as day}
      {#if day}
        {@const count = shown.filter((event) => onDay(event, day)).length}
        <button aria-label={dateTitle.format(new Date(`${day}T00:00:00Z`)) + (count ? `, мероприятий: ${count}` : '')}
          aria-pressed={selected === day} aria-current={day === today ? 'date' : undefined} onclick={() => { selected = day; }}>
          {Number(day.slice(-2))}
          {#if count}<span class="dot" aria-hidden="true"></span>{/if}
        </button>
      {:else}<span></span>{/if}
    {/each}
  </div>
</section>
<section class="stack">
  <h2>Мероприятия · {dateTitle.format(new Date(`${selected}T00:00:00Z`))}</h2>
  {#each dayEvents as event (event.id)}
    <article>
      <div class="card-top"><span class="badge teal">{event.category}</span>
        <span class="badge {event.status === 'CANCELLED' ? 'danger' : ''}">
          {event.status === 'CANCELLED' ? 'Отменено' : event.participation ? (labels[event.participation] ?? event.participation) : 'Открыта запись'}
        </span>
      </div>
      <h3>{event.title}</h3>
      <p class="metadata">
        {#if kazanDay(event.starts_at) === kazanDay(event.ends_at - 1)}
          {time.format(event.starts_at * 1000)}–{kazanDay(event.ends_at) === kazanDay(event.starts_at) ? time.format(event.ends_at * 1000) : '24:00'}
        {:else}
          {dateTitle.format(new Date(`${kazanDay(event.starts_at)}T00:00:00Z`))} {time.format(event.starts_at * 1000)} –
          {dateTitle.format(new Date(`${kazanDay(event.ends_at)}T00:00:00Z`))} {time.format(event.ends_at * 1000)}
        {/if}
        · {event.location}
      </p>
      <button onclick={() => open(event.id)}>Открыть задание</button>
    </article>
  {:else}
    <p class="inset">На эту дату мероприятий нет.</p>
  {/each}
</section>

<style>
  .calendar { max-width: 700px; }
  .calendar h2 { margin: 0; text-align: center; }
  .calendar h2::first-letter { text-transform: uppercase; }
  .days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 4px; text-align: center; }
  .days button { position: relative; padding-inline: 0; }
  .dot { position: absolute; width: 4px; height: 4px; background: currentColor; border-radius: 50%; left: calc(50% - 2px); bottom: 4px; }
</style>
