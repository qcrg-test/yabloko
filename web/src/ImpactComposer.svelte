<script lang="ts">
  import RequiredMark from './RequiredMark.svelte';
  type CompletedTask = { id: number; version_id: number; title: string };
  type Metric = { label: string; value?: number; unit: string };

  let { tasks, taskID, busy, publish, cancel }: {
    tasks: CompletedTask[]; taskID?: number; busy: boolean;
    publish: (id: number, form: FormData) => void; cancel: () => void;
  } = $props();
  let selected = $state<number | undefined>(undefined);
  let task = $derived(tasks.find((candidate) => candidate.id === (selected ?? taskID ?? tasks[0]?.id)));
  let description = $state('');
  let gratitude = $state('');
  let metrics = $state<Metric[]>([{ label: '', unit: '' }]);
  let photos = $state<FileList>();
  let photoProblem = $derived(photos && (photos.length > 3 || Array.from(photos).some((photo) => photo.size > 5 * 1024 * 1024)));
  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!task || photoProblem) return;
    const form = new FormData();
    form.set('result', JSON.stringify({ version_id: task.version_id, description, gratitude, metrics }));
    for (const file of Array.from(photos ?? [])) form.append('photos', file);
    publish(task.id, form);
  }
</script>

<form class="editor impact-editor" onsubmit={submit}>
  <h2>Опубликовать итоги</h2>
  <label><span>Завершённое задание <RequiredMark /></span>
    <select value={task?.id ?? ''} onchange={(e) => { selected = Number(e.currentTarget.value); }} required aria-required="true">
      {#each tasks as item (item.id)}<option value={item.id}>{item.title}</option>{/each}
    </select>
  </label>
  <label><span>Описание результата <RequiredMark /></span> <textarea bind:value={description} maxlength="2500" required aria-required="true"></textarea></label>
  <fieldset>
    <legend>Измеримые результаты организатора</legend>
    {#each metrics as metric, i}
      <div class="metric-fields">
        <label><span>Показатель <RequiredMark /></span> <input bind:value={metric.label} maxlength="80" placeholder="Например, собрано отходов" required aria-required="true" /></label>
        <label><span>Значение <RequiredMark /></span> <input type="number" bind:value={metric.value} min="0" max="1000000000" step="any" required aria-required="true" /></label>
        <label><span>Единица <RequiredMark /></span> <input bind:value={metric.unit} maxlength="32" placeholder="кг" required aria-required="true" /></label>
        {#if metrics.length > 1}
          <button type="button" aria-label={`Удалить показатель ${i + 1}`} onclick={() => { metrics.splice(i, 1); }}>Удалить</button>
        {/if}
      </div>
    {/each}
    {#if metrics.length < 5}
      <button type="button" onclick={() => { metrics.push({ label: '', unit: '' }); }}>Добавить показатель</button>
    {/if}
  </fieldset>
  <label><span>Благодарность участникам <RequiredMark /></span> <textarea bind:value={gratitude} maxlength="500" required aria-required="true"></textarea></label>
  <label>Фотографии результата <input type="file" accept="image/png,image/jpeg" multiple bind:files={photos} /></label>
  <p class="subtle">До 3 снимков JPEG или PNG, каждый до 5 МиБ. Загружайте только фотографии, которые можно показывать в ленте.</p>
  {#if photoProblem}<p class="error" role="alert">Выберите до трёх файлов размером не более 5 МиБ каждый.</p>{/if}
  <div class="actions">
    <button class="primary" disabled={busy || !task || photoProblem}>Опубликовать</button>
    <button type="button" onclick={cancel} disabled={busy}>Отмена</button>
  </div>
</form>

<style>
  .impact-editor { max-width: 760px; }
  .metric-fields { display: grid; align-items: end; grid-template-columns: minmax(0, 3fr) repeat(2, minmax(0, 1fr)); gap: 8px; }
  .metric-fields > button { grid-column: 1 / -1; justify-self: start; margin-bottom: 8px; }
  @media (max-width: 530px) { .metric-fields { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .metric-fields > label:first-child { grid-column: 1 / -1; } }
</style>
