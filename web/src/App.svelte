<script lang="ts">
  import { onMount } from 'svelte';

  type Account = { id: number; name: string; role: 'resident' | 'organizer' | 'moderator' };
  type Question = { id: string; text: string; options: { id: string; text: string }[] };
  type StepType = 'report' | 'survey' | 'code' | 'attendance';
  type Step = { id: string; type: StepType; questions?: Question[]; photo_required?: boolean; minimum_seconds?: number };
  const methodNames: Record<StepType, string> = {
    report: 'Текстовый отчёт', survey: 'Мини-опрос', code: 'Одноразовый код', attendance: 'QR-вход и выход',
  };
  const methodTypes = Object.keys(methodNames) as StepType[];
  type ActivityToken = { token: string; expires_at: number; qr_image?: string };
  type TaskInput = {
    title: string; description: string; location: string; category: string;
    points: number; starts_at: number; ends_at: number; steps: Step[];
  };
  type Task = TaskInput & {
    id: number; status: string; version_id: number; reference_trusted?: boolean;
    decision?: { reason: string; source: string; audit_pending?: boolean; rule_id?: string };
  };
  type Participation = { id: number; task_id: number; status: string; report?: string; review_reason?: string;
    completed_steps: string[]; attachment_ids: number[]; attendance_phase?: string };
  type Reward = { id: number; name: string; price: number; stock: number };
  type ReviewRun = {
    version_id: number; status: string; model?: string;
    semantic?: { status: string; model: string; threshold: number; selected_version_id?: number;
      matches: { version_id: number; title: string; score: number; eligible: boolean; changed_fields: string[] }[] };
    agents: { name: string; status: string; verdict?: string; summary?: string;
      score?: number; rule_id?: string; events: { tool: string; evidence_id: string }[] }[];
  };
  type Settings = { semantic_auto_enabled: boolean; semantic_approve_threshold: number;
    semantic_top_k: number; post_approval_audit_rate: number;
    agent_auto_approve_enabled: boolean; agent_approve_threshold: number;
    agent_auto_reject_enabled: boolean; agent_reject_threshold: number };
  type ReviewConfig = { version: number; global: Settings; categories: Record<string, Partial<Settings>> };
  type ReviewStats = { pending_audit: number; semantic_publications: number };
  const changedLabels: Record<string, string> = {
    title: 'название', description: 'условия', category: 'категория', location: 'место',
    verification: 'подтверждение', organization: 'организация', points: 'баллы', duration: 'длительность',
    event_day: 'тот же день',
  };
  const reviewLabels: Record<string, string> = {
    NONE: 'Для этой редакции нет запуска', QUEUED: 'В очереди', RUNNING: 'Проверяется',
    DONE: 'Рекомендации готовы', FAILED: 'Проверка не завершилась. Доступно ручное решение',
    CANCELLED: 'Проверка отменена решением модератора',
    APPROVE: 'Согласовать', REJECT: 'Отклонить', REVIEW: 'Проверить вручную',
    COMPLETE: 'Вывод подтверждён инструментом', INCOMPLETE: 'Вывод не подтверждён',
  };
  type Redemption = { id: number; price: number; code: string };
  const labels: Record<string, string> = {
    COMPLETED: 'Завершено', CANCELLED: 'Отменено', DRAFT: 'Черновик', SUBMITTED: 'На модерации', PUBLISHED: 'Опубликовано',
    HUMAN_REVIEW: 'Требуется решение модератора', VERIFYING: 'Проверяется',
    CHANGES_REQUESTED: 'На доработке', REJECTED: 'Отклонено', IN_PROGRESS: 'В процессе',
    PENDING_REVIEW: 'Отчёт на проверке', REWARDED: 'Баллы начислены',
  };

  let accounts = $state<Account[]>([]);
  let me = $state<Account>();
  let tasks = $state<Task[]>([]);
  let participations = $state<Participation[]>([]);
  let rewards = $state<Reward[]>([]);
  let redemptions = $state<Redemption[]>([]);
  let balance = $state(0);
  let selected = $state<number>();
  let editing = $state<number>();
  let error = $state('');
  let busy = $state(false);
  let reason = $state('');
  let reviewTask = $state<number>();
  let reviewRun = $state<ReviewRun>();
  let reviewConfig = $state<ReviewConfig>();
  let reviewStats = $state<ReviewStats>();
  let overrideCategory = $state('Городские инициативы');
  let overrideThreshold = $state('');
  let overrideEnabled = $state('default');
  let reports = $state<Record<number, string>>({});
  let answers = $state<Record<string, string>>({});
  let redemptionKeys: Record<number, string> = {};
  let title = $state('');
  let description = $state('');
  let location = $state('');
  let category = $state('Городские инициативы');
  let points = $state(25);
  let start = $state(localInput(new Date()));
  let end = $state(localInput(new Date(Date.now() + 86400000)));
  let method = $state<StepType>('report');
  let additionalMethods = $state<StepType[]>([]);
  let photoRequired = $state(false);
  let minMinutes = $state(1);
  let photoIDs = $state<Record<number, number[]>>({});
  let residentTokens = $state<Record<number, string>>({});
  let eventTokens = $state<Record<number, ActivityToken>>({});
  let codes = $state<Record<number, ActivityToken>>({});
  let activePhase = $state<{ task: number; phase: string }>();
  let qrLink = $state<{ task: number; token: string }>();
  let question = $state('');
  let previousQuestions = $state<Question[]>([]);
  let options = $state('');

  function locationHash() { return window.location.hash.slice(1); }

  function localInput(date: Date) {
    return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  }

  async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
    const response = await fetch('/api/v1' + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!response.ok) {
      const problem = await response.json().catch(() => ({}));
      throw new Error(problem.message ?? `Ошибка HTTP ${response.status}`);
    }
    return response.status === 204 ? undefined as T : response.json();
  }

  async function refresh() {
    if (!me) return;
    if (me.role === 'resident') {
      [tasks, participations, rewards, redemptions, { balance }] = await Promise.all([
        api<Task[]>('/tasks'), api<Participation[]>('/me/participations'), api<Reward[]>('/rewards'),
        api<Redemption[]>('/me/redemptions'), api<{balance: number}>('/me/points'),
      ]);
    } else if (me.role === 'organizer') {
      tasks = await api('/organizer/tasks');
      participations = selected ? await api(`/organizer/tasks/${selected}/participations`) : [];
    } else {
      [tasks, reviewStats] = await Promise.all([api<Task[]>('/moderation/tasks'), api<ReviewStats>('/moderation/stats')]);
      if (reviewTask !== undefined) reviewRun = await api(`/moderation/tasks/${reviewTask}/runs`);
    }
  }

  async function run(action: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await action();
      await refresh();
    } catch (problem) {
      error = problem instanceof Error ? problem.message : String(problem);
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    const hash = new URLSearchParams(locationHash());
    const token = hash.get('attendance');
    const task = Number(hash.get('task'));
    if (token && task > 0) qrLink = { task, token };
    void run(async () => {
      accounts = await api('/demo/accounts');
      me = await api<Account>('/me').catch(() => undefined);
    });
  });

  $effect(() => {
    if (me?.role !== 'moderator' || !reviewRun || !['QUEUED', 'RUNNING'].includes(reviewRun.status)) return;
    const timer = setInterval(() => { if (!busy) void run(async () => {}); }, 2500);
    return () => clearInterval(timer);
  });

  function selectAccount(user_id: number) {
    void run(async () => {
      me = await api('/session', 'POST', { user_id });
      selected = undefined;
      reviewTask = undefined;
      reviewRun = undefined;
      reviewConfig = undefined;
      editing = undefined;
      reason = '';
      reports = {};
      answers = {};
      photoIDs = {};
      residentTokens = {};
      activePhase = undefined;
      eventTokens = {};
      codes = {};
      redemptionKeys = {};
    });
  }

  function setAdditional(kind: StepType, checked: boolean) {
    additionalMethods = checked ? [...additionalMethods, kind] : additionalMethods.filter((step) => step !== kind);
  }

  async function addPhoto(id: number, file: File) {
    const form = new FormData();
    form.set('file', file);
    const response = await fetch(`/api/v1/participations/${id}/attachments`, { method: 'POST', body: form });
    const data = await response.json();
    if (!response.ok) throw new Error(data.message ?? 'Фото не загружено');
    photoIDs[id] = [...(photoIDs[id] ?? []), data.id];
  }

  async function setPhase(task: number, phase: string, action: 'open' | 'close') {
    await api(`/organizer/tasks/${task}/attendance/phase`, 'POST', { phase, action });
    activePhase = action === 'open' ? { task, phase } : undefined;
    if (action === 'open') eventTokens[task] = await api(`/organizer/tasks/${task}/attendance/qr`);
    else delete eventTokens[task];
  }

  $effect(() => {
    const active = activePhase;
    if (me?.role !== 'organizer' || !active) return;
    const timer = setInterval(async () => {
      if (busy) return;
      try {
        eventTokens[active.task] = await api(`/organizer/tasks/${active.task}/attendance/qr`);
      } catch {
        if (activePhase?.task === active.task && activePhase.phase === active.phase) {
          activePhase = undefined;
          delete eventTokens[active.task];
        }
      }
    }, 2500);
    return () => clearInterval(timer);
  });

  function edit(task: Task) {
    editing = task.id;
    ({ title, description, location, category, points } = task);
    start = localInput(new Date(task.starts_at * 1000));
    end = localInput(new Date(task.ends_at * 1000));
    method = task.steps[0].type;
    additionalMethods = task.steps.slice(1).map((step) => step.type);
    photoRequired = task.steps.find((step) => step.type === 'report')?.photo_required ?? false;
    minMinutes = (task.steps.find((step) => step.type === 'attendance')?.minimum_seconds ?? 60) / 60;
    const survey = task.steps.find((step) => step.type === 'survey');
    previousQuestions = survey?.questions ?? [];
    question = previousQuestions[0]?.text ?? '';
    options = previousQuestions[0]?.options.map((option) => option.text).join('\n') ?? '';
  }

  async function saveTask() {
    const steps: Step[] = [method, ...additionalMethods.filter((kind) => kind !== method)].map((type) => ({
      id: type, type,
      ...(type === 'report' && photoRequired ? { photo_required: true } : {}),
      ...(type === 'attendance' ? { minimum_seconds: Math.round(minMinutes * 60) } : {}),
    }));
    const survey = steps.find((step) => step.type === 'survey');
    if (survey) {
      const initial = previousQuestions[0];
      const usedIDs = new Set(initial?.options.map((option) => option.id));
      const variants = options.split('\n').map((text) => text.trim()).filter(Boolean).map((text,index) => {
        if (initial?.options[index]) return { id: initial.options[index].id, text };
        let id = String(index + 1);
        while (usedIDs.has(id)) id = 'new-' + id;
        usedIDs.add(id);
        return { id, text };
      });
      survey.questions = [{ id: initial?.id ?? 'question', text: question, options: variants }, ...previousQuestions.slice(1)];
    }
    const form: TaskInput = { title, description, location, category, points,
      starts_at: Date.parse(start) / 1000, ends_at: Date.parse(end) / 1000, steps };
    await api(editing ? `/tasks/${editing}` : '/tasks', editing ? 'PATCH' : 'POST', form);
    editing = undefined;
    title = description = location = question = options = '';
    additionalMethods = [];
    previousQuestions = [];
    photoRequired = false;
    minMinutes = 1;
  }

  function loadOverride() {
    const override = reviewConfig?.categories[overrideCategory.trim()];
    overrideThreshold = override?.semantic_approve_threshold?.toString() ?? '';
    overrideEnabled = override?.semantic_auto_enabled === undefined ? 'default' : String(override.semantic_auto_enabled);
  }

  async function saveReviewConfig() {
    if (!reviewConfig) return;
    const scope = overrideCategory.trim();
    const categories = { ...reviewConfig.categories };
    if (scope) {
      const current = { ...categories[scope] };
      if (overrideThreshold === '') delete current.semantic_approve_threshold;
      else current.semantic_approve_threshold = Number(overrideThreshold);
      if (overrideEnabled === 'default') delete current.semantic_auto_enabled;
      else current.semantic_auto_enabled = overrideEnabled === 'true';
      if (Object.keys(current).length) categories[scope] = current;
      else delete categories[scope];
    }
    reviewConfig = await api('/moderation/settings', 'PATCH', { ...reviewConfig, categories });
  }

  function trust(task: Task) {
    return run(() => api(`/moderation/tasks/${task.id}/trust`, 'PATCH',
      { version_id: task.version_id, trusted: !task.reference_trusted }));
  }

  async function redeem(reward: Reward) {
    const key = redemptionKeys[reward.id] ??= Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
    await api(`/rewards/${reward.id}/redeem`, 'POST', { idempotency_key: key });
    delete redemptionKeys[reward.id];
  }
