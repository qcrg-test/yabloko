<script lang="ts" module>
  import type { ReportSettings } from './ReportVerificationSettings.svelte';

  type Finding = {
    agent: string; status: string; recommendation?: string; score?: number;
    checked?: number[]; fulfilled?: number[]; unfulfilled?: number[];
    missing?: string[]; contradictions?: string[]; evidence?: string[]; summary?: string;
    calls?: {tool: string; evidence: string}[]; duration_ms?: number;
  };
  type PhotoFinding = {
    attachment_id: number; analysis_status: string; observed_content?: string; matched_criteria?: number[];
    unmatched_criteria?: number[]; unverifiable_criteria?: number[]; inconsistencies?: string[];
    evidence_sufficient?: boolean; recommendation?: string; score?: number; explanation?: string; duration_ms?: number;
  };
  type Trace = {
    attempt?: number; status?: string; model?: string; agents?: Finding[]; photos?: PhotoFinding[]; settings?: ReportSettings;
    policy?: {allow_approve: boolean; allow_reject: boolean};
    checks?: {criterion: number; state: string; evidence?: string}[];
    vision?: boolean; visual_required?: boolean; attachments_valid?: boolean;
    text_duplicate?: boolean; photo_duplicate?: boolean;
    decision?: {outcome: string; reason: string};
  };
  export type ReportAudit = {status: string; latest: Trace; attempts?: Trace[]};
  export function reportVerificationLabel(status?: string, outcome?: string) {
    if (status === 'QUEUED') return 'Ожидает проверки';
    if (status === 'RUNNING') return 'Автоматическая проверка';
    if (status === 'FAILED') return 'Проверка недоступна';
    if (status === 'DONE') {
      if (outcome === 'APPROVED') return 'Принят автоматически';
      if (outcome === 'REJECTED') return 'Отклонён автоматически';
      return 'Требуется ручная проверка';
    }
    return '';
  }
</script>

<script lang="ts">
  let { reportID, status, load, expanded = false, recommendation, outcome, settings }: {
    reportID: number; status?: string; load: (id: number, signal: AbortSignal) => Promise<ReportAudit>;
    expanded?: boolean; recommendation?: string; outcome?: string; settings?: ReportSettings;
  } = $props();

  let open = $state(false);
  let audit = $state<ReportAudit>();
  let error = $state('');
  const recommendations: Record<string, string> = { approve: 'Принять', reject: 'Отклонить', manual_review: 'Проверить вручную' };
  const names: Record<string, string> = { report: 'Report Agent', evidence: 'Evidence Agent', risk: 'Risk Agent' };
  const sections: Record<string, string> = { report: 'Анализ отчёта', evidence: 'Анализ фотографий', risk: 'Анализ рисков' };
  const decisions: Record<string, string> = { APPROVED: 'Принят автоматически', REJECTED: 'Отклонён автоматически', MANUAL: 'Решение за организатором' };
  const checks: Record<string, string> = { pass: 'Подтверждён', fail: 'Не выполнен', manual: 'Требуется оценка', visual: 'По содержимому фотографий', other_step: 'Проверяется на другом шаге' };
  const photoStatus: Record<string, string> = { analyzed: 'Проанализировано', unusable: 'Непригодно для анализа',
    invalid: 'Не удалось подтвердить результат анализа', unavailable: 'Анализ недоступен' };
  const ratio = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 3 });

  $effect(() => {
    if ((!open && !expanded) || !status || ['QUEUED', 'RUNNING'].includes(status)) return;
    const controller = new AbortController();
    const id = reportID;
    error = '';
    void load(id, controller.signal).then((value) => {
      if (!controller.signal.aborted) audit = value;
    }).catch((failure: Error) => {
      if (!controller.signal.aborted) error = failure.message;
    });
    return () => controller.abort();
  });

  function criterionNames(trace: Trace, criteria?: number[]) {
    return criteria?.map((number) => trace.settings?.criteria[number - 1]?.text || `Критерий ${number}`).join(', ');
  }
</script>

