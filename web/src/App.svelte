<script lang="ts">
  import TaskLink from './TaskLink.svelte';
  import BackButton from './BackButton.svelte';
  import TaskStartCard from './TaskStartCard.svelte';
  import RequiredMark from './RequiredMark.svelte';
  import { onMount, tick } from 'svelte';
  import Shell from './Shell.svelte';
  import ModerationOverview, { type ReviewStats } from './ModerationOverview.svelte';
  import ResidentProfile, { type PointHistory, type Reward, type Redemption } from './ResidentProfile.svelte';
  import AccountPicker, { type Account } from './AccountPicker.svelte';
  import EventEditor from './EventEditor.svelte';
  import Notifications, { type Inbox, type Notice } from './Notifications.svelte';
  import Calendar from './Calendar.svelte';
  import ScheduleFields from './ScheduleFields.svelte';
  import CatalogFilterPanel, { emptyCatalogFilters } from './CatalogFilters.svelte';
  import WorkTypePicker from './WorkTypePicker.svelte';
  import CapacityField from './CapacityField.svelte';
  import { retainCompatible, type WorkType } from './workTypes';
  import { addDays, eventPeriod, kazanDay, kazanInput, kazanTimestamp, kazanTimeZone, scheduleValues,
    type CalendarEvent, type CalendarView, type Schedule } from './calendar';
  import PhotoEvidence from './PhotoEvidence.svelte';
  import SettingSlider from './SettingSlider.svelte';
  import Districts, { type District } from './Districts.svelte';
  import Achievements from './Achievements.svelte';
  import Contribution, { formatDuration, type Stats } from './Contribution.svelte';
  import ImpactFeed, { type Feed, type ImpactPost, type ImpactReaction } from './ImpactFeed.svelte';
  import CompletionBadges from './CompletionBadges.svelte';
  import { taskVerificationTone, verificationTone } from './verificationTone';
  import ReportVerification, { reportVerificationLabel, type ReportAudit } from './ReportVerification.svelte';
  import ReportVerificationSettings, { defaultReportSettings, type ReportSettings } from './ReportVerificationSettings.svelte';
  import ImpactComposer from './ImpactComposer.svelte';
  import Leaderboard, { type Board, type RankPeriod } from './Leaderboard.svelte';
  import ReviewPanel, { type Decision, type ReviewRun } from './ReviewPanel.svelte';
  import Icon, { type IconName } from './Icon.svelte';


  type Question = { id: string; text: string; options: { id: string; text: string }[] };
  type Method = 'report' | 'survey' | 'photo' | 'manual';
  type StepType = Method | 'code' | 'attendance';
  type Step = { id: string; type: StepType; questions?: Question[]; photo_required?: boolean; photo_min?: number; photo_max?: number; photo_requirements?: string };
  const methodNames: Record<StepType, string> = {
    report: 'Текстовый отчёт', survey: 'Встроенный опрос', photo: 'Фотографии', manual: 'Ручное подтверждение организатором',
    code: 'Архивный способ', attendance: 'Архивный способ',
  };
  const methodTypes: Method[] = ['report', 'photo', 'survey', 'manual'];
  function isMethod(kind: StepType): kind is Method { return kind !== 'code' && kind !== 'attendance'; }
  type TaskInput = {
    title: string; description: string; location: string; category: string; district?: string;
    customer?: string; expected_minutes?: number; report_verification?: ReportSettings;
    points: number; starts_at: number; ends_at: number; schedule: Schedule; report_due_at?: number; capacity: number; work_type_ids?: number[]; steps: Step[];
  };
  type Task = TaskInput & {
    id: number; status: string; version_id: number; reference_trusted?: boolean; impact_published?: boolean; review_status?: string; review_stage?: string; organizer_name?: string; risk_verdict?: string;
    result_post_id?: number; decision?: Decision; organizer_person?: string; organizer_organization?: string; occupied: number; free?: number; work_types?: WorkType[];
  };
  type Participation = { id: number; resident_id: number; task_id: number; status: string; report?: string; review_reason?: string; review_result?: string; awarded_points?: number; resident_name?: string; task_title?: string; report_at?: number;
    report_verification_status?: string; report_verification_outcome?: string; report_verification_reason?: string;
    agent_recommendation?: string; automatic_decision?: boolean;
    completed_steps: string[]; attachment_ids: number[]; report_id?: number;
    review_history?: { id: number; action: string; comment?: string; created_at: number; automatic?: boolean; report_id?: number }[] };
  type OrganizerDetail = { task: Task; confirmed_participants: number; history: { revision: number; outcome: string; reason?: string; created_at: number }[] };
  type ReportCard = Pick<Participation, 'task_id' | 'task_title' | 'resident_name' | 'status' | 'review_result' | 'report_at' |
    'report_verification_status' | 'report_verification_outcome' | 'agent_recommendation' | 'automatic_decision'> & { report_id: number; preview?: string };
  type OrganizerReport = Participation & {
    task_status: string; conditions: string; step?: Step; settings?: ReportSettings;
    survey_answers?: { question: string; answer: string }[];
  };
  type Settings = { semantic_auto_enabled: boolean; semantic_approve_threshold: number;
    semantic_top_k: number; post_approval_audit_rate: number;
    agent_auto_approve_enabled: boolean; agent_approve_threshold: number;
    agent_auto_reject_enabled: boolean; agent_reject_threshold: number };
  type ReviewConfig = { version: number; global: Settings; categories: Record<string, Partial<Settings>> };
  const labels: Record<string, string> = {
    COMPLETED: 'Завершено', CANCELLED: 'Отменено', DRAFT: 'Черновик', SUBMITTED: 'На модерации', PUBLISHED: 'Опубликовано',
    HUMAN_REVIEW: 'Требуется решение модератора', VERIFYING: 'Проверяется',
    CHANGES_REQUESTED: 'На доработке', REJECTED: 'Отклонено', IN_PROGRESS: 'В процессе',
    PENDING_REVIEW: 'Отчёт на проверке', REWARDED: 'Баллы начислены', EXCLUDED: 'Исключён из задания', WITHDRAWN: 'Участие отменено',
  };

  const roleNav: Record<Account['role'], { id: string; label: string; icon: IconName }[]> = {
    resident: [
      { id: 'home', label: 'Главная', icon: 'home' },
      { id: 'catalog', label: 'Задания', icon: 'grid' },
      { id: 'calendar', label: 'Календарь', icon: 'calendar' },
      { id: 'impact', label: 'Лента', icon: 'news' },
      { id: 'rewards', label: 'Награды', icon: 'gift' },
      { id: 'profile', label: 'Профиль', icon: 'user' },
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
    home: 'Город говорит спасибо', calendar: 'Календарь', profile: 'Профиль', notifications: 'Уведомления', task: 'Задание', 'organizer-task': 'Задание', 'event-results': 'Итоги мероприятия', catalog: 'Каталог заданий', participation: 'Моё участие',
    rewards: 'Магазин наград', contribution: 'Мой вклад', achievements: 'Мои достижения', leaderboard: 'Лидеры добрых дел', districts: 'Рейтинг районов', tasks: 'Мои задания', create: 'Создать задание', reports: 'Проверка отчётов',
    queue: 'Очередь модерации заявок', settings: 'Настройки автоматизации', review: 'Проверка задания', 'report-review': 'Проверка отчёта', impact: 'Город меняется',
  };
  const pendingStatuses = ['SUBMITTED', 'VERIFYING', 'HUMAN_REVIEW'];
  const dateFormat = new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit', timeZone: kazanTimeZone,
  });
  let page = $state('home');
  const organizerTaskScreens = ['organizer-task', 'event-results'];
  const backTargets: Record<string, string> = {
    task: 'catalog', 'organizer-task': 'tasks', create: 'tasks', reports: 'tasks', contribution: 'home', achievements: 'contribution',
    leaderboard: 'contribution', districts: 'leaderboard', participation: 'profile', 'report-review': 'reports',
  };
  const returnPositions: Record<string, { page: string; top: number }> = {};
  let taskOrigin = $state('catalog');
  let nowSeconds = $state(Math.floor(Date.now() / 1000));
  let catalogFilters = $state(emptyCatalogFilters());
  let catalogTasks = $state<Task[]>([]);
  let catalogBusy = $state(false);
  let catalogError = $state('');
  let workTypes = $state<WorkType[]>([]);
  let selectedReward = $state<Redemption>();
  let detailID = $state<number>();
  let detailTask = $state<Task>();
  let organizerDetail = $state<OrganizerDetail>();
  let organizerParticipants = $state<Participation[]>([]);
  let detailError = $state('');
  let evidencePanel = $state<HTMLElement>();
  let events = $state<CalendarEvent[]>([]);
  let calendarDate = $state(kazanDay(Date.now() / 1000));
  let calendarView = $state<CalendarView>(defaultCalendarView());
  let calendarCategory = $state('');
  let calendarWorkTypes = $state<number[]>([]);
  let calendarPersonal = $state(false);
  let inbox = $state<Inbox>();
  let inboxVersion = 0;
  let latestNotice: number | undefined;
  let toast = $state('');
  let toastTimer: ReturnType<typeof setTimeout>;

  const upcoming = $derived(events.filter((event) => event.participation && event.status === 'PUBLISHED' && event.starts_at >= nowSeconds).slice(0, 3));
  function taskPreview(description: string) {
    return (description.match(/[^.!?\n]+[.!?]?/g) ?? [])
      .filter((line) => !/(?:отч[её]т|после встречи опишите|опишите.*вклад|подтверждени[ея]|прикрепите фото|выберите ответ)/i.test(line))
      .map((line) => line.trim()).join(' ');
  }

  function isCurrentTask(task: Task) { return task.steps.every((step) => isMethod(step.type)); }


  let accounts = $state<Account[]>([]);
  let me = $state<Account>();
  let tasks = $state<Task[]>([]);
  let participations = $state<Participation[]>([]);
  let rewards = $state<Reward[]>([]);
  let redemptions = $state<Redemption[]>([]);
  let pointHistory = $state<PointHistory>();
  let balance = $state(0);
  let contribution = $state<Stats>();
  let board = $state<Board>();
  let rankPeriod = $state<RankPeriod>('month');
  let feed = $state<Feed>();
  let impactCategory = $state('');
  let impactDistrict = $state('');
  let resultPost = $state<ImpactPost>();
  let resultsOriginTop = 0;
  let districts = $state<District[]>([]);
  let selected = $state<number>();
  let reportFilter = $state('all');
  let reportMethod = $state('all');
  let reportCards = $state<ReportCard[]>([]);
  let reportDetailID = $state<number>();
  let reportDetail = $state<OrganizerReport>();
  let reportDetailError = $state('');
  let editing = $state<number>();
  let error = $state('');
  let busy = $state(false);
  let refreshVersion = 0;
  let editingEvent = $state<number>();
  let reviewMenuOpen = $state(false);
  let reason = $state('');
  let reportComments = $state<Record<number, string>>({});
  let reviewTask = $state<number>();
  let queueReturn: { id: number; top: number } | undefined;
  let queueFilter = $state('all');
  let queueCategory = $state('');
  let queueRisk = $state('');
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
  let customer = $state('');
  let customerRequired = $state(true);
  let expectedMinutes = $state<number>();
  let reportSettings = $state<ReportSettings>(defaultReportSettings());
  let location = $state('');
  let district = $state('');
  let category = $state('Городские инициативы');
  let points = $state(25);
  let capacity = $state(0);
  let formWorkTypes = $state<number[]>([]);
  let start = $state(kazanInput(Date.now() / 1000).slice(0, 16));
  let end = $state(kazanInput(Date.now() / 1000 + 86400).slice(0, 16));
  let schedule = $state<Schedule>('timed');
  let deadline = $state('');
  let method = $state<Method>('report');
  let additionalMethods = $state<Method[]>([]);
  let photoRequired = $state(false);
  let reportPhotosRequired = $state(false);
  const includesReport = $derived(method === 'report' || additionalMethods.includes('report'));
  const includesPhoto = $derived(method === 'photo' || additionalMethods.includes('photo'));
  let photoMin = $state(1);
  let photoMax = $state(5);
  let photoRequirements = $state('');
  let photoSubmission = $state<number>();
  let question = $state('');
  let previousQuestions = $state<Question[]>([]);
  let options = $state('');

  const organizerActivity = $derived(participations.filter((item) => item.report_at)
    .sort((a, b) => (b.report_at ?? 0) - (a.report_at ?? 0)).slice(0, 3));
  const taskCategories = $derived([...new Set(tasks.map((task) => task.category))]);
  const activeReviewTask = $derived(tasks.find((task) => task.id === reviewTask));
  const visibleReports = $derived(reportCards.filter((item) => {
    if (selected && item.task_id !== selected) return false;
    if (reportFilter !== 'all' && item.status !== reportFilter && reportStatus(item) !== reportFilter) return false;
    switch (reportMethod) {
      case 'completed': return !!item.agent_recommendation;
      case 'none': return !item.report_verification_status || item.report_verification_status === 'CANCELLED';
      case 'handoff': return !!item.agent_recommendation && item.report_verification_outcome === 'MANUAL';
      case 'approved': return item.automatic_decision && item.report_verification_outcome === 'APPROVED';
      case 'rejected': return item.automatic_decision && item.report_verification_outcome === 'REJECTED';
      case 'running': return ['QUEUED', 'RUNNING'].includes(item.report_verification_status ?? '');
      case 'failed': return item.report_verification_status === 'FAILED';
      default: return true;
    }
  }));
  const agentSummary: Record<string, string> = { approve: 'Рекомендуют принять', reject: 'Рекомендуют отклонить', manual_review: 'Рекомендуют ручное решение' };

  function reportStatus(item: Pick<ReportCard, 'status' | 'review_result'>) {
    if (['EXCLUDED', 'WITHDRAWN'].includes(item.status)) return item.status;
    if (item.review_result === 'REJECTED') return 'REJECTED';
    if (item.review_result === 'APPROVED') return 'REWARDED';
    return item.status;
  }
  const organizerResidents = $derived(new Set(participations.map((item) => item.resident_id)).size);
  const reviewReports = $derived(participations.filter((item) => item.status === 'PENDING_REVIEW').length);
  const pendingTasks = $derived(tasks.filter((task) => pendingStatuses.includes(task.status)));
  const moderationTasks = $derived(tasks.filter((task) => {
    if (queueCategory && task.category !== queueCategory) return false;
    if (queueRisk && (task.risk_verdict ?? 'none') !== queueRisk) return false;
    switch (queueFilter) {
      case 'pending': return pendingStatuses.includes(task.status);
      case 'published': return task.status === 'PUBLISHED';
      case 'history': return task.status === 'COMPLETED';
      case 'changes': return task.status === 'CHANGES_REQUESTED';
      case 'rejected': return task.status === 'REJECTED';
      default: return task.status !== 'COMPLETED';
    }
  }));

  const availableCategories = $derived([...new Set([...taskCategories, ...workTypes.map((type) => type.category)])]
    .sort((a, b) => a.localeCompare(b, 'ru')));
  const formCategories = $derived([...new Set(workTypes.map((type) => type.category))]);
  const activeCatalogFilters = $derived([
    catalogFilters.category,
    ...workTypes.filter((work) => catalogFilters.types.includes(work.id)).map((work) => work.name),
    catalogFilters.onlyFree ? 'Со свободными местами' : '',
    catalogFilters.notEnrolled ? 'Без моей записи' : '',
    districts.find((item) => item.code === catalogFilters.district)?.name ?? '',
    catalogFilters.date ? new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, dateStyle: 'medium' })
      .format(kazanTimestamp(catalogFilters.date) * 1000) : '',
    catalogFilters.minimum ? `От ${catalogFilters.minimum} баллов` : '',
    catalogFilters.maximum ? `До ${catalogFilters.maximum} баллов` : '',
  ].filter(Boolean));
  const visibleResidentTasks = $derived(page === 'catalog' ? catalogTasks : tasks.filter((task) => page === 'home'
    ? task.ends_at > nowSeconds && isCurrentTask(task) : participations.some((item) => item.task_id === task.id))
    .slice(0, page === 'home' ? 3 : undefined));

  $effect(() => {
    if (page !== 'catalog' || me?.role !== 'resident') return;
    const filters = catalogFilters;
    const params = new URLSearchParams();
    if (filters.query.trim()) params.set('q', filters.query.trim());
    if (filters.category) params.set('category', filters.category);
    for (const id of filters.types) params.append('work_type', String(id));
    if (filters.onlyFree) params.set('only_free', 'true');
    if (filters.notEnrolled) params.set('not_enrolled', 'true');
    if (filters.district) params.set('district', filters.district);
    if (filters.minimum) params.set('min_points', String(filters.minimum));
    if (filters.maximum) params.set('max_points', String(filters.maximum));
    if (filters.date) {
      params.set('from', String(kazanTimestamp(filters.date)));
      params.set('to', String(kazanTimestamp(addDays(filters.date, 1))));
    }
    const controller = new AbortController();
    catalogBusy = true;
    catalogError = '';
    const timeout = window.setTimeout(async () => {
      try {
        const result = await api<Task[]>('/catalog?' + params, 'GET', undefined, controller.signal);
        if (!controller.signal.aborted) catalogTasks = result;
      } catch {
        if (!controller.signal.aborted) catalogError = 'Не удалось загрузить задания. Проверьте значения фильтров.';
      } finally {
        if (!controller.signal.aborted) catalogBusy = false;
      }
    }, 140);
    return () => { window.clearTimeout(timeout); controller.abort(); };
  });

  function initialPage(role?: Account['role']) {
    return role === 'resident' ? 'home' : 'overview';
  }

  function navigate(next: string, remember = true) {
    if (remember && next !== page && page !== 'accounts' &&
      (backTargets[next] || next === 'accounts' || next === 'notifications')) {
      returnPositions[next] = { page, top: window.scrollY };
      if (next === 'task') taskOrigin = page;
    }
    page = next;
    nowSeconds = Math.floor(Date.now() / 1000);
    if (!['review', 'report-review', 'accounts', 'task', ...organizerTaskScreens].includes(next) && taskRoute()) {
      window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search);
    }
    if (next !== 'review' && next !== 'accounts') {
      reviewTask = undefined; reviewRun = undefined; editingEvent = undefined; reviewMenuOpen = false;
    }
    error = '';
    if (['overview', 'reports', 'home', 'catalog', 'profile', 'contribution', 'leaderboard', 'impact', 'districts', 'create'].includes(next)) void run(async () => {});
    if (next === 'settings' && !reviewConfig) {
      void run(async () => { reviewConfig = await api('/moderation/settings'); loadOverride(); });
    }
    window.scrollTo(0, 0);
  }

  async function goBack() {
    const current = page;
    const origin = returnPositions[current];
    delete returnPositions[current];
    if (current === 'create') resetTaskForm();
    const target = current === 'report-review' ? 'reports' : origin?.page ?? backTargets[current] ?? initialPage(me?.role);
    if (['task', ...organizerTaskScreens].includes(target) && detailID) {
      window.history.replaceState(window.history.state, '', `#${target}/${detailID}`);
    }
    navigate(target, false);
    await tick();
    if (page === target && origin) {
      window.scrollTo(0, origin.top);
      if (current === 'report-review') document.getElementById(`report-card-${reportDetailID}`)?.focus({ preventScroll: true });
    }
  }

  function focusEvidence() {
    evidencePanel?.focus();
    evidencePanel?.scrollIntoView({ block: 'start' });
  }

  function enroll(task: Task) {
    void run(async () => {
      await api(`/tasks/${task.id}/participations`, 'POST');
      await refresh();
      await tick();
      if (task.starts_at <= nowSeconds) focusEvidence();
    }, false);
  }

  function verificationStatus(task: Task) {
    const source = task.decision?.source;
    const level = source === 'RULE' ? 'L0' : source === 'SEMANTIC' ? 'L1' : source === 'AGENT' ? 'L2' : '';
    switch (task.status) {
      case 'CHANGES_REQUESTED': return level ? `Требуется доработка · ${level}` : 'Требуется доработка';
      case 'REJECTED': return level ? `Отклонено автоматически · ${level}` : source === 'HUMAN' ? 'Отклонено модератором' : 'Отклонено';
      case 'PUBLISHED': return level ? `Согласовано автоматически · ${level}` : source === 'HUMAN' ? 'Согласовано модератором' : 'Опубликовано';
      case 'HUMAN_REVIEW':
        if (task.review_status === 'FAILED') return 'Проверка недоступна';
        return source === 'AGENT' || (task.review_status === 'DONE' && task.risk_verdict)
          ? 'Передано модератору · L2' : 'Ожидает решения модератора';
      case 'VERIFYING': return task.review_stage === 'L1' ? 'Поиск аналогичных заданий' : 'Верификация';
      case 'SUBMITTED': return task.review_status === 'QUEUED' ? 'Ожидает проверки' : 'Ожидает решения модератора';
      default: return labels[task.status] ?? task.status;
    }
  }

  function taskRoute() {
    const match = /^#(task|organizer-task|event-results|review|report-review)\/([1-9]\d*)$/.exec(window.location.hash);
    if (!match) return;
    const id = Number(match[2]);
    if (Number.isSafeInteger(id)) return { screen: match[1], id };
  }

  function openTaskDetail(screen: string, id: number) {
    if (screen === 'event-results') resultsOriginTop = page === 'organizer-task' && detailID === id ? window.scrollY : 0;
    detailID = id;
    detailTask = undefined;
    organizerDetail = undefined;
    organizerParticipants = [];
    detailError = '';
    resultPost = undefined;
    navigate(screen, page !== 'event-results');
  }

  async function loadTaskDetail(screen: string, id: number, signal?: AbortSignal) {
    if (screen === 'task') {
      const task = await api<Task>(`/tasks/${id}`, 'GET', undefined, signal);
      if (!signal?.aborted && page === screen && detailID === id) detailTask = task;
    } else {
      const [detail, participants] = await Promise.all([
        api<OrganizerDetail>(`/organizer/tasks/${id}`, 'GET', undefined, signal),
        screen === 'organizer-task' ? api<Participation[]>(`/organizer/tasks/${id}/participations`, 'GET', undefined, signal) : [],
      ]);
      if (!signal?.aborted && page === screen && detailID === id) {
        organizerDetail = detail;
        organizerParticipants = participants;
      }
      if (screen === 'event-results' && detail.task.result_post_id) {
        const post = await api<ImpactPost>(`/impact/${detail.task.result_post_id}`, 'GET', undefined, signal);
        if (!signal?.aborted && page === screen && detailID === id) resultPost = post;
      }
    }
  }

  $effect(() => {
    const screen = page, id = detailID;
    if (!id || !['task', ...organizerTaskScreens].includes(screen)) return;
    const controller = new AbortController();
    void loadTaskDetail(screen, id, controller.signal).catch((problem: Error) => {
      if (!controller.signal.aborted) detailError = problem.message;
    });
    return () => controller.abort();
  });

  function openReview(id: number) {
    if (page === 'queue') queueReturn = { id, top: window.scrollY };
    reviewTask = id;
    reviewRun = undefined;
    editingEvent = undefined;
    reviewMenuOpen = false;
    reason = '';
    navigate('review');
  }

  async function returnToQueue() {
    const position = queueReturn;
    queueReturn = undefined;
    navigate('queue');
    await tick();
    if (page === 'queue' && position) {
      window.scrollTo(0, position.top);
      document.getElementById(`queue-task-${position.id}`)?.focus({ preventScroll: true });
    }
  }

  function defaultCalendarView(): CalendarView {
    return window.matchMedia('(max-width: 760px)').matches ? 'day' : 'week';
  }

  function loadCalendar(params: string, signal: AbortSignal) {
    return api<CalendarEvent[]>('/me/calendar?' + params, 'GET', undefined, signal);
  }

  async function api<T>(path: string, method = 'GET', body?: unknown, signal?: AbortSignal): Promise<T> {
    const multipart = body instanceof FormData;
    const response = await fetch('/api/v1' + path, {
      method, signal,
      headers: multipart || body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: multipart ? body : body === undefined ? undefined : JSON.stringify(body),
    });
    if (!response.ok) {
      const problem = await response.json().catch(() => ({}));
      throw new Error(problem.message ?? `Ошибка HTTP ${response.status}`);
    }
    return response.status === 204 ? undefined as T : response.json();
  }

  function openResidentTask(id: number) {
    window.location.hash = `task/${id}`;
  }

  function loadReportAudit(id: number, signal: AbortSignal) {
    return api<ReportAudit>(`/organizer/reports/${id}/verification`, 'GET', undefined, signal);
  }

  async function loadReportDetail(id: number, signal?: AbortSignal) {
    const version = refreshVersion;
    try {
      const report = await api<OrganizerReport>(`/organizer/reports/${id}`, 'GET', undefined, signal);
      if (!signal?.aborted && reportDetailID === id && page === 'report-review' && version === refreshVersion) {
        reportDetail = report;
        reportDetailError = '';
      }
    } catch (problem) {
      if (!signal?.aborted && reportDetailID === id && page === 'report-review' && version === refreshVersion) {
        reportDetail = undefined;
        reportDetailError = (problem as Error).message;
      }
    }
  }

  $effect(() => {
    const id = reportDetailID;
    if (page !== 'report-review' || me?.role !== 'organizer' || !id) return;
    const controller = new AbortController();
    let pending = false;
    async function poll() {
      if (pending) return;
      pending = true;
      try { await loadReportDetail(id!, controller.signal); }
      finally { pending = false; }
    }
    void poll();
    const timer = setInterval(() => { if (!busy) void poll(); }, 2500);
    return () => { controller.abort(); clearInterval(timer); };
  });

  function reviewReport(item: Participation, action: 'approve' | 'reject') {
    const key = item.report_id ?? item.id;
    void run(async () => {
      await api(`/participations/${item.id}/review`, 'POST', { action, report_id: item.report_id, reason: reportComments[key] ?? '' });
      delete reportComments[key];
      showToast(action === 'approve' ? 'Отчёт принят' : 'Отчёт можно исправить');
    });
  }

  function exitParticipation(item: Participation, action: 'exclude' | 'withdraw') {
    const exclusion = action === 'exclude';
    const name = item.resident_name ?? 'участника';
    const message = exclusion ? `Исключить из задания: ${name}?` : 'Отменить участие в этом задании?';
    if (!window.confirm(message)) return;
    void run(async () => {
      await api(`/participations/${item.id}/${action}`, 'POST');
      delete reportComments[item.report_id ?? item.id];
      showToast(exclusion ? 'Участник исключён' : 'Участие отменено');
    });
  }

  function canEditEvent(task: Task) {
    return task.status === 'PUBLISHED' && !task.decision?.audit_pending && isCurrentTask(task) && task.ends_at > nowSeconds;
  }

  function canTrust(task: Task) {
    return ['PUBLISHED', 'COMPLETED'].includes(task.status) && task.decision?.source === 'HUMAN';
  }

  function showToast(message: string) {
    toast = message;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { toast = ''; }, 4500);
  }

  async function refreshInbox(announce = false) {
    const owner = me?.id;
    const token = ++inboxVersion;
    const next = await api<Inbox>('/me/notifications');
    if (owner !== me?.id || token !== inboxVersion) return;
    const fresh = latestNotice === undefined ? [] : next.items.filter((item) => item.id > latestNotice! && !item.read);
    latestNotice = Math.max(latestNotice ?? 0, next.items[0]?.id ?? 0);
    if (announce && fresh.length) showToast(fresh.length === 1 ? fresh[0].title : `Новые уведомления: ${fresh.length}`);
    if (page === 'notifications' && inbox && inbox.items.length > next.items.length && !busy) {
      const firstPage = new Set(next.items.map((item) => item.id));
      inbox = { ...inbox, ...next, items: [...next.items, ...inbox.items.filter((item) => !firstPage.has(item.id))], next_before: inbox.next_before };
    } else inbox = next;
  }

  function markNotice(item?: Notice) {
    void run(async () => {
      ++inboxVersion;
      await api(item ? `/me/notifications/${item.id}/read` : '/me/notifications/read-all', 'PUT');
      if (inbox) inbox = {
        ...inbox, unread: item ? Math.max(0, inbox.unread - Number(!item.read)) : 0,
        items: inbox.items.map((notice) => !item || notice.id === item.id ? { ...notice, read: true } : notice),
      };
      showToast(item ? 'Уведомление прочитано' : 'Все уведомления прочитаны');
    }, false);
  }

  function openNotice(item: Notice) {
    void run(async () => {
      if (!item.read) await api(`/me/notifications/${item.id}/read`, 'PUT');
      window.location.hash = `${me?.role === 'organizer' ? 'organizer-task' : 'task'}/${item.task_id}`;
    });
  }

  function moreNotices() {
    void run(async () => {
      if (!inbox?.next_before) return;
      const next = await api<Inbox>(`/me/notifications?before=${inbox.next_before}`);
      inbox = { ...next, items: [...inbox.items, ...next.items] };
    }, false);
  }

  function morePoints() {
    void run(async () => {
      if (!pointHistory?.next_before) return;
      const next = await api<PointHistory>(`/me/points/history?before=${pointHistory.next_before}`);
      pointHistory = { ...next, items: [...pointHistory.items, ...next.items] };
    }, false);
  }

  async function refresh() {
    if (!me) return;
    if (!workTypes.length) workTypes = await api('/work-types');
    if (me.role !== 'moderator') await refreshInbox(true);
    if (me.role === 'resident') {
      [tasks, participations, rewards, redemptions, { balance }] = await Promise.all([
        api<Task[]>('/tasks'), api<Participation[]>('/me/participations'), api<Reward[]>('/rewards'),
        api<Redemption[]>('/me/redemptions'), api<{balance: number}>('/me/points'),
      ]);
      if (page === 'contribution' || page === 'home') {
        [contribution, board] = await Promise.all([api<Stats>('/me/contribution'), api<Board>('/leaderboard?period=all')]);
      }
      if (['home', 'profile'].includes(page)) events = await api('/me/calendar');
      if (page === 'profile') pointHistory = await api('/me/points/history');
      if (page === 'task' && detailID && detailTask?.id === detailID) await loadTaskDetail(page, detailID);
      if (page === 'leaderboard') {
        board = await api(`/leaderboard?period=${rankPeriod}`);
      }
    } else if (me.role === 'organizer') {
      tasks = await api('/organizer/tasks');
      if (page === 'overview') participations = await api('/organizer/participations');
      if (page === 'reports') reportCards = await api('/organizer/reports');
      if (page === 'report-review' && reportDetailID) await loadReportDetail(reportDetailID);
      if (page === 'organizer-task' && detailID && organizerDetail?.task.id === detailID) await loadTaskDetail(page, detailID);
    } else {
      [tasks, reviewStats] = await Promise.all([api<Task[]>('/moderation/tasks'), api<ReviewStats>('/moderation/stats')]);
      const id = reviewTask;
      if (id !== undefined && tasks.some((task) => task.id === id)) {
        const details = await api<ReviewRun>(`/moderation/tasks/${id}/runs`);
        if (id === reviewTask) reviewRun = details;
      }
    }
    if (page === 'impact') feed = await api(impactPath());
    if (page === 'home' && me.role === 'resident') feed = await api('/impact');
    if (page === 'districts' || (['create', 'impact', 'catalog'].includes(page) && !districts.length)) districts = await api('/districts');
  }

  async function run(action: () => Promise<unknown>, refreshAfter = true) {
    if (busy) return;
    busy = true;
    ++refreshVersion;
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

  async function returnFromResults() {
    if (!detailID) {
      navigate('tasks');
      return;
    }
    window.history.replaceState(window.history.state, '', `#organizer-task/${detailID}`);
    navigate('organizer-task', false);
    await tick();
    if (page === 'organizer-task') window.scrollTo(0, resultsOriginTop);
  }

  function publishImpact(id: number, form: FormData) {
    void run(async () => {
      await api<ImpactPost>(`/organizer/tasks/${id}/impact`, 'POST', form);
      if (page === 'event-results' && detailID === id) await returnFromResults();
      showToast('Итоги мероприятия опубликованы');
    });
  }

  function reactToImpact(post: ImpactPost) {
    void run(async () => {
      const result = await api<ImpactReaction>(`/impact/${post.id}/thanks`, post.thanked ? 'DELETE' : 'PUT');
      Object.assign(post, result);
    }, false);
  }

  function impactPath(before?: number) {
    const params = new URLSearchParams();
    if (impactCategory) params.set('category', impactCategory);
    if (impactDistrict) params.set('district', impactDistrict);
    if (before) params.set('before', String(before));
    return `/impact?${params}`;
  }

  function filterImpact() {
    void run(async () => { feed = await api(impactPath()); }, false);
  }

  function moreImpact() {
    void run(async () => {
      if (!feed?.next_before) return;
      const next = await api<Feed>(impactPath(feed.next_before));
      feed = { ...feed, posts: [...feed.posts, ...next.posts], next_before: next.next_before };
    }, false);
  }

  onMount(() => {
    function syncTaskRoute() {
      const route = taskRoute();
      if (route?.screen === 'review' && me?.role === 'moderator') {
        if (page !== 'review' || reviewTask !== route.id) {
          openReview(route.id);
          void run(async () => {});
        }
      } else if (route?.screen === 'report-review' && me?.role === 'organizer') {
        if (page !== 'report-review' || reportDetailID !== route.id) {
          reportDetailID = route.id;
          reportDetail = undefined;
          reportDetailError = '';
          navigate('report-review', page === 'reports');
        }
      } else if (route && (route.screen === 'task' && me?.role === 'resident' ||
        organizerTaskScreens.includes(route.screen) && me?.role === 'organizer')) {
        if (page !== route.screen || detailID !== route.id) openTaskDetail(route.screen, route.id);
      } else if (page === 'review') {
        void returnToQueue();
      } else if (page === 'event-results') {
        void returnFromResults();
      } else if (page === 'task' || page === 'organizer-task' || page === 'report-review') {
        void goBack();
      }
    }
    void run(async () => {
      accounts = await api('/demo/accounts');
      me = await api<Account>('/me').catch(() => undefined);
      page = initialPage(me?.role);
      resetTaskForm();
      syncTaskRoute();
    });
    window.addEventListener('hashchange', syncTaskRoute);
    const timer = setInterval(() => { nowSeconds = Math.floor(Date.now() / 1000); }, 5000);
    return () => {
      window.removeEventListener('hashchange', syncTaskRoute);
      clearInterval(timer);
      clearTimeout(toastTimer);
    };
  });

  $effect(() => {
    const role = me?.role, screen = page;
    const queue = role === 'moderator' && ['overview', 'queue', 'review'].includes(screen);
    const organizerTasks = role === 'organizer' && ['overview', 'tasks', 'organizer-task', 'reports'].includes(screen);
    if (!queue && !organizerTasks) return;
    let pending = false;
    let disposed = false;
    const timer = setInterval(async () => {
      if (busy || pending) return;
      pending = true;
      const owner = me?.id;
      const id = reviewTask;
      const requestVersion = refreshVersion;
      try {
        const [nextTasks, stats, details, nextReports] = await Promise.all([
          api<Task[]>(queue ? '/moderation/tasks' : '/organizer/tasks'),
          queue ? api<ReviewStats>('/moderation/stats') : undefined,
          queue && id !== undefined && tasks.some((task) => task.id === id)
            ? api<ReviewRun>(`/moderation/tasks/${id}/runs`) : undefined,
          screen === 'reports' ? api<ReportCard[]>('/organizer/reports') : undefined,
        ]);
        if (!disposed && !busy && owner === me?.id && requestVersion === refreshVersion) {
          tasks = nextTasks;
          if (stats) reviewStats = stats;
          if (nextReports) reportCards = nextReports;
          if (id === reviewTask && details) reviewRun = details;
          if (screen === 'organizer-task' && detailID && organizerDetail) {
            const updated = nextTasks.find((task) => task.id === detailID);
            const previous = organizerDetail.task;
            if (updated && (updated.status !== previous.status || updated.review_stage !== previous.review_stage ||
              updated.review_status !== previous.review_status || updated.version_id !== previous.version_id)) await loadTaskDetail(screen, detailID);
          }
        }
      } catch {
        // The next poll retries temporary failures.
      } finally { pending = false; }
    }, 2500);
    return () => { disposed = true; clearInterval(timer); };
  });

  const openReportPending = $derived(me?.role === 'resident' && page === 'task' &&
    participations.some((item) => item.task_id === detailID && item.status === 'PENDING_REVIEW'));

  $effect(() => {
    if (!openReportPending) return;
    const controller = new AbortController();
    let pending = false;
    const timer = setInterval(async () => {
      if (busy || pending) return;
      pending = true;
      const owner = me?.id, version = refreshVersion;
      try {
        const [progress, points] = await Promise.all([
          api<Participation[]>('/me/participations', 'GET', undefined, controller.signal),
          api<{balance: number}>('/me/points', 'GET', undefined, controller.signal),
        ]);
        if (!controller.signal.aborted && !busy && owner === me?.id && version === refreshVersion) {
          participations = progress;
          balance = points.balance;
        }
      } catch {
        // Retry on the next poll.
      } finally { pending = false; }
    }, 2500);
    return () => { controller.abort(); clearInterval(timer); };
  });

  $effect(() => {
    if (!me || me.role === 'moderator') return;
    const timer = setInterval(() => {
      if (!busy) void refreshInbox(true).catch(() => undefined);
    }, 10000);
    return () => clearInterval(timer);
  });

  function selectAccount(user_id: number) {
    void run(async () => {
      me = await api<Account>('/session', 'POST', { user_id });
      tasks = [];
      participations = [];
      rewards = [];
      redemptions = [];
      pointHistory = undefined;
      taskOrigin = 'catalog';
      balance = 0;
      reviewStats = undefined;
      queueFilter = 'all';
      queueCategory = queueRisk = '';
      queueReturn = undefined;
      navigate(initialPage(me.role));
      for (const screen of Object.keys(returnPositions)) delete returnPositions[screen];
      catalogFilters = emptyCatalogFilters();
      catalogTasks = [];
      selectedReward = undefined;
      contribution = undefined;
      board = undefined;
      rankPeriod = 'month';
      feed = undefined;
      impactCategory = impactDistrict = '';
      resultPost = undefined;
      resultsOriginTop = 0;
      district = '';
      detailID = undefined;
      organizerDetail = undefined;
      organizerParticipants = [];
      detailError = '';
      detailTask = undefined;
      events = [];
      calendarDate = kazanDay(Date.now() / 1000);
      calendarView = defaultCalendarView();
      calendarCategory = '';
      calendarWorkTypes = [];
      calendarPersonal = false;
      inbox = undefined;
      latestNotice = undefined;
      ++inboxVersion;
      toast = '';
      selected = undefined;
      reportFilter = 'all';
      reportMethod = 'all';
      reportCards = [];
      reportDetailID = undefined;
      reportDetail = undefined;
      reportComments = {};
      reviewTask = undefined;
      reviewRun = undefined;
      reviewConfig = undefined;
      resetTaskForm();
      reason = '';
      reports = {};
      answers = {};
      redemptionKeys = {};
    });
  }

  function setAdditional(kind: Method, checked: boolean) {
    additionalMethods = checked ? [...additionalMethods, kind] : additionalMethods.filter((step) => step !== kind);
  }

  function submitPhotos(id: number, files: File[], uploaded: Map<File, number>, legacyReport?: string) {
    if (busy) return;
    photoSubmission = id;
    void run(async () => {
      try {
        for (const [file, attachment] of uploaded) {
          if (!files.includes(file)) {
            await api(`/attachments/${attachment}`, 'DELETE');
            uploaded.delete(file);
          }
        }
        for (const file of files) {
          if (uploaded.has(file)) continue;
          const form = new FormData();
          form.set('file', file);
          const photo = await api<{ id: number }>(`/participations/${id}/attachments`, 'POST', form);
          uploaded.set(file, photo.id);
        }
        const attachment_ids = files.map((file) => uploaded.get(file)!);
        if (legacyReport !== undefined) {
          await api(`/participations/${id}/report`, 'POST', { text: legacyReport, attachment_ids });
        } else {
          await api(`/participations/${id}/evidence`, 'POST', { kind: 'photo', attachment_ids });
        }
        uploaded.clear();
      } finally { photoSubmission = undefined; }
    });
  }

  function decideTask(task: Task, endpoint: string, action?: string) {
    void run(async () => {
      await api(`/moderation/tasks/${task.id}/${endpoint}`, 'POST', { version_id: task.version_id, reason, action });
      reason = '';
    });
  }

  function edit(task: Task) {
    editing = task.id;
    navigate('create');
    ({ title, description, location, category, points } = task);
    customer = task.customer ?? '';
    customerRequired = Boolean(task.customer);
    expectedMinutes = task.expected_minutes;
    const settings = task.report_verification;
    reportSettings = settings ? { ...settings, criteria: (settings.criteria ?? []).map((criterion) => ({...criterion})) } : defaultReportSettings();
    district = task.district ?? '';
    capacity = task.capacity;
    formWorkTypes = [...(task.work_type_ids ?? [])];
    start = kazanInput(task.starts_at);
    end = kazanInput(task.ends_at);
    schedule = task.schedule;
    deadline = task.report_due_at ? kazanInput(task.report_due_at) : '';
    const methods = task.steps.map((step) => step.type).filter(isMethod);
    method = methods[0] ?? 'report';
    additionalMethods = methods.slice(1);
    const photo = task.steps.find((step) => step.type === 'photo');
    reportPhotosRequired = task.steps.some((step) => step.type === 'report' && step.photo_required);
    photoRequired = photo?.photo_required ?? false;
    photoMin = photo?.photo_min ?? 1;
    photoMax = photo?.photo_max ?? 5;
    photoRequirements = photo?.photo_requirements ?? '';
    const survey = task.steps.find((step) => step.type === 'survey');
    previousQuestions = survey?.questions ?? [];
    question = previousQuestions[0]?.text ?? '';
    options = previousQuestions[0]?.options.map((option) => option.text).join('\n') ?? '';
  }

  async function saveTask() {
    const steps: Step[] = [method, ...additionalMethods.filter((kind) => kind !== method)].map((type) => ({
      id: type, type,
      ...(type === 'report' && reportPhotosRequired ? { photo_required: true } : {}),
      ...(type === 'photo' ? {
        photo_required: photoRequired, photo_min: photoMin,
        photo_max: photoMax, photo_requirements: photoRequirements.trim(),
      } : {}),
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
    if (!formWorkTypes.length) throw new Error('Выберите хотя бы один тип предполагаемых работ.');
    const criteria = reportSettings.criteria.filter((criterion) => criterion.text.trim() &&
      (criterion.kind !== 'exact_text' || criterion.value?.trim()));
    if (reportSettings.enabled && (!criteria.length || criteria.length !== reportSettings.criteria.length ||
      !steps.some((step) => step.type !== 'survey'))) {
      throw new Error('Включите способ подтверждения отчётом и заполните каждый критерий.');
    }
    if (reportSettings.enabled && steps.some((step) => (step.type === 'photo' || step.type === 'report') && step.photo_required) &&
      !criteria.some((criterion) => criterion.kind === 'visual')) {
      throw new Error('Укажите критерии проверки фотографий.');
    }
    const customerValue = customer.trim();
    const form: TaskInput = { title, description, location, category, district, points, capacity,
      customer: !editing && customerValue === me?.organization?.trim() ? undefined : customerValue,
      expected_minutes: schedule === 'untimed' ? expectedMinutes : undefined, work_type_ids: formWorkTypes,
      report_verification: reportSettings.enabled || criteria.length ? { ...reportSettings, criteria } : undefined,
      ...scheduleValues(start, end, deadline, schedule), steps };
    await api(editing ? `/tasks/${editing}` : '/tasks', editing ? 'PATCH' : 'POST', form);
    if (editing && returnPositions.create?.page === 'organizer-task') await goBack();
    else {
      resetTaskForm();
      navigate('tasks');
    }
  }

  function resetTaskForm() {
    editing = undefined;
    category = 'Городские инициативы';
    points = 25;
    capacity = 0;
    formWorkTypes = [];
    schedule = 'timed';
    deadline = '';
    start = kazanInput(Date.now() / 1000).slice(0, 16);
    end = kazanInput(Date.now() / 1000 + 86400).slice(0, 16);
    title = description = location = question = options = district = '';
    customer = me?.role === 'organizer' ? me.organization ?? '' : '';
    customerRequired = true;
    expectedMinutes = undefined;
    reportSettings = defaultReportSettings();
    method = 'report';
    additionalMethods = [];
    previousQuestions = [];
    photoRequired = false;
    reportPhotosRequired = false;
    photoMin = 1;
    photoMax = 5;
    photoRequirements = '';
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
    showToast('Настройки модерации сохранены');
  }

  function trust(task: Task) {
    return run(() => api(`/moderation/tasks/${task.id}/trust`, 'PATCH',
      { version_id: task.version_id, trusted: !task.reference_trusted }));
  }

  async function redeem(reward: Reward) {
    const key = redemptionKeys[reward.id] ??= Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
    selectedReward = await api<Redemption>(`/rewards/${reward.id}/redeem`, 'POST', { idempotency_key: key });
    showToast('Промокод получен');
    delete redemptionKeys[reward.id];
  }
</script>

{#snippet taskStatus(task: Task)}
  {#if task.status === 'COMPLETED'}<CompletionBadges published={task.impact_published} />
  {:else}<span class="badge {taskVerificationTone(task.status, task.review_status)}">{verificationStatus(task)}</span>{/if}
{/snippet}

{#snippet taskWorkAndSeats(task: Task)}
  {#if task.work_types?.length}
    <ul class="task-work-types" aria-label="Типы предполагаемых работ">
      {#each task.work_types as work (work.id)}<li class="badge">{work.name}</li>{/each}
    </ul>
  {/if}
  <p class="metadata">Участников: {task.occupied}{task.capacity ? ` из ${task.capacity} · Свободно: ${task.free}` : ' · Без ограничения'}</p>
{/snippet}

{#snippet reportPills(item: ReportCard | Participation)}
  {@const status = reportStatus(item)}
  <div class="report-pills">
    <span class="badge {verificationTone(status)}">
      {item.automatic_decision && !['EXCLUDED', 'WITHDRAWN'].includes(status)
        ? reportVerificationLabel('DONE', item.report_verification_outcome) : status === 'REWARDED' ? 'Подтверждён' : labels[status] ?? status}
    </span>
    {#if item.agent_recommendation}<span class="badge info auto-report-badge"><Icon name="sparkles" size={14} />Автопроверка</span>{/if}
  </div>
{/snippet}

{#snippet reportHistory(item: Participation)}
  {#if item.review_history?.length}
    <details class="report-history" open>
      <summary>История проверки</summary>
      <ul>
        {#each item.review_history as entry (entry.id)}
          <li>
            <strong class="badge {verificationTone(entry.action)}">{entry.action === 'APPROVED' ? 'Принято' : entry.action === 'REJECTED' ? 'Отклонено' : 'Запрошено исправление'}{entry.automatic ? ' автоматически' : ''}</strong>
            <small class="subtle">{dateFormat.format(entry.created_at * 1000)}</small>
            {#if entry.comment}<p>{entry.comment}</p>{/if}
            {#if entry.automatic && entry.report_id && entry.report_id !== item.report_id}
              <ReportVerification reportID={entry.report_id} status="DONE" load={loadReportAudit} />
            {/if}
          </li>
        {/each}
      </ul>
    </details>
  {/if}
{/snippet}

{#snippet accountsMenu()}
  {#if me && me.role !== 'moderator'}
    <Notifications {inbox} openTask={openNotice} mark={markNotice} markAll={() => markNotice()}
      openAll={() => navigate('notifications')} />
  {/if}
  {#if me && page !== 'accounts'}
    <button class="demo-switch" aria-label="Сменить демонстрационный аккаунт" disabled={busy} onclick={() => navigate('accounts')}>
      {me.name}
    </button>
  {/if}

{/snippet}

<Shell role={me?.role} page={organizerTaskScreens.includes(page) ? 'tasks' : page === 'task' ? taskOrigin === 'calendar' ? 'calendar' : taskOrigin === 'profile' ? 'profile' : 'catalog' : page === 'review' ? 'queue' : page === 'report-review' ? 'reports' : ['leaderboard', 'achievements', 'districts', 'contribution'].includes(page) ? 'profile' : page} {busy} nav={me ? roleNav[me.role] : []} {navigate} accounts={accountsMenu}>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if toast}<div class="toast" role="status">{toast}</div>{/if}
  {#if !me || page === 'accounts'}
    {#if me}<div class="subpage-toolbar"><BackButton back={goBack} /></div>{/if}
    <div class="page-heading"><h1>Выбор демо-аккаунта</h1></div>
    <AccountPicker {accounts} current={me?.id} {busy} choose={selectAccount} />
  {:else if page === 'impact'}
    <div class="page-heading">
      <div><h1>Город меняется</h1><p>Результаты завершённых городских заданий</p></div>
    </div>
    {#if feed?.summary}
      <div class="stats impact-stats">
        <div class="card stat"><strong>{feed.summary.participants}</strong><span>Участников</span></div>
        <div class="card stat"><strong>{feed.summary.posts}</strong><span>Опубликовано итогов</span></div>
        <div class="card stat"><strong>{formatDuration(feed.summary.time_seconds)}</strong><span>Подтверждённое время</span></div>
      </div>
    {/if}
    <div class="panel queue-filters feed-filters">
      <label>Категория
        <select aria-label="Категория" value={impactCategory} onchange={(e) => { impactCategory = e.currentTarget.value; filterImpact(); }} disabled={busy}>
          <option value="">Все категории</option>
          {#each feed?.categories ?? [] as item (item)}<option value={item}>{item}</option>{/each}
        </select>
      </label>
      <label>Район
        <select aria-label="Район" value={impactDistrict} onchange={(e) => { impactDistrict = e.currentTarget.value; filterImpact(); }} disabled={busy}>
          <option value="">Все районы</option>
          {#each [...districts].sort((a,b) => a.name.localeCompare(b.name, 'ru')) as item (item.code)}
            <option value={item.code}>{item.name}</option>
          {/each}
        </select>
      </label>
    </div>
    <ImpactFeed {feed} {busy} react={reactToImpact} loadNext={moreImpact} />
  {:else if page === 'notifications'}
    <div class="subpage-toolbar"><BackButton back={goBack} /></div>
    <div class="page-heading"><h1>Уведомления</h1></div>
    <Notifications {inbox} full openTask={openNotice} mark={markNotice} markAll={() => markNotice()} loadMore={moreNotices} />
  {:else if me.role === 'organizer'}
    {#if ['create', 'reports', 'report-review', ...organizerTaskScreens].includes(page)}
      <div class="subpage-toolbar"><BackButton back={page === 'event-results' ? returnFromResults : goBack} /></div>
    {/if}
    <div class="page-heading">
      <div><h1>{page === 'overview' ? 'Кабинет организатора' : editing && page === 'create' ? 'Редактирование задания' : page === 'organizer-task' && organizerDetail ? organizerDetail.task.title : pageTitles[page]}</h1>
        {#if page === 'overview'}<p>{me.organization || me.name} · задания и отчёты</p>{/if}
      </div>
      {#if page === 'overview' || page === 'tasks'}
        <button class="primary" onclick={() => navigate('create')}>Создать задание</button>
      {/if}
    </div>
    {#if page === 'overview'}
      <div class="stats">
        <div class="card stat"><strong>{tasks.filter((task) => task.status === 'PUBLISHED' && task.ends_at > nowSeconds).length}</strong><span>Активных заданий</span></div>
        <div class="card stat"><strong>{organizerResidents}</strong><span>Участников</span></div>
        <div class="card stat"><strong>{reviewReports}</strong><span>Отчётов на проверке</span></div>
        <div class="card stat"><strong>{pendingTasks.length}</strong><span>Заявок на модерации</span></div>
        <div class="card stat"><strong>{tasks.filter((task) => ['CHANGES_REQUESTED', 'REJECTED'].includes(task.status)).length}</strong><span>Требуют доработки</span></div>
      </div>
      {#if tasks.some((task) => ['CHANGES_REQUESTED', 'REJECTED'].includes(task.status))}
        <section class="stack returned-tasks">
          <h2>Возвращённые заявки</h2>
          {#each tasks.filter((task) => ['CHANGES_REQUESTED', 'REJECTED'].includes(task.status)) as task (task.id)}
            <article><h3>{task.title}</h3>
              {#if task.decision?.reason}<p>{task.decision.reason}</p>{/if}
              <button onclick={() => edit(task)} disabled={busy}>Исправить заявку</button>
            </article>
          {/each}
        </section>
      {/if}
    {/if}
    {#if page === 'overview' && organizerActivity.length}
      <section class="panel organizer-activity">
        <h2>Недавняя активность</h2>
        <ul>{#each organizerActivity as item (item.id)}
          <li><strong>{item.resident_name ?? 'Участник'}</strong> · {item.task_title}
            <small class="subtle">{item.report_at ? dateFormat.format(item.report_at * 1000) : ''}</small>
          </li>
        {/each}</ul>
      </section>
    {/if}
    {#if page === 'create'}
    <section>
      <form class="editor" onsubmit={(e) => { e.preventDefault(); void run(saveTask); }}>
        <div class="builder-fields">
        <fieldset>
          <legend>Основная информация и категория</legend>

        <label><span>Название <RequiredMark /></span> <input bind:value={title} required aria-required="true" /></label>
        <label><span>Заказчик {#if !editing || customerRequired}<RequiredMark />{/if}</span>
          <input bind:value={customer} maxlength="300" required={!editing || customerRequired} aria-required={!editing || customerRequired}
            placeholder="Например, Комитет по благоустройству Казани" />
        </label>
        <label><span>Условия <RequiredMark /></span> <textarea bind:value={description} required aria-required="true"></textarea></label>
        <label><span>Категория <RequiredMark /></span>
          <select value={category} required aria-required="true" onchange={(e) => {
            category = e.currentTarget.value;
            formWorkTypes = retainCompatible(formWorkTypes, workTypes, category);
          }}>
            {#each formCategories as kind (kind)}<option value={kind}>{kind}</option>{/each}
          </select>
        </label>
        <WorkTypePicker types={workTypes} {category} bind:selected={formWorkTypes} required />
        <label><span>Баллы <RequiredMark /></span> <input type="number" min="1" max="10000" bind:value={points} required aria-required="true" /></label>
        </fieldset>
        <fieldset>
          <legend>Дата, место и условия участия</legend>
        <label><span>Место <RequiredMark /></span> <input bind:value={location} required aria-required="true" /></label>
        <label>Район задания
          <select bind:value={district}>
            <option value="">Не указан</option>
            {#each [...districts].sort((a, b) => a.name.localeCompare(b.name, 'ru')) as item (item.code)}
              <option value={item.code}>{item.name}</option>
            {/each}
          </select>
        </label>
        <ScheduleFields bind:start bind:end bind:schedule bind:deadline />
        {#if schedule === 'untimed'}
          <label>Ожидаемое время выполнения, мин
            <input type="number" min="1" step="1" bind:value={expectedMinutes} />
          </label>
        {/if}
        <CapacityField bind:capacity />
        </fieldset>
        <fieldset>
          <legend>Конструктор подтверждения</legend>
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
        {#if includesReport}
          <label><span><input type="checkbox" bind:checked={reportPhotosRequired} /> Требовать фотографии в текстовом отчёте</span></label>
        {/if}
        {#if includesPhoto}
          <fieldset>
            <legend>Фотографии</legend>
            <label><span><input type="checkbox" bind:checked={photoRequired} /> Фотографии обязательны</span></label>
            <label><span>Минимум фотографий <RequiredMark /></span> <input type="number" min={photoRequired ? 1 : 0} max={photoMax ?? 5} bind:value={photoMin} required aria-required="true" /></label>
            <label><span>Максимум фотографий <RequiredMark /></span> <input type="number" min={Math.max(1, photoMin ?? 0)} max="5" bind:value={photoMax} required aria-required="true" /></label>
            <label>Требования к фотографиям <textarea bind:value={photoRequirements} maxlength="650" placeholder="Например, приложите фотографии участка до и после уборки"></textarea></label>
          </fieldset>
        {/if}
        {#if method === 'survey' || additionalMethods.includes('survey')}
          <label><span>Вопрос <RequiredMark /></span> <input bind:value={question} required aria-required="true" /></label>
          <label><span>Варианты ответа, по одному на строку <RequiredMark /></span> <textarea bind:value={options} required aria-required="true"></textarea></label>
        {/if}
        </fieldset>
        <ReportVerificationSettings bind:settings={reportSettings} hasPhoto={includesPhoto || (includesReport && reportPhotosRequired)}
          requirePhotoCriteria={(includesPhoto && photoRequired) || (includesReport && reportPhotosRequired)} />
        <aside class="inset builder-preview" aria-label="Предварительный просмотр">
          <h2>Предварительный просмотр</h2>
          <h3>{title || 'Название задания'}</h3>
          <p>Заказчик: {customer.trim() || 'Не указан'}</p>
          <p>{category}{location ? ` · ${location}` : ''}</p>
          <p class="points">+{points ?? 0} баллов</p>
          <ol>{#each [method, ...additionalMethods] as kind (kind)}<li>{methodNames[kind]}</li>{/each}</ol>
        </aside>
        </div>
        <div class="actions">
          <button class="primary" disabled={busy}>Сохранить</button>
        </div>
      </form>
    </section>
    {:else if page === 'event-results'}
      {#if detailError}
        <p class="inset" role="alert">{detailError}</p>
      {:else if organizerDetail}
        {@const task = organizerDetail.task}
        {#if task.status === 'COMPLETED'}
          <section class="stack" aria-label="Итоги задания">
            <dl class="panel event-results-facts" aria-label="Данные мероприятия">
              <div><dt>Мероприятие</dt><dd>{task.title}</dd></div>
              <div><dt>Категория</dt><dd><span class="badge teal">{task.category}</span></dd></div>
              <div><dt>Дата проведения</dt><dd>{eventPeriod(task)}</dd></div>
              <div><dt>Подтверждённые участники</dt><dd>{organizerDetail.confirmed_participants}</dd></div>
            </dl>
            <div class="actions"><CompletionBadges published={task.impact_published} /></div>
            {#if task.impact_published}
              {#if resultPost}<ImpactFeed feed={{ posts: [resultPost] }} {busy} react={reactToImpact} loadNext={moreImpact} />
              {:else}<p class="subtle" role="status">Загружаем публикацию…</p>{/if}
            {:else}
              {#key task.id}<ImpactComposer {task} {busy} publish={publishImpact} />{/key}
            {/if}
          </section>
        {:else}
          <p class="inset">Итоги можно опубликовать после завершения задания.</p>
        {/if}
      {:else}
        <p class="inset" role="status">Загружаем задание…</p>
      {/if}
    {:else if page === 'organizer-task'}
      {#if organizerDetail}
        {@const task = organizerDetail.task}
        <div class="task-detail-layout">
          <div class="stack">
            <article>
              <div class="card-top">
                <span class="badge teal">{task.category}</span>
                <div class="actions">
                  {@render taskStatus(task)}
                </div>
              </div>
              <p><strong>Заказчик:</strong> {task.customer || 'Не указан'}</p>
              <p class="task-description">{task.description}</p>
              <p class="metadata"><Icon name="pin" size={16} />{task.location}</p>
              <p class="metadata"><Icon name="calendar" size={16} />{eventPeriod(task)}</p>
              <p class="points">+{task.points} баллов</p>
              {@render taskWorkAndSeats(task)}
              {#if task.steps.some((step) => isMethod(step.type))}
                <h3>Способы подтверждения</h3>
                <ol>{#each task.steps.filter((step) => isMethod(step.type)) as step (step.id)}<li>{methodNames[step.type]}</li>{/each}</ol>
              {/if}
              {#if task.status === 'REJECTED'}<p class="subtle">Заявку можно исправить и отправить повторно.</p>{/if}
              <div class="actions card-actions">
              {#if ['DRAFT', 'CHANGES_REQUESTED', 'REJECTED'].includes(task.status)}
                <button onclick={() => edit(task)} disabled={busy}>Редактировать</button>
              {/if}
              {#if task.status === 'DRAFT'}
                <button onclick={() => run(() => api(`/tasks/${task.id}/submit`, 'POST', { version_id: task.version_id }))} disabled={busy}>Отправить на модерацию</button>
              {/if}
              {#if ['PUBLISHED', 'COMPLETED', 'CANCELLED'].includes(task.status)}
                <button onclick={() => run(async () => { selected = task.id; reason = ''; reportFilter = 'all'; navigate('reports'); })} disabled={busy}>Открыть отчёты</button>
              {/if}
              {#if task.status === 'PUBLISHED'}
                {#if (task.report_due_at || task.ends_at) <= nowSeconds}
                  <button onclick={() => run(() => api(`/organizer/tasks/${task.id}/complete`, 'POST', { version_id: task.version_id }))}
                    disabled={busy} title="Сначала разберите отчёты, ожидающие проверки">Завершить задание</button>
                {:else if task.ends_at <= nowSeconds && task.report_due_at}
                  <span class="subtle">Отчёты принимаются до {dateFormat.format(task.report_due_at * 1000)}</span>
                {/if}
              {:else if task.status === 'COMPLETED'}
                <a class="action-link" class:primary={!task.impact_published}
                  href={`#event-results/${task.id}`}>{task.impact_published ? 'Посмотреть итоги' : 'Опубликовать итоги'}</a>
              {/if}
              </div>
            </article>
            <article aria-labelledby="organizer-decisions">
              <h2 id="organizer-decisions">История проверки и комментарии модератора</h2>
              <ul class="organizer-detail-list">
                {#each organizerDetail.history as decision}
                  <li>
                    <strong>{labels[decision.outcome] ?? decision.outcome}</strong>
                    <small class="subtle">Редакция {decision.revision} · {dateFormat.format(decision.created_at * 1000)}</small>
                    {#if decision.reason}<p>{decision.reason}</p>{/if}
                  </li>
                {:else}
                  <li class="subtle">Решений по заявке пока нет.</li>
                {/each}
              </ul>
            </article>
          </div>
          <article aria-labelledby="organizer-participants">
            <h2 id="organizer-participants">Участники</h2>
            <ul class="organizer-detail-list">
              {#each organizerParticipants as item (item.id)}
                <li><strong>{item.resident_name || 'Участник'}</strong>
                  <span class="badge">{labels[item.status] ?? item.status}</span>
                  {#if item.report_id}
                    <a class="action-link" href={`#report-review/${item.report_id}`}>Открыть отчёт</a>
                  {/if}
                  {#if task.status === 'PUBLISHED' && ['IN_PROGRESS', 'CHANGES_REQUESTED', 'REWARDED'].includes(item.status)}
                    <button onclick={() => exitParticipation(item, 'exclude')} disabled={busy}>Исключить участника</button>
                  {/if}
                </li>
              {:else}
                <li class="subtle">Участников пока нет.</li>
              {/each}
            </ul>
          </article>
        </div>
      {:else}
        <p class="inset" role={detailError ? 'alert' : 'status'}>{detailError || 'Загружаем задание…'}</p>
      {/if}
    {:else if page === 'overview' || page === 'tasks'}
      <section class="stack">
        {#if page === 'overview'}<div class="page-heading"><h2>Недавние задания</h2><button onclick={() => navigate('tasks')}>Все задания</button></div>{/if}
        {#each (page === 'overview' ? tasks.filter((task) => task.status !== 'CHANGES_REQUESTED').slice(0, 6) : tasks) as task (task.id)}
          <TaskLink id={`organizer-task-${task.id}`} href={`#organizer-task/${task.id}`}>
            <div class="card-top">
              <h3>{task.title}</h3>
              <div class="actions">
                {@render taskStatus(task)}
              </div>
            </div>
            <p class="metadata"><Icon name="pin" size={16} />{task.location} · {task.points} баллов</p>
            {@render taskWorkAndSeats(task)}
          </TaskLink>
        {:else}
          <p class="inset">Вы ещё не создали заданий.</p>
        {/each}
      </section>
    {/if}
    {#if page === 'reports'}
      <section class="panel queue-filters" aria-label="Фильтры отчётов">
        <label>Задание
          <select aria-label="Задание" value={selected ?? ''} onchange={(e) => { selected = Number(e.currentTarget.value) || undefined; }}>
            <option value="">Все мои задания</option>
            {#each tasks.filter((task) => ['PUBLISHED', 'COMPLETED', 'CANCELLED'].includes(task.status)) as task (task.id)}
              <option value={task.id}>{task.title}</option>
            {/each}
          </select>
        </label>
        <label>Статус проверки
          <select aria-label="Статус проверки" bind:value={reportFilter}>
            <option value="all">Все статусы</option>
            <option value="PENDING_REVIEW">Ожидает проверки</option>
            <option value="CHANGES_REQUESTED">На доработке</option>
            <option value="REWARDED">Подтверждено</option>
            <option value="REJECTED">Отклонено</option>
            <option value="EXCLUDED">Исключены</option>
            <option value="WITHDRAWN">Участие отменено</option>
          </select>
        </label>
        <label>Способ проверки
          <select aria-label="Способ проверки" bind:value={reportMethod}>
            <option value="all">Все способы проверки</option>
            <option value="completed">Проверены автоматически</option>
            <option value="none">Без автопроверки</option>
            <option value="handoff">Переданы агентами организатору</option>
            <option value="approved">Приняты автоматически</option>
            <option value="rejected">Отклонены автоматически</option>
            <option value="running">Автопроверка выполняется</option>
            <option value="failed">Ошибка автопроверки</option>
          </select>
        </label>
      </section>
      <section class="stack report-queue">
        <h2>Отчёты участников</h2>
        {#each visibleReports as item (item.report_id)}
          {@const verificationLabel = reportVerificationLabel(item.report_verification_status, item.report_verification_outcome)}
          <TaskLink class="report-card" id={`report-card-${item.report_id}`} href={`#report-review/${item.report_id}`}>
            <div class="report-card-heading">
              <div><h3>{item.resident_name ?? 'Участник'}</h3><p class="metadata">{item.task_title}</p></div>
              {@render reportPills(item)}
            </div>
            {#if item.report_at}<p class="metadata">{dateFormat.format(item.report_at * 1000)}</p>{/if}
            {#if item.preview}<p class="report-preview">{item.preview}</p>{/if}
            {#if item.agent_recommendation && !item.automatic_decision}
              <p class="metadata">{agentSummary[item.agent_recommendation]}{item.status === 'PENDING_REVIEW' ? ' · Решение за организатором' : ''}</p>
            {:else if verificationLabel && !item.agent_recommendation && item.report_verification_status !== 'DONE'}
              <p class="metadata">{verificationLabel}</p>
            {/if}
          </TaskLink>
        {:else}
          <p class="inset">Подходящих отчётов пока нет.</p>
        {/each}
      </section>
    {/if}
    {#if page === 'report-review'}
      {#if reportDetail}
        {@const item = reportDetail}
        <section class="stack report-review">
          <article>
            <div class="report-card-heading">
              <div><h2>{item.resident_name ?? 'Участник'}</h2><p class="metadata">{item.task_title}</p></div>
              {@render reportPills(item)}
            </div>
            <p class="metadata">{dateFormat.format((item.report_at ?? 0) * 1000)}</p>
          </article>
          <article>
            <h2>Условия выполнения</h2>
            <p class="report-copy">{item.conditions}</p>
            {#if item.step}<p class="subtle">{methodNames[item.step.type]}{item.step.photo_requirements ? ' · ' + item.step.photo_requirements : ''}</p>{/if}
          </article>
          <article>
            <h2>Содержание отчёта</h2>
            {#if item.report}<p class="report-copy">{item.report}</p>
            {:else if item.step?.type === 'manual'}<p>Запрос ручного подтверждения</p>{/if}
            {#if item.attachment_ids.length}
              <div class="report-photos">
                {#each item.attachment_ids as id, i (id)}
                  <a href={`/api/v1/attachments/${id}`} target="_blank" rel="noreferrer">
                    <img width="112" height="90" loading="lazy" src={`/api/v1/attachments/${id}`} alt={`Фото к подтверждению ${i+1}`} />
                  </a>
                {/each}
              </div>
            {/if}
            {#if item.survey_answers?.length}
              <h3>Ответы на опрос</h3>
              <dl>{#each item.survey_answers as answer}<dt>{answer.question}</dt><dd>{answer.answer}</dd>{/each}</dl>
            {/if}
          </article>
          {#if item.report_id && (item.settings?.enabled || item.report_verification_status)}
            {#key item.report_id}
              <ReportVerification expanded reportID={item.report_id} status={item.report_verification_status}
                recommendation={item.agent_recommendation} outcome={item.report_verification_outcome} settings={item.settings} load={loadReportAudit} />
            {/key}
          {/if}
          {#if item.review_history?.length}
            <article>{@render reportHistory(item)}</article>
          {/if}
          {#if item.status === 'PENDING_REVIEW' && item.task_status !== 'CANCELLED'}
            <article>
              <label>Комментарий
                <textarea rows="2" maxlength="500" placeholder="Добавьте комментарий при необходимости"
                  bind:value={reportComments[item.report_id ?? item.id]}></textarea>
              </label>
              <div class="card-actions actions">
                <button class="primary" onclick={() => reviewReport(item, 'approve')} disabled={busy}>Принять</button>
                <button onclick={() => reviewReport(item, 'reject')} disabled={busy}>Отклонить</button>
                <button onclick={() => exitParticipation(item, 'exclude')} disabled={busy}>Исключить участника</button>
              </div>
            </article>
          {:else if item.review_result !== 'APPROVED' && item.task_status === 'PUBLISHED' && ['IN_PROGRESS', 'CHANGES_REQUESTED'].includes(item.status)}
            <div class="actions"><button onclick={() => exitParticipation(item, 'exclude')} disabled={busy}>Исключить участника</button></div>
          {/if}
        </section>
      {:else if reportDetailError}
        <p class="inset" role="alert">{reportDetailError}</p>
      {:else}
        <p class="inset" role="status">Загружаем отчёт…</p>
      {/if}
    {/if}
  {:else if me.role === 'moderator'}
    {#if page === 'review'}
      <div class="review-toolbar">
        <BackButton back={returnToQueue} />
        {#if activeReviewTask}
          {@const task = activeReviewTask}
          <details class="review-menu" bind:open={reviewMenuOpen}>
            <summary aria-label="Настройки" title="Настройки"><Icon name="ellipsis" size={20} /></summary>
            <div class="panel">
              <button disabled={busy || !canEditEvent(task)}
                onclick={() => { editingEvent = task.version_id; reviewMenuOpen = false; }}>Изменить мероприятие</button>
              <button disabled={busy || !canTrust(task)} onclick={() => { reviewMenuOpen = false; trust(task); }}>
                {task.reference_trusted ? 'Отозвать доверие' : 'Доверять как образцу'}
              </button>
            </div>
          </details>
        {/if}
      </div>
    {/if}
    <div class="page-heading">
      <div><h1>{page === 'overview' ? 'Кабинет модератора' : pageTitles[page]}</h1>
        {#if page === 'overview'}<p>{me.name} · решения по заявкам организаторов</p>{/if}
      </div>
      {#if page === 'overview'}<button class="primary" onclick={() => navigate('queue')}>Открыть очередь</button>{/if}
    </div>
    {#if page === 'overview' && reviewStats}
      <ModerationOverview stats={reviewStats} total={tasks.length} waiting={pendingTasks.length}
        unavailable={tasks.filter((task) => task.status === 'HUMAN_REVIEW' && task.review_status === 'FAILED').length}
        open={() => navigate('queue')} />
    {/if}
    <section class="stack">
      {#if page === 'settings'}
      {#if reviewConfig}
        <form class="settings-grid" onsubmit={(e) => { e.preventDefault(); void run(saveReviewConfig); }}>
          <section class="panel settings-global">
            <h2>Глобальные пороги и правила</h2>
            <p class="subtle">Сходство и оценки агентов учитываются вместе с правилами и доказательствами. Решение принимает Decision Engine.</p>
            <div class="setting-row">
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.semantic_auto_enabled} /> Семантическое автосогласование (L1)</span></label>
          <SettingSlider label="Порог сходства" value={reviewConfig.global.semantic_approve_threshold} disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.semantic_approve_threshold = value; }} />
            </div>
            <div class="setting-row">
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.agent_auto_approve_enabled} /> Автосогласование по рекомендациям агентов (L2)</span></label>
          <SettingSlider label="Порог доказательств для согласования" value={reviewConfig.global.agent_approve_threshold} disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.agent_approve_threshold = value; }} />
            </div>
            <div class="setting-row">
          <label><span><input type="checkbox" bind:checked={reviewConfig.global.agent_auto_reject_enabled} /> Автоотклонение по подтверждённому правилу (L2)</span></label>
          <SettingSlider label="Порог доказательств для отклонения" value={reviewConfig.global.agent_reject_threshold} disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.agent_reject_threshold = value; }} />
            </div>
            <div class="setting-row">
              <h3>Выборочный аудит</h3>
          <SettingSlider label="Доля аудита" value={reviewConfig.global.post_approval_audit_rate} step={0.01} percent disabled={busy}
            onvalue={(value) => { if (reviewConfig) reviewConfig.global.post_approval_audit_rate = value; }} />
            </div>
            <div class="actions"><button class="primary" disabled={busy}>Сохранить настройки</button></div>
          </section>
          <section class="panel settings-categories">
            <h2>Пороги по категориям</h2>
            {#if Object.keys(reviewConfig.categories).length}
              <div class="chips" aria-label="Настроенные категории">
                {#each Object.keys(reviewConfig.categories).sort() as kind (kind)}
                  <button type="button" aria-pressed={kind === overrideCategory} onclick={() => { overrideCategory = kind; loadOverride(); }}>{kind}</button>
                {/each}
              </div>
            {/if}
          <label>Категория <input bind:value={overrideCategory} onchange={loadOverride} list="moderation-categories" /></label>
          <datalist id="moderation-categories">{#each taskCategories as kind (kind)}<option value={kind}></option>{/each}</datalist>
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
          </section>
        </form>
      {:else}
        <button onclick={() => run(async () => { reviewConfig = await api('/moderation/settings'); loadOverride(); })} disabled={busy}>Загрузить настройки</button>
      {/if}
      {:else if page === 'review'}
        {#if activeReviewTask}
        {@const task = activeReviewTask}
        <div class="review-layout">
          <div class="stack">
            <article>
              <div class="actions">
                <span class="badge">{task.category}</span>
                {#if task.status === 'COMPLETED'}
                  <CompletionBadges published={task.impact_published} />
                {/if}
              </div>
              <h2>{task.title}</h2>
              {#if reviewRun?.author.name}
                <p class="metadata review-author">
                  <span class="metadata"><Icon name="user" size={16} />
                    <span>Автор задания: <strong>{reviewRun.author.name}</strong></span>
                  </span>
                  {#if reviewRun.author.organization}
                    <span>Организация: <strong>{reviewRun.author.organization}</strong></span>
                  {/if}
                </p>
              {/if}
              <p class="metadata"><strong>Заказчик:</strong> {task.customer || 'Не указан'}</p>
              {#if task.report_verification?.enabled}
                <h3>Автоматическая проверка отчётов</h3>
                <p class="subtle">{task.report_verification.mode === 'recommend' ? 'Рекомендации организатору' : 'Автоматическое принятие при выполнении условий'}</p>
                <ul>{#each task.report_verification.criteria as criterion}<li>{criterion.text}{criterion.value ? ` · ${criterion.value}` : ''}</li>{/each}</ul>
              {/if}
              <p>{task.description}</p>
              <p class="metadata"><Icon name="pin" size={16} />{task.location}</p>
              <p>{eventPeriod(task)}</p>
              <p class="points">+{task.points} баллов</p>
              {@render taskWorkAndSeats(task)}
              <h3>Подтверждение участия</h3>
              <ol>{#each task.steps.filter((step) => isMethod(step.type)) as step (step.id)}<li>{methodNames[step.type]}{step.photo_required ? ' с обязательным фото' : ''}</li>{/each}</ol>
            </article>
            {#if editingEvent === task.version_id && canEditEvent(task)}
              <article>
                {#key task.version_id}
                  <EventEditor {task} {busy} close={() => { editingEvent = undefined; }} save={(input) => run(async () => {
                    await api(`/moderation/tasks/${task.id}/event`, 'PATCH', input);
                    editingEvent = undefined;
                    showToast('Изменения опубликованы');
                  })} />
                {/key}
              </article>
            {/if}
          </div>
          {#if reviewRun?.version_id === task.version_id}
            {#snippet moderationActions()}
            {#if pendingStatuses.includes(task.status) || task.status === 'PUBLISHED' || task.decision?.audit_pending}
              <div class="decision-actions">
                <h3>Решение модератора</h3>
                <label>Комментарий <textarea bind:value={reason} placeholder={pendingStatuses.includes(task.status) ? 'Необязательно' : 'Обязателен для аудита или отмены'}></textarea></label>
                <div class="actions">
                  {#if pendingStatuses.includes(task.status)}
                    {#each [['approve', 'Принять'], ['reject', 'Отклонить']].filter(([action]) => action !== 'approve' || task.decision?.rule_id !== 'DEMO_PROHIBITED_CATEGORY') as [action, label]}
                      <button class:primary={action === 'approve'} onclick={() => decideTask(task, 'decision', action)} disabled={busy}>{label}</button>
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
              </div>
            {/if}
            {/snippet}
            <ReviewPanel run={reviewRun} stateLabel={verificationStatus(task)} actions={moderationActions} />
          {:else}
            <p class="inset">Загружаем результаты проверки.</p>
          {/if}
        </div>
        {:else}
          <p class="inset">{busy ? 'Загружаем задание.' : 'Заявка не найдена в очереди модерации.'}</p>
        {/if}
      {:else}
        {#if page === 'overview'}<h2>Заявки организаторов</h2>{/if}
        {#if page === 'queue'}
          <div class="panel queue-filters" aria-label="Фильтры очереди">
            <label>Категория
              <select bind:value={queueCategory}>
                <option value="">Все категории</option>
                {#each taskCategories as kind (kind)}<option value={kind}>{kind}</option>{/each}
              </select>
            </label>
            <label>Статус
              <select bind:value={queueFilter}>
                {#each [['all','Все текущие'],['pending','На проверке'],['published','Опубликованы'],['changes','На доработке'],['rejected','Отклонены'],['history','Исторические']] as [filter,label]}
                  <option value={filter}>{label}</option>
                {/each}
              </select>
            </label>
            <label>Рекомендация Risk Agent
              <select bind:value={queueRisk}>
                <option value="">Любая рекомендация</option>
                <option value="APPROVE">Согласовать</option>
                <option value="REVIEW">Проверить вручную</option>
                <option value="REJECT">Отклонить</option>
                <option value="none">Рекомендации нет</option>
              </select>
            </label>
          </div>
          <div class="queue-columns" aria-hidden="true">
            <span>Задание</span><span>Организатор</span><span>Категория</span><span>Статус проверки</span>
          </div>
        {/if}
        {#each (page === 'overview' ? tasks.filter((task) => task.status !== 'COMPLETED').slice(0, 5) : moderationTasks) as task (task.id)}
          {@const preview = page === 'queue' ? taskPreview(task.description) : ''}
          <TaskLink class={page === 'queue' ? 'queue-item queue-row' : 'queue-item'}
            id={`queue-task-${task.id}`} href={`#review/${task.id}`}>
            <div>
              <h3>{task.title}</h3>
              {#if preview}<p class="subtle queue-description">{preview}</p>{/if}
              <p class="metadata">{task.location} · {task.points} баллов</p>
              {#if page === 'overview' && task.decision?.reason}<p class="subtle">{task.decision.reason}</p>{/if}
            </div>
            {#if page === 'queue'}
              <span class="queue-organizer">{task.organizer_name ?? '—'}</span>
              <span><span class="badge">{task.category}</span></span>
            {/if}
            <div class="actions">
              {@render taskStatus(task)}
            </div>
          </TaskLink>
        {:else}
          <p class="inset">Заявок в этой категории статусов пока нет.</p>
        {/each}
      {/if}
    </section>
  {:else}
    {#if page in backTargets}<div class="subpage-toolbar"><BackButton back={goBack} /></div>{/if}
    <div class="page-heading"><h1>{page === 'home' ? 'Мой вклад' : page === 'task' && detailTask ? detailTask.title : pageTitles[page]}</h1>
      {#if page === 'rewards'}<span class="badge teal">Баланс · {balance} баллов</span>{/if}
      {#if page === 'catalog'}<span class="badge" aria-live="polite">Заданий: {visibleResidentTasks.length}</span>{/if}
    </div>
    {#if page === 'home' && contribution}
      <Contribution stats={contribution} name={me.name} district={me.district} rank={board?.place} compact details={() => navigate('contribution')} rewards={() => navigate('rewards')}
        leaders={() => navigate('leaderboard')} achievements={() => navigate('achievements')} />
      <section>
        <div class="page-heading"><h2>Мои ближайшие мероприятия</h2><button onclick={() => navigate('calendar')}>Открыть календарь</button></div>
        {#if upcoming.length}
          <div class="stack">
          {#each upcoming as event (event.id)}
            <TaskLink href={`#task/${event.id}`}><h3>{event.title}</h3>
              <p class="metadata">{eventPeriod(event)} · {event.location}</p>
            </TaskLink>
          {/each}
          </div>
        {:else}
          <p class="inset">Предстоящих записей пока нет.</p>
        {/if}
      </section>
    {/if}
    {#if page === 'profile'}
      <ResidentProfile account={me} {balance} {events} {redemptions} {rewards} history={pointHistory} {labels} {busy}
        open={openResidentTask} more={morePoints} contribution={() => navigate('contribution')} />
    {:else if page === 'calendar'}
      <Calendar {labels} categories={availableCategories} {workTypes} load={loadCalendar}
        bind:selected={calendarDate} bind:view={calendarView} bind:mine={calendarPersonal} bind:category={calendarCategory} bind:selectedTypes={calendarWorkTypes} />
    {:else if page === 'task' && detailTask}
      {@const task = detailTask}
      {@const participation = participations.find((item) => item.task_id === task.id)}
      {@const active = participation && ['IN_PROGRESS', 'CHANGES_REQUESTED'].includes(participation.status)}
      <div class="task-detail-layout">
        <article class="task-detail">
          <div class="actions">
            <span class="badge teal">{task.category}</span>
            {#if task.status === 'COMPLETED'}
              <CompletionBadges published={task.impact_published} />
            {/if}
          </div>
          <dl class="task-parties">
            <div><dt>Заказчик</dt><dd>{task.customer || 'Не указан'}</dd></div>
            <div><dt>Организатор</dt><dd>{task.organizer_person || 'Не указан'}</dd></div>
            {#if task.organizer_organization && task.organizer_organization.trim().toLocaleLowerCase('ru') !== task.customer?.trim().toLocaleLowerCase('ru')}
              <div><dt>Организация организатора</dt><dd>{task.organizer_organization}</dd></div>
            {/if}
          </dl>
          <h2>Условия выполнения</h2>
          <p class="task-description">{task.description}</p>
          <p class="metadata"><Icon name="pin" size={16} />{task.location}</p>
          <p class="metadata"><Icon name="calendar" size={16} />{eventPeriod(task)}</p>
          {@render taskWorkAndSeats(task)}
          {#if task.report_due_at}<p class="subtle">Отчёт до {dateFormat.format(task.report_due_at * 1000)}</p>{/if}
          {#if task.steps.some((step) => isMethod(step.type))}
            <div class="inset task-steps">
              <h3>Способы подтверждения</h3>
              <ol>
                {#each task.steps.filter((step) => isMethod(step.type)) as step (step.id)}
                  <li>{methodNames[step.type]}{participation?.completed_steps.includes(step.id) ? ' · выполнено' : ''}</li>
                {/each}
              </ol>
            </div>
          {/if}
        </article>
        <TaskStartCard {task} participation={participation?.status} now={nowSeconds} {busy}
          supported={isCurrentTask(task)} start={() => enroll(task)} continueTask={focusEvidence} />
        {#if participation && (participation.review_reason || participation.review_result || participation.awarded_points ||
          task.status === 'PUBLISHED' && (active || participation.status === 'PENDING_REVIEW'))}
          <article class="task-evidence" tabindex="-1" bind:this={evidencePanel} aria-labelledby="task-evidence-heading">
            <h2 id="task-evidence-heading">Подтверждение выполнения</h2>
            {#if participation.review_result}
              <p>{participation.review_result === 'APPROVED' ? 'Отчёт принят' :
                participation.review_result === 'REJECTED' ? 'Отчёт отклонён' : 'Отчёт требует исправления'}</p>
            {/if}
            {#if participation.review_reason}<p><strong>Последний комментарий организатора:</strong> {participation.review_reason}</p>{/if}
            {#if participation.awarded_points}<p class="points">Начислено {participation.awarded_points} баллов</p>{/if}
            {#if task.status === 'PUBLISHED' && active && task.starts_at <= nowSeconds && nowSeconds < (task.report_due_at || task.ends_at)}
                {@const step = task.steps.find((candidate) => !participation.completed_steps.includes(candidate.id))}
                {#if step?.type === 'report'}
                  <label><span>Отчёт <RequiredMark /></span> <textarea bind:value={reports[participation.id]} required aria-required="true"></textarea></label>
                  {#if step.photo_required}
                    {#if reports[participation.id]?.trim()}
                      <PhotoEvidence minimum={1} maximum={5} required busy={photoSubmission === participation.id}
                        submit={(files, uploaded) => submitPhotos(participation.id, files, uploaded, reports[participation.id])} />
                    {:else}<p class="subtle">Сначала заполните отчёт.</p>{/if}
                  {:else}
                    <button onclick={() => run(() => api(`/participations/${participation.id}/report`, 'POST', { text: reports[participation.id] }))}
                      disabled={busy || !reports[participation.id]?.trim()}>Отправить отчёт</button>
                  {/if}
                {:else if step?.type === 'photo'}
                  <PhotoEvidence minimum={step.photo_min ?? 0} maximum={step.photo_max ?? 5}
                    required={step.photo_required} instructions={step.photo_requirements} busy={photoSubmission === participation.id}
                    submit={(files, uploaded) => submitPhotos(participation.id, files, uploaded)} />
                {:else if step?.type === 'manual'}
                  <button class="primary" disabled={busy}
                    onclick={() => run(() => api(`/participations/${participation.id}/evidence`, 'POST', { kind: 'manual' }))}>Запросить подтверждение</button>
                {:else if step?.type === 'survey'}
                  <form onsubmit={(e) => {
                    e.preventDefault();
                    const selectedAnswers = Object.fromEntries((step.questions ?? [])
                      .map((item) => [item.id, answers[`${participation.id}:${item.id}`]]));
                    void run(() => api(`/participations/${participation.id}/survey`, 'POST', { answers: selectedAnswers }));
                  }}>
                    {#each step.questions ?? [] as item (item.id)}
                      <label><span>{item.text} <RequiredMark /></span>
                        <select required aria-required="true" bind:value={answers[`${participation.id}:${item.id}`]}>
                          <option value="">Выберите ответ</option>
                          {#each item.options as option (option.id)}<option value={option.id}>{option.text}</option>{/each}
                        </select>
                      </label>
                    {/each}
                    <button disabled={busy}>Отправить ответы</button>
                  </form>
                {:else if step}
                  <p class="subtle">Этот шаг использует архивный способ подтверждения.</p>
                {/if}
            {/if}
            {#if task.status === 'PUBLISHED' && ['IN_PROGRESS', 'PENDING_REVIEW', 'CHANGES_REQUESTED'].includes(participation.status)}
              <button onclick={() => exitParticipation(participation, 'withdraw')} disabled={busy}>Отменить участие</button>
            {/if}
          </article>
        {/if}
      </div>
    {:else if page === 'task'}
      <p class="inset" role={detailError ? 'alert' : 'status'}>{detailError || 'Загружаем задание…'}</p>
    {:else if ['catalog', 'home', 'participation'].includes(page)}
    <section class:catalog-layout={page === 'catalog'}>
      {#if page === 'home'}<div class="page-heading"><h2>Доступные задания</h2><button onclick={() => navigate('catalog')}>Найти задание</button></div>{/if}
      {#if page === 'catalog'}
        <CatalogFilterPanel bind:filters={catalogFilters} categories={availableCategories} {workTypes} {districts} />
      {/if}
      <div>
      {#if page === 'catalog'}
        {#if activeCatalogFilters.length}
          <div class="actions catalog-active" aria-label="Активные фильтры">
            {#each activeCatalogFilters as filter}<span class="badge info">{filter}</span>{/each}
            <button class="status-link" onclick={() => { catalogFilters = emptyCatalogFilters(); }}>Сбросить</button>
          </div>
        {/if}
        {#if catalogBusy}<p class="subtle" role="status">Загружаем задания…</p>{/if}
        {#if catalogError}<p class="error" role="alert">{catalogError}</p>{/if}
      {/if}
      <div class="card-grid">
      {#each visibleResidentTasks as task (task.id)}
        {@const participation = participations.find((item) => item.task_id === task.id)}
        {@const preview = taskPreview(task.description)}
        <TaskLink class="task-card" href={`#task/${task.id}`}>
          <div class="card-top"><span class="badge teal">{task.category}</span><span class="points">+{task.points} баллов</span></div>
          <h3>{task.title}</h3>
          {#if preview}<p class="task-preview">{preview}</p>{/if}
          <p class="metadata"><Icon name="pin" size={16} />{eventPeriod(task)} · {task.location}</p>
          {@render taskWorkAndSeats(task)}
          <div class="actions card-actions task-summary">
            {#if task.status === 'CANCELLED'}
              <span class="badge danger">Мероприятие отменено</span>
            {:else if task.status === 'COMPLETED'}
              <CompletionBadges published={task.impact_published} />
            {:else if participation}
              <span class="badge {participation.status === 'REWARDED' ? 'success' : ''}">{labels[participation.status] ?? participation.status}</span>
            {:else if task.ends_at <= nowSeconds || !isCurrentTask(task)}
              <span class="badge">Запись завершена</span>
            {:else if task.free === 0}
              <span class="badge warning">Все места заняты</span>
            {:else}
              <span class="badge info">Открыта запись</span>
            {/if}
          </div>
        </TaskLink>
      {:else}
        <p class="inset">{page === 'participation' ? 'У вас пока нет участий.' : 'Подходящих заданий пока нет.'}</p>
      {/each}
      </div>
      </div>
    </section>
    {#if page === 'home'}
      <section>
        <div class="page-heading"><h2>Город меняется</h2><button onclick={() => navigate('impact')}>Вся лента</button></div>
        <ImpactFeed feed={feed ? { posts: feed.posts.slice(0, 2) } : undefined} {busy} react={reactToImpact} loadNext={moreImpact} />
      </section>
      <section>
        <div class="page-heading"><h2>Награды</h2><button onclick={() => navigate('rewards')}>В магазин наград</button></div>
        <div class="card-grid">
          {#each rewards.slice(0, 3) as reward (reward.id)}
            <article><h3>{reward.name}</h3><p class="points">{reward.price} баллов</p></article>
          {:else}<p class="inset">Пока нет доступных наград.</p>{/each}
        </div>
      </section>
    {/if}
    {:else if page === 'contribution'}
      {#if contribution}
        <Contribution stats={contribution} name={me.name} district={me.district} rank={board?.place} rewards={() => navigate('rewards')}
          leaders={() => navigate('leaderboard')} achievements={() => navigate('achievements')} />
      {/if}
    {:else if page === 'achievements'}
      {#if contribution}<Achievements items={contribution.achievements} />{/if}
    {:else if page === 'leaderboard'}
      <Leaderboard board={board?.period === rankPeriod ? board : undefined} period={rankPeriod} {busy}
        changePeriod={(next) => { rankPeriod = next; void run(async () => {}); }}
        setOptIn={(enabled) => run(() => api('/me/leaderboard', 'PUT', { enabled }))} />
      <div class="actions">
        <button onclick={() => navigate('districts')}>Рейтинг районов</button>
      </div>
    {:else if page === 'districts'}
      <Districts items={districts} />
    {:else if page === 'rewards'}
      {#if selectedReward}
        <section class="panel reward-receipt" aria-label="Полученная награда">
          <div class="page-heading"><div><h2>Награда получена</h2>
            <p>{rewards.find((reward) => reward.id === selectedReward?.reward_id)?.name}</p></div>
            <button onclick={() => { selectedReward = undefined; }}>Закрыть</button>
          </div>
          <label>Ваш промокод <input readonly value={selectedReward.code} onclick={(e) => e.currentTarget.select()} /></label>
        </section>
      {/if}
      <section>
        <div class="card-grid">
          {#each rewards as reward (reward.id)}
            <article class="reward-card">
              <div class="card-top">
                <span class="reward-icon"><Icon name="gift" size={27} /></span>
                <span class="badge {reward.stock ? 'success' : ''}">{reward.stock ? 'В наличии' : 'Закончились'}</span>
              </div>
              <h3>{reward.name}</h3>
              <div class="card-actions actions task-summary">
                <span class="points">{reward.price} баллов</span>
                <button class="primary" onclick={() => run(() => redeem(reward))}
                  disabled={busy || reward.stock === 0 || balance < reward.price}>Получить промокод</button>
              </div>
              {#if reward.stock && balance < reward.price}<p class="subtle">Не хватает {reward.price - balance} баллов</p>{/if}
            </article>
          {:else}<p class="inset">Наград пока нет.</p>{/each}
        </div>
        <p><button onclick={() => navigate('profile')}>Полученные награды</button></p>
      </section>
    {/if}
  {/if}
</Shell>