</script>

<header>
  <h1>Город говорит спасибо</h1>
  <nav aria-label="Демонстрационные аккаунты">
    {#each accounts as account (account.id)}
      <button onclick={() => selectAccount(account.id)} aria-pressed={account.id === me?.id} disabled={busy}>{account.name}</button>
    {/each}
  </nav>
</header>

<main>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !me}
    <p>Выберите демонстрационный аккаунт.</p>
  {:else if me.role === 'organizer'}
    <section>
      <h2>{editing ? 'Редактирование задания' : 'Новое задание'}</h2>
      <form onsubmit={(e) => { e.preventDefault(); void run(saveTask); }}>
        <label>Название <input bind:value={title} required /></label>
        <label>Условия <textarea bind:value={description} required></textarea></label>
        <label>Место <input bind:value={location} required /></label>
        <label>Категория <input bind:value={category} required /></label>
        <label>Баллы <input type="number" min="1" max="10000" bind:value={points} required /></label>
        <label>Начало <input type="datetime-local" bind:value={start} required /></label>
        <label>Окончание <input type="datetime-local" bind:value={end} required /></label>
        <label>Подтверждение
          <select aria-label="Подтверждение" bind:value={method} onchange={() => { additionalMethods = additionalMethods.filter((kind) => kind !== method); }}>
            {#each methodTypes as kind}<option value={kind}>{methodNames[kind]}</option>{/each}
          </select>
        </label>
        <fieldset>
          <legend>Дополнительные шаги в порядке выбора</legend>
          {#each methodTypes.filter((kind) => kind !== method) as kind}
            <label><span><input type="checkbox" checked={additionalMethods.includes(kind)}
              onchange={(e) => setAdditional(kind, e.currentTarget.checked)} /> {methodNames[kind]}</span></label>
          {/each}
          {#if additionalMethods.length}
            <p>{[method, ...additionalMethods].map((kind) => methodNames[kind]).join(' → ')}</p>
          {/if}
        </fieldset>
        {#if method === 'report' || additionalMethods.includes('report')}
          <label><span><input type="checkbox" bind:checked={photoRequired} /> Требовать фото к отчёту</span></label>
        {/if}
        {#if method === 'attendance' || additionalMethods.includes('attendance')}
          <label>Минимум минут на площадке <input type="number" min="0.05" max="1440" step="0.05" bind:value={minMinutes} required /></label>
        {/if}
        {#if method === 'survey' || additionalMethods.includes('survey')}
          <label>Вопрос <input bind:value={question} required /></label>
          <label>Варианты ответа, по одному на строку <textarea bind:value={options} required></textarea></label>
        {/if}
        <button disabled={busy}>Сохранить</button>
        {#if editing}<button type="button" onclick={() => { editing = undefined; }}>Выйти из редактирования</button>{/if}
      </form>
    </section>
    <section>
      <h2>Мои задания</h2>
      {#each tasks.filter((task) => task.status !== 'COMPLETED') as task (task.id)}
        <article>
          <h3>{task.title}</h3>
          <p>{labels[task.status] ?? task.status}{task.decision ? ` · ${task.decision.reason}` : ''}</p>
          {#if ['DRAFT', 'CHANGES_REQUESTED', 'REJECTED'].includes(task.status)}
            <button onclick={() => edit(task)} disabled={busy}>Редактировать</button>
          {/if}
          {#if task.status === 'DRAFT'}
            <button onclick={() => run(() => api(`/tasks/${task.id}/submit`, 'POST', { version_id: task.version_id }))} disabled={busy}>Отправить на модерацию</button>
          {:else if task.status === 'PUBLISHED'}
            <button onclick={() => run(async () => { selected = task.id; reason = ''; })} disabled={busy}>Открыть отчёты</button>
            {#if task.steps.some((step) => step.type === 'code')}
              <button onclick={() => run(async () => { codes[task.id] = await api(`/organizer/tasks/${task.id}/codes`, 'POST'); })}
                disabled={busy}>Выдать одноразовый код</button>
              {#if codes[task.id]}<p><code>{codes[task.id].token}</code> · Действует до {new Date(codes[task.id].expires_at * 1000).toLocaleTimeString('ru-RU')}</p>{/if}
            {/if}
            {#if task.steps.some((step) => step.type === 'attendance')}
              {#each [['check_in', 'вход'], ['check_out', 'выход']] as [phase, label]}
                <button onclick={() => run(() => setPhase(task.id, phase, 'open'))} disabled={busy}>Открыть {label}</button>
                <button onclick={() => run(() => setPhase(task.id, phase, 'close'))} disabled={busy}>Закрыть {label}</button>
              {/each}
              <button onclick={() => run(async () => { eventTokens[task.id] = await api(`/organizer/tasks/${task.id}/attendance/qr`); })}
                disabled={busy}>Получить QR</button>
              {#if eventTokens[task.id]?.qr_image}
                <p><img width="220" height="220" src={eventTokens[task.id].qr_image} alt="QR для отметки участия" /></p>
                <label>Ручной ввод <input readonly value={eventTokens[task.id].token} /></label>
              {/if}
            {/if}
          {/if}
        </article>
      {/each}
    </section>
    {#if selected}
      <section>
        <h2>Отчёты по заданию</h2>
        {#each participations as item (item.id)}
          <article>
            <p>{item.report ?? 'Отчёт пока отсутствует'}</p>
            {#each item.attachment_ids as id (id)}
              <a href={`/api/v1/attachments/${id}`} target="_blank" rel="noreferrer">Фото {id}</a>
            {/each}
            <p>{labels[item.status] ?? item.status}</p>
            {#if item.status === 'PENDING_REVIEW'}
              {#each [['approve', 'Принять'], ['return', 'Вернуть'], ['reject', 'Отклонить']] as [action, label]}
                <button onclick={() => run(() => api(`/participations/${item.id}/review`, 'POST', { action, reason }))} disabled={busy || !reason.trim()}>{label}</button>
              {/each}
            {/if}
          </article>
        {:else}
          <p>Пока нет участников.</p>
        {/each}
        {#if participations.some((item) => item.status === 'PENDING_REVIEW')}
          <label>Комментарий к решению <textarea bind:value={reason}></textarea></label>
        {/if}
      </section>
    {/if}
  {:else if me.role === 'moderator'}
    <section>
      <h2>Модерация заявок</h2>
      {#if reviewStats}
        <p>Автопубликации: {reviewStats.semantic_publications} · Ожидают аудита: {reviewStats.pending_audit}</p>
      {/if}
      <button onclick={() => run(async () => { reviewConfig = await api('/moderation/settings'); loadOverride(); })} disabled={busy}>
        Настройки семантической проверки
      </button>
      {#if reviewConfig}
        <form onsubmit={(e) => { e.preventDefault(); void run(saveReviewConfig); }}>
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.semantic_auto_enabled} /> Автопубликация</span></label>
          <label>Порог сходства <input type="number" min="0" max="1" step="0.001" bind:value={reviewConfig.global.semantic_approve_threshold} required /></label>
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.agent_auto_approve_enabled} /> Автосогласование по рекомендациям агентов</span></label>
          <label>Порог доказательств для согласования <input type="number" min="0" max="1" step="0.001" bind:value={reviewConfig.global.agent_approve_threshold} required /></label>
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.agent_auto_reject_enabled} /> Автоотклонение по подтверждённому правилу</span></label>
          <label>Порог доказательств для отклонения <input type="number" min="0" max="1" step="0.001" bind:value={reviewConfig.global.agent_reject_threshold} required /></label>
          <label>Доля аудита <input type="number" min="0" max="1" step="0.01" bind:value={reviewConfig.global.post_approval_audit_rate} required /></label>
          <label>Категория <input bind:value={overrideCategory} onchange={loadOverride} /></label>
          <label>Порог категории <input type="number" min="0" max="1" step="0.001" value={overrideThreshold}
            oninput={(e) => { overrideThreshold = e.currentTarget.value; }} /></label>
          <label>Автопубликация в категории
            <select bind:value={overrideEnabled}>
              <option value="default">Общая настройка</option><option value="true">Включена</option><option value="false">Выключена</option>
            </select>
          </label>
          <button disabled={busy}>Сохранить настройки</button>
        </form>
      {/if}
      <label>Причина решения <textarea bind:value={reason}></textarea></label>
      {#each tasks.filter((task) => task.status !== 'COMPLETED') as task (task.id)}
        <article>
          <h3>{task.title}</h3>
          <p>{task.description}</p>
          <p>{task.location} · {task.points} баллов · {labels[task.status] ?? task.status}</p>
          {#if task.decision}<p>{task.decision.reason}</p>{/if}
          <button onclick={() => run(async () => { reviewTask = task.id; reviewRun = undefined; })}
            disabled={busy}>Проверка ИИ</button>
          {#if reviewTask === task.id && reviewRun?.version_id === task.version_id}
            <p>{reviewLabels[reviewRun.status] ?? reviewRun.status}{reviewRun.model ? ` · ${reviewRun.model}` : ''}</p>
            {#if reviewRun.semantic}
              <h4>Семантический поиск</h4>
              <p>{reviewRun.semantic.model} · Порог {reviewRun.semantic.threshold.toFixed(3)}</p>
              {#if reviewRun.semantic.status === 'UNAVAILABLE'}<p>Поиск недоступен.</p>{/if}
              <ul>
                {#each reviewRun.semantic.matches as match (match.version_id)}
                  <li>{match.title} · {match.score.toFixed(3)}
                    {#if match.version_id === reviewRun.semantic.selected_version_id} · Доверенный образец для публикации
                    {:else if match.changed_fields.length} · Отличия: {match.changed_fields.map((field) => changedLabels[field] ?? field).join(', ')}
                    {/if}
                  </li>
                {:else}
                  {#if reviewRun.semantic.status === 'SEARCHED'}<li>Доверенные образцы отсутствуют.</li>{/if}
                {/each}
              </ul>
            {/if}
            {#each reviewRun.agents as specialist (specialist.name)}
              <h4>{specialist.name === 'policy' ? 'Проверка правил' : 'Проверка рисков'}</h4>
              <p>{reviewLabels[specialist.verdict ?? specialist.status]}
                {#if specialist.score !== undefined} · Сила доказательств: {specialist.score.toFixed(2)}{/if}
                {#if specialist.rule_id} · <code>{specialist.rule_id}</code>{/if}
              </p>
              {#if specialist.summary}<p>{specialist.summary}</p>{/if}
              {#if specialist.events.length}
                <ul>
                  {#each specialist.events as event}
                    <li><code>{event.tool}</code> · <code>{event.evidence_id}</code></li>
                  {/each}
                </ul>
              {/if}
            {/each}
          {/if}
          {#if task.status === 'PUBLISHED'}
            <button disabled={busy || !reason.trim()} onclick={() => run(() => api(`/moderation/tasks/${task.id}/cancel`, 'POST',
              { version_id: task.version_id, reason }))}>Отменить публикацию</button>
          {/if}
          {#if task.decision?.audit_pending}
            <button disabled={busy || !reason.trim()} onclick={() => run(() => api(`/moderation/tasks/${task.id}/audit`, 'POST',
              { version_id: task.version_id, reason }))}>Подтвердить аудит</button>
          {/if}
          {#if task.status === 'PUBLISHED' && task.decision?.source === 'HUMAN'}
            <button disabled={busy} onclick={() => trust(task)}>{task.reference_trusted ? 'Отозвать доверие' : 'Доверять как образцу'}</button>
          {/if}
          {#if ['SUBMITTED', 'VERIFYING', 'HUMAN_REVIEW'].includes(task.status)}
            {#each [['approve', 'Опубликовать'], ['return', 'Вернуть'], ['reject', 'Отклонить']].filter(([action]) => action !== 'approve' || task.decision?.rule_id !== 'DEMO_PROHIBITED_CATEGORY') as [action, label]}
              <button onclick={() => run(() => api(`/moderation/tasks/${task.id}/decision`, 'POST',
                { action, reason, version_id: task.version_id }))} disabled={busy || !reason.trim()}>{label}</button>
            {/each}
          {/if}
        </article>
      {:else}
        <p>Пока нет заявок.</p>
      {/each}
      {#if tasks.some((task) => task.status === 'COMPLETED')}
        <details>
          <summary>Исторические образцы</summary>
          {#each tasks.filter((task) => task.status === 'COMPLETED') as task (task.id)}
            <p>{task.title} · {task.decision?.reason}
              {#if task.decision?.source === 'HUMAN'}
                <button disabled={busy} onclick={() => trust(task)}>{task.reference_trusted ? 'Отозвать доверие' : 'Доверять как образцу'}</button>
              {/if}
            </p>
          {/each}
        </details>
      {/if}
    </section>
  {:else}
    <section>
      <h2>Задания</h2>
      {#each tasks as task (task.id)}
        {@const participation = participations.find((item) => item.task_id === task.id)}
        <article>
          <h3>{task.title}</h3>
          <p>{task.description}</p>
          <p>{task.location} · {task.points} баллов</p>
          {#if !participation}
            <button onclick={() => run(() => api(`/tasks/${task.id}/participations`, 'POST'))} disabled={busy}>Участвовать</button>
          {:else}
            <p>{labels[participation.status] ?? participation.status}</p>
            {#if participation.review_reason}<p>{participation.review_reason}</p>{/if}
            {#if ['IN_PROGRESS', 'CHANGES_REQUESTED'].includes(participation.status)}
              {@const step = task.steps.find((candidate) => !participation.completed_steps.includes(candidate.id))}
              {#if step?.type === 'report'}
                <label>Отчёт <textarea bind:value={reports[participation.id]}></textarea></label>
                <label>{step.photo_required ? 'Фото к отчёту (обязательно)' : 'Фото к отчёту'}
                  <input type="file" accept="image/jpeg,image/png" disabled={busy || (photoIDs[participation.id]?.length ?? 0) >= 3}
                    onchange={(e) => { const file = e.currentTarget.files?.[0]; if (file) void run(() => addPhoto(participation.id, file)); }} />
                </label>
                {#if photoIDs[participation.id]?.length}<p>Фото загружено: {photoIDs[participation.id].length}</p>{/if}
                <button onclick={() => run(() => api(`/participations/${participation.id}/report`, 'POST',
                  { text: reports[participation.id], attachment_ids: photoIDs[participation.id] ?? [] }))}
                  disabled={busy || !reports[participation.id]?.trim() || (step.photo_required && !photoIDs[participation.id]?.length)}>Отправить отчёт</button>
              {:else if step?.type === 'survey'}
                <form onsubmit={(e) => {
                  e.preventDefault();
                  const selectedAnswers = Object.fromEntries((step.questions ?? [])
                    .map((item) => [item.id, answers[`${participation.id}:${item.id}`]]));
                  void run(() => api(`/participations/${participation.id}/survey`, 'POST', { answers: selectedAnswers }));
                }}>
                  {#each step.questions ?? [] as item (item.id)}
                    <label>{item.text}
                      <select required bind:value={answers[`${participation.id}:${item.id}`]}>
                        <option value="">Выберите ответ</option>
                        {#each item.options as option (option.id)}<option value={option.id}>{option.text}</option>{/each}
                      </select>
                    </label>
                  {/each}
                  <button disabled={busy}>Отправить ответы</button>
                </form>
              {:else if step?.type === 'code' || step?.type === 'attendance'}
                {@const fromQR = step.type === 'attendance' && qrLink?.task === task.id ? qrLink.token : ''}
                {#if step.type === 'attendance' && participation.attendance_phase === 'check_in'}
                  <p>Вход отмечен. Подтвердите выход после {step.minimum_seconds ?? 0} секунд на площадке.</p>
                {/if}
                <form onsubmit={(e) => {
                  e.preventDefault();
                  const token = (residentTokens[participation.id] ?? fromQR).trim();
                  const body = step.type === 'code' ? { step_id: step.id, code: token } : { step_id: step.id, token };
                  void run(async () => {
                    await api(`/participations/${participation.id}/${step.type}`, 'POST', body);
                    delete residentTokens[participation.id];
                    if (fromQR) {
                      qrLink = undefined;
                      history.replaceState(null, '', window.location.pathname + window.location.search);
                    }
                  });
                }}>
                  <label>{step.type === 'code' ? 'Одноразовый код' : 'Токен QR'}
                    <input required value={residentTokens[participation.id] ?? fromQR}
                      oninput={(e) => { residentTokens[participation.id] = e.currentTarget.value; }} />
                  </label>
                  <button disabled={busy}>Подтвердить {step.type === 'code' ? 'код' : 'отметку'}</button>
                </form>
              {/if}
            {/if}
          {/if}
        </article>
      {:else}
        <p>Пока нет опубликованных заданий.</p>
      {/each}
    </section>
    <section>
      <h2>Награды</h2>
      <p>Баланс: <strong>{balance}</strong></p>
      {#each rewards as reward (reward.id)}
        <article>
          <h3>{reward.name}</h3>
          <p>{reward.price} баллов{reward.stock === 0 ? ' · закончились' : ''}</p>
          <button onclick={() => run(() => redeem(reward))} disabled={busy || reward.stock === 0 || balance < reward.price}>Получить промокод</button>
        </article>
      {/each}
      {#if redemptions.length}
        <h3>Мои промокоды</h3>
        <ul>{#each redemptions as item (item.id)}<li><code>{item.code}</code></li>{/each}</ul>
      {/if}
    </section>
  {/if}
</main>

<style>
  :global(body) { margin: 0; color: #17241b; background: #f3f5f0; font: 1rem/1.5 system-ui, sans-serif; }
  header, main { max-width: 62rem; margin-inline: auto; padding: 1rem; }
  h1, h2, h3 { line-height: 1.2; margin-block: 0 0.65rem; }
  section { margin-block: 1rem 2rem; }
  article, form { padding: 1rem; background: white; border: 1px solid #d5ded6; border-radius: 0.5rem; margin-block: 0.65rem; }
  label { display: grid; gap: 0.25rem; max-width: 40rem; margin-block: 0.6rem; }
  input, textarea, select, button { font: inherit; padding: 0.5rem; border: 1px solid #647c6b; border-radius: 0.35rem; }
  button { background: white; color: inherit; margin: 0.15rem; cursor: pointer; }
  button[aria-pressed='true'], button:not(:disabled):hover { background: #20553b; color: white; }
  button:disabled { cursor: default; opacity: 0.55; }
  .error { color: #861d1d; font-weight: 600; }
</style>
