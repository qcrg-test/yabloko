<script lang="ts">
  import Icon from './Icon.svelte';
  import { kazanTimeZone, type Schedule } from './calendar';

  let { task, participation, now, busy, supported, start, continueTask }: {
    task: { status: string; schedule: Schedule; starts_at: number; ends_at: number;
      report_due_at?: number; expected_minutes?: number; points: number; free?: number };
    participation?: string;
    now: number;
    busy: boolean;
    supported: boolean;
    start: () => void;
    continueTask: () => void;
  } = $props();

  const date = new Intl.DateTimeFormat('ru-RU', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
    timeZone: kazanTimeZone,
  });
  const units = {
    day: new Intl.NumberFormat('ru-RU', { style: 'unit', unit: 'day', unitDisplay: 'long' }),
    hour: new Intl.NumberFormat('ru-RU', { style: 'unit', unit: 'hour', unitDisplay: 'long' }),
    minute: new Intl.NumberFormat('ru-RU', { style: 'unit', unit: 'minute', unitDisplay: 'long' }),
  };
  const minutes = $derived(task.schedule === 'untimed' ? task.expected_minutes
    : Math.ceil((task.ends_at - task.starts_at) / 60));
  const duration = $derived(minutes ? formatMinutes(minutes) : 'Не указано');

  function formatMinutes(total: number) {
    const days = Math.floor(total / 1440);
    const hours = Math.floor(total / 60) % 24;
    const minutes = total % 60;
    return [days && units.day.format(days), hours && units.hour.format(hours),
      minutes && units.minute.format(minutes)].filter(Boolean).join(' ');
  }

  const state = $derived.by(() => {
    if (task.status === 'CANCELLED') return { label: 'Мероприятие отменено' };
    switch (participation) {
      case 'EXCLUDED':
      case 'WITHDRAWN': return { label: 'Участие прекращено' };
      case 'REWARDED': return { label: 'Задание выполнено' };
      case 'PENDING_REVIEW': return { label: 'На проверке' };
    }
    if (task.status !== 'PUBLISHED' || now >= (participation ? task.report_due_at || task.ends_at : task.ends_at)) {
      return { label: 'Срок выполнения истёк' };
    }
    if (participation) {
      const note = now < task.starts_at ? 'Подтверждение откроется к началу мероприятия.' : undefined;
      if (participation !== 'CHANGES_REQUESTED') return { note };
      return { label: 'Исправить отчёт', note, action: note ? undefined : continueTask };
    }
    if (!supported) return { label: 'Запись недоступна' };
    if (task.free === 0) return { label: 'Все места заняты' };
    return { label: 'Приступить', action: start };
  });
</script>

<aside class="panel task-start" aria-labelledby="task-start-heading">
  <h2 id="task-start-heading">Начать задание</h2>
  <dl>
    <div><dt>Доступно до</dt><dd>{date.format(task.ends_at * 1000)}</dd></div>
    <div><dt>Время выполнения</dt><dd>{duration}</dd></div>
    <div><dt>Примечание</dt><dd>Задание можно успешно выполнить один раз</dd></div>
    <div class="task-reward">
      <dt>Вознаграждение</dt><dd class="points"><Icon name="gift" size={19} />{task.points} баллов</dd>
    </div>
  </dl>
  {#if state.label}
    <button class="primary" type="button" onclick={state.action} disabled={!state.action || busy}>{state.label}</button>
  {/if}
  {#if state.note}<p class="subtle">{state.note}</p>{/if}
</aside>
