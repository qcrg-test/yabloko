<script lang="ts">
  import ScheduleFields from './ScheduleFields.svelte';
  import { kazanInput, scheduleValues, type Schedule } from './calendar';

  type Event = {
    version_id: number; description: string; location: string; starts_at: number; ends_at: number;
    schedule: Schedule; report_due_at?: number;
  };
  let { task, busy, save }: { task: Event; busy: boolean; save: (event: Event) => void } = $props();
  let location = $state('');
  let description = $state('');
  let starts = $state('');
  let ends = $state('');
  let deadline = $state('');
  let schedule = $state<Schedule>('timed');
  let error = $state('');
  let open = $state(false);

  function openEditor() {
    location = task.location;
    description = task.description;
    starts = kazanInput(task.starts_at);
    ends = kazanInput(task.ends_at);
    deadline = task.report_due_at ? kazanInput(task.report_due_at) : '';
    schedule = task.schedule;
    error = '';
    open = true;
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    try {
      save({ version_id: task.version_id, description, location, ...scheduleValues(starts, ends, deadline, schedule) });
    } catch (problem) {
      error = problem instanceof Error ? problem.message : String(problem);
    }
  }
</script>

{#if open}
  <form onsubmit={submit}>
    <h3>Изменить мероприятие</h3>
    <label>Условия <textarea bind:value={description} required></textarea></label>
    <label>Место <input bind:value={location} required /></label>
    <ScheduleFields bind:start={starts} bind:end={ends} bind:schedule bind:deadline />
    {#if error}<p role="alert">{error}</p>{/if}
    <div class="actions">
      <button class="primary" disabled={busy}>Сохранить изменения</button>
      <button type="button" disabled={busy} onclick={() => { open = false; }}>Закрыть</button>
    </div>
  </form>
{:else}
  <button type="button" disabled={busy} onclick={openEditor}>Изменить мероприятие</button>
{/if}
