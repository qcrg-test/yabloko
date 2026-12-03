<script lang="ts">
  import { onMount } from 'svelte';

  type Account = { id: number; name: string; role: 'resident' | 'organizer' | 'moderator' };
  type Question = { id: string; text: string; options: { id: string; text: string }[] };
  type Step = { id: string; type: 'report' | 'survey'; questions?: Question[] };
  type TaskInput = {
    title: string; description: string; location: string; category: string;
    points: number; starts_at: number; ends_at: number; steps: Step[];
  };
  type Task = TaskInput & {
    id: number; status: string; version_id: number; decision?: { reason: string };
  };
  type Participation = { id: number; task_id: number; status: string; report?: string; review_reason?: string };
  type Reward = { id: number; name: string; price: number; stock: number };
  type ReviewRun = {
    version_id: number; status: string; model?: string;
    agents: { name: string; status: string; verdict?: string; summary?: string;
      events: { tool: string; evidence_id: string }[] }[];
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
    DRAFT: 'Черновик', SUBMITTED: 'На модерации', PUBLISHED: 'Опубликовано',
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
  let method = $state<Step['type']>('report');
  let question = $state('');
  let options = $state('');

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
      tasks = await api('/moderation/tasks');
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
      editing = undefined;
      reason = '';
      reports = {};
      answers = {};
      redemptionKeys = {};
    });
  }

  function edit(task: Task) {
    editing = task.id;
    ({ title, description, location, category, points } = task);
    start = localInput(new Date(task.starts_at * 1000));
    end = localInput(new Date(task.ends_at * 1000));
    method = task.steps[0].type;
    question = task.steps[0].questions?.[0]?.text ?? '';
    options = task.steps[0].questions?.[0]?.options.map((option) => option.text).join('\n') ?? '';
  }

  async function saveTask() {
    const steps: Step[] = [{ id: method, type: method }];
    if (method === 'survey') {
      steps[0].questions = [{ id: 'question', text: question,
        options: options.split('\n').map((text) => text.trim()).filter(Boolean)
          .map((text, index) => ({ id: String(index + 1), text })) }];
    }
    const form: TaskInput = { title, description, location, category, points,
      starts_at: Date.parse(start) / 1000, ends_at: Date.parse(end) / 1000, steps };
    await api(editing ? `/tasks/${editing}` : '/tasks', editing ? 'PATCH' : 'POST', form);
    editing = undefined;
    title = description = location = question = options = '';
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
          <select bind:value={method}><option value="report">Текстовый отчёт</option><option value="survey">Мини-опрос</option></select>
        </label>
        {#if method === 'survey'}
          <label>Вопрос <input bind:value={question} required /></label>
          <label>Варианты ответа, по одному на строку <textarea bind:value={options} required></textarea></label>
        {/if}
        <button disabled={busy}>Сохранить</button>
        {#if editing}<button type="button" onclick={() => { editing = undefined; }}>Выйти из редактирования</button>{/if}
      </form>
    </section>
    <section>
      <h2>Мои задания</h2>
      {#each tasks as task (task.id)}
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
      <label>Причина решения <textarea bind:value={reason}></textarea></label>
      {#each tasks as task (task.id)}
        <article>
          <h3>{task.title}</h3>
          <p>{task.description}</p>
          <p>{task.location} · {task.points} баллов · {labels[task.status] ?? task.status}</p>
          {#if task.decision}<p>{task.decision.reason}</p>{/if}
          <button onclick={() => run(async () => { reviewTask = task.id; reviewRun = undefined; })}
            disabled={busy}>Проверка ИИ</button>
          {#if reviewTask === task.id && reviewRun?.version_id === task.version_id}
            <p>{reviewLabels[reviewRun.status] ?? reviewRun.status}{reviewRun.model ? ` · ${reviewRun.model}` : ''}</p>
            {#each reviewRun.agents as specialist (specialist.name)}
              <h4>{specialist.name === 'policy' ? 'Проверка правил' : 'Проверка рисков'}</h4>
              <p>{reviewLabels[specialist.verdict ?? specialist.status]}</p>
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
          {#if ['SUBMITTED', 'VERIFYING', 'HUMAN_REVIEW'].includes(task.status)}
            {#each [['approve', 'Опубликовать'], ['return', 'Вернуть'], ['reject', 'Отклонить']] as [action, label]}
              <button onclick={() => run(() => api(`/moderation/tasks/${task.id}/decision`, 'POST',
                { action, reason, version_id: task.version_id }))} disabled={busy || !reason.trim()}>{label}</button>
            {/each}
          {/if}
        </article>
      {:else}
        <p>Пока нет заявок.</p>
      {/each}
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
              {#if task.steps[0].type === 'report'}
                <label>Отчёт <textarea bind:value={reports[participation.id]}></textarea></label>
                <button onclick={() => run(() => api(`/participations/${participation.id}/report`, 'POST', { text: reports[participation.id] }))}
                  disabled={busy || !reports[participation.id]?.trim()}>Отправить отчёт</button>
              {:else}
                <form onsubmit={(e) => {
                  e.preventDefault();
                  const selectedAnswers = Object.fromEntries((task.steps[0].questions ?? [])
                    .map((item) => [item.id, answers[`${participation.id}:${item.id}`]]));
                  void run(() => api(`/participations/${participation.id}/survey`, 'POST', { answers: selectedAnswers }));
                }}>
                  {#each task.steps[0].questions ?? [] as item (item.id)}
                    <label>{item.text}
                      <select required bind:value={answers[`${participation.id}:${item.id}`]}>
                        <option value="">Выберите ответ</option>
                        {#each item.options as option (option.id)}<option value={option.id}>{option.text}</option>{/each}
                      </select>
                    </label>
                  {/each}
                  <button disabled={busy}>Отправить ответы</button>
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
