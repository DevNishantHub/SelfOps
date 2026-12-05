export function dayKey(date) {
  const pad = n => String(n).padStart(2, "0");
  return [date.getFullYear(), pad(date.getMonth() + 1), pad(date.getDate())].join("-");
}

export function parseDay(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return null;
  const date = new Date(value + "T12:00:00");
  return dayKey(date) === value ? date : null;
}

export async function monthTasks(api, year, month, signal) {
  const start = new Date(year, month, 1);
  const end = new Date(year, month + 1, 1);
  const params = new URLSearchParams({due_after:start.toISOString(), due_before:end.toISOString(), limit:"200"});
  const days = new Map();
  for (let offset = 0; ; offset += 200) {
    params.set("offset", offset);
    const rows = await api("tasks?" + params, "GET", undefined, signal);
    for (const task of rows) {
      const deadline = new Date(task.deadline);
      if (!task.deadline || deadline < start || deadline >= end) continue;
      const key = dayKey(deadline);
      if (!days.has(key)) days.set(key, []);
      days.get(key).push(task);
    }
    if (rows.length < 200) return days;
  }
}
