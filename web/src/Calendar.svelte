<script lang="ts">
  import WorkTypePicker from './WorkTypePicker.svelte';
  import { retainCompatible, type WorkType } from './workTypes';
  import { addDays, categoryColor, civilDate, coversDay, kazanDay, kazanTime, kazanTimestamp, monthStart, overlaps, period,
    placeTimed, scheduleLabel, weekStart, type CalendarEvent, type CalendarView } from './calendar';

  let { labels, categories, workTypes, load, selected = $bindable(), view = $bindable(),
    mine = $bindable(), category = $bindable(), selectedTypes = $bindable([]) }: {
    labels: Record<string, string>; categories: string[]; workTypes: WorkType[]; selectedTypes?: number[];
    load: (params: string, signal: AbortSignal) => Promise<CalendarEvent[]>;
    selected: string; view: CalendarView; mine: boolean; category: string;
  } = $props();

  const weekdays = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
  const modes = [{ id: 'day', text: 'День' }, { id: 'week', text: 'Неделя' }, { id: 'month', text: 'Месяц' }] as const;
  const monthTitle = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', month: 'long', year: 'numeric' });
  const dateTitle = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', month: 'long', day: 'numeric' });
  const fullTitle = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', month: 'long', day: 'numeric', weekday: 'long' });
  const hours = Array.from({ length: 24 }, (_, i) => String(i).padStart(2, '0') + ':00');
  const initialTime = Date.now() / 1000;
  const initialDay = kazanDay(initialTime);
  let now = $state(initialTime);
  let events = $state<CalendarEvent[]>([]);
  let pending = $state(true);
  let error = $state('');
  let retry = $state(0);
  let viewport = $state<HTMLDivElement>();
  let today = $derived(kazanDay(now));
  const bounds = $derived(period(selected, view));
  const dayList = $derived.by(() => {
    const days: string[] = [];
    for (let day = bounds.first; day < bounds.last; day = addDays(day, 1)) days.push(day);
    return days;
  });
  const dateStrip = $derived(weekdays.map((_, i) => addDays(weekStart(selected), i)));
  const visible = $derived(events.filter((event) => !category || event.category === category));
  const options = $derived(Array.from(new Set([...categories, ...events.map((event) => event.category), category]))
    .filter(Boolean).sort((a, b) => a.localeCompare(b, 'ru')));
  const untimed = $derived(visible.filter((event) => event.schedule !== 'timed'));
  const scheduled = $derived(visible.filter((event) => event.schedule === 'timed'));
  const dayColumns = $derived(view === 'month' ? [] : dayList.map((day) => ({
    day,
    timed: placeTimed(scheduled, day),
    allDay: [...untimed.filter((event) => overlaps(event, day)), ...scheduled.filter((event) => coversDay(event, day))],
  })));
  const title = $derived(view === 'month' ? monthTitle.format(civilDate(selected)) :
    view === 'week' ? dateTitle.formatRange(civilDate(bounds.first), civilDate(addDays(bounds.last, -1))) :
      fullTitle.format(civilDate(selected)));
  const request = $derived.by(() => {
    const params = new URLSearchParams({
      from: String(kazanTimestamp(bounds.first)), to: String(kazanTimestamp(bounds.last)), scope: mine ? 'mine' : 'all',
    });
    if (category) params.set('category', category);
    for (const id of selectedTypes) params.append('work_type', String(id));
    return params.toString();
  });

  $effect(() => {
    const interval = window.setInterval(() => { now = Date.now() / 1000; }, 15000);
    return () => window.clearInterval(interval);
  });

  $effect(() => {
    const params = request;
    const controller = new AbortController();
    void retry;
    pending = true;
    events = [];
    error = '';
    load(params, controller.signal).then((result) => {
      if (!controller.signal.aborted) events = result;
    }).catch(() => {
      if (!controller.signal.aborted) error = 'Не удалось загрузить мероприятия.';
    }).finally(() => {
      if (!controller.signal.aborted) pending = false;
    });
    return () => controller.abort();
  });

  $effect(() => {
    if (view === 'month' || !viewport) return;
    const containsToday = bounds.first <= initialDay && initialDay < bounds.last;
    const hour = (initialTime - kazanTimestamp(initialDay)) / 3600;
    viewport.scrollTop = Math.max(8, containsToday ? Math.floor(hour) - 5 : 8) * 64;
  });

  function move(delta: number) {
    selected = view === 'month' ? monthStart(selected, delta) : addDays(selected, delta * (view === 'week' ? 7 : 1));
  }
  function showDay(day: string) {
    selected = day;
    view = 'day';
  }
  function participation(event: CalendarEvent) {
    if (event.status === 'CANCELLED') return 'Отменено';
    if (event.participation === 'IN_PROGRESS') return 'Вы записаны';
    if (event.participation) return labels[event.participation] ?? event.participation;
    return event.available ? 'Открыта запись' : 'Все места заняты';
  }
  function description(event: CalendarEvent) {
    const timing = scheduleLabel(event.schedule) || (kazanDay(event.starts_at) === kazanDay(event.ends_at)
      ? kazanTime(event.starts_at) + '–' + kazanTime(event.ends_at)
      : dateTitle.format(civilDate(kazanDay(event.starts_at))) + ' ' + kazanTime(event.starts_at) + ' — ' +
        dateTitle.format(civilDate(kazanDay(event.ends_at))) + ' ' + kazanTime(event.ends_at));
    return [event.title, timing, event.category, participation(event), event.location, '+' + event.points + ' баллов'].join(' · ');
  }
