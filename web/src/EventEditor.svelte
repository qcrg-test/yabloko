<script lang="ts">
  type Event = { version_id: number; description: string; location: string; starts_at: number; ends_at: number };
  let { task, busy, save }: { task: Event; busy: boolean; save: (event: Event) => void } = $props();
  const localInput = (seconds: number) => new Date((seconds + 10800) * 1000).toISOString().slice(0, 19);
  let location = $state('');
  let description = $state('');
  let starts = $state('');
  let ends = $state('');
  let open = $state(false);
  function openEditor() {
    location = task.location;
    description = task.description;
    starts = localInput(task.starts_at);
    ends = localInput(task.ends_at);
    open = true;
  }
</script>

{#if open}
  <form onsubmit={(e) => {
    e.preventDefault();
    save({
      version_id: task.version_id, description, location,
      starts_at: Date.parse(`${starts}+03:00`) / 1000,
      ends_at: Date.parse(`${ends}+03:00`) / 1000,
    });
  }}>
    <h3>Изменить мероприятие</h3>
    <label>Условия <textarea bind:value={description} required></textarea></label>
    <label>Место <input bind:value={location} required /></label>
    <label>Начало по Казани <input type="datetime-local" step="1" bind:value={starts} required /></label>
    <label>Окончание по Казани <input type="datetime-local" step="1" bind:value={ends} required /></label>
    <div class="actions">
      <button class="primary" disabled={busy}>Сохранить изменения</button>
      <button type="button" disabled={busy} onclick={() => { open = false; }}>Закрыть</button>
    </div>
  </form>
{:else}
  <button type="button" disabled={busy} onclick={openEditor}>Изменить мероприятие</button>
{/if}
