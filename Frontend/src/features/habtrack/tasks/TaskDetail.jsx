import { useEffect, useState } from "react";
import { Link } from "../../../shared/nav.jsx";

const date = value => value ? new Date(value).toLocaleString() : "No due date";

export default function TaskDetail({id, api, version, statuses, actions, change}) {
  const [task, setTask] = useState(null);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    api("tasks/" + id, "GET", undefined, controller.signal)
      .then(value => { if (!controller.signal.aborted) setTask(value); })
      .catch(err => { if (!controller.signal.aborted) setError(err.message); });
    return () => controller.abort();
  }, [api,id,version,retry]);

  return <section className="panel task-detail" aria-label="Task details">
    <Link href="/dashboard/tasks">Back to tasks</Link>
    {error ? <p role="alert">Could not open task ({error}). <button onClick={()=>setRetry(n=>n+1)}>Retry</button></p>
      : !task ? <p role="status">Loading task…</p> : <>
        <h2>{task.title}</h2>
        <p>{task.description || "No description added."}</p>
        <label>Status<select value={task.status} onChange={e=>change("tasks/"+id+"/status","PATCH",{status:e.target.value})}>
          {statuses.map(s=><option key={s} value={s}>{s.replaceAll("_"," ")}</option>)}
        </select></label>
        <dl>
          <dt>{task.is_overdue ? "Overdue" : "Due"}</dt><dd>{date(task.deadline)}</dd>
          <dt>Type</dt><dd>{task.type.replaceAll("_"," ")}</dd>
          <dt>Repeat schedule</dt>
          <dd>{task.repeat_timezone
            ? (task.type === "weekly" ? "Every week" : "Every day")
            : "Does not repeat"}</dd>
          <dt>Category</dt><dd>{task.category_name || "Uncategorized"}</dd>
          <dt>Created</dt><dd>{date(task.created_at)}</dd>
          <dt>Updated</dt><dd>{date(task.updated_at)}</dd>
          {task.completed_at && <><dt>Completed</dt><dd>{date(task.completed_at)}</dd></>}
        </dl>
        {actions("tasks",task)}
      </>}
  </section>;
}
