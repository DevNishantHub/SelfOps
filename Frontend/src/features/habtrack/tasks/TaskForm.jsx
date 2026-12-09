import { useState } from "react";
import { Field } from "../../../shared/forms.jsx";
import { Link, navigate, useSearchParams } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import { dayKey, parseDay } from "../calendar/dates.js";
import { useApi } from "../api.js";
import { label } from "../constants.js";
import {
  blankForm,
  changedPayload,
  formFromTask,
  payloadFromForm,
  quickDeadlines,
  toLocalInput,
  validateForm,
} from "./taskForm.js";

const MAX_NOTES = 2000;

/**
 * Page for creating a task (no `id`) or editing one. It loads the dropdown
 * data (and the task when editing), then hands over to TaskEditor.
 */
export default function TaskForm({ token, signOut, id }) {
  const api = useApi(token, signOut);
  const [params] = useSearchParams();
  const calendarDay = !id && parseDay(params.get("date"));
  // Back goes to where the user most likely came from.
  const returnPath = calendarDay
    ? "/dashboard/calendar?date=" + dayKey(calendarDay)
    : id
      ? "/dashboard/tasks/" + id
      : "/dashboard";
  const backText = calendarDay ? "calendar" : id ? "task" : "dashboard";
  const heading = id ? "Edit task" : "New task";

  const { data, error } = useQuery(
    async (signal) => {
      const get = (path) => api(path, "GET", undefined, signal);
      const [options, categories, task] = await Promise.all([
        get("options"),
        get("categories"),
        id ? get("tasks/" + id) : null,
      ]);
      return { options, categories, task };
    },
    [api, id],
  );

  if (error || !data) {
    return (
      <main className="form-page">
        <Link className="back" href={returnPath}>
          Back to {backText}
        </Link>
        <div className="page-heading">
          <h1>{heading}</h1>
        </div>
        {error ? (
          <p role="alert">{error === "not found" ? "That task no longer exists." : error}</p>
        ) : (
          <p role="status">Loading…</p>
        )}
      </main>
    );
  }

  const initial = data.task
    ? formFromTask(data.task)
    : calendarDay
      ? { ...blankForm, deadline: dayKey(calendarDay) + "T23:59" }
      : blankForm;
  return (
    <TaskEditor
      api={api}
      id={id}
      data={data}
      initial={initial}
      returnPath={returnPath}
      backText={backText}
      heading={heading}
      openSchedule={Boolean(id || calendarDay)}
    />
  );
}

function TaskEditor({ api, id, data, initial, returnPath, backText, heading, openSchedule }) {
  const [form, setForm] = useState(initial);
  const [errors, setErrors] = useState({}); // per-field messages
  const [error, setError] = useState(""); // message from the server
  const [saving, setSaving] = useState(false);

  // Update one field and drop its error (and the deadline one when the type
  // changes, since "long term needs a deadline" may no longer apply).
  const set = (key, value) => {
    setForm((f) => ({ ...f, [key]: value }));
    setErrors((e) => ({ ...e, [key]: undefined, ...(key === "type" && { deadline: undefined }) }));
  };

  async function save(event) {
    event.preventDefault();
    if (saving) return;
    const found = validateForm(form, id ? initial : blankForm);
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

    // When editing, send only what changed.
    const body = id ? changedPayload(initial, form) : payloadFromForm(form);
    if (id && !Object.keys(body).length) {
      navigate(returnPath);
      return;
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

  return (
    <main className="form-page">
      <Link className="back" href={returnPath}>
        Back to {backText}
      </Link>
      <div className="page-heading">
        <h1>
          {heading}
          <span>.</span>
        </h1>
      </div>

      <div className="task-composer">
        <form className="panel form" onSubmit={save} noValidate>
          <Field id="title" label="Title" error={errors.title}>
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

          <details className="task-settings" open={openSchedule ? true : undefined}>
            <summary>Schedule and deadline</summary>
            <div className="task-field-pair">
              <Field id="type" label="Task type">
                <select id="type" value={form.type} onChange={(e) => set("type", e.target.value)}>
                  {data.options.types.map((type) => (
                    <option key={type} value={type}>
                      {label(type)}
                    </option>
                  ))}
                </select>ssssss
              </Field>
              {form.type !== "long_term" && (
                <label className="repeat-option">
                  <input
                    type="checkbox"
                    checked={!!form.repeat_timezone}
                    onChange={(e) =>
                      set(
                        "repeat_timezone",
                        e.target.checked
                          ? Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"
                          : "",
                      )
                    }
                  />
                  {form.type === "weekly" ? " Repeat every week" : " Repeat every day"}
                </label>
              )}
            </div>
            <Field
              id="deadline"
              label={form.type === "long_term" ? "Deadline (required)" : "Deadline"}
              hint={
                form.repeat_timezone
                  ? "Repeating tasks need a deadline; it sets the time of day."
                  : "Optional for daily and weekly tasks."
              }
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
                  {quickDeadlines().map(([name, date]) => {
                    const passed = date < new Date();
                    return (
                      <button
                        key={name}
                        type="button"
                        disabled={passed}
                        title={passed ? "That time has already passed" : undefined}
                        onClick={() => set("deadline", toLocalInput(date))}
                      >
                        {name}
                      </button>
                    );
                  })}
                  <button
                    type="button"
                    disabled={!form.deadline || !!form.repeat_timezone}
                    title={
                      form.repeat_timezone ? "Turn repeat off to remove the deadline" : undefined
                    }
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
                <select
                  id="status"
                  value={form.status}
                  onChange={(e) => set("status", e.target.value)}
                >
                  {data.options.statuses.map((status) => (
                    <option key={status} value={status}>
                      {label(status)}
                    </option>
                  ))}
                </select>
              </Field>
              <Field id="category_id" label="Category">
                <select
                  id="category_id"
                  value={form.category_id}
                  onChange={(e) => set("category_id", e.target.value)}
                >
                  <option value="">Uncategorized</option>
                  {data.categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </Field>
            </div>
            <Field
              id="description"
              label="Notes"
              hint="Optional details, links, or steps."
              count={form.description.length}
              max={MAX_NOTES}
            >
              <textarea
                id="description"
                rows={4}
                maxLength={MAX_NOTES}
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
