import { Link } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import { label } from "../constants.js";

const date = (value) => (value ? new Date(value).toLocaleString() : "No due date");
const HISTORY_LENGTH = 14;

/** "Current" for the live occurrence; "Done" or "Missed" for past ones. */
const occurrenceLabel = (t) =>
  !t.superseded_at ? "Current · " + label(t.status) : t.status === "done" ? "Done" : "Missed";

/** Recent occurrences of a repeating task, newest first. */
function History({ api, seriesId, currentId, version }) {
  const { data } = useQuery(
    (signal) =>
      api(
        `tasks?series_id=${seriesId}&newest_first=true&limit=${HISTORY_LENGTH + 1}`,
        "GET",
        undefined,
        signal,
      ),
    [api, seriesId, version],
  );
  const past = data?.filter((t) => t.id !== currentId).slice(0, HISTORY_LENGTH);
  if (!past?.length) return null;
  return (
    <section aria-label="Earlier occurrences">
      <h3>Earlier occurrences</h3>
      <ul className="occurrences">
        {past.map((t) => (
          <li key={t.id} data-status={t.status}>
            <span>{t.deadline ? new Date(t.deadline).toLocaleDateString() : "—"}</span>
            <span>{occurrenceLabel(t)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * The right-hand pane of the Tasks page.
 * `onStatus(status)` changes the status; `onDelete(task)` asks to delete.
 */
export default function TaskDetail({ id, api, version, statuses, onStatus, onDelete }) {
  const {
    data: task,
    error,
    reload,
  } = useQuery((signal) => api("tasks/" + id, "GET", undefined, signal), [api, id, version]);

  return (
    <section className="panel task-detail" aria-label="Task details">
      <Link href="/dashboard/tasks">Back to tasks</Link>
      {error ? (
        <p role="alert">
          Could not open task ({error}) <button onClick={reload}>Retry</button>
        </p>
      ) : !task ? (
        <p role="status">Loading task…</p>
      ) : (
        <>
          <h2>{task.title}</h2>
          <p>{task.description || "No description added."}</p>
          <label>
            Status
            <select value={task.status} onChange={(e) => onStatus(e.target.value)}>
              {statuses.map((s) => (
                <option key={s} value={s}>
                  {label(s)}
                </option>
              ))}
            </select>
          </label>
          <dl>
            <dt>{task.is_overdue ? "Overdue" : "Due"}</dt>
            <dd>{date(task.deadline)}</dd>
            <dt>Type</dt>
            <dd>{label(task.type)}</dd>
            <dt>Repeat schedule</dt>
            <dd>
              {task.repeat_timezone
                ? task.type === "weekly"
                  ? "Every week"
                  : "Every day"
                : task.superseded_at
                  ? "Past occurrence"
                  : "Does not repeat"}
            </dd>
            <dt>Category</dt>
            <dd>{task.category_name || "Uncategorized"}</dd>
            <dt>Created</dt>
            <dd>{date(task.created_at)}</dd>
            <dt>Updated</dt>
            <dd>{date(task.updated_at)}</dd>
            {task.completed_at && (
              <>
                <dt>Completed</dt>
                <dd>{date(task.completed_at)}</dd>
              </>
            )}
          </dl>
          {task.series_id && (
            <History api={api} seriesId={task.series_id} currentId={task.id} version={version} />
          )}
          <div className="controls">
            <Link className="button" href={"/dashboard/tasks/" + task.id + "/edit"}>
              Edit
            </Link>
            <button onClick={() => onDelete(task)}>Delete</button>
          </div>
        </>
      )}
    </section>
  );
}
