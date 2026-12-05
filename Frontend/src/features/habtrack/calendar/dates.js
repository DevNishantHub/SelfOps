/** "2026-12-05" for a local date. */
export function dayKey(date) {
  const pad = (n) => String(n).padStart(2, "0");
  return [date.getFullYear(), pad(date.getMonth() + 1), pad(date.getDate())].join("-");
}

/** Parses "YYYY-MM-DD" into a local date at noon, or null when it is not a real date. */
export function parseDay(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value ?? "")) return null;
  const date = new Date(value + "T12:00:00");
  return dayKey(date) === value ? date : null;
}

export const daysInMonth = (year, month) => new Date(year, month + 1, 0).getDate();

/** The date `delta` months away, keeping the day of month where possible (Jan 31 + 1 = Feb 28). */
export function shiftMonth(date, delta) {
  const year = date.getFullYear();
  const month = date.getMonth() + delta;
  const length = daysInMonth(year, month);
  return new Date(year, month, Math.min(date.getDate(), length), 12);
}

/** First day of the week for a locale: 1 = Monday … 7 = Sunday (Monday when unknown). */
export function firstDayOfWeek(language = globalThis.navigator?.language) {
  try {
    const locale = new Intl.Locale(language);
    const info = locale.getWeekInfo?.() ?? locale.weekInfo;
    if (info && info.firstDay >= 1 && info.firstDay <= 7) return info.firstDay;
  } catch {
    // Unknown locale: fall through to Monday.
  }
  return 1;
}

/** Short weekday names starting from `first` (1 = Monday … 7 = Sunday). */
export function weekdayLabels(first, language) {
  return Array.from({ length: 7 }, (_, i) => {
    const isoDay = ((first - 1 + i) % 7) + 1;
    // 5 Jan 2026 is a Monday.
    return new Date(2026, 0, 4 + isoDay).toLocaleDateString(language, { weekday: "short" });
  });
}

/** How many empty cells come before the 1st of the month in a week starting on `first`. */
export function leadingBlanks(year, month, first) {
  return (new Date(year, month, 1).getDay() - (first % 7) + 7) % 7;
}

const PAGE = 200;

/**
 * Every task whose deadline falls in the month (past occurrences of repeating
 * tasks included), grouped by day: Map<"YYYY-MM-DD", task[]>.
 */
export async function monthTasks(api, year, month, signal) {
  const start = new Date(year, month, 1);
  const end = new Date(year, month + 1, 1);
  const params = new URLSearchParams({
    due_after: start.toISOString(),
    due_before: end.toISOString(),
    include_history: "true",
    limit: String(PAGE),
  });
  const page = (offset) => api.paged("tasks?" + params + "&offset=" + offset, signal);

  const first = await page(0);
  const rest = [];
  for (let offset = PAGE; offset < first.total; offset += PAGE) rest.push(page(offset));
  const rows = [first.items, ...(await Promise.all(rest)).map((p) => p.items)].flat();

  const days = new Map();
  for (const task of rows) {
    if (!task.deadline) continue;
    const deadline = new Date(task.deadline);
    if (deadline < start || deadline >= end) continue; // the API range is inclusive at both ends
    const key = dayKey(deadline);
    if (!days.has(key)) days.set(key, []);
    days.get(key).push(task);
  }
  return days;
}
