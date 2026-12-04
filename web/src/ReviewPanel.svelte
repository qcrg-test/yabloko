<script lang="ts" module>
  export type Decision = { outcome: string; reason: string; source: string; audit_pending?: boolean; rule_id?: string };
  export type DecisionRecord = Decision & {
    id: number; version_id: number; revision: number; created_at: number;
    policy_version?: string; settings_version?: number; actor?: string; threshold?: number;
  };
  export type ReviewRun = {
    version_id: number; status: string; task_status: string; model?: string; policy_version?: string; route_reason?: string;
    author: { name: string; organization?: string };
    rules: { id: string; status: string; detail: string }[];
    history: DecisionRecord[];
    semantic?: { status: string; model: string; threshold: number; settings_version: number; selected_version_id?: number;
      matches: { version_id: number; title: string; work_types?: string[]; score: number; eligible: boolean; changed_fields: string[] }[] };
    automation?: { settings_version: number; approve_enabled: boolean; approve_threshold: number; reject_enabled: boolean; reject_threshold: number };
    agents: { name: string; status: string; verdict?: string; summary?: string; duration_ms?: number; evidence_id?: string;
      score?: number; rule_id?: string; events: { tool: string; evidence_id: string }[] }[];
  };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  let { run, stateLabel, actions }: { run: ReviewRun; stateLabel: string; actions?: Snippet } = $props();

  const fields: Record<string, string> = {
    title: 'название', description: 'условия', category: 'категория', location: 'место',
    verification: 'подтверждение', organization: 'организация', points: 'баллы', duration: 'длительность',
    event_day: 'тот же день', schedule: 'расписание', capacity: 'вместимость', work_types: 'типы работ',
    report_window: 'срок отчёта', customer: 'заказчик', expected_minutes: 'ожидаемое время выполнения',
  };
  const labels: Record<string, string> = {
    NONE: 'Проверка не запускалась', QUEUED: 'В очереди', RUNNING: 'Проверка выполняется', DONE: 'Проверка завершена',
    FAILED: 'Проверка не завершилась', CANCELLED: 'Проверка отменена',
    APPROVE: 'Согласовать', REJECT: 'Отклонить', REVIEW: 'Проверить вручную',
    COMPLETE: 'Вывод подтверждён инструментом', INCOMPLETE: 'Вывод не подтверждён',
    PUBLISHED: 'Опубликовано', CHANGES_REQUESTED: 'На доработку', REJECTED: 'Отклонено', HUMAN_REVIEW: 'Ручная проверка',
    PASS: 'Пройдено', FAIL: 'Нарушение', SKIPPED: 'Не выполнялось',
    AGENT: 'Рекомендации агентов · L2', SEMANTIC: 'Доверенный аналог · L1', RULE: 'Проверка политики · L0', HUMAN: 'Модератор',
  };
  const current = $derived(run.history.find((entry) => entry.version_id === run.version_id));
  const decisionSource = $derived(run.task_status === 'HUMAN_REVIEW' && run.status === 'DONE' && run.agents.length
    ? 'AGENT' : current?.source);
  const historicalRule = $derived(run.history.find((entry) => entry.version_id === run.version_id && entry.source === 'RULE'));
  const timeFormat = new Intl.DateTimeFormat('ru-RU', {
    day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', timeZone: 'Europe/Moscow',
  });
  const readyForHuman = $derived(run.task_status === 'HUMAN_REVIEW' || run.task_status === 'SUBMITTED' && run.status === 'NONE');
</script>

