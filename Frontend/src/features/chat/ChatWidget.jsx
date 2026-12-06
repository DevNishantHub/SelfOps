import { useState } from "react";
import { Link } from "../../shared/router.jsx";
import Icon from "../../shared/ui/Icon.jsx";
import { label } from "../habtrack/constants.js";

import { formFromTask, payloadFromForm } from "../habtrack/tasks/taskForm.js";
import { timezone } from "./chat.js";

const panel = "grid w-full max-w-lg gap-3 raised-card rounded-xl bg-black p-4";
const interactive = "rounded-lg border border-neutral-800 bg-neutral-900 hover:border-candy";

export default function ChatWidget({ widget, onComplete, onSave }) {
  if (widget?.kind === "saved_draft")
    return (
      <Link className={panel} href={"/dashboard/tasks/" + widget.task.id}>
        Created · {widget.task.title}
      </Link>
    );
  if (widget?.kind === "task_draft") return <Draft widget={widget} onSave={onSave} />;
  if (widget?.kind === "task_list") return <TaskList widget={widget} onComplete={onComplete} />;
  if (widget?.kind === "task_summary" && widget.summary) {
    return <TaskSummary summary={widget.summary} />;
  }
  return null;
}

function TaskList({ widget: { tasks = [], total }, onComplete }) {
  return (
    <section className={panel} aria-label="Matching tasks">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">Matching tasks</h3>
        <span className="text-xs text-neutral-400">
          {tasks.length < total ? `${tasks.length} of ${total}` : total}
        </span>
      </div>
      {tasks.length ? (
        <ul className="grid max-h-64 gap-2 overflow-y-auto">
          {tasks.map((task) => (
            <li key={task.id} className="flex items-center gap-2">
              <Link
                href={"/dashboard/tasks/" + task.id}
                className={`${interactive} flex min-w-0 flex-1 items-center justify-between gap-3 px-3 py-2`}
              >
                <span className="min-w-0">
                  <span className="block break-words text-sm font-medium">{task.title}</span>
                  <span className="block text-xs capitalize text-neutral-400">
                    {label(task.type)} · {label(task.status)}
                    {task.is_overdue && " · Overdue"}
                    {task.deadline &&
                      " · Due " +
                        new Date(task.deadline).toLocaleString([], {
                          dateStyle: "medium",
                          timeStyle: "short",
                        })}
                  </span>
                </span>
                <Icon name="arrow" className="size-4 shrink-0 text-neutral-400" />
              </Link>
              {task.status !== "done" && <CompleteButton task={task} onComplete={onComplete} />}
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-neutral-400">No matching tasks.</p>
      )}
    </section>
  );
}

function CompleteButton({ task, onComplete }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function complete() {
    setBusy(true);
    setError("");
    try {
      await onComplete(task.id);
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div>
      <button
        type="button"
        disabled={busy}
        aria-label={"Mark " + task.title + " done"}
        onClick={complete}
      >
        {busy ? "Saving…" : "Mark done"}
      </button>
      {error && <p role="alert">{error}</p>}
    </div>
  );
}

function TaskSummary({ summary }) {
  const stats = [
    ["All tasks", summary.total, ""],
    ["Overdue", summary.overdue, "?overdue=true"],
    ["Done", summary.by_status?.done ?? 0, "?status=done"],
  ];
  return (
    <section className={panel} aria-label="Task summary">
      <h3 className="text-sm font-semibold">Task summary</h3>
      <ul className="grid grid-cols-3 gap-2">
        {stats.map(([name, value, filter]) => (
          <li key={name}>
            <Link
              href={"/dashboard/tasks" + filter}
              className={`${interactive} grid h-full gap-1 px-2 py-2 sm:px-3`}
            >
              <span className="text-lg font-semibold tabular-nums">{value}</span>
              <span className="text-xs text-neutral-400">{name}</span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Draft({ widget, onSave }) {
  const [form, setForm] = useState(() => formFromTask(widget.draft));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const set = (key, value) => setForm((current) => ({ ...current, [key]: value }));
  async function save(event) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await onSave(payloadFromForm(form));
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className={panel} onSubmit={save}>
      <h3>Task draft</h3>
      <label>
        Title
        <input
          required
          maxLength={200}
          value={form.title}
          onChange={(e) => set("title", e.target.value)}
        />
      </label>
      <label>
        Type
        <select value={form.type} onChange={(e) => set("type", e.target.value)}>
          {["daily", "weekly", "long_term"].map((type) => (
            <option key={type} value={type}>
              {label(type)}
            </option>
          ))}
        </select>
      </label>
      <label>
        Deadline
        <input
          type="datetime-local"
          required={form.type === "long_term"}
          value={form.deadline}
          onChange={(e) => set("deadline", e.target.value)}
        />
      </label>
      <label>
        Category
        <select value={form.category_id} onChange={(e) => set("category_id", e.target.value)}>
          <option value="">Uncategorized</option>
          {widget.categories?.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </label>
      {form.type !== "long_term" && (
        <label>
          <input
            type="checkbox"
            checked={!!form.repeat_timezone}
            onChange={(e) => set("repeat_timezone", e.target.checked ? timezone() : "")}
          />{" "}
          Repeat {form.type}
        </label>
      )}
      {error && <p role="alert">{error}</p>}
      <button className="primary" disabled={busy}>
        {busy ? "Saving…" : "Save task"}
      </button>
    </form>
  );
}
