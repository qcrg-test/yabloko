<script lang="ts" module>
  import type { ReportSettings } from './ReportVerificationSettings.svelte';

  type Finding = {
    agent: string; status: string; recommendation?: string; score?: number;
    checked?: number[]; fulfilled?: number[]; unfulfilled?: number[];
    missing?: string[]; contradictions?: string[]; evidence?: string[]; summary?: string;
    calls?: {tool: string; evidence: string}[]; duration_ms?: number;
  };
  type Trace = {
    attempt?: number; model?: string; agents?: Finding[]; settings?: ReportSettings;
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
  let { reportID, status, load }: {
    reportID: number; status: string; load: (id: number, signal: AbortSignal) => Promise<ReportAudit>;
  } = $props();

  let open = $state(false);
  let audit = $state<ReportAudit>();
  let error = $state('');
  const recommendations: Record<string, string> = { approve: 'Принять', reject: 'Отклонить', manual_review: 'Проверить вручную' };
  const names: Record<string, string> = { report: 'Report Agent', evidence: 'Evidence Agent', risk: 'Risk Agent' };
  const checks: Record<string, string> = { pass: 'Подтверждён', fail: 'Не выполнен', manual: 'Требуется оценка' };
  const ratio = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 3 });

  $effect(() => {
    if (!open || !status) return;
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

<details class="report-verification" bind:open>
  <summary>Результаты верификации</summary>
  {#if open}
    {#if error}<p role="alert">{error}</p>
    {:else if audit}
      {#each (audit.attempts?.length ? audit.attempts : [audit.latest]) as trace, index (trace.attempt ?? index)}
        <section>
          {#if trace.attempt}<h4>Попытка {trace.attempt}{trace.model ? ` · ${trace.model}` : ''}</h4>{/if}
          {#if trace.decision}<p><strong>Итог:</strong> {trace.decision.reason}</p>
          {:else}<p class="subtle">Заключение пока недоступно.</p>{/if}
          {#if trace.settings}
            <p class="subtle">Порог принятия {ratio.format(trace.settings.approve_threshold)} · Порог отклонения {ratio.format(trace.settings.reject_threshold)}.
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
            <div class="inset">
              <h4>{names[agent.agent] ?? agent.agent}</h4>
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
              {#if agent.calls?.length}
                <ul aria-label="Вызовы инструментов">
                  {#each agent.calls as call}<li><code>{call.tool}</code> · {call.evidence}</li>{/each}
                </ul>
              {/if}
            </div>
          {/each}
        </section>
      {/each}
    {:else}<p role="status">Загружаем результаты…</p>{/if}
  {/if}
</details>

<style>
  .report-verification { margin-block: 10px; }
  section { margin-block: 10px; }
  .inset { margin-block: 6px; }
  .inset > :last-child { margin-bottom: 0; }
</style>
