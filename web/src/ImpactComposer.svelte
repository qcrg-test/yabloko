<script lang="ts">
  import RequiredMark from './RequiredMark.svelte';
  type CompletedTask = { id: number; version_id: number; title: string };
  type Metric = { label: string; value?: number; unit: string };

  let { task, busy, publish }: {
    task: CompletedTask; busy: boolean;
    publish: (id: number, form: FormData) => void;
  } = $props();
  let description = $state('');
  let gratitude = $state('');
  let metrics = $state<Metric[]>([{ label: '', unit: '' }]);
  let photos = $state<FileList>();
  let previews = $state<{name: string; url: string}[]>([]);
  let photoProblem = $derived(photos && (photos.length > 3 || Array.from(photos).some((photo) => photo.size > 5 * 1024 * 1024)));
  $effect(() => {
    const images = photoProblem ? [] : Array.from(photos ?? [])
      .filter((file) => ['image/png', 'image/jpeg'].includes(file.type))
      .map((file) => ({ name: file.name, url: URL.createObjectURL(file) }));
    previews = images;
    return () => { for (const image of images) URL.revokeObjectURL(image.url); };
  });
  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy || photoProblem) return;
    const form = new FormData();
    form.set('result', JSON.stringify({ version_id: task.version_id, description, gratitude, metrics }));
    for (const file of Array.from(photos ?? [])) form.append('photos', file);
    publish(task.id, form);
  }
</script>

<div class="impact-composer">
<form class="editor" onsubmit={submit}>
  <label><span>Описание результатов <RequiredMark /></span> <textarea rows="4" bind:value={description} maxlength="2500" required aria-required="true"></textarea></label>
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
    <button class="primary" disabled={busy || photoProblem}>Опубликовать итоги</button>
  </div>
</form>
<aside class="panel impact-preview">
  <h2>Предпросмотр публикации</h2>
  <h3>{task.title}</h3>
  {#if description.trim()}<p>{description}</p>{/if}
  {#if previews.length}
    <div class="impact-preview-photos">
      {#each previews as photo (photo.url)}<img src={photo.url} alt={photo.name} />{/each}
    </div>
  {/if}
  {#each metrics.filter((metric) => metric.label.trim() && metric.value !== undefined && metric.unit.trim()) as metric}
    <p>{metric.label} · <strong>{metric.value} {metric.unit}</strong></p>
  {/each}
  {#if gratitude.trim()}<p>{gratitude}</p>{/if}
</aside>
</div>

<style>
  .impact-composer { display: grid; grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); gap: var(--space); align-items: start; }
  .impact-preview p { white-space: pre-wrap; }
  .impact-preview-photos { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 80px), 1fr)); gap: 6px; }
  .impact-preview-photos img { width: 100%; aspect-ratio: 1.5; border-radius: var(--radius); }
  .metric-fields { display: grid; align-items: end; grid-template-columns: minmax(0, 3fr) repeat(2, minmax(0, 1fr)); gap: 8px; }
  .metric-fields > button { grid-column: 1 / -1; justify-self: start; margin-bottom: 8px; }
  @media (max-width: 760px) { .impact-composer { grid-template-columns: minmax(0, 1fr); } }
  @media (max-width: 530px) { .metric-fields { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .metric-fields > label:first-child { grid-column: 1 / -1; } }
</style>
