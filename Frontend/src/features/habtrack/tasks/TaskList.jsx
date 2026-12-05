import { Link } from "../../../shared/router.jsx";
import { label } from "../constants.js";
import { PAGE_SIZE } from "./taskQuery.js";

/** One page of task rows plus Previous/Next. `total` is the number of matches over all pages. */
export default function TaskList({ tasks, total, page, onPage, selectedId, filtered }) {
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  return (
    <>
      {!tasks.length && (
        <div className="empty">
          <p>{filtered ? "No matching tasks." : "No tasks yet."}</p>
        </div>
      )}
      {tasks.map((task) => (
        <Link
          key={task.id}
          href={"/dashboard/tasks/" + task.id}
          className="viewer-row"
          aria-current={String(task.id) === selectedId ? "page" : undefined}
        >
          <strong>{task.title}</strong>
          <span>{label(task.status)}</span>
          <small>
            {task.deadline
              ? (task.is_overdue ? "Overdue · " : "Due · ") +
                new Date(task.deadline).toLocaleDateString()
              : "No due date"}
          </small>
        </Link>
      ))}
      {pages > 1 && (
        <div className="controls">
          <button disabled={page === 0} onClick={() => onPage(page - 1)}>
            Previous
          </button>
          <span aria-live="polite">
            Page {page + 1} of {pages}
          </span>
          <button disabled={page + 1 >= pages} onClick={() => onPage(page + 1)}>
            Next
          </button>
        </div>
      )}
    </>
  );
}
