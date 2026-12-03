<script lang="ts" module>
  export type Event = {
    id: number; title: string; category: string; location: string; starts_at: number;
    ends_at: number; points: number; status: string; participation?: string; available: boolean;
  };

  // Kazan uses the same IANA rules as Europe/Moscow. Asia/Kazan is not an IANA zone.
  export const kazanTimeZone = 'Europe/Moscow';
  const iso = new Intl.DateTimeFormat('sv-SE', { timeZone: kazanTimeZone, year: 'numeric', month: '2-digit', day: '2-digit' });
  export function kazanDay(seconds: number) { return iso.format(seconds * 1000); }
</script>

<script lang="ts">
  const today = kazanDay(Date.now() / 1000);
  let { events, labels, open, selected = $bindable(today), month = $bindable(today.slice(0, 7)), mine = $bindable(false) }: {
    events: Event[]; labels: Record<string, string>; open: (id: number) => void; selected?: string; month?: string; mine?: boolean;
  } = $props();
  const weekdays = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
  const heading = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', month: 'long', year: 'numeric' });
  const dateTitle = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', day: 'numeric', month: 'long' });
  const selectedTitle = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', day: 'numeric', month: 'long', weekday: 'long' });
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

<div class="calendar-filter" aria-label="Фильтр мероприятий">
  <button aria-pressed={!mine} onclick={() => { mine = false; }}>Все мероприятия</button>
  <button aria-pressed={mine} onclick={() => { mine = true; }}>Мои мероприятия</button>
</div>
<div class="calendar-layout">
<section class="panel calendar" aria-label="Сетка месяца">
  <div class="card-top">
    <h2>{heading.format(monthDate)}</h2>
    <div class="actions">
      <button onclick={() => { month = today.slice(0, 7); selected = today; }}>Сегодня</button>
      <button aria-label="Предыдущий месяц" onclick={() => changeMonth(-1)}>‹</button>
      <button aria-label="Следующий месяц" onclick={() => changeMonth(1)}>›</button>
    </div>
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
<section class="stack events-on-day" aria-label="События на выбранную дату">
  <div class="card-top"><h2>{selectedTitle.format(new Date(`${selected}T00:00:00Z`))}</h2><span class="subtle">Событий: {dayEvents.length}</span></div>
  {#each dayEvents as event (event.id)}
    <article>
      <div class="card-top">
        <div class="actions">
          <span class="badge teal">{event.category}</span>
          <span class="badge {event.status === 'CANCELLED' ? 'danger' : event.participation === 'REWARDED' ? 'success' : event.participation ? 'info' : ''}">
            {event.status === 'CANCELLED' ? 'Отменено' : event.participation === 'IN_PROGRESS' ? 'Вы записаны'
              : event.participation ? (labels[event.participation] ?? event.participation) : 'Открыта запись'}
          </span>
        </div>
        <span class="points">+{event.points} баллов</span>
      </div>
      <h3 class:cancelled={event.status === 'CANCELLED'}>{event.title}</h3>
      <p class="metadata">
        {#if kazanDay(event.starts_at) === kazanDay(event.ends_at - 1)}
          {time.format(event.starts_at * 1000)}–{kazanDay(event.ends_at) === kazanDay(event.starts_at) ? time.format(event.ends_at * 1000) : '24:00'}
        {:else}
          {dateTitle.format(new Date(`${kazanDay(event.starts_at)}T00:00:00Z`))} {time.format(event.starts_at * 1000)} –
          {dateTitle.format(new Date(`${kazanDay(event.ends_at)}T00:00:00Z`))} {time.format(event.ends_at * 1000)}
        {/if}
        · {event.location}
      </p>
      <div class="event-action"><button class:primary={event.status === 'PUBLISHED'} onclick={() => open(event.id)}>Открыть задание</button></div>
    </article>
  {:else}
    <p class="inset">На эту дату мероприятий нет.</p>
  {/each}
</section>
</div>

<style>
  .calendar-layout { display: grid; grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); gap: 24px; align-items: start; }
  .calendar-filter { width: fit-content; display: flex; padding: 4px; background: var(--inset); border: 1px solid var(--line); border-radius: var(--card-radius); margin-bottom: 16px; }
  .calendar-filter button { border-color: transparent; background: transparent; }
  .calendar-filter button[aria-pressed='true'] { background: white; color: var(--primary); }
  .events-on-day { margin: 0; }
  .calendar h2, .events-on-day h2 { margin: 0; }
  .calendar h2::first-letter, .events-on-day h2::first-letter { text-transform: uppercase; }
  .calendar .card-top { flex-wrap: wrap; }
  .days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 4px; text-align: center; }
  .days button { position: relative; padding-inline: 0; min-height: 48px; }
  .days button[aria-current='date']:not([aria-pressed='true']) { color: var(--primary); border-color: var(--primary); }
  .dot { position: absolute; width: 5px; height: 5px; background: currentColor; border-radius: 50%; left: calc(50% - 2px); bottom: 4px; }
  .cancelled { color: var(--muted); text-decoration: line-through; }
  .event-action { display: flex; justify-content: flex-end; }
  @media (max-width: 860px) {
    .calendar-layout { grid-template-columns: minmax(0, 1fr); gap: 16px; }
    .calendar-filter { width: 100%; }
    .calendar-filter button { flex: 1; }
  }
  @media (max-width: 480px) { .days button { min-height: 40px; } }
</style>
