import { dayKey, parseDay } from "../calendar/dates.js";
import { useEffect, useState } from "react";
import { useApi } from "../api.js";
import { Field } from "../../../shared/forms.jsx";
import { Link, navigate } from "../../../shared/nav.jsx";

const label = (value) => value.replaceAll("_", " ");

// Date helpers. <input type="datetime-local"> wants "YYYY-MM-DDTHH:mm" in local time.
const toLocal = (value) => {
  const d = new Date(value);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
};
const at = (daysFromNow, hour) => {
  const d = new Date();
  d.setDate(d.getDate() + daysFromNow);
  d.setHours(hour, 0, 0, 0);
  return d;
};
const QUICK_DEADLINES = [
  ["Tonight", () => at(0, 21)],
  ["Tomorrow", () => at(1, 18)],
  ["Next week", () => at(7, 18)],
];

const blank = {
  repeat_timezone: "",
  title: "",
  description: "",
  type: "daily",
  status: "pending",
  category_id: "",
  deadline: "",
};

/**
 * Full page for creating a task (no id) or editing one (id from the URL).
 * Saves through the HabTrack API, then returns to the dashboard.
 */
export default function TaskForm({ token, logout, id }) {
  const api = useApi(token, logout);
  const [data, setData] = useState(null); // { options, categories, task }
  const calendarDay = !id && parseDay(new URLSearchParams(location.search).get("date"));
  const returnPath = calendarDay ? "/dashboard/calendar?date=" + dayKey(calendarDay) : "/dashboard";
  const [form, setForm] = useState(() => calendarDay
    ? { ...blank, deadline: dayKey(calendarDay) + "T23:59" }
    : blank);
  const [errors, setErrors] = useState({}); // per-field messages
  const [error, setError] = useState(""); // message from the server
  const [loadError, setLoadError] = useState("");
  const [saving, setSaving] = useState(false);
  // Update one field, and drop that field's error message (and the deadline
  // one when the type changes, since "long term needs a deadline" may no longer apply).
  const set = (key, value) => {
    setForm((f) => ({ ...f, [key]: value }));
    setErrors((e) => ({ ...e, [key]: undefined, ...(key === "type" && { deadline: undefined }) }));
  };

  // Load dropdown data, and the task itself when editing.
  useEffect(() => {
    const controller = new AbortController();
    const paths = ["options", "categories", ...(id ? ["tasks/" + id] : [])];
    Promise.all(paths.map((p) => api(p, "GET", undefined, controller.signal)))
      .then(([options, categories, task]) => {
        if (controller.signal.aborted) return;
        setData({ options, categories, task });
        if (task)
          setForm({
            repeat_timezone: task.repeat_timezone || "",
            title: task.title,
            description: task.description,
            type: task.type,
            status: task.status,
            category_id: task.category_id == null ? "" : String(task.category_id),
            deadline: task.deadline ? toLocal(task.deadline) : "",
          });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          setLoadError(
            e.message === "not found" ? "That task no longer exists." : e.message,
          );
      });
    return () => controller.abort();
  }, [api, id]);

  /** Returns a { field: message } object; empty means the form is valid. */
  function validate() {
    const found = {};
    if (!form.title.trim()) found.title = "Give the task a title.";
    if (form.type === "long_term" && !form.deadline)
      found.deadline = "Long term tasks need a deadline.";
    else if (!id && form.deadline && new Date(form.deadline) < new Date())
      found.deadline = "Pick a time that hasn't passed yet.";
    return found;
  }

  async function save(event) {
    event.preventDefault();
    if (saving) return;
    const found = validate();
    setErrors(found);
    setError("");
    const first = Object.keys(found)[0];
    if (first) {
      const input = document.getElementById(first);
      const section = input?.closest("details");
      if (section) section.open = true;
      input?.focus();
      return;
    }

    const body = {
      repeat_timezone: form.type === "long_term" ? "" : form.repeat_timezone,
      title: form.title.trim(),
      description: form.description.trim(),
      type: form.type,
      status: form.status,
      category_id: Number(form.category_id) || null,
      deadline: form.deadline ? new Date(form.deadline).toISOString() : null,
    };
    if (id) {
      // When editing, send only what changed.
      const old = data.task;
      const same = {
        repeat_timezone: old.repeat_timezone || "",
        title: old.title,
        description: old.description,
        type: old.type,
        status: old.status,
        category_id: old.category_id ?? null,
        deadline: form.deadline === (old.deadline ? toLocal(old.deadline) : "")
          ? body.deadline
          : undefined,
      };
      for (const key of Object.keys(body)) {
        if (key === "deadline" ? same.deadline !== undefined : body[key] === same[key])
          delete body[key];
      }
      if (!Object.keys(body).length) {
        navigate(returnPath);
        return;
      }
    }

    setSaving(true);
    try {
      await api(id ? "tasks/" + id : "tasks", id ? "PATCH" : "POST", body);
      navigate(returnPath);
    } catch (e) {
      setError(e.message);
      setSaving(false);
    }
  }

  const heading = id ? "Edit task" : "New task";
  if (loadError)
    return (
      <main className="form-page">
        <Link className="back" href={returnPath}>
          Back to {calendarDay ? "calendar" : "dashboard"}
        </Link>
        <div className="page-heading"><h1>{heading}</h1></div>
        <p role="alert">{loadError}</p>
      </main>
    );
  if (!data)
    return (
      <main className="form-page">
        <div className="page-heading"><h1>{heading}</h1></div>
        <p role="status">Loading…</p>
      </main>
    );

  return (
    <main className="form-page">
      <Link className="back" href={returnPath}>
        Back to {calendarDay ? "calendar" : "dashboard"}
      </Link>
      <div className="page-heading"><h1>
        {heading}
        <span>.</span>
      </h1></div>

      <div className="task-composer">
        <form className="panel form" onSubmit={save} noValidate>
          <Field
            id="title"
            label="Title"
            error={errors.title}
          >
            <input
              id="title"
              className="title-input"
              autoFocus
              maxLength={200}
              placeholder="What needs doing?"
              value={form.title}
              aria-invalid={!!errors.title}
              onChange={(e) => set("title", e.target.value)}
            />
          </Field>

          <details className="task-settings" open={calendarDay || id ? true : undefined}>
            <summary>Schedule and deadline</summary>
            <div className="task-field-pair">
            <Field id="type" label="Task type">
              <select id="type" value={form.type} onChange={e => set("type", e.target.value)}>
                {data.options.types.map(type => <option key={type} value={type}>{label(type)}</option>)}
              </select>
            </Field>
            {form.type !== "long_term" && (
              <label className="repeat-option"><input type="checkbox" checked={!!form.repeat_timezone}
                onChange={e => set("repeat_timezone", e.target.checked ? Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC" : "")} />
                {form.type === "weekly" ? " Repeat every week" : " Repeat every day"}
              </label>
            )}
            </div>
          <Field
            id="deadline"
            label={form.type === "long_term" ? "Deadline (required)" : "Deadline"}
            hint="Optional for daily and weekly tasks."
            error={errors.deadline}
          >
            <div className="deadline-row">
              <input
                id="deadline"
                type="datetime-local"
                value={form.deadline}
                aria-invalid={!!errors.deadline}
                onChange={(e) => set("deadline", e.target.value)}
              />
              <div className="quick">
                {QUICK_DEADLINES.map(([name, pick]) => (
                  <button
                    key={name}
                    type="button"
                    disabled={pick() < new Date()}
                    onClick={() => set("deadline", toLocal(pick()))}
                  >
                    {name}
                  </button>
                ))}
                <button
                  type="button"
                  disabled={!form.deadline}
                  onClick={() => set("deadline", "")}
                >
                  Clear
                </button>
              </div>
            </div>
          </Field>

          </details>
          <details className="task-settings">
            <summary>Status, category and notes</summary>
            <div className="task-field-pair">
            <Field id="status" label="Status">
              <select id="status" value={form.status} onChange={e => set("status", e.target.value)}>
                {data.options.statuses.map(status => <option key={status} value={status}>{label(status)}</option>)}
              </select>
            </Field>
            <Field id="category" label="Category">
              <select id="category" value={form.category_id} onChange={e => set("category_id", e.target.value)}>
                <option value="">Uncategorized</option>
                {data.categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
              </select>
            </Field>
            </div>
          <Field
            id="description"
            label="Notes"
            hint="Optional details, links, or steps."
            count={form.description.length}
            max={2000}
          >
            <textarea
              id="description"
              rows={4}
              maxLength={2000}
              value={form.description}
              onChange={(e) => set("description", e.target.value)}
            />
          </Field>

          </details>

          {error && <p role="alert">{error}</p>}
          <div className="form-actions">
            <button className="primary" disabled={saving}>
              {saving ? "Saving…" : id ? "Save changes" : "Create task"}
            </button>
            <Link className="button" href={returnPath}>
              Cancel
            </Link>
          </div>
        </form>

      </div>
    </main>
  );
}
