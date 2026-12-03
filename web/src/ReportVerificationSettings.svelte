<script lang="ts" module>
  export type Criterion = { kind: 'text' | 'exact_text' | 'visual'; text: string; value?: string };
  export type ReportSettings = {
    enabled: boolean; mode: 'recommend' | 'automatic'; criteria: Criterion[];
    approve_threshold: number; allow_reject: boolean; reject_threshold: number;
  };
  export function defaultReportSettings(): ReportSettings {
    return { enabled: false, mode: 'recommend', criteria: [], approve_threshold: .9, allow_reject: false, reject_threshold: .95 };
  }
</script>

<script lang="ts">
  import RequiredMark from './RequiredMark.svelte';
  import SettingSlider from './SettingSlider.svelte';

  let { settings = $bindable() }: { settings: ReportSettings } = $props();

  function addCriterion() {
    settings.criteria.push({ kind: 'text', text: '' });
  }
</script>

<fieldset class="report-settings">
  <legend>Автоматическая проверка отчётов</legend>
  <label><span><input type="checkbox" bind:checked={settings.enabled}
    onchange={(event) => { if (event.currentTarget.checked && !settings.criteria.length) addCriterion(); }} /> Включить агентную проверку</span></label>
  {#if settings.enabled}
    <label>Режим проверки
      <select bind:value={settings.mode}>
        <option value="recommend">Рекомендации организатору</option>
        <option value="automatic">Автоматическое принятие</option>
      </select>
    </label>
    <p class="subtle">Автоматическое решение возможно при согласии агентов и проверяемых условиях. В остальных случаях решение принимает организатор.</p>
    <h3>Критерии проверки <RequiredMark /></h3>
    {#each settings.criteria as criterion, index}
      <div class="inset">
        <label><span>Критерий {index + 1} <RequiredMark /></span>
          <textarea rows="2" maxlength="300" required aria-required="true" bind:value={criterion.text}></textarea>
        </label>
        <label>Тип критерия
          <select bind:value={criterion.kind} onchange={() => { criterion.value = undefined; }}>
            <option value="text">Текстовый, по смыслу</option>
            <option value="exact_text">Обязательная фраза в отчёте</option>
            <option value="visual">Визуальный, по фотографиям</option>
          </select>
        </label>
        {#if criterion.kind === 'exact_text'}
          <label><span>Обязательная фраза <RequiredMark /></span>
            <input maxlength="120" required aria-required="true" bind:value={criterion.value} />
          </label>
        {/if}
        {#if settings.criteria.length > 1}
          <button type="button" onclick={() => settings.criteria.splice(index, 1)}>Удалить критерий {index + 1}</button>
        {/if}
      </div>
    {/each}
    {#if settings.criteria.length < 8}<button type="button" onclick={addCriterion}>Добавить критерий</button>{/if}
    {#if settings.mode === 'automatic'}
      <SettingSlider label="Порог автоматического принятия" value={settings.approve_threshold} min={.9} step={.01} percent
        onvalue={(value) => { settings.approve_threshold = value; }} />
      <label><span><input type="checkbox" bind:checked={settings.allow_reject} /> Разрешить автоматическое отклонение</span></label>
      {#if settings.allow_reject}
        <SettingSlider label="Порог автоматического отклонения" value={settings.reject_threshold} min={.95} step={.01} percent
          onvalue={(value) => { settings.reject_threshold = value; }} />
      {/if}
    {/if}
  {/if}
</fieldset>

<style>
  .report-settings .inset { margin-block: 8px; }
  textarea { min-height: 3.5rem; }
</style>
