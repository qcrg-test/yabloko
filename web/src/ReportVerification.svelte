<script lang="ts" module>
  import type { ReportSettings } from './ReportVerificationSettings.svelte';

  type Finding = {
    agent: string; status: string; recommendation?: string; score?: number | null;
    checked?: number[]; fulfilled?: number[]; unfulfilled?: number[];
    missing?: string[]; contradictions?: string[]; evidence?: string[]; summary?: string;
    calls?: {tool: string; evidence: string}[]; duration_ms?: number;
  };
  type PhotoFinding = {
    attachment_id: number; analysis_status: string; observed_content?: string; matched_criteria?: number[];
    unmatched_criteria?: number[]; unverifiable_criteria?: number[]; inconsistencies?: string[];
    evidence_sufficient?: boolean; recommendation?: string; score?: number | null; explanation?: string; duration_ms?: number;
  };
  type Trace = {
    attempt?: number; status?: string; origin?: string; model?: string; agents?: Finding[]; photos?: PhotoFinding[]; settings?: ReportSettings;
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
    if (status === 'CANCELLED') return 'Автопроверка отменена';
    if (status === 'DONE') {
      if (outcome === 'APPROVED') return 'Принят автоматически';
      if (outcome === 'REJECTED') return 'Отклонён автоматически';
      return 'Требуется ручная проверка';
    }
    return '';
  }
</script>

<script lang="ts">
  import AgentReviewCard from './AgentReviewCard.svelte';
  import { verificationTone } from './verificationTone';

  let { reportID, status, load, expanded = false, recommendation, outcome, settings }: {
    reportID: number; status?: string; load: (id: number, signal: AbortSignal) => Promise<ReportAudit>;
    expanded?: boolean; recommendation?: string; outcome?: string; settings?: ReportSettings;
  } = $props();

  let open = $state(false);
  let audit = $state<ReportAudit>();
  let error = $state(false);
  const recommendations: Record<string, string> = { approve: 'Принять', reject: 'Отклонить', manual_review: 'Проверить вручную' };
  const names: Record<string, string> = { report: 'Агент анализа отчёта', evidence: 'Агент анализа фотографий', risk: 'Агент анализа рисков' };
  const checks: Record<string, string> = { pass: 'Подтверждён', fail: 'Не выполнен', manual: 'Требуется оценка', visual: 'По содержимому фотографий', other_step: 'Проверяется на другом шаге' };
  const photoStatus: Record<string, string> = { analyzed: 'Проанализировано', unusable: 'Непригодно для анализа',
    invalid: 'Не удалось подтвердить результат анализа', unavailable: 'Анализ недоступен' };
  const toolNames: Record<string, string> = {
    demo_read_report: 'Чтение отчёта и условий',
    demo_check_files: 'Проверка вложений и хешей',
    demo_check_duplicates: 'Поиск повторных доказательств',
    get_task_requirements: 'Чтение условий задания', get_report: 'Чтение отчёта',
    get_verification_criteria: 'Чтение критериев', get_report_attachments: 'Чтение вложений',
    get_report_history: 'Чтение истории отправок', check_duplicate_report: 'Поиск повторов отчёта',
    check_duplicate_attachments: 'Поиск повторов вложений', get_deterministic_check_results: 'Чтение результатов проверки по правилам',
  };
  const evidenceNames: Record<string, string> = {
    report: 'Текст отчёта', attachments: 'Вложения', requirements: 'Условия задания', criteria: 'Критерии',
    history: 'История отправок', 'attachment-duplicates': 'Повторы вложений', checks: 'Проверка по правилам',
  };
  // These stored reasons only restate the result or the mode shown in the audit.
  const repeatedReasons = new Set([
    'Доказательства требуют проверки организатором',
    'Режим рекомендаций. Решение принимает организатор',
    'Отчёт автоматически принят по проверяемым критериям',
    'Автоматическая проверка недоступна. Решение принимает организатор',
  ]);
  const ratio = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 3 });

  const settingUp = $derived(status === 'QUEUED' || status === 'RUNNING');
  const current = $derived(audit?.latest?.status ? audit.latest : audit?.attempts?.[0]);
  const earlier = $derived(audit?.attempts?.filter((trace) => trace.attempt !== current?.attempt) ?? []);
  const effectiveStatus = $derived(audit?.status ?? status);
  const decision = $derived(current?.decision?.outcome ?? outcome);
  const reason = $derived(current?.decision?.reason?.trim());
  const duplicate = $derived(current?.text_duplicate || current?.photo_duplicate);
  const duplicatedReason = $derived(duplicate && reason === 'Обнаружен повтор доказательства. Требуется проверка организатором');
  const specificReason = $derived(reason && !repeatedReasons.has(reason) && !duplicatedReason ? reason : undefined);
  const aggregate = $derived(recommendation && recommendations[recommendation]);
  const matchesDecision = $derived(recommendation === (decision === 'APPROVED' ? 'approve' :
    decision === 'REJECTED' ? 'reject' : decision === 'MANUAL' ? 'manual_review' : undefined));

  $effect(() => {
    if ((!open && !expanded) || !status || settingUp) return;
    const controller = new AbortController();
    const id = reportID;
    error = false;
    void load(id, controller.signal).then((value) => {
      if (!controller.signal.aborted) audit = value;
    }).catch(() => {
      if (!controller.signal.aborted) error = true;
    });
    return () => controller.abort();
  });

  function criterionNames(config: ReportSettings | undefined, criteria: number[]) {
    return criteria.map((number) => config?.criteria[number - 1]?.text || `Критерий ${number}`).join(', ');
  }

  function citeEvidence(value: string) {
    return evidenceNames[value] ?? value;
  }
