import Ball from "../../../shared/Ball.jsx";
import { useEffect, useState } from "react";
import { useApi } from "../api.js";
import { Field, Group } from "../../../shared/forms.jsx";
import { Link, navigate } from "../../../shared/nav.jsx";

const HINTS = {
  daily: "Do it today",
  weekly: "Do it this week",
  long_term: "A bigger goal with a deadline",
};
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
  const [form, setForm] = useState(blank);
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
      document.getElementById(first)?.focus();
      return;
    }

    const body = {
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
        navigate("/dashboard");
        return;
      }
    }

    setSaving(true);
    try {
      await api(id ? "tasks/" + id : "tasks", id ? "PATCH" : "POST", body);
      navigate("/dashboard");
    } catch (e) {
      setError(e.message);
      setSaving(false);
    }
  }

  const heading = id ? "Edit task" : "New task";
  if (loadError)
    return (
      <main className="form-page">
        <Link className="back" href="/dashboard">
          Back to tasks
        </Link>
        <div className="page-heading"><h1>{heading}</h1><Ball /></div>
        <p role="alert">{loadError}</p>
      </main>
    );
  if (!data)
    return (
      <main className="form-page">
        <div className="page-heading"><h1>{heading}</h1><Ball /></div>
        <p role="status">Loading…</p>
      </main>
    );

  const category = data.categories.find((c) => String(c.id) === form.category_id);
  return (
    <main className="form-page">
      <Link className="back" href="/dashboard">
        Back to tasks
      </Link>
      <div className="page-heading"><h1>
        {heading}
        <span>.</span>
      </h1><Ball /></div>

      <div className="form-grid">
        <form className="panel form" onSubmit={save} noValidate>
          <Field
            id="title"
            label="Title"
            error={errors.title}
            count={form.title.length}
            max={200}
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

          <Group legend="Type" hint="How long this task lives.">
            <div className="choices types">
              {data.options.types.map((v) => (
                <label key={v} className="choice">
                  <input
                    type="radio"
                    name="type"
                    value={v}
                    checked={form.type === v}
                    onChange={() => set("type", v)}
                  />
                  <span>
                    <b>{label(v)}</b>
                    <small>{HINTS[v]}</small>
                  </span>
                </label>
              ))}
            </div>
          </Group>

          <Group legend="Status">
            <div className="choices statuses">
              {data.options.statuses.map((v) => (
                <label key={v} className="choice" data-status={v}>
                  <input
                    type="radio"
                    name="status"
                    value={v}
                    checked={form.status === v}
                    onChange={() => set("status", v)}
                  />
                  <span>
                    <i className="dot" />
                    {label(v)}
                  </span>
                </label>
              ))}
            </div>
          </Group>

          <Group legend="Category" hint="Optional. Add categories from the dashboard.">
            <div className="choices categories">
              <label className="choice">
                <input
                  type="radio"
                  name="category"
                  value=""
                  checked={form.category_id === ""}
                  onChange={() => set("category_id", "")}
                />
                <span>None</span>
              </label>
              {data.categories.map((c) => (
                <label key={c.id} className="choice">
                  <input
                    type="radio"
                    name="category"
                    value={c.id}
                    checked={form.category_id === String(c.id)}
                    onChange={() => set("category_id", String(c.id))}
                  />
                  <span>
                    <i className="swatch" style={{ background: c.color || "black" }} />
                    {c.name}
                  </span>
                </label>
              ))}
            </div>
          </Group>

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

          {error && <p role="alert">{error}</p>}
          <div className="form-actions">
            <button className="primary" disabled={saving}>
              {saving ? "Saving…" : id ? "Save changes" : "Create task"}
            </button>
            <Link className="button" href="/dashboard">
              Cancel
            </Link>
          </div>
        </form>

        {/* Live preview: shows the card as it will look on the dashboard. */}
        <aside className="preview" aria-label="Preview">
          <p className="preview-title">Preview</p>
          <article className="task" data-status={form.status}>
            <span className="check" aria-hidden="true" />
            <div className="task-body">
              <div className="chips">
                <span className="chip">{label(form.type)}</span>
                <span className="chip">{category?.name || "Uncategorized"}</span>
                <span className="pill">{label(form.status)}</span>
              </div>
              <h3>{form.title.trim() || "Your task title"}</h3>
              {form.description.trim() && <p>{form.description.trim()}</p>}
              {form.deadline && (
                <p className="due">
                  Due · {new Date(form.deadline).toLocaleString()}
                </p>
              )}
            </div>
          </article>
        </aside>
      </div>
    </main>
  );
}
