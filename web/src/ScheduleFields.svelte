<script lang="ts">
  import { addDays, type Schedule } from './calendar';

  let { schedule = $bindable(), start = $bindable(), end = $bindable(), deadline = $bindable() }: {
    schedule: Schedule; start: string; end: string; deadline: string;
  } = $props();

  function changeSchedule(next: Schedule) {
    if (schedule === 'timed' && next !== 'timed') {
      if (start) start = start.slice(0, 10) + 'T00:00';
      if (end && !/^00:00(?::00)?$/.test(end.slice(11))) end = addDays(end.slice(0, 10), 1) + 'T00:00';
    }
    schedule = next;
  }
</script>

<label>Расписание
  <select value={schedule} onchange={(e) => changeSchedule(e.currentTarget.value as Schedule)}>
    <option value="timed">С указанием времени</option>
    <option value="all_day">Весь день</option>
    <option value="untimed">Без фиксированного времени</option>
  </select>
</label>
{#if schedule === 'timed'}
  <label>Начало по Казани <input type="datetime-local" step="1" bind:value={start} required /></label>
  <label>Окончание по Казани <input type="datetime-local" step="1" bind:value={end} required /></label>
{:else}
  <label>Дата начала по Казани
    <input type="date" value={start.slice(0, 10)} required
      oninput={(e) => { start = e.currentTarget.value ? e.currentTarget.value + 'T00:00' : ''; }} />
  </label>
  <label>Последний день по Казани
    <input type="date" value={end ? addDays(end.slice(0, 10), -1) : ''} required
      oninput={(e) => { end = e.currentTarget.value ? addDays(e.currentTarget.value, 1) + 'T00:00' : ''; }} />
  </label>
{/if}
<label>Срок отправки отчёта по Казани
  <input type="datetime-local" step="1" bind:value={deadline} />
  <small class="subtle">Если оставить поле пустым, подтверждение доступно до окончания мероприятия.</small>
</label>
