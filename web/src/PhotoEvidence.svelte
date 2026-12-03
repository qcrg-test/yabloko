<script lang="ts">
  import { onDestroy } from 'svelte';
  let { minimum, maximum, required = false, instructions, busy, submit }: {
    minimum: number; maximum: number; required?: boolean; instructions?: string; busy: boolean;
    submit: (files: File[], uploaded: Map<File, number>) => void;
  } = $props();
  let selected = $state<{ file: File; url: string }[]>([]);
  const needsPhotos = $derived((required || selected.length > 0) && selected.length < minimum);
  let checking = $state(false);
  let error = $state('');
  const uploaded = new Map<File, number>();
  let destroyed = false;
  const maxBytes = 10 * 1024 * 1024;
  const sizeFormat = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 });

  function formatSize(bytes: number) {
    if (bytes < 1024) return `${bytes} Б`;
    if (bytes < 1048576) return `${sizeFormat.format(bytes / 1024)} КиБ`;
    return `${sizeFormat.format(bytes / 1048576)} МиБ`;
  }

  onDestroy(() => {
    destroyed = true;
    selected.forEach((item) => URL.revokeObjectURL(item.url));
  });

  async function add(files: File[]) {
    checking = true;
    error = '';
    try {
      if (files.length + selected.length > maximum) throw new Error(`Можно выбрать до ${maximum} фотографий.`);
      for (const file of files) {
        if (file.size > maxBytes) throw new Error(`«${file.name}» превышает 10 МиБ.`);
        const header = new Uint8Array(await file.slice(0, 8).arrayBuffer());
        const png = [137, 80, 78, 71, 13, 10, 26, 10].every((byte, i) => header[i] === byte);
        const jpeg = header[0] === 255 && header[1] === 216 && header[2] === 255;
        if (!png && !jpeg) throw new Error(`«${file.name}» должен быть файлом JPEG или PNG.`);
        let preview: ImageBitmap;
        try { preview = await createImageBitmap(file); }
        catch { throw new Error(`Не удалось открыть «${file.name}». Проверьте файл.`); }
        const tooLarge = preview.width > 4096 || preview.height > 4096;
        preview.close();
        if (tooLarge) throw new Error(`«${file.name}» превышает 4096 пикселей по одной из сторон.`);
        if (destroyed) return;
        selected = [...selected, { file, url: URL.createObjectURL(file) }];
      }
    } catch (problem) {
      error = problem instanceof Error ? problem.message : 'Не удалось прочитать файл.';
    } finally { checking = false; }
  }

  function remove(item: (typeof selected)[number]) {
    URL.revokeObjectURL(item.url);
    selected = selected.filter((entry) => entry !== item);
    error = '';
  }
</script>

<div class="photo-heading">
  <h3>Фотографии результата</h3>
  <span class="badge">{selected.length} из {maximum}</span>
</div>
{#if instructions}<p>{instructions}</p>{/if}
<div class="photo-inputs">
  <label>Выбрать фотографии
    <input type="file" accept="image/jpeg,image/png" multiple disabled={busy || checking || selected.length >= maximum}
      onchange={(e) => { const input = e.currentTarget; void add(Array.from(input.files ?? [])); input.value = ''; }} />
  </label>
  {#if typeof navigator !== 'undefined' && navigator.maxTouchPoints > 0}
    <label class="camera-label">Камера
      <input type="file" accept="image/jpeg,image/png" capture="environment" disabled={busy || checking || selected.length >= maximum}
        onchange={(e) => { const input = e.currentTarget; void add(Array.from(input.files ?? [])); input.value = ''; }} />
    </label>
  {/if}
</div>
<p class="subtle">JPEG или PNG, до 10 МиБ на файл{minimum ? ` · минимум ${minimum}${required ? '' : ' при загрузке'}` : ''}.</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if selected.length}
  <ul class="previews">
    {#each selected as item (item.url)}
      <li><img src={item.url} alt={item.file.name} />
        <span>{formatSize(item.file.size)}</span>
        <button type="button" disabled={busy || checking} aria-label={`Удалить ${item.file.name}`} onclick={() => remove(item)}>Удалить</button>
      </li>
    {/each}
  </ul>
{/if}
{#if checking || busy}<p role="status">{checking ? 'Проверяем выбранные файлы…' : 'Загружаем фотографии…'}</p>{/if}
<button class="primary" disabled={busy || checking || needsPhotos}
  onclick={() => submit(selected.map((item) => item.file), uploaded)}>
  {selected.length ? 'Отправить фотографии' : 'Передать на проверку без фотографий'}
</button>

<style>
  .photo-heading { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-top: 12px; }
  .photo-heading h3 { margin: 0; }
  .photo-inputs { display: flex; flex-wrap: wrap; gap: 8px; }
  .camera-label { color: var(--primary); }
  .previews { display: flex; flex-wrap: wrap; gap: 12px; list-style: none; padding: 0; }
  .previews li { display: grid; width: min(100%, 112px); gap: 4px; font-size: .82rem; }
  .previews img { width: 100%; aspect-ratio: 1; border-radius: var(--radius); }
</style>
