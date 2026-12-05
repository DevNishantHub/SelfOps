import { useEffect, useState } from "react";
import { motion } from "motion/react";
import CountUp from "../../shared/CountUp.jsx";
import { Field, Group } from "../../shared/forms.jsx";
import { Link } from "../../shared/nav.jsx";
import Collapsible from "../../shared/ui/Collapsible.jsx";
import Icon from "../../shared/ui/Icon.jsx";
import Modal from "../../shared/ui/Modal.jsx";
import ActionTile from "../../shared/ui/ActionTile.jsx";
import TextGenerate from "../../shared/ui/TextGenerate.jsx";
import { useApi } from "./api.js";
import { COLORS, label } from "./constants.js";

const greeting = () => {
  const hour = new Date().getHours();
  return hour < 5
    ? "Still up?"
    : hour < 12
      ? "Good morning."
      : hour < 18
        ? "Good afternoon."
        : "Good evening.";
};

/**
 * The signed-in home page: progress and stats, shortcuts to add a task or a
 * category, and the task lists grouped as Today (daily), Weekly and Long term.
 */
export default function Overview({ token, logout }) {
  const api = useApi(token, logout);
  const [data, setData] = useState(null);
  const [error, setError] = useState("");
  const [version, refresh] = useState(0); // bump to reload
  const [busyId, setBusyId] = useState(null); // task being updated
  const [modal, setModal] = useState(false);
  const [notice, setNotice] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    const get = (path) => api(path, "GET", undefined, controller.signal);
    setError("");
    get("summary")
      .then((summary) => {
        if (!controller.signal.aborted) setData({ summary });
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [api, version]);

  // Hide the confirmation message after a moment.
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(""), 3000);
    return () => clearTimeout(timer);
  }, [notice]);

  /** Tick a task off, or reopen it if it is already done. */
  async function toggle(task) {
    if (busyId) return;
    setBusyId(task.id);
    setError("");
    try {
      await api("tasks/" + task.id + "/status", "PATCH", {
        status: task.status === "done" ? "pending" : "done",
      });
      refresh((v) => v + 1);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusyId(null);
    }
  }

  const stats = data && statsOf(data.summary);
  return (
    <div className="grid gap-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <p className="text-sm font-medium uppercase tracking-widest text-candy">HabTrack</p>
          <h1 className="mt-1 text-3xl font-semibold tracking-tight sm:text-4xl">Dashboard</h1>
        </div>
      </div>

      {error && (
        <p role="alert" className="rounded-xl border border-candy/40 bg-candy/10 px-4 py-3">
          {error}{" "}
          <button type="button" className="ghost-button ml-2" onClick={() => refresh((v) => v + 1)}>
            Try again
          </button>
        </p>
      )}

      {!data ? (
        !error && <Skeleton />
      ) : (
        <>
          <StatsCard stats={stats} />

          <div className="grid gap-4 sm:grid-cols-2">
            <ActionTile as={Link} href="/dashboard/tasks/new">
              <ActionCard
                icon="plus"
                title="Add new task"
                text="Plan something for today, this week, or the long run."
              />
            </ActionTile>
            <ActionTile as="button" type="button" onClick={() => setModal(true)}>
              <ActionCard
                icon="folder"
                title="Add new category"
                text="Group related tasks under a name like Work or Study."
              />
            </ActionTile>
          </div>

          <section
            aria-label="Your tasks"
            className="overflow-hidden rounded-2xl border border-neutral-700 bg-neutral-900 px-2 sm:px-4"
          >
            {[
              ["daily", "Today"],
              ["weekly", "Weekly tasks"],
              ["long_term", "Long term tasks"],
            ].map(([type, title]) => (
              <Collapsible
                key={type}
                title={title}
                hint={type === "daily" ? "Daily tasks" : undefined}
                count={data.summary.by_type[type] || 0}
                defaultOpen={type === "daily"}
              >
                <GroupPage
                  type={type}
                  total={data.summary.by_type[type] || 0}
                  api={api}
                  version={version}
                  busyId={busyId}
                  onToggle={toggle}
                />
              </Collapsible>
            ))}
          </section>
        </>
      )}

      <CategoryModal
        open={modal}
        onClose={() => setModal(false)}
        api={api}
        onCreated={(name) => {
          setModal(false);
          setNotice('Category "' + name + '" created.');
          refresh((v) => v + 1);
        }}
      />
      {notice && (
        <motion.p
          role="status"
          initial={{ opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          className="fixed bottom-6 left-1/2 z-50 -translate-x-1/2 rounded-full border border-white/15 bg-neutral-900 px-5 py-2.5 text-sm font-medium shadow-lg"
        >
          {notice}
        </motion.p>
      )}
    </div>
  );
}

const pageSize = 20;

function GroupPage({ type, total, api, version, busyId, onToggle }) {
  const [requested, setPage] = useState(1);
  const [result, setResult] = useState(null);
  const [retry, setRetry] = useState(0);
  const pages = Math.max(1, Math.ceil(total / pageSize));
  const page = Math.min(requested, pages);
  const offset = (page - 1) * pageSize;

  useEffect(() => {
    const controller = new AbortController();
    api(
      `tasks?type=${type}&limit=${pageSize}&offset=${offset}`,
      "GET",
      undefined,
      controller.signal,
    )
      .then((tasks) => {
        if (!controller.signal.aborted) setResult({ page, tasks });
      })
      .catch((error) => {
        if (!controller.signal.aborted) setResult({ page, error: error.message });
      });
    return () => controller.abort();
  }, [api, type, offset, page, version, retry]);

  return (
    <>
      {result?.page !== page ? (
        <p role="status">Loading tasks…</p>
      ) : result.error ? (
        <p role="alert">
          {result.error} <button onClick={() => setRetry((n) => n + 1)}>Retry</button>
        </p>
      ) : (
        <TaskList
          tasks={result.tasks}
          busyId={busyId}
          onToggle={onToggle}
          empty="No tasks in this group."
        />
      )}
      {pages > 1 && (
        <nav className="controls" aria-label={label(type) + " task pages"}>
          <button disabled={page === 1} onClick={() => setPage(page - 1)}>
            Previous
          </button>
          <span aria-live="polite">
            Page {page} of {pages}
          </span>
          <button disabled={page === pages} onClick={() => setPage(page + 1)}>
            Next
          </button>
        </nav>
      )}
    </>
  );
}

/** Turns the API summary into the numbers shown on the dashboard. */
function statsOf(summary) {
  const by = summary.by_status;
  const total = summary.total;
  const done = by.done || 0;
  return {
    total,
    done,
    open: total - done,
    current: (by.started || 0) + (by.partially_done || 0), // in progress
    pending: by.pending || 0,
    overdue: summary.overdue,
    percent: total ? Math.round((done / total) * 100) : 0,
  };
}

function StatsCard({ stats }) {
  const headline = !stats.total
    ? "Nothing planned yet. Start with one small task."
    : stats.open
      ? stats.open + (stats.open === 1 ? " task" : " tasks") + " left to finish."
      : "Everything is done. Nice work.";
  const tiles = [
    ["Current", stats.current, "In progress", "bg-white"],
    ["Pending", stats.pending, "Not started", "bg-neutral-500"],
    ["Completed", stats.done, "Done so far", "bg-candy"],
  ];
  return (
    <div className="relative overflow-hidden rounded-2xl border border-neutral-700 bg-neutral-900 p-6 sm:p-8">
      <div className="relative flex items-start justify-between gap-6">
        <div>
          <p className="text-neutral-400">{greeting()}</p>
          <h2 className="mt-1 max-w-xl text-2xl font-semibold tracking-tight sm:text-3xl">
            <TextGenerate key={headline} text={headline} />
          </h2>
          {stats.overdue > 0 && (
            <p className="mt-3 inline-flex items-center gap-2 rounded-full border border-candy/40 bg-candy/10 px-3 py-1 text-sm font-medium text-candy">
              <span className="size-2 animate-pulse rounded-full bg-candy" />
              {stats.overdue} overdue
            </p>
          )}
        </div>
      </div>

      <div className="relative mt-6 grid gap-3 sm:grid-cols-3">
        {tiles.map(([name, value, note, dot]) => (
          <div key={name} className="rounded-xl border border-neutral-700 bg-neutral-800 p-4">
            <p className="flex items-center gap-2 text-sm text-neutral-400">
              <span className={"size-2 rounded-full " + dot} />
              {name}
            </p>
            <p className="mt-1 text-4xl font-semibold tabular-nums tracking-tight">
              <CountUp value={value} />
            </p>
            <p className="text-xs text-neutral-500">{note}</p>
          </div>
        ))}
      </div>

      <div className="relative mt-6">
        <div className="mb-2 flex justify-between text-sm text-neutral-400">
          <span>Overall progress</span>
          <span className="tabular-nums">{stats.percent}%</span>
        </div>
        <div
          role="progressbar"
          aria-label="Tasks completed"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={stats.percent}
          className="h-2 overflow-hidden rounded-full bg-white/10"
        >
          <motion.div
            className="h-full rounded-full bg-candy"
            initial={{ width: 0 }}
            animate={{ width: stats.percent + "%" }}
            transition={{ duration: 1, ease: "easeOut" }}
          />
        </div>
      </div>
    </div>
  );
}

function ActionCard({ icon, title, text }) {
  return (
    <span className="flex items-start gap-4">
      <span className="grid size-11 shrink-0 place-items-center rounded-xl border border-white/10 bg-white/5 text-candy transition-colors group-hover:bg-candy group-hover:text-white">
        <Icon name={icon} />
      </span>
      <span className="block">
        <span className="block text-lg font-semibold tracking-tight">{title}</span>
        <span className="mt-0.5 block text-sm text-neutral-400">{text}</span>
      </span>
      <Icon
        name="arrow"
        className="ml-auto size-5 shrink-0 self-center text-neutral-600 transition-all group-hover:translate-x-1 group-hover:text-white"
      />
    </span>
  );
}

/** Rows for one group of tasks. Open tasks come first, finished ones last. */
function TaskList({ tasks, busyId, onToggle, empty }) {
  if (!tasks.length)
    return (
      <p className="px-3 py-4 text-sm text-neutral-500">
        {empty}{" "}
        <Link
          href="/dashboard/tasks/new"
          className="font-semibold text-white underline underline-offset-4"
        >
          Add one
        </Link>
      </p>
    );
  const sorted = [...tasks].sort((a, b) => (a.status === "done") - (b.status === "done"));
  return (
    <ul className="grid gap-1">
      {sorted.map((task, i) => (
        <motion.li
          key={task.id}
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ delay: Math.min(i, 8) * 0.04 }}
        >
          <TaskRow task={task} busy={busyId === task.id} onToggle={onToggle} />
        </motion.li>
      ))}
    </ul>
  );
}