</script>

<section class="panel toolbar" aria-label="Управление календарём">
  <div class="period-control">
    <button onclick={() => { selected = today; }}>Сегодня</button>
    <div class="arrows">
      <button aria-label="Предыдущий период" onclick={() => move(-1)}>‹</button>
      <button aria-label="Следующий период" onclick={() => move(1)}>›</button>
    </div>
    <h2>{title}</h2>
  </div>
  <div class="filters">
    <div class="segmented" role="group" aria-label="Вид календаря">
      {#each modes as mode (mode.id)}
        <button aria-pressed={view === mode.id} onclick={() => { view = mode.id; }}>{mode.text}</button>
      {/each}
    </div>
    <div class="segmented" role="group" aria-label="Фильтр участия">
      <button aria-pressed={!mine} onclick={() => { mine = false; }}>Все мероприятия</button>
      <button aria-pressed={mine} onclick={() => { mine = true; }}>Мои мероприятия</button>
    </div>
    <select aria-label="Категория" value={category} onchange={(e) => {
      category = e.currentTarget.value;
      selectedTypes = retainCompatible(selectedTypes,workTypes,category);
    }}>
      <option value="">Все категории</option>
      {#each options as option (option)}
        <option value={option}>{option}</option>
      {/each}
    </select>
    <details class="calendar-types">
      <summary>Типы работ{selectedTypes.length ? ` (${selectedTypes.length})` : ''}</summary>
      <div class="panel"><WorkTypePicker types={workTypes} {category} bind:selected={selectedTypes} />
        {#if selectedTypes.length}<button onclick={() => { selectedTypes = []; }}>Сбросить типы работ</button>{/if}
      </div>
    </details>
  </div>
</section>
{#if pending}
  <p class="subtle state" role="status">Загружаем мероприятия…</p>
{:else if error}
  <p class="state" role="alert">{error} <button onclick={() => retry++}>Повторить</button></p>
{/if}

{#if view === 'month'}
  <section class="panel month" aria-label="Обзор месяца" aria-busy={pending}>
    <div class="month-grid">
      {#each weekdays as name}<span class="weekday">{name}</span>{/each}
      {#each dayList as day (day)}
        {@const scheduled = visible.filter((event) => overlaps(event, day))}
        <button class="month-day" class:outside={!day.startsWith(selected.slice(0, 7))}
          aria-current={day === today ? 'date' : undefined}
          aria-label={fullTitle.format(civilDate(day)) + (scheduled.length ? ', мероприятий: ' + scheduled.length : '')}
          onclick={() => showDay(day)}>
          <span class="number">{Number(day.slice(-2))}</span>
          {#each scheduled.slice(0, 2) as event (event.id)}
            <span class="chip" data-color={categoryColor(event.category)} class:cancelled={event.status === 'CANCELLED'}>
              {event.title}
            </span>
          {/each}
          {#if scheduled.length > 2}<span class="more">+ ещё {scheduled.length - 2}</span>{/if}
        </button>
      {/each}
    </div>
  </section>
{:else}
  {#if view === 'day'}
    <div class="panel date-strip" aria-label="Дни выбранной недели">
      {#each dateStrip as day, index (day)}
        <button aria-current={day === today ? 'date' : undefined} aria-pressed={day === selected}
          aria-label={fullTitle.format(civilDate(day))} onclick={() => { selected = day; }}>
          {weekdays[index]} <strong>{Number(day.slice(-2))}</strong>
        </button>
      {/each}
    </div>
  {/if}
  <section class="panel timeline" aria-label={view === 'week' ? 'Недельная сетка времени' : 'Дневная сетка времени'} aria-busy={pending}>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="viewport" class:week={view === 'week'} bind:this={viewport} tabindex="0" role="region" aria-label="Время по Казани">
      <div class="timeline-inner" style:--columns={dayColumns.length}>
        <div class="sticky">
          <div class="time-row headers">
            <span class="zone" title="Время Казани">МСК</span>
            {#each dayColumns as { day } (day)}
              <button class="day-heading" aria-current={day === today ? 'date' : undefined}
                aria-label={fullTitle.format(civilDate(day))} onclick={() => showDay(day)}>
                <span>{weekdays[(civilDate(day).getUTCDay() + 6) % 7]}{day === today ? ' · Сегодня' : ''}</span>
                <strong>{Number(day.slice(-2))}</strong>
              </button>
            {/each}
          </div>
          <div class="time-row untimed">
            <span>Весь день</span>
            {#each dayColumns as { day, allDay } (day)}
              <div class:current={day === today}>
                {#each allDay as event (event.id)}
                  <a class="chip" href={`#task/${event.id}`} data-color={categoryColor(event.category)} class:cancelled={event.status === 'CANCELLED'}
                    title={description(event)} aria-label={description(event)}>
                    <strong>{event.title}</strong>
                    <small>{scheduleLabel(event.schedule) || 'Весь день · продолжается'} · {event.category}</small>
                    <small>{participation(event)} · +{event.points} баллов</small>
                  </a>
                {/each}
              </div>
            {/each}
          </div>
        </div>
        <div class="time-row timeline-body">
          <div class="ruler" aria-hidden="true">
            {#each hours as time}<span>{time}</span>{/each}
          </div>
          {#each dayColumns as { day, timed } (day)}
            {@const midnight = kazanTimestamp(day)}
            <div class="day-column" class:current={day === today}>
              {#each timed as { event, start, end, lane, columns } (event.id)}
                {@const from = start === midnight ? '00:00' : kazanTime(start)}
                {@const until = end === midnight + 86400 ? '24:00' : kazanTime(end)}
                <a class="timed-event" href={`#task/${event.id}`} data-color={categoryColor(event.category)} class:cancelled={event.status === 'CANCELLED'}
                  style:--start={(start - midnight) / 86400 * 100 + '%'} style:--duration={(end - start) / 86400 * 100 + '%'}
                  style:--left={lane / columns * 100 + '%'} style:--width={100 / columns + '%'}
                  title={description(event)} aria-label={description(event)}>
                  <strong>{event.title}</strong>
                  {#if end - start >= 1800}<span>{from}–{until}</span>{/if}
                  {#if end - start >= 2700}<span>{event.category} · {participation(event)}</span>{/if}
                  {#if end - start >= 3600}<span>+{event.points} баллов</span>{/if}
                </a>
              {/each}
              {#if day === today}
                <div class="now" style:top={(now - midnight) / 86400 * 100 + '%'}
                  role="img" aria-label={'Текущее время ' + kazanTime(now)}></div>
              {/if}
            </div>
          {/each}
        </div>
      </div>
    </div>
  </section>
{/if}
{#if !pending && !error && !visible.length}<p class="subtle state">На этот период мероприятий нет.</p>{/if}

<style>
  .toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
  .period-control, .arrows, .filters { display: flex; align-items: center; gap: 8px; }
  .period-control, .filters { flex-wrap: wrap; }
  .period-control h2 { margin: 0 0 0 4px; font-size: 1.15rem; }
  h2::first-letter { text-transform: uppercase; }
  .arrows button { font-size: 1.2rem; padding: 0; width: 40px; }
  .filters select { font-size: .85rem; }
  .calendar-types { position: relative; }
  .calendar-types summary { font-size: .85rem; padding: 8px; cursor: pointer; }
  .calendar-types .panel { position: absolute; z-index: 4; width: min(250px, 72vw); right: 0; }
  @media (max-width: 600px) {
    .calendar-types .panel { right: auto; left: 0; max-width: 170px; }
  }
  .segmented { display: inline-flex; padding: 3px; border: 1px solid var(--line-soft); border-radius: var(--radius); background: var(--inset); }
  .segmented button { color: var(--muted); background: transparent; border-color: transparent; min-height: 36px; white-space: nowrap; padding: .3rem .6rem; }
  .segmented button[aria-pressed='true'] { background: var(--panel); color: var(--primary); border-color: var(--line-soft); }
  .state { margin: 8px 0; }
  .timeline, .month, .date-strip { padding: 0; overflow: hidden; }
  .viewport { max-height: min(72vh, 760px); overflow: auto; overscroll-behavior: contain; }
  .timeline-inner { --hour: 64px; --ruler: 66px; }
  .week .timeline-inner { min-width: 930px; }
  .time-row { display: grid; grid-template-columns: var(--ruler) repeat(var(--columns), minmax(0, 1fr)); }
  .time-row > * + * { border-left: 1px solid var(--line-soft); }
  .sticky { position: sticky; top: 0; z-index: 2; background: var(--panel); }
  .headers { background: var(--inset); }
  .zone, .untimed > span { display: grid; place-items: center; text-align: center; font-size: .72rem; color: var(--muted); padding: 4px; }
  .day-heading { border: 0; border-radius: 0; background: transparent; padding: 4px 2px; min-height: 50px; display: grid; place-content: center; font-size: .75rem; }
  .day-heading strong { font-size: 1rem; }
  .day-heading[aria-current='date'], .month-day[aria-current='date'] { background: var(--info-bg); color: var(--primary); }
  .untimed { border-block: 1px solid var(--line-soft); }
  .untimed > div { min-height: 34px; max-height: 124px; overflow: auto; padding: 3px; }
  .chip, .timed-event {
    --event-bg: var(--info-bg);
    --event-ink: var(--info-ink);
    display: block; min-height: 0; min-width: 0; text-align: left; border: 0;
    border-left: 3px solid var(--event-ink); border-radius: 4px;
    background: var(--event-bg); color: var(--event-ink); font-size: .73rem;
    line-height: 1.2; padding: 3px 4px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis;
  }
  [data-color='teal'] { --event-bg: var(--teal-bg); --event-ink: var(--teal-ink); }
  [data-color='warning'] { --event-bg: var(--warning-bg); --event-ink: var(--warning-ink); }
  [data-color='blue'] { --event-bg: #e1e6ff; --event-ink: var(--primary); }
  [data-color='green'] { --event-bg: var(--success-bg); --event-ink: var(--success-ink); }
  .chip.cancelled, .timed-event.cancelled { --event-bg: var(--inset); --event-ink: var(--muted); border-left-style: dashed; }
  .cancelled strong, .month-day .cancelled { text-decoration: line-through; }
  .untimed .chip { width: 100%; margin-bottom: 2px; text-align: left; }
  a.chip, a.timed-event { text-decoration: none; cursor: pointer; }
  .chip strong, .chip small, .timed-event strong, .timed-event span { display: block; overflow: hidden; text-overflow: ellipsis; }
  .week :is(.zone, .untimed > span, .ruler) { position: sticky; left: 0; z-index: 1; background: var(--panel); }
  .week .zone { background: var(--inset); }
  .ruler span {
    display: block; height: var(--hour); padding: 2px 6px; border-bottom: 1px solid var(--line-soft);
    font-size: .7rem; font-variant-numeric: tabular-nums; color: var(--muted); text-align: right;
  }
  .day-column {
    position: relative; height: calc(var(--hour) * 24);
    background-image: repeating-linear-gradient(to bottom, transparent 0 calc(var(--hour) / 2 - 1px),
      var(--line-soft) calc(var(--hour) / 2 - 1px) calc(var(--hour) / 2),
      transparent calc(var(--hour) / 2) calc(var(--hour) - 1px), var(--line) calc(var(--hour) - 1px) var(--hour));
  }
  .current { background-color: #f5f8ff; }
  .timed-event {
    position: absolute; top: var(--start); height: var(--duration); left: var(--left); width: calc(var(--width) - 1px);
    display: flex; flex-direction: column; align-items: stretch;
  }
  .timed-event > * { flex: none; }
  .timed-event:hover, .chip:hover { background: var(--event-bg); filter: brightness(.96); }
  .timed-event:focus-visible, .chip:focus-visible { z-index: 1; outline-offset: -2px; }
  .now { position: absolute; height: 2px; left: 0; right: 0; background: #ba1a1a; pointer-events: none; }
  .now::before { content: ''; position: absolute; top: -3px; left: 0; width: 8px; height: 8px; border-radius: 50%; background: inherit; }
  .date-strip { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); margin-bottom: 12px; }
  .date-strip button { border: 0; border-radius: 0; padding: 4px; display: grid; place-content: center; font-size: .72rem; }
  .date-strip strong { font-size: .9rem; }
  .date-strip button[aria-current='date']:not([aria-pressed='true']) { color: var(--primary); background: var(--info-bg); }
  .month-grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); }
  .weekday { text-align: center; padding: 7px 0; font-size: .78rem; background: var(--inset); color: var(--muted); }
  .month-day { display: flex; flex-direction: column; border: 1px solid var(--line-soft); border-width: 1px 1px 0 0; border-radius: 0; padding: 6px; gap: 3px; min-height: 88px; text-align: left; }
  .month-day > * { max-width: 100%; }
  .month-day .number { display: grid; place-items: center; border-radius: 50%; width: 23px; height: 23px; flex: none; }
  .month-day[aria-current='date'] .number { background: var(--primary); color: white; }
  .outside { background: #faf9fc; color: var(--muted); }
  .more { color: var(--primary); font-size: .68rem; }
  @media (max-width: 600px) {
    .toolbar { padding: 10px; }
    .filters { width: 100%; }
    .period-control h2 { font-size: 1rem; }
    .timeline-inner { --ruler: 46px; }
    .ruler span { padding-inline: 3px; }
    .month-day { padding: 4px 2px; min-height: 78px; }
    .month-day .chip { font-size: .59rem; max-width: 100%; padding-inline: 2px; }
    .more { font-size: .53rem; }
  }
</style>
