<script lang="ts">
  import { onMount } from 'svelte';
  import Shell from './Shell.svelte';
  import SettingSlider from './SettingSlider.svelte';
  import Districts, { type District } from './Districts.svelte';
  import Achievements from './Achievements.svelte';
  import Contribution, { type Stats } from './Contribution.svelte';
  import ImpactFeed, { type Feed, type ImpactPost, type ImpactReaction } from './ImpactFeed.svelte';
  import ImpactComposer from './ImpactComposer.svelte';
  import Leaderboard, { type Board, type RankPeriod } from './Leaderboard.svelte';
  import ReviewPanel, { type Decision, type ReviewRun } from './ReviewPanel.svelte';
  import Icon, { type IconName } from './Icon.svelte';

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
    title: string; description: string; location: string; category: string; district?: string;
    points: number; starts_at: number; ends_at: number; steps: Step[];
  };
  type Task = TaskInput & {
    id: number; status: string; version_id: number; reference_trusted?: boolean; impact_published?: boolean;
    decision?: Decision;
  };
  type Participation = { id: number; task_id: number; status: string; report?: string; review_reason?: string;
    completed_steps: string[]; attachment_ids: number[]; attendance_phase?: string };
  type Reward = { id: number; name: string; price: number; stock: number };
  type Settings = { semantic_auto_enabled: boolean; semantic_approve_threshold: number;
    semantic_top_k: number; post_approval_audit_rate: number;
    agent_auto_approve_enabled: boolean; agent_approve_threshold: number;
    agent_auto_reject_enabled: boolean; agent_reject_threshold: number };
  type ReviewConfig = { version: number; global: Settings; categories: Record<string, Partial<Settings>> };
  type ReviewStats = { pending_audit: number; semantic_publications: number };
  type Redemption = { id: number; price: number; code: string };
  const labels: Record<string, string> = {
    COMPLETED: 'Завершено', CANCELLED: 'Отменено', DRAFT: 'Черновик', SUBMITTED: 'На модерации', PUBLISHED: 'Опубликовано',
    HUMAN_REVIEW: 'Требуется решение модератора', VERIFYING: 'Проверяется',
    CHANGES_REQUESTED: 'На доработке', REJECTED: 'Отклонено', IN_PROGRESS: 'В процессе',
    PENDING_REVIEW: 'Отчёт на проверке', REWARDED: 'Баллы начислены',
  };

  const roleNav: Record<Account['role'], { id: string; label: string; icon: IconName }[]> = {
    resident: [
      { id: 'home', label: 'Главная', icon: 'home' },
      { id: 'catalog', label: 'Задания', icon: 'grid' },
      { id: 'participation', label: 'Участие', icon: 'check' },
      { id: 'rewards', label: 'Награды', icon: 'gift' },
      { id: 'contribution', label: 'Мой вклад', icon: 'user' },
      { id: 'impact', label: 'Город', icon: 'news' },
    ],
    organizer: [
      { id: 'overview', label: 'Обзор', icon: 'home' },
      { id: 'tasks', label: 'Мои задания', icon: 'list' },
      { id: 'create', label: 'Создать задание', icon: 'plus' },
      { id: 'reports', label: 'Проверка отчётов', icon: 'check' },
      { id: 'impact', label: 'Город меняется', icon: 'news' },
    ],
    moderator: [
      { id: 'overview', label: 'Обзор', icon: 'home' },
      { id: 'queue', label: 'Очередь модерации', icon: 'list' },
      { id: 'settings', label: 'Настройки', icon: 'settings' },
      { id: 'impact', label: 'Город меняется', icon: 'news' },
    ],
  };
  const pageTitles: Record<string, string> = {
    home: 'Город говорит спасибо', catalog: 'Каталог заданий', participation: 'Моё участие',
    rewards: 'Магазин наград', contribution: 'Мой вклад', achievements: 'Мои достижения', leaderboard: 'Лидеры добрых дел', districts: 'Рейтинг районов', tasks: 'Мои задания', create: 'Создать задание', reports: 'Проверка отчётов',
    queue: 'Очередь модерации заявок', settings: 'Настройки автоматизации', review: 'Проверка заявки', impact: 'Город меняется',
  };
  const pendingStatuses = ['SUBMITTED', 'VERIFYING', 'HUMAN_REVIEW'];
  const dateFormat = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit', timeZone: 'Europe/Moscow',
  });
  let page = $state('home');
  let nowSeconds = $state(Math.floor(Date.now() / 1000));
  let categoryFilter = $state('');
  let catalogQuery = $state('');
  let residentTask = $state<number>();

  let accounts = $state<Account[]>([]);
  let me = $state<Account>();
  let tasks = $state<Task[]>([]);
  let participations = $state<Participation[]>([]);
  let rewards = $state<Reward[]>([]);
  let redemptions = $state<Redemption[]>([]);
  let balance = $state(0);
  let contribution = $state<Stats>();
  let board = $state<Board>();
  let rankPeriod = $state<RankPeriod>('month');
  let feed = $state<Feed>();
  let composerOpen = $state(false);
  let impactTask = $state<number>();
  let districts = $state<District[]>([]);
  let selected = $state<number>();
  let editing = $state<number>();
  let error = $state('');
  let busy = $state(false);
  let reason = $state('');
  let reviewTask = $state<number>();
  let queueFilter = $state('all');
  let reviewRun = $state<ReviewRun>();
  let reviewConfig = $state<ReviewConfig>();
  let reviewStats = $state<ReviewStats>();
  let overrideCategory = $state('Городские инициативы');
  let overrideThreshold = $state<number>();
  let overrideEnabled = $state('default');
  let reports = $state<Record<number, string>>({});
  let answers = $state<Record<string, string>>({});
  let redemptionKeys: Record<number, string> = {};
  let title = $state('');
  let description = $state('');
  let location = $state('');
  let district = $state('');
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

  const readyForImpact = $derived(tasks.filter((task) => task.status === 'COMPLETED' && !task.impact_published));
  const taskCategories = $derived([...new Set(tasks.map((task) => task.category))]);
  const activeReviewTask = $derived(tasks.find((task) => task.id === reviewTask));
  const pendingTasks = $derived(tasks.filter((task) => pendingStatuses.includes(task.status)));
  const visibleResidentTasks = $derived(tasks.filter((task) => {
    if (page === 'home') return true;
    if (page === 'participation') return participations.some((item) => item.task_id === task.id);
    return (!categoryFilter || task.category === categoryFilter) &&
      `${task.title} ${task.location} ${task.description}`.toLocaleLowerCase('ru-RU').includes(catalogQuery.trim().toLocaleLowerCase('ru-RU'));
  }).slice(0, page === 'home' ? 3 : undefined));

  function initialPage(role?: Account['role']) {
    return role === 'resident' ? (qrLink ? 'catalog' : 'home') : 'overview';
  }

  function navigate(next: string) {
    page = next;
    nowSeconds = Math.floor(Date.now() / 1000);
    if (next !== 'review') { reviewTask = undefined; reviewRun = undefined; }
    error = '';
    if (['contribution', 'leaderboard', 'impact', 'districts', 'create'].includes(next)) void run(async () => {});
    if (next === 'settings' && !reviewConfig) {
      void run(async () => { reviewConfig = await api('/moderation/settings'); loadOverride(); });
    }
    window.scrollTo(0, 0);
  }

  function openReview(task: Task) {
    void run(async () => {
      reviewTask = task.id;
      reviewRun = undefined;
      reason = '';
      navigate('review');
    });
  }

  function locationHash() { return window.location.hash.slice(1); }

  function localInput(date: Date) {
    return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  }

  async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
    const multipart = body instanceof FormData;
    const response = await fetch('/api/v1' + path, {
      method,
      headers: multipart || body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: multipart ? body : body === undefined ? undefined : JSON.stringify(body),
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
      if (page === 'contribution') {
        [contribution, board] = await Promise.all([api<Stats>('/me/contribution'), api<Board>('/leaderboard?period=all')]);
      } else if (page === 'leaderboard') {
        board = await api(`/leaderboard?period=${rankPeriod}`);
      }
    } else if (me.role === 'organizer') {
      tasks = await api('/organizer/tasks');
      participations = selected ? await api(`/organizer/tasks/${selected}/participations`) : [];
    } else {
      [tasks, reviewStats] = await Promise.all([api<Task[]>('/moderation/tasks'), api<ReviewStats>('/moderation/stats')]);
      if (reviewTask !== undefined) reviewRun = await api(`/moderation/tasks/${reviewTask}/runs`);
    }
    if (page === 'impact') feed = await api('/impact');
    if (page === 'districts' || (page === 'create' && !districts.length)) districts = await api('/districts');
  }

  async function run(action: () => Promise<unknown>, refreshAfter = true) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await action();
      if (refreshAfter) await refresh();
    } catch (problem) {
      error = problem instanceof Error ? problem.message : String(problem);
    } finally {
      busy = false;
    }
  }

  function openComposer(task?: Task) {
    impactTask = task?.id;
    composerOpen = true;
    navigate('impact');
  }

  function publishImpact(id: number, form: FormData) {
    void run(async () => {
      await api(`/organizer/tasks/${id}/impact`, 'POST', form);
      composerOpen = false;
      impactTask = undefined;
    });
  }

  function reactToImpact(post: ImpactPost) {
    void run(async () => {
      const result = await api<ImpactReaction>(`/impact/${post.id}/thanks`, post.thanked ? 'DELETE' : 'PUT');
      Object.assign(post, result);
    }, false);
  }

  function moreImpact() {
    void run(async () => {
      if (!feed?.next_before) return;
      const next = await api<Feed>(`/impact?before=${feed.next_before}`);
      feed = { posts: [...feed.posts, ...next.posts], next_before: next.next_before };
    }, false);
  }

  onMount(() => {
    const hash = new URLSearchParams(locationHash());
    const token = hash.get('attendance');
    const task = Number(hash.get('task'));
    if (token && task > 0) qrLink = { task, token };
    void run(async () => {
      accounts = await api('/demo/accounts');
      me = await api<Account>('/me').catch(() => undefined);
      page = initialPage(me?.role);
      if (qrLink) residentTask = qrLink.task;
    });
    const timer = setInterval(() => { nowSeconds = Math.floor(Date.now() / 1000); }, 5000);
    return () => clearInterval(timer);
  });

  $effect(() => {
    if (me?.role !== 'moderator' || !reviewRun || !['QUEUED', 'RUNNING'].includes(reviewRun.status)) return;
    const timer = setInterval(() => { if (!busy) void run(async () => {}); }, 2500);
    return () => clearInterval(timer);
  });

  function selectAccount(user_id: number) {
    void run(async () => {
      me = await api<Account>('/session', 'POST', { user_id });
      tasks = [];
      participations = [];
      rewards = [];
      redemptions = [];
      balance = 0;
      reviewStats = undefined;
      page = initialPage(me.role);
      categoryFilter = catalogQuery = '';
      contribution = undefined;
      board = undefined;
      rankPeriod = 'month';
      feed = undefined;
      composerOpen = false;
      impactTask = undefined;
      district = '';
      residentTask = qrLink?.task;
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
    const photo = await api<{ id: number }>(`/participations/${id}/attachments`, 'POST', form);
    photoIDs[id] = [...(photoIDs[id] ?? []), photo.id];
  }

  function decideTask(task: Task, endpoint: string, action?: string) {
    void run(async () => {
      await api(`/moderation/tasks/${task.id}/${endpoint}`, 'POST', { version_id: task.version_id, reason, action });
      reason = '';
    });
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
    navigate('create');
    ({ title, description, location, category, points } = task);
    district = task.district ?? '';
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
    const form: TaskInput = { title, description, location, category, district, points,
      starts_at: Date.parse(start) / 1000, ends_at: Date.parse(end) / 1000, steps };
    await api(editing ? `/tasks/${editing}` : '/tasks', editing ? 'PATCH' : 'POST', form);
    editing = undefined;
    title = description = location = question = options = district = '';
    additionalMethods = [];
    previousQuestions = [];
    photoRequired = false;
    minMinutes = 1;
    navigate('tasks');
  }

  function loadOverride() {
    const override = reviewConfig?.categories[overrideCategory.trim()];
    overrideThreshold = override?.semantic_approve_threshold;
    overrideEnabled = override?.semantic_auto_enabled === undefined ? 'default' : String(override.semantic_auto_enabled);
  }

  async function saveReviewConfig() {
    if (!reviewConfig) return;
    const scope = overrideCategory.trim();
    const categories = { ...reviewConfig.categories };
    if (scope) {
      const current = { ...categories[scope] };
      if (overrideThreshold === undefined) delete current.semantic_approve_threshold;
      else current.semantic_approve_threshold = overrideThreshold;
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

{#snippet accountsMenu()}
  {#if accounts.length}
    <label class="account-switch">
      <span>Демо-аккаунт</span>
      <select aria-label="Демонстрационный аккаунт" value={me?.id ?? ''} disabled={busy}
        onchange={(e) => selectAccount(Number(e.currentTarget.value))}>
        {#if !me}<option value="" disabled>Выбрать аккаунт</option>{/if}
        {#each accounts as account (account.id)}<option value={account.id}>{account.name}</option>{/each}
      </select>
    </label>
  {/if}
{/snippet}

<Shell role={me?.role} page={page === 'review' ? 'queue' : ['leaderboard', 'achievements', 'districts'].includes(page) ? 'contribution' : page} {busy} nav={me ? roleNav[me.role] : []} {navigate} accounts={accountsMenu}>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if !me}
    <section class="hero">
      <h1>Город говорит спасибо</h1>
      <p>Участвуйте в городских делах, подтверждайте свой вклад и получайте награды.</p>
    </section>
    <div class="card-grid">
      {#each accounts as account (account.id)}
        <article>
          <h2>{account.name}</h2>
          <button class="primary" onclick={() => selectAccount(account.id)} disabled={busy}>Войти</button>
        </article>
      {/each}
    </div>
  {:else if page === 'impact'}
    <div class="page-heading">
      <div><h1>Город меняется</h1><p>Результаты завершённых городских заданий</p></div>
      {#if me.role === 'organizer' && readyForImpact.length && !composerOpen}
        <button class="primary" onclick={() => openComposer()}>Опубликовать итоги</button>
      {/if}
    </div>
    {#if me.role === 'organizer' && composerOpen && readyForImpact.length}
      {#key impactTask}
        <section>
          <ImpactComposer tasks={readyForImpact} taskID={impactTask} {busy} publish={publishImpact}
            cancel={() => { composerOpen = false; impactTask = undefined; }} />
        </section>
      {/key}
    {/if}
    <ImpactFeed {feed} {busy} react={reactToImpact} loadNext={moreImpact} />
  {:else if me.role === 'organizer'}
    <div class="page-heading">
      <div><h1>{page === 'overview' ? 'Кабинет организатора' : editing && page === 'create' ? 'Редактирование задания' : pageTitles[page]}</h1>
        {#if page === 'overview'}<p>{me.name} · задания и отчёты</p>{/if}
      </div>
      {#if page === 'overview' || page === 'tasks'}
        <button class="primary" onclick={() => navigate('create')}>Создать задание</button>
      {/if}
    </div>
    {#if page === 'overview'}
      <div class="stats">
        <div class="card stat"><strong>{tasks.length}</strong><span>Заданий</span></div>
        <div class="card stat"><strong>{tasks.filter((task) => task.status === 'PUBLISHED').length}</strong><span>Опубликовано</span></div>
        <div class="card stat"><strong>{pendingTasks.length}</strong><span>На модерации</span></div>
        <div class="card stat"><strong>{tasks.filter((task) => task.status === 'CHANGES_REQUESTED').length}</strong><span>Требуют доработки</span></div>
      </div>
    {/if}
    {#if page === 'create'}
    <section>
      <form class="editor" onsubmit={(e) => { e.preventDefault(); void run(saveTask); }}>
        <label>Название <input bind:value={title} required /></label>
        <label>Условия <textarea bind:value={description} required></textarea></label>
        <label>Место <input bind:value={location} required /></label>
        <label>Район задания
          <select bind:value={district}>
            <option value="">Не указан</option>
            {#each [...districts].sort((a, b) => a.name.localeCompare(b.name, 'ru')) as item (item.code)}
              <option value={item.code}>{item.name}</option>
            {/each}
          </select>
        </label>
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
        <div class="actions">
          <button class="primary" disabled={busy}>Сохранить</button>
          {#if editing}<button type="button" onclick={() => { editing = undefined; navigate('tasks'); }}>Выйти из редактирования</button>{/if}
        </div>
      </form>
    </section>
    {:else if page === 'overview' || page === 'tasks'}
    <section class="stack">
      {#if page === 'overview'}<h2>Мои задания</h2>{/if}
      {#each tasks as task (task.id)}
        <article>
          <div class="card-top"><h3>{task.title}</h3><span class="badge">{labels[task.status] ?? task.status}</span></div>
          <p class="metadata"><Icon name="pin" size={16} />{task.location} · {task.points} баллов</p>
          {#if task.decision}<p class="subtle">{task.decision.reason}</p>{/if}
          <div class="actions card-actions">
          {#if ['DRAFT', 'CHANGES_REQUESTED', 'REJECTED'].includes(task.status)}
            <button onclick={() => edit(task)} disabled={busy}>Редактировать</button>
          {/if}
          {#if task.status === 'DRAFT'}
            <button onclick={() => run(() => api(`/tasks/${task.id}/submit`, 'POST', { version_id: task.version_id }))} disabled={busy}>Отправить на модерацию</button>
          {:else if task.status === 'PUBLISHED'}
            <button onclick={() => run(async () => { selected = task.id; reason = ''; navigate('reports'); })} disabled={busy}>Открыть отчёты</button>
            {#if task.ends_at <= nowSeconds}
              <button onclick={() => run(() => api(`/organizer/tasks/${task.id}/complete`, 'POST', { version_id: task.version_id }))}
                disabled={busy} title="Сначала разберите отчёты, ожидающие проверки">Завершить задание</button>
            {/if}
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
          {:else if task.status === 'COMPLETED'}
            {#if task.impact_published}<span class="badge success">Итоги опубликованы</span>
            {:else}<button onclick={() => openComposer(task)}>Опубликовать итоги</button>{/if}
          {/if}
          </div>
        </article>
      {:else}
        <p class="inset">Вы ещё не создали заданий.</p>
      {/each}
    </section>
    {/if}
    {#if page === 'reports'}
      <label>Задание
        <select value={selected ?? ''} onchange={(e) => {
          const id = Number(e.currentTarget.value);
          void run(async () => { selected = id || undefined; reason = ''; });
        }}>
          <option value="">Выберите задание</option>
          {#each tasks.filter((task) => ['PUBLISHED', 'COMPLETED', 'CANCELLED'].includes(task.status)) as task (task.id)}
            <option value={task.id}>{task.title}</option>
          {/each}
        </select>
      </label>
    {#if selected}
      <section class="stack">
        <h2>Отчёты по заданию</h2>
        {#if participations.some((item) => item.status === 'PENDING_REVIEW')}
          <label>Комментарий к решению <textarea bind:value={reason}></textarea></label>
        {/if}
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
      </section>
    {/if}
    {/if}
  {:else if me.role === 'moderator'}
    <div class="page-heading">
      <div><h1>{page === 'overview' ? 'Кабинет модератора' : pageTitles[page]}</h1>
        {#if page === 'overview'}<p>{me.name} · решения по заявкам организаторов</p>{/if}
      </div>
      {#if page === 'overview'}<button class="primary" onclick={() => navigate('queue')}>Открыть очередь</button>{/if}
    </div>
    {#if page === 'overview'}
      <div class="stats">
        <div class="card stat"><strong>{pendingTasks.length}</strong><span>В очереди</span></div>
        <div class="card stat"><strong>{reviewStats?.semantic_publications ?? 0}</strong><span>Автопубликации L1</span></div>
        <div class="card stat"><strong>{reviewStats?.pending_audit ?? 0}</strong><span>Ожидают аудита</span></div>
      </div>
    {/if}
    <section class="stack">
      {#if page === 'settings'}
      {#if reviewConfig}
        <form class="editor" onsubmit={(e) => { e.preventDefault(); void run(saveReviewConfig); }}>
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.semantic_auto_enabled} /> Автопубликация</span></label>
          <SettingSlider label="Порог сходства" value={reviewConfig.global.semantic_approve_threshold} disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.semantic_approve_threshold = value; }} />
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.agent_auto_approve_enabled} /> Автосогласование по рекомендациям агентов</span></label>
          <SettingSlider label="Порог доказательств для согласования" value={reviewConfig.global.agent_approve_threshold} disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.agent_approve_threshold = value; }} />
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.agent_auto_reject_enabled} /> Автоотклонение по подтверждённому правилу</span></label>
          <SettingSlider label="Порог доказательств для отклонения" value={reviewConfig.global.agent_reject_threshold} disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.agent_reject_threshold = value; }} />
          <SettingSlider label="Доля аудита" value={reviewConfig.global.post_approval_audit_rate} step={0.01} percent disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.post_approval_audit_rate = value; }} />
          <label>Категория <input bind:value={overrideCategory} onchange={loadOverride} /></label>
          <label><span><input type="checkbox" checked={overrideThreshold !== undefined} disabled={busy || !overrideCategory.trim()}
            onchange={(e) => {
              overrideThreshold = e.currentTarget.checked ? reviewConfig?.global.semantic_approve_threshold : undefined;
            }} /> Переопределить порог для категории</span></label>
          <SettingSlider label="Порог категории" value={overrideThreshold ?? reviewConfig.global.semantic_approve_threshold}
            disabled={busy || overrideThreshold === undefined || !overrideCategory.trim()}
            onvalue={(value) => { overrideThreshold = value; }} />
          <label>Автопубликация в категории
            <select bind:value={overrideEnabled}>
              <option value="default">Общая настройка</option><option value="true">Включена</option><option value="false">Выключена</option>
            </select>
          </label>
          <button class="primary" disabled={busy}>Сохранить настройки</button>
        </form>
      {:else}
        <button onclick={() => run(async () => { reviewConfig = await api('/moderation/settings'); loadOverride(); })} disabled={busy}>Загрузить настройки</button>
      {/if}
      {:else if page === 'review' && activeReviewTask}
        {@const task = activeReviewTask}
        <div class="actions"><button onclick={() => navigate('queue')}>К очереди</button></div>
        <div class="review-layout">
          <div class="stack">
            <article>
              <span class="badge">{task.category}</span>
              <h2>{task.title}</h2>
              <p>{task.description}</p>
              <p class="metadata"><Icon name="pin" size={16} />{task.location}</p>
              <p>{dateFormat.format(task.starts_at * 1000)} — {dateFormat.format(task.ends_at * 1000)}</p>
              <p class="points">+{task.points} баллов</p>
              <h3>Подтверждение участия</h3>
              <ol>{#each task.steps as step (step.id)}<li>{methodNames[step.type]}{step.photo_required ? ' с обязательным фото' : ''}</li>{/each}</ol>
            </article>
            {#if pendingStatuses.includes(task.status) || task.status === 'PUBLISHED' || task.decision?.audit_pending}
              <article>
                <h3>Решение модератора</h3>
                <label>Причина решения <textarea bind:value={reason}></textarea></label>
                <div class="actions">
                  {#if pendingStatuses.includes(task.status)}
                    {#each [['approve', 'Опубликовать'], ['return', 'Вернуть'], ['reject', 'Отклонить']].filter(([action]) => action !== 'approve' || task.decision?.rule_id !== 'DEMO_PROHIBITED_CATEGORY') as [action, label]}
                      <button class:primary={action === 'approve'} onclick={() => decideTask(task, 'decision', action)} disabled={busy || !reason.trim()}>{label}</button>
                    {/each}
                  {:else}
                    {#if task.decision?.audit_pending}
                      <button disabled={busy || !reason.trim()} onclick={() => decideTask(task, 'audit')}>Подтвердить аудит</button>
                    {/if}
                    {#if task.status === 'PUBLISHED'}
                      <button disabled={busy || !reason.trim()} onclick={() => decideTask(task, 'cancel')}>Отменить публикацию</button>
                    {/if}
                  {/if}
                </div>
              </article>
            {/if}
            {#if ['PUBLISHED', 'COMPLETED'].includes(task.status) && task.decision?.source === 'HUMAN'}
              <div><button disabled={busy} onclick={() => trust(task)}>{task.reference_trusted ? 'Отозвать доверие' : 'Доверять как образцу'}</button></div>
            {/if}
          </div>
          {#if reviewRun?.version_id === task.version_id}
            <ReviewPanel run={reviewRun} stateLabel={labels[reviewRun.task_status] ?? reviewRun.task_status} />
          {:else}
            <p class="inset">Загружаем результаты проверки.</p>
          {/if}
        </div>
      {:else}
        {#if page === 'overview'}<h2>Заявки организаторов</h2>{/if}
        {#if page === 'queue'}
          <div class="chips" aria-label="Фильтр очереди">
            {#each [['all', 'Все текущие'], ['pending', 'На проверке'], ['published', 'Опубликованы'], ['history', 'Исторические']] as [filter, label]}
              <button aria-pressed={queueFilter === filter} onclick={() => { queueFilter = filter; }}>{label}</button>
            {/each}
          </div>
        {/if}
        {#each (page === 'overview' ? tasks.filter((task) => task.status !== 'COMPLETED').slice(0, 5) : tasks.filter((task) =>
          queueFilter === 'pending' ? pendingStatuses.includes(task.status)
          : queueFilter === 'published' ? task.status === 'PUBLISHED'
          : queueFilter === 'history' ? task.status === 'COMPLETED'
          : task.status !== 'COMPLETED')) as task (task.id)}
          <article class="queue-item">
            <div>
              <h3>{task.title}</h3>
              <p class="metadata">{task.category} · {task.location} · {task.points} баллов</p>
              {#if task.decision}<p class="subtle">{task.decision.reason}</p>{/if}
            </div>
            <div class="actions">
              <span class="badge {pendingStatuses.includes(task.status) ? 'warning' : task.status === 'PUBLISHED' ? 'success' : ''}">{labels[task.status] ?? task.status}</span>
              <button onclick={() => openReview(task)} disabled={busy}>Проверка ИИ</button>
            </div>
          </article>
        {:else}
          <p class="inset">Заявок в этой категории статусов пока нет.</p>
        {/each}
      {/if}
    </section>
  {:else}
    {#if page === 'home'}
      <section class="hero">
        <h1>Добрые дела меняют город</h1>
        <p>Выберите задание, помогите городу и получите баллы за подтверждённое участие.</p>
        <button onclick={() => navigate('catalog')}>Найти задание</button>
      </section>
    {:else}
      <div class="page-heading"><h1>{pageTitles[page]}</h1>
        {#if page === 'rewards'}<span class="badge teal">Баланс · {balance} баллов</span>{/if}
      </div>
    {/if}
    {#if page === 'catalog' || page === 'home' || page === 'participation'}
    <section>
      {#if page === 'home'}<h2>Доступные задания</h2>{/if}
      {#if page === 'catalog'}
        <label>Поиск заданий <input type="search" bind:value={catalogQuery} placeholder="Название, место или описание" /></label>
        {#if taskCategories.length}
          <div class="chips" aria-label="Категории заданий">
            <button aria-pressed={categoryFilter === ''} onclick={() => { categoryFilter = ''; }}>Все</button>
            {#each taskCategories as kind (kind)}
              <button aria-pressed={categoryFilter === kind} onclick={() => { categoryFilter = kind; }}>{kind}</button>
            {/each}
          </div>
        {/if}
      {/if}
      <div class="card-grid">
      {#each visibleResidentTasks as task (task.id)}
        {@const participation = participations.find((item) => item.task_id === task.id)}
        <article class="task-card">
          <div class="card-body">
          <div class="card-top"><span class="badge teal">{task.category}</span><span class="points">+{task.points} баллов</span></div>
          <h3>{task.title}</h3>
          <p>{task.description}</p>
          <p class="metadata"><Icon name="pin" size={16} />{dateFormat.format(task.starts_at * 1000)} · {task.location}</p>
          <p class="metadata">Подтверждение · {task.steps.map((step) => methodNames[step.type]).join(' → ')}</p>
          <div class="card-actions">
          {#if !participation && task.starts_at > nowSeconds}
            <span class="badge info">Запись откроется к началу</span>
          {:else if !participation && task.ends_at <= nowSeconds}
            <span class="badge">Запись завершена</span>
          {:else if !participation}
            <button class="primary" onclick={() => run(async () => {
              await api(`/tasks/${task.id}/participations`, 'POST');
              residentTask = task.id;
              navigate('participation');
            })} disabled={busy}>Участвовать</button>
          {:else}
            <span class="badge {participation.status === 'REWARDED' ? 'success' : ''}">{labels[participation.status] ?? participation.status}</span>
            {#if participation.review_reason}<p>{participation.review_reason}</p>{/if}
            {#if ['IN_PROGRESS', 'CHANGES_REQUESTED'].includes(participation.status) && residentTask !== task.id}
              <button onclick={() => { residentTask = task.id; if (page === 'home') navigate('participation'); }}>Продолжить</button>
            {:else if ['IN_PROGRESS', 'CHANGES_REQUESTED'].includes(participation.status)}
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
          </div>
          </div>
        </article>
      {:else}
        <p class="inset">{page === 'participation' ? 'У вас пока нет участий.' : 'Подходящих заданий пока нет.'}</p>
      {/each}
      </div>
    </section>
    {:else if page === 'contribution'}
      {#if contribution}
        <Contribution stats={contribution} name={me.name} rank={board?.place} rewards={() => navigate('rewards')}
          leaders={() => navigate('leaderboard')} achievements={() => navigate('achievements')} />
      {/if}
    {:else if page === 'achievements'}
      {#if contribution}<Achievements items={contribution.achievements} />{/if}
      <p><button onclick={() => navigate('contribution')}>Вернуться к моему вкладу</button></p>
    {:else if page === 'leaderboard'}
      <Leaderboard board={board?.period === rankPeriod ? board : undefined} period={rankPeriod} {busy}
        changePeriod={(next) => { rankPeriod = next; void run(async () => {}); }}
        setOptIn={(enabled) => run(() => api('/me/leaderboard', 'PUT', { enabled }))} />
      <div class="actions">
        <button onclick={() => navigate('districts')}>Рейтинг районов</button>
        <button onclick={() => navigate('contribution')}>Вернуться к моему вкладу</button>
      </div>
    {:else if page === 'districts'}
      <Districts items={districts} />
      <p><button onclick={() => navigate('leaderboard')}>К рейтингу жителей</button></p>
    {:else if page === 'rewards'}
    <section>
      <div class="card-grid">
      {#each rewards as reward (reward.id)}
        <article>
          <div class="card-top"><Icon name="gift" size={25} /><span class="points">{reward.price} баллов</span></div>
          <h3>{reward.name}</h3>
          {#if reward.stock === 0}<p class="subtle">Закончились</p>{/if}
          <button class="primary" onclick={() => run(() => redeem(reward))} disabled={busy || reward.stock === 0 || balance < reward.price}>Получить промокод</button>
        </article>
      {/each}
      </div>
      {#if redemptions.length}
        <h3>Мои промокоды</h3>
        <ul>{#each redemptions as item (item.id)}<li><code>{item.code}</code></li>{/each}</ul>
      {/if}
    </section>
    {/if}
  {/if}
</Shell>