<div class="review-stack" aria-label="Результаты проверки заявки">
  <section class="review-block decision" aria-label="Итог Decision Engine">
    <div class="card-top">
      <div><p class="eyebrow">Детерминированный Decision Engine</p><h3>{stateLabel}</h3></div>
      <span class="badge {readyForHuman ? 'warning' : 'info'}">{labels[decisionSource ?? run.status] ?? decisionSource ?? run.status}</span>
    </div>
    {#if readyForHuman}
      <p class="inset"><strong>Почему нужен модератор.</strong>
        {run.route_reason ?? current?.reason ?? (run.status === 'NONE'
          ? 'Для этой редакции автоматическая проверка не выполнялась.'
          : run.status === 'FAILED'
            ? 'Автоматическая проверка не завершилась.'
            : 'По сохранённому запуску автоматического решения нет. Подробная причина не записывалась.')}</p>
    {:else if current?.reason}
      <p>{current.reason}</p>
    {/if}
    <dl class="facts">
      <dt>Редакция</dt><dd>#{run.version_id}</dd>
      {#if current?.policy_version || run.policy_version}<dt>Политика</dt><dd><code>{current?.policy_version ?? run.policy_version}</code></dd>{/if}
      {#if current?.rule_id}<dt>Правило</dt><dd><code>{current.rule_id}</code></dd>{/if}
      {#if current?.settings_version}<dt>Версия настроек</dt><dd>{current.settings_version}</dd>{/if}
      {#if current?.threshold !== undefined}<dt>Применённый порог</dt><dd>{current.threshold.toFixed(3)}</dd>{/if}
    </dl>
    {#if run.automation}
      <p class="subtle">Настройки L2 на момент запуска · версия {run.automation.settings_version}</p>
      <div class="actions">
        <span class="badge">Согласование {run.automation.approve_enabled ? 'вкл.' : 'выкл.'} · {run.automation.approve_threshold.toFixed(3)}</span>
        <span class="badge">Отклонение {run.automation.reject_enabled ? 'вкл.' : 'выкл.'} · {run.automation.reject_threshold.toFixed(3)}</span>
      </div>
    {/if}
    {#if actions}{@render actions()}{/if}
  </section>

  <section class="review-block">
    <h3>L0 · Проверка по правилам</h3>
    {#if run.rules.length}
      <ul class="trace-list">
        {#each run.rules as rule (rule.id)}
          <li><div><code>{rule.id}</code><p>{rule.detail}</p></div>
            <span class="badge {rule.status === 'PASS' ? 'success' : rule.status === 'FAIL' ? 'danger' : ''}">{labels[rule.status] ?? rule.status}</span></li>
        {/each}
      </ul>
    {:else if historicalRule}
      <p><code>{historicalRule.rule_id ?? 'Правило политики'}</code> · {historicalRule.reason}</p>
      <p class="subtle">Для этой редакции сохранён итог правила.</p>
    {:else}
      <p class="subtle">Пооперационный протокол этой редакции отсутствует.</p>
    {/if}
  </section>

  <section class="review-block">
    <h3>L1 · Семантический поиск</h3>
    {#if run.semantic}
      <p class="subtle">{run.semantic.model} · Порог {run.semantic.threshold.toFixed(3)} · Настройки версии {run.semantic.settings_version}</p>
      {#if run.semantic.status === 'UNAVAILABLE'}<p>Поиск недоступен.</p>{/if}
      <ul class="trace-list">
        {#each run.semantic.matches as match (match.version_id)}
          <li>
            <div>
              <strong>{match.title}</strong> <span class="subtle">#{match.version_id}</span>
              {#if match.work_types?.length}<p class="subtle">{match.work_types.join(' · ')}</p>{/if}
              <p>{match.eligible ? 'Условия совместимы' : 'Условия несовместимы'}
                {#if match.changed_fields.length} · Отличия: {match.changed_fields.map((field) => fields[field] ?? field).join(', ')}{/if}
              </p>
              {#if match.version_id === run.semantic.selected_version_id}<span class="badge success">Доверенный образец для публикации</span>{/if}
            </div>
            <span class="badge {match.score >= run.semantic.threshold ? 'info' : 'warning'}">Cosine {match.score.toFixed(3)}</span>
          </li>
        {:else}
          {#if run.semantic.status === 'SEARCHED'}<li>Доверенные образцы отсутствуют.</li>{/if}
        {/each}
      </ul>
    {:else}
      <p class="subtle">Результатов поиска для этой редакции нет.</p>
    {/if}
  </section>

  <section class="review-block">
    <h3>L2 · Мультиагентная проверка</h3>
    {#if run.agents.length}
      <p class="subtle">{run.model ?? ''}</p>
      <div class="card-grid">
        {#each run.agents as specialist (specialist.name)}
          <div class="agent inset">
            <h4>{specialist.name === 'policy' ? 'Policy Agent' : 'Risk Agent'}</h4>
            <span class="badge {specialist.status === 'COMPLETE' ? 'info' : 'warning'}">{labels[specialist.verdict ?? specialist.status]}</span>
            <dl class="facts">
              {#if specialist.score !== undefined}<dt>Сила доказательств</dt><dd>{specialist.score.toFixed(2)}</dd>{/if}
              {#if specialist.duration_ms !== undefined}<dt>Время выполнения</dt><dd>{(specialist.duration_ms / 1000).toLocaleString('ru-RU', { maximumFractionDigits: 2 })} с</dd>{/if}
              {#if specialist.rule_id}<dt>Правило</dt><dd><code>{specialist.rule_id}</code></dd>{/if}
              {#if specialist.evidence_id}<dt>Доказательство</dt><dd><code>{specialist.evidence_id}</code></dd>{/if}
            </dl>
            {#if specialist.summary}<p>{specialist.summary}</p>{/if}
            {#if specialist.events.length}
              <details><summary>Вызовы инструментов ({specialist.events.length})</summary>
                <ol>{#each specialist.events as event}<li><code>{event.tool}</code> · <code>{event.evidence_id}</code></li>{/each}</ol>
              </details>
            {/if}
          </div>
        {/each}
      </div>
    {:else if run.semantic?.selected_version_id}
      <p class="subtle">Доверенный аналог прошёл порог L1. Вызовов агентов не было.</p>
    {:else}
      <p class="subtle">{labels[run.status]}. Результатов агентов пока нет.</p>
    {/if}
  </section>

  <section class="review-block">
    <h3>История решений</h3>
    <ul class="trace-list">
      {#each run.history as entry (entry.id)}
        <li><div>
          <strong>{labels[entry.outcome] ?? entry.outcome}</strong>
          <p class="subtle">{timeFormat.format(entry.created_at * 1000)} · Редакция {entry.revision} · {labels[entry.source] ?? entry.source}{entry.actor ? ' · ' + entry.actor : ''}</p>
          {#if entry.reason}<p>{entry.reason}</p>{/if}
          {#if entry.policy_version || entry.settings_version || entry.rule_id || entry.threshold !== undefined}
            <p class="subtle">
              {#if entry.policy_version}Политика {entry.policy_version} · {/if}
              {#if entry.settings_version}Настройки {entry.settings_version} · {/if}
              {#if entry.rule_id}<code>{entry.rule_id}</code> {/if}
              {#if entry.threshold !== undefined}Порог {entry.threshold.toFixed(3)}{/if}
            </p>
          {/if}
        </div></li>
      {:else}
        <li>Решения пока отсутствуют.</li>
      {/each}
    </ul>
  </section>
</div>

<style>
  .review-stack { display: grid; gap: 12px; }
  .review-block { background: var(--panel); border: 1px solid var(--line); border-radius: var(--card-radius); padding: 16px; }
  .review-block + .review-block { margin: 0; }
  .decision { background: var(--info-bg); border-color: #b6d9eb; }
  .decision .inset { background: var(--panel); }
  .eyebrow { color: var(--muted); font-size: .79rem; margin: 0 0 4px; }
  .facts { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 4px 10px; font-size: .86rem; }
  .facts dt { color: var(--muted); }
  .facts dd { margin: 0; font-weight: 650; min-width: 0; }
  .trace-list { list-style: none; padding: 0; margin: 4px 0 0; }
  .trace-list li { display: flex; justify-content: space-between; align-items: start; gap: 8px; padding: 9px 0; border-top: 1px solid var(--line-soft); }
  .trace-list li:first-child { border-top: 0; }
  .trace-list p { margin: 3px 0; }
  .trace-list .badge { flex-shrink: 0; }
  .agent { min-width: 0; }
  @media (max-width: 440px) { .trace-list li { flex-wrap: wrap; } }
</style>