{#snippet content()}
  {#if !status}
    <p class="subtle">Автопроверка этого отчёта не запускалась.</p>
  {:else if ['QUEUED', 'RUNNING'].includes(status)}
    <p role="status">{reportVerificationLabel(status, outcome)}</p>
  {:else}
    {#if error}<p role="alert">{error}</p>
    {:else if audit}
      {#each (audit.attempts?.length ? audit.attempts : [audit.latest]) as trace, index (trace.attempt ?? index)}
        <section>
          {#if trace.attempt || trace.model}<h3>{trace.attempt ? `Попытка ${trace.attempt}` : 'Проверка'}{trace.model ? ` · ${trace.model}` : ''}</h3>{/if}
          {#if trace.status === 'FAILED' || trace.status === 'QUEUED'}<p class="subtle">Попытка завершилась технической ошибкой.</p>{/if}
          {#if index === 0 && audit.status === 'DONE' && recommendation}
            <p><strong>Рекомендация агентов:</strong> {recommendations[recommendation]}</p>
          {/if}
          {#if trace.decision}
            <p><strong>Решение системы:</strong> {decisions[trace.decision.outcome]}</p>
            <p>{trace.decision.reason}</p>
          {:else}<p class="subtle">Заключение пока недоступно.</p>{/if}
          {#if trace.settings}
            <p class="subtle">{trace.settings.mode === 'automatic' ? 'Автоматический режим' : 'Режим рекомендаций'} ·
              Порог принятия {ratio.format(trace.settings.approve_threshold)} · Порог отклонения {ratio.format(trace.settings.reject_threshold)}.
              Автоматическое отклонение {trace.settings.allow_reject && trace.policy?.allow_reject ? 'разрешено' : 'выключено'}.</p>
          {/if}
          {#if trace.checks?.length}
            <ul>
              {#each trace.checks as check (check.criterion)}
                <li>{criterionNames(trace, [check.criterion])} · {checks[check.state] ?? check.state}{check.evidence ? ` · ${check.evidence}` : ''}</li>
              {/each}
            </ul>
          {/if}
          {#if trace.visual_required}
            <p class="subtle">{trace.vision ? 'Модели переданы фотографии.' : 'Визуальная проверка недоступна.'}</p>
          {/if}
          {#if trace.settings && !trace.attachments_valid}<p class="subtle">Целостность или количество вложений требуют проверки.</p>{/if}
          {#if trace.text_duplicate || trace.photo_duplicate}
            <p class="subtle">Найден повтор {trace.text_duplicate && trace.photo_duplicate ? 'текста и вложений' : trace.text_duplicate ? 'текста' : 'вложений'}.</p>
          {/if}
          {#each trace.agents ?? [] as agent (agent.agent)}
            <details class="inset">
              <summary>{sections[agent.agent] ?? agent.agent} · {names[agent.agent] ?? agent.agent}</summary>
              <p>{recommendations[agent.recommendation ?? ''] ?? 'Заключение не получено'}
                {#if agent.score !== undefined} · Оценка {ratio.format(agent.score)}{/if}
                {#if agent.duration_ms !== undefined} · {agent.duration_ms} мс{/if}
              </p>
              {#if agent.summary}<p>{agent.summary}</p>{/if}
              {#if agent.checked?.length}<p>Проверено: {criterionNames(trace, agent.checked)}</p>{/if}
              {#if agent.fulfilled?.length}<p>Выполнено: {criterionNames(trace, agent.fulfilled)}</p>{/if}
              {#if agent.unfulfilled?.length}<p>Не выполнено: {criterionNames(trace, agent.unfulfilled)}</p>{/if}
              {#if agent.missing?.length}<p>Не хватает доказательств: {agent.missing.join(', ')}</p>{/if}
              {#if agent.contradictions?.length}<p>Противоречия: {agent.contradictions.join(', ')}</p>{/if}
              {#if agent.evidence?.length}<p>Доказательства: {agent.evidence.join(', ')}</p>{/if}
              {#if agent.agent === 'evidence'}
                {#each trace.photos ?? [] as photo, i (photo.attachment_id)}
                  <div class="photo-finding">
                    <a href={`/api/v1/attachments/${photo.attachment_id}`} target="_blank" rel="noreferrer">
                      <img src={`/api/v1/attachments/${photo.attachment_id}`} width="112" height="90" loading="lazy" alt={`Фото к подтверждению ${i + 1}`} />
                    </a>
                    <div>
                      <strong>{photoStatus[photo.analysis_status] ?? 'Анализ недоступен'}</strong>
                      {#if photo.duration_ms !== undefined} · {photo.duration_ms} мс{/if}
                      {#if photo.recommendation}
                        <p>{recommendations[photo.recommendation]}
                          {#if photo.score !== undefined && photo.score !== null} · Оценка {ratio.format(photo.score)}{/if}
                        </p>
                      {/if}
                      {#if photo.observed_content}<p>{photo.observed_content}</p>{/if}
                      {#if photo.matched_criteria?.length}<p>Подтверждено: {criterionNames(trace, photo.matched_criteria)}</p>{/if}
                      {#if photo.unmatched_criteria?.length}<p>Не подтверждено: {criterionNames(trace, photo.unmatched_criteria)}</p>{/if}
                      {#if photo.unverifiable_criteria?.length}<p>Невозможно проверить: {criterionNames(trace, photo.unverifiable_criteria)}</p>{/if}
                      {#if photo.inconsistencies?.length}<p>Противоречия: {photo.inconsistencies.join(', ')}</p>{/if}
                      {#if photo.explanation}<p>{photo.explanation}</p>{/if}
                    </div>
                  </div>
                {/each}
              {/if}
              {#if agent.calls?.length}
                <details>
                  <summary>Вызовы инструментов ({agent.calls.length})</summary>
                  <ul>{#each agent.calls as call}<li><code>{call.tool}</code> · {call.evidence}</li>{/each}</ul>
                </details>
              {/if}
            </details>
          {/each}
        </section>
      {/each}
    {:else}<p role="status">Загружаем результаты…</p>{/if}
  {/if}
{/snippet}

{#if expanded}
  <article>
    <h2>Результаты автопроверки</h2>
    {#if status === 'FAILED'}<p role="status">Проверка недоступна</p>{/if}
    {#if status === 'CANCELLED'}<p role="status">Автоматическая проверка отменена</p>{/if}
    {#if settings?.criteria.length}
      <h3>Критерии проверки</h3>
      <ul>{#each settings.criteria as criterion}<li>{criterion.text}</li>{/each}</ul>
    {/if}
    {@render content()}
  </article>
{:else}
  <details class="report-verification" bind:open>
    <summary>Результаты автопроверки</summary>
    {#if open}{@render content()}{/if}
  </details>
{/if}

<style>
  .report-verification { margin-block: 10px; }
  section { margin-block: 10px; }
  .inset { margin-block: 6px; }
  .photo-finding { display: flex; flex-wrap: wrap; gap: .75rem; align-items: flex-start; margin-block: .75rem; }
  .photo-finding img { object-fit: cover; border-radius: .5rem; }
  .photo-finding > div { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; }
  .photo-finding p { margin-block: .25rem; }
  .inset > :last-child { margin-bottom: 0; }
</style>
