// Pure helpers for the task form: converting between API tasks, form values and request bodies.

/** "YYYY-MM-DDTHH:mm" in local time, as <input type="datetime-local"> expects. */
export const toLocalInput = (value) => {
  const d = new Date(value);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
};

const at = (daysFromNow, hour, now) => {
  const d = new Date(now);
  d.setDate(d.getDate() + daysFromNow);
  d.setHours(hour, 0, 0, 0);
  return d;
};

/** Shortcut buttons next to the deadline field: [name, date]. */
export const quickDeadlines = (now = new Date()) => [
  ["Tonight", at(0, 21, now)],
  ["Tomorrow", at(1, 18, now)],
  ["Next week", at(7, 18, now)],
];

export const blankForm = {
  repeat_timezone: "",
  title: "",
  description: "",
  type: "daily",
  status: "pending",
  category_id: "",
  deadline: "",
};

/** Form values for an existing task. */
export const formFromTask = (task) => ({
  repeat_timezone: task.repeat_timezone || "",
  title: task.title,
  description: task.description,
  type: task.type,
  status: task.status,
  category_id: task.category_id == null ? "" : String(task.category_id),
  deadline: task.deadline ? toLocalInput(task.deadline) : "",
});

/** The API request body for the form's values. */
export const payloadFromForm = (form) => ({
  repeat_timezone: form.type === "long_term" ? "" : form.repeat_timezone,
  title: form.title.trim(),
  description: form.description.trim(),
  type: form.type,
  status: form.status,
  category_id: Number(form.category_id) || null,
  deadline: form.deadline ? new Date(form.deadline).toISOString() : null,
});

/** Only the request-body fields that differ between two forms (for PATCH). */
export function changedPayload(before, after) {
  const was = payloadFromForm(before);
  const now = payloadFromForm(after);
  return Object.fromEntries(Object.entries(now).filter(([key, value]) => value !== was[key]));
}

/**
 * Checks the form and returns { field: message }; an empty object means valid.
 * A past deadline is only a problem when it is new or changed, so overdue tasks
 * can still have their other fields edited.
 */
export function validateForm(form, initial, now = new Date()) {
  const found = {};
  if (!form.title.trim()) found.title = "Give the task a title.";
  if (form.type === "long_term" && !form.deadline) {
    found.deadline = "Long term tasks need a deadline.";
  } else if (form.deadline && form.deadline !== initial.deadline && new Date(form.deadline) < now) {
    found.deadline = "Pick a time that hasn't passed yet.";
  }
  return found;
}