function TaskRow({ task, busy, onToggle }) {
  const done = task.status === "done";
  return (
    <div className="task-row" data-status={task.status}>
      <button
        type="button"
        className="tick"
        aria-pressed={done}
        aria-label={(done ? "Reopen " : "Mark done: ") + task.title}
        disabled={busy}
        onClick={() => onToggle(task)}
      >
        <Icon name="check" className="size-3.5" />
      </button>
      <Link href={"/dashboard/tasks/" + task.id} className="min-w-0 flex-1">
        <span
          className={
            "block truncate font-medium " +
            (done ? "text-neutral-500 line-through decoration-candy" : "")
          }
        >
          {task.title}
        </span>
        <span className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-neutral-500">
          <span className="status-pill">
            <i className="dot" />
            {label(task.status)}
          </span>
          {task.category_name && <span>{task.category_name}</span>}
          {task.deadline && (
            <span className={task.is_overdue ? "font-semibold text-candy" : ""}>
              {task.is_overdue ? "Overdue · " : "Due · "}
              {new Date(task.deadline).toLocaleString([], {
                dateStyle: "medium",
                timeStyle: "short",
              })}
            </span>
          )}
        </span>
      </Link>
    </div>
  );
}

/** Loading placeholder shaped like the page. */
function Skeleton() {
  return (
    <div className="grid animate-pulse gap-6" role="status" aria-label="Loading dashboard">
      <div className="h-72 rounded-2xl bg-white/5" />
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="h-24 rounded-2xl bg-white/5" />
        <div className="h-24 rounded-2xl bg-white/5" />
      </div>
      <div className="h-56 rounded-2xl bg-white/5" />
    </div>
  );
}

