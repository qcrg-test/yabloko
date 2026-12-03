import type { WorkType } from './workTypes';

export type CalendarView = 'day' | 'week' | 'month';
export type Schedule = 'timed' | 'all_day' | 'untimed';

export type CalendarEvent = {
  id: number;
  title: string;
  category: string;
  location: string;
  starts_at: number;
  ends_at: number;
  schedule: Schedule;
  points: number;
  status: string;
  participation?: string;
  impact_published?: boolean;
  available: boolean;
  capacity: number;
  occupied: number;
  work_types?: WorkType[];
};

export const kazanTimeZone = 'Europe/Moscow';
const dayFormat = new Intl.DateTimeFormat('sv-SE', { timeZone: kazanTimeZone, dateStyle: 'short' });
const timeFormat = new Intl.DateTimeFormat('ru-RU', { timeZone: kazanTimeZone, hour: '2-digit', minute: '2-digit' });
const civilFormat = new Intl.DateTimeFormat('sv-SE', { timeZone: kazanTimeZone, dateStyle: 'short', timeStyle: 'medium' });

export function kazanDay(seconds: number) { return dayFormat.format(seconds * 1000); }
export function kazanTime(seconds: number) { return timeFormat.format(seconds * 1000); }
export function kazanInput(seconds: number) { return civilFormat.format(seconds * 1000).replace(' ', 'T'); }

// Contemporary Kazan civil time is UTC+03:00. Date-only inputs represent local midnight.
export function kazanTimestamp(value: string) {
  return Date.parse((value.length === 10 ? value + 'T00:00' : value) + '+03:00') / 1000;
}

export function civilDate(day: string) { return new Date(day + 'T00:00:00Z'); }

export function addDays(day: string, count: number) {
  const date = civilDate(day);
  date.setUTCDate(date.getUTCDate() + count);
  return date.toISOString().slice(0, 10);
}

export function weekStart(day: string) {
  return addDays(day, -((civilDate(day).getUTCDay() + 6) % 7));
}

export function monthStart(day: string, offset = 0) {
  const date = civilDate(day.slice(0, 7) + '-01');
  date.setUTCMonth(date.getUTCMonth() + offset);
  return date.toISOString().slice(0, 10);
}

export function period(day: string, view: CalendarView) {
  if (view === 'day') return { first: day, last: addDays(day, 1) };
  if (view === 'week') {
    const first = weekStart(day);
    return { first, last: addDays(first, 7) };
  }
  return { first: weekStart(monthStart(day)), last: addDays(weekStart(addDays(monthStart(day, 1), -1)), 7) };
}

export function overlaps(event: CalendarEvent, day: string) {
  const start = kazanTimestamp(day);
  const end = kazanTimestamp(addDays(day, 1));
  return event.starts_at < end && event.ends_at > start;
}

export function coversDay(event: CalendarEvent, day: string) {
  return event.starts_at <= kazanTimestamp(day) && event.ends_at >= kazanTimestamp(addDays(day, 1));
}

type Segment = { event: CalendarEvent; start: number; end: number; lane: number; columns: number };

export function placeTimed(events: CalendarEvent[], day: string): Segment[] {
  const midnight = kazanTimestamp(day);
  const midnightNext = kazanTimestamp(addDays(day, 1));
  const pieces = events.filter((event) => event.schedule === 'timed' && overlaps(event, day) && !coversDay(event, day))
    .map((event) => ({
      event, start: Math.max(midnight, event.starts_at), end: Math.min(midnightNext, event.ends_at), lane: 0, columns: 1,
    }))
    .sort((a, b) => a.start - b.start || b.end - a.end || a.event.id - b.event.id);

  // Group intervals connected by overlaps. Each group uses only as many columns as peak concurrency.
  let group: Segment[] = [];
  let laneEnds: number[] = [];
  let groupEnd = 0;
  function finishGroup() {
    for (const piece of group) piece.columns = laneEnds.length;
    group = [];
    laneEnds = [];
  }
  for (const piece of pieces) {
    if (piece.start >= groupEnd) finishGroup();
    const freeLane = laneEnds.findIndex((end) => end <= piece.start);
    piece.lane = freeLane === -1 ? laneEnds.length : freeLane;
    laneEnds[piece.lane] = piece.end;
    group.push(piece);
    groupEnd = Math.max(groupEnd, piece.end);
  }
  finishGroup();
  return pieces;
}

export function scheduleLabel(schedule: Schedule) {
  return schedule === 'all_day' ? 'Весь день' : schedule === 'untimed' ? 'Без фиксированного времени' : '';
}

export function categoryColor(category: string) {
  const name = category.toLowerCase();
  if (name.includes('экол')) return 'teal';
  if (name.includes('спорт')) return 'warning';
  if (name.includes('культур')) return 'blue';
  if (name.includes('опрос')) return 'info';
  if (name.includes('волонт')) return 'green';
  const colors = ['teal', 'warning', 'blue', 'info', 'green'];
  let hash = 0;
  for (const letter of name) hash = (hash * 31 + letter.charCodeAt(0)) % colors.length;
  return colors[hash];
}

export function scheduleValues(start: string, end: string, deadline: string, schedule: Schedule) {
  const starts_at = kazanTimestamp(start);
  const ends_at = kazanTimestamp(end);
  const report_due_at = deadline ? kazanTimestamp(deadline) : 0;
  if (!Number.isFinite(starts_at) || !Number.isFinite(ends_at) || ends_at <= starts_at) {
    throw new Error('Окончание мероприятия должно быть позже начала.');
  }
  if (deadline && (!Number.isFinite(report_due_at) || report_due_at < ends_at)) {
    throw new Error('Срок отправки отчёта должен быть не раньше окончания мероприятия.');
  }
  return { starts_at, ends_at, schedule, report_due_at };
}

const formatDate = new Intl.DateTimeFormat('ru-RU', { timeZone: 'UTC', day: 'numeric', month: 'long' });
const formatDateTime = new Intl.DateTimeFormat('ru-RU', {
  timeZone: kazanTimeZone, day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit',
});

export function eventPeriod(event: Pick<CalendarEvent, 'starts_at' | 'ends_at' | 'schedule'>) {
  if (event.schedule !== 'timed') {
    const first = civilDate(kazanDay(event.starts_at));
    const last = civilDate(kazanDay(event.ends_at - 1));
    return formatDate.formatRange(first, last) + ' · ' + scheduleLabel(event.schedule);
  }
  return formatDateTime.formatRange(event.starts_at * 1000, event.ends_at * 1000);
}
