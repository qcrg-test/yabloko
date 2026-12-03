<script lang="ts">
  import RequiredMark from './RequiredMark.svelte';
  import { onMount } from 'svelte';
  import CapacityField from './CapacityField.svelte';
  import ScheduleFields from './ScheduleFields.svelte';
  import { kazanInput, scheduleValues, type Schedule } from './calendar';

  type Event = {
    version_id: number; description: string; location: string; starts_at: number; ends_at: number;
    schedule: Schedule; report_due_at?: number; capacity: number; occupied?: number;
  };
  let { task, busy, save, close }: { task: Event; busy: boolean; save: (event: Event) => void; close: () => void } = $props();
  let location = $state('');
  let description = $state('');
  let starts = $state('');
  let ends = $state('');
  let deadline = $state('');
  let schedule = $state<Schedule>('timed');
  let error = $state('');
  let capacity = $state(0);
  onMount(openEditor);

  function openEditor() {
    location = task.location;
    description = task.description;
    starts = kazanInput(task.starts_at);
    ends = kazanInput(task.ends_at);
    deadline = task.report_due_at ? kazanInput(task.report_due_at) : '';
    schedule = task.schedule;
    error = '';
    capacity = task.capacity;
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    try {
      save({ version_id: task.version_id, description, location, capacity, ...scheduleValues(starts, ends, deadline, schedule) });
    } catch (problem) {
      error = problem instanceof Error ? problem.message : String(problem);
    }
  }
</script>

  <form onsubmit={submit}>
    <h3>Изменить мероприятие</h3>
    <label><span>Условия <RequiredMark /></span> <textarea bind:value={description} required aria-required="true"></textarea></label>
    <label><span>Место <RequiredMark /></span> <input bind:value={location} required aria-required="true" /></label>
    <ScheduleFields bind:start={starts} bind:end={ends} bind:schedule bind:deadline />
    <CapacityField bind:capacity occupied={task.occupied} />
    {#if error}<p role="alert">{error}</p>{/if}
    <div class="actions">
      <button class="primary" disabled={busy}>Сохранить изменения</button>
      <button type="button" disabled={busy} onclick={close}>Закрыть</button>
    </div>
  </form>