/** Dialog with a small form that creates a category. */
function CategoryModal({ open, onClose, api, onCreated }) {
  const [name, setName] = useState("");
  const [color, setColor] = useState("#dc1639");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  // Start fresh each time the dialog opens.
  useEffect(() => {
    if (open) {
      setName("");
      setColor("#dc1639");
      setError("");
    }
  }, [open]);

  async function submit(event) {
    event.preventDefault();
    if (saving) return;
    const trimmed = name.trim();
    if (!trimmed) {
      setError("Give the category a name.");
      return;
    }
    setSaving(true);
    setError("");
    try {
      await api("categories", "POST", { name: trimmed, color: color || null });
      onCreated(trimmed);
    } catch (e) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal open={open} onClose={onClose} title="New category">
      <form onSubmit={submit} className="form" noValidate>
        <h2 className="text-xl font-semibold tracking-tight">New category</h2>
        <Field id="category-name" label="Name" error={error} count={name.length} max={50}>
          <input
            id="category-name"
            maxLength={50}
            placeholder="Health, Study, Work…"
            value={name}
            aria-invalid={!!error}
            onChange={(e) => {
              setName(e.target.value);
              setError("");
            }}
          />
        </Field>
        <Group legend="Color" hint="Shown next to the category name.">
          <div className="choices colors">
            {[["", "None"], ...COLORS].map(([value, colorName]) => (
              <label key={value} className="choice swatch-choice">
                <input
                  type="radio"
                  name="color"
                  value={value}
                  checked={color === value}
                  onChange={() => setColor(value)}
                />
                <span title={colorName}>
                  <i className="swatch" style={{ background: value || "transparent" }} />
                  <b>{colorName}</b>
                </span>
              </label>
            ))}
          </div>
        </Group>
        <div className="flex gap-3">
          <button className="primary" disabled={saving}>
            {saving ? "Saving…" : "Create category"}
          </button>
          <button type="button" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </Modal>
  );
}