</script>

{#snippet agentCards(trace: Trace)}
  {@const config = trace.settings ?? settings}
  {#if trace.agents?.length}
    <div class="card-grid">
      {#each trace.agents as agent (agent.agent)}
        {@const photos = agent.agent === 'evidence' ? trace.photos ?? [] : []}
        {@const checked = agent.checked?.filter((id) => !agent.fulfilled?.includes(id) && !agent.unfulfilled?.includes(id))}
        {@const details = checked?.length || agent.fulfilled?.length || agent.unfulfilled?.length ||
          agent.missing?.length || agent.contradictions?.length || agent.evidence?.length || photos.length}
        {#snippet agentDetails()}
          {#if checked?.length}<p>Проверено: {criterionNames(config, checked)}</p>{/if}
          {#if agent.fulfilled?.length}<p>Подтверждено: {criterionNames(config, agent.fulfilled)}</p>{/if}
          {#if agent.unfulfilled?.length}<p>Не выполнено: {criterionNames(config, agent.unfulfilled)}</p>{/if}
          {#if agent.missing?.length}<p>Не хватает доказательств: {agent.missing.join(', ')}</p>{/if}
          {#if agent.contradictions?.length}<p>Противоречия: {agent.contradictions.join(', ')}</p>{/if}
          {#if agent.evidence?.length}<p>Доказательства: {agent.evidence.map(citeEvidence).join(', ')}</p>{/if}
          {#each photos as photo, i (photo.attachment_id)}
            <div class="photo-finding">
              <a href={`/api/v1/attachments/${photo.attachment_id}`} target="_blank" rel="noreferrer">
                <img src={`/api/v1/attachments/${photo.attachment_id}`} width="112" height="90" loading="lazy" alt={`Фото к подтверждению ${i + 1}`} />
              </a>
              <div>
                <strong>{photoStatus[photo.analysis_status] ?? 'Анализ недоступен'}</strong>
                {#if photo.duration_ms !== undefined} · {photo.duration_ms} мс{/if}
                {#if photo.recommendation && recommendations[photo.recommendation] || photo.score != null}
                  <p>
                    {#if photo.recommendation && recommendations[photo.recommendation]}
                      <span class="badge {verificationTone(photo.recommendation)}">{recommendations[photo.recommendation]}</span>
                    {/if}
                    {#if photo.score != null}Оценка {ratio.format(photo.score)}{/if}
                  </p>
                {/if}
                {#if photo.observed_content}<p>{photo.observed_content}</p>{/if}
                {#if photo.matched_criteria?.length}<p>Подтверждено: {criterionNames(config, photo.matched_criteria)}</p>{/if}
                {#if photo.unmatched_criteria?.length}<p>Не подтверждено: {criterionNames(config, photo.unmatched_criteria)}</p>{/if}
                {#if photo.unverifiable_criteria?.length}<p>Невозможно проверить: {criterionNames(config, photo.unverifiable_criteria)}</p>{/if}
                {#if photo.inconsistencies?.length}<p>Противоречия: {photo.inconsistencies.join(', ')}</p>{/if}
                {#if photo.explanation && photo.explanation !== photo.observed_content}<p>{photo.explanation}</p>{/if}
              </div>
            </div>
          {/each}
        {/snippet}
        <AgentReviewCard name={names[agent.agent] ?? 'Агент проверки'}
          result={agent.status === 'COMPLETE' ? recommendations[agent.recommendation ?? ''] ?? 'Заключение не получено' : 'Вывод не подтверждён'}
          outcome={agent.status === 'COMPLETE' ? agent.recommendation : agent.status} score={agent.score} duration={agent.duration_ms} summary={agent.summary}
          details={details ? agentDetails : undefined} title={photos.length ? 'Анализ фотографий и доказательств' : undefined}
          calls={agent.calls?.map((call) => ({ tool: toolNames[call.tool] ?? 'Вызов инструмента', evidence: citeEvidence(call.evidence) }))} />
      {/each}
    </div>
  {/if}
{/snippet}

{#snippet technical(trace: Trace)}
  {@const config = trace.settings ?? settings}
  {#if trace.model || config || trace.checks?.length}
    <details>
      <summary>Параметры и проверки системы</summary>
      {#if trace.model}<p>Модель: {trace.model}</p>{/if}
      {#if config}
        <p>{config.mode === 'automatic' ? 'Автоматический режим' : 'Режим рекомендаций'} ·
          Порог принятия {ratio.format(config.approve_threshold)} · Порог отклонения {ratio.format(config.reject_threshold)}.
          {#if trace.policy}Автоматическое отклонение {config.allow_reject && trace.policy.allow_reject ? 'разрешено' : 'выключено'}.{/if}</p>
      {/if}
      {#if trace.checks?.length}
        <ul>
          {#each trace.checks as check (check.criterion)}
            <li>{criterionNames(config, [check.criterion])}
              <span class="badge {verificationTone(check.state)}">{checks[check.state] ?? 'Результат недоступен'}</span>
              {check.evidence ? ` · ${citeEvidence(check.evidence)}` : ''}
            </li>
          {/each}
        </ul>
      {:else if config?.criteria.length}
        <ul>{#each config.criteria as criterion}<li>{criterion.text}</li>{/each}</ul>
      {/if}
    </details>
  {/if}
{/snippet}

{#snippet content()}
  {#if !status || settingUp}
    <p role="status"><span class="badge {verificationTone(status)}">{reportVerificationLabel(status, outcome) || 'Автопроверка этого отчёта не запускалась'}</span></p>
    {#if settings?.criteria.length}
      <details>
        <summary>Критерии проверки</summary>
        <ul>{#each settings.criteria as criterion}<li>{criterion.text}</li>{/each}</ul>
      </details>
    {/if}
  {:else}
    <div class="verification-stack">
      {#if effectiveStatus === 'DONE' && decision}
        <div class="inset verification-result" data-tone={verificationTone(decision)}>
          <h3>Решение системы: {reportVerificationLabel('DONE', decision)}</h3>
          {#if specificReason}<p>{specificReason}</p>{/if}
          {#if duplicate}
            <p>Найден повтор {current?.text_duplicate && current.photo_duplicate ? 'текста и вложений' : current?.text_duplicate ? 'текста' : 'вложений'}.</p>
          {/if}
          {#if current?.settings && !current.attachments_valid}<p>Целостность или количество вложений требуют проверки.</p>{/if}
          {#if current?.visual_required && !current.vision}<p>Визуальная проверка недоступна.</p>{/if}
          {#if aggregate && !matchesDecision}<p><strong>Рекомендация агентов:</strong> {aggregate}</p>{/if}
        </div>
      {:else if effectiveStatus === 'FAILED' || effectiveStatus === 'CANCELLED'}
        <div class="inset verification-result" data-tone={verificationTone(effectiveStatus)}>
          <h3>{reportVerificationLabel(effectiveStatus)}</h3>
          {#if specificReason}<p>{specificReason}</p>{/if}
        </div>
      {/if}
      {#if current?.origin === 'codex_demo'}
        <p class="subtle demo-origin"><span class="badge info">Демонстрационное заключение</span> Оценки подготовлены Codex.</p>
      {/if}
      {#if error}<p role="alert">Не удалось загрузить результаты автопроверки.</p>
      {:else if current}
        {@render agentCards(current)}
        {@render technical(current)}
        {#each earlier as trace (trace.attempt)}
          <details>
            <summary>Попытка {trace.attempt} · {trace.status === 'CANCELLED' ? 'Отменена' :
              trace.status === 'FAILED' || trace.status === 'QUEUED' ? 'Техническая ошибка' : 'Завершена'}</summary>
            {#if trace.decision?.reason && !repeatedReasons.has(trace.decision.reason)}<p>{trace.decision.reason}</p>{/if}
            {@render agentCards(trace)}
            {@render technical(trace)}
          </details>
        {/each}
      {:else if !audit}<p role="status">Загружаем результаты…</p>
      {:else if effectiveStatus === 'DONE' && !decision}<p>Заключение недоступно.</p>{/if}
    </div>
  {/if}
{/snippet}

{#if expanded}
  <article>
    <h2>Результаты автопроверки</h2>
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
  .verification-stack { display: grid; gap: 12px; }
  .demo-origin { margin: 0; }
  .verification-stack > .inset > :last-child { margin-bottom: 0; }
  .photo-finding { display: flex; flex-wrap: wrap; gap: .75rem; align-items: flex-start; margin-block: .75rem; }
  .photo-finding img { object-fit: cover; border-radius: .5rem; }
  .photo-finding > div { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; }
  .photo-finding p { margin-block: .25rem; }
</style>
