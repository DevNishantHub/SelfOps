import TaskDetail from "./tasks/TaskDetail.jsx";
import { useState, useEffect, useRef } from "react";
import { useApi } from "./api.js";
import { Field, Group } from "../../shared/forms.jsx";
import { Link, navigate } from "../../shared/nav.jsx";
import { COLORS, label } from "./constants.js";

function Select({ name, values, value, all }) {
  return (
    <label>
      {name}
      <select name={name} defaultValue={value}>
        {all && <option value="">All</option>}
        {values.map((v) => (
          <option key={v} value={v}>
            {label(v)}
          </option>
        ))}
      </select>
    </label>
  );
}
export default function Dashboard({ token, logout, selectedId }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const [version, refresh] = useState(0);
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(0);
  const [editor, edit] = useState(null);
  const [deleteTarget, setDeleteTarget] = useState(null);
  const deleteDialog = useRef(null);
  const api = useApi(token, logout);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    Promise.all(
      ["options", "summary", "categories", "tasks?limit=21&offset=" + page * 20 + "&" + query].map(
        (p) => api(p, "GET", undefined, controller.signal),
      ),
    )
      .then(([options, summary, categories, tasks]) => {
        if (controller.signal.aborted) return;
        if (!tasks.length && page > 0) {
          setPage(page - 1);
          return;
        }
        setData({ options, summary, categories, tasks });
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [api, query, page, version]);
  async function change(path, method, body) {
    if (lock.current) return;
    lock.current = true;
    setBusy(true);
    setError("");
    try {
      await api(path, method, body);
      if (
        method === "DELETE" &&
        path.startsWith("tasks/") &&
        location.pathname.replace(/\/$/, "") === "/dashboard/" + path
      )
        navigate("/dashboard/tasks");
      edit(null);
      refresh((v) => v + 1);
    } catch (e) {
      setError(e.message);
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  // Saves the category form (tasks have their own page, see TaskForm).
  function save(event) {
    event.preventDefault();
    const { row } = editor;
    const body = Object.fromEntries(new FormData(event.currentTarget));
    body.name = body.name.trim();
    body.color = body.color || null;
    if (row.id) {
      if (body.name === row.name) delete body.name;
      if (body.color === (row.color ?? null)) delete body.color;
    }
    change("categories" + (row.id ? "/" + row.id : ""), row.id ? "PATCH" : "POST", body);
  }
  function filters(event) {
    event.preventDefault();
    const params = new URLSearchParams();
    for (const [k, v] of new FormData(event.currentTarget)) {
      if (!v) continue;
      if (k === "category_id" && v === "none") params.set("uncategorized", "true");
      else params.set(k, k.startsWith("due_") ? new Date(v).toISOString() : v);
    }
    setPage(0);
    setQuery(params.toString());
  }
  // Edit/Delete buttons. Tasks edit on their own page; categories edit inline.
  const actions = (kind, row) => (
    <div className="controls">
      {kind === "tasks" ? (
        <Link className="button" href={"/dashboard/tasks/" + row.id + "/edit"}>
          Edit
        </Link>
      ) : (
        <button onClick={() => edit({ kind, row })}>Edit</button>
      )}
      <button
        onClick={() => {
          setDeleteTarget({ kind, row });
          deleteDialog.current.showModal();
        }}
      >
        Delete
      </button>
    </div>
  );
  const category = (value, filter) => (
    <label>
      Category
      <select name="category_id" defaultValue={value ?? ""}>
        {filter && <option value="">All</option>}
        <option value={filter ? "none" : ""}>Uncategorized</option>
        {data.categories.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </select>
    </label>
  );
  const row = editor?.row;
  const total = data?.summary.total ?? 0;
  const done = data?.summary.by_status.done || 0;
  return (
    <main>
      <dialog
        ref={deleteDialog}
        className="delete-card"
        aria-labelledby="delete-title"
        aria-describedby="delete-description"
        onClose={() => setDeleteTarget(null)}
      >
        <h2 id="delete-title">
          Delete {deleteTarget?.kind === "categories" ? "category" : "task"}?
        </h2>
        <p id="delete-description">
          “{deleteTarget?.row.title || deleteTarget?.row.name}” will be permanently deleted.
        </p>
        <div className="delete-actions">
          <button autoFocus onClick={() => deleteDialog.current.close()}>
            Cancel
          </button>
          <button
            className="primary"
            onClick={() => {
              deleteDialog.current.close();
              change(deleteTarget.kind + "/" + deleteTarget.row.id, "DELETE");
            }}
          >
            Delete
          </button>
        </div>
      </dialog>
      <div className="page-heading">
        <h1>
          HabTrack<span>.</span>
        </h1>
      </div>
      {loading && <p role="status">Updating workspace…</p>}
      {error && (
        <p role="alert">
          {error} <button onClick={() => refresh((v) => v + 1)}>Reload data</button>
        </p>
      )}
      {data && (
        <fieldset disabled={busy || loading}>
          {editor ? (
            <form key={"category" + (row.id || "new")} onSubmit={save} className="panel form">
              <h2>{row.id ? "Edit category" : "New category"}</h2>
              <Field id="name" label="Name">
                <input
                  id="name"
                  name="name"
                  autoFocus
                  required
                  maxLength={50}
                  placeholder="Health, Study, Work…"
                  defaultValue={row.name}
                />
              </Field>
              <Group legend="Color" hint="Shown next to the category name.">
                <div className="choices colors">
                  {[["", "None"], ...COLORS].map(([value, name]) => (
                    <label key={value} className="choice swatch-choice">
                      <input
                        type="radio"
                        name="color"
                        value={value}
                        defaultChecked={(row.color ?? "").toLowerCase() === value}
                      />
                      <span title={name}>
                        <i className="swatch" style={{ background: value || "white" }} />
                        <b>{name}</b>
                      </span>
                    </label>
                  ))}
                </div>
              </Group>
              <div className="form-actions">
                <button className="primary">Save category</button>
                <button type="button" onClick={() => edit(null)}>
                  Cancel
                </button>
              </div>
            </form>
          ) : null}
          <div hidden={!!editor}>
            <div
              className={
                "task-workspace" +
                (total || selectedId ? " viewer" : "") +
                (selectedId ? " viewing" : "")
              }
            >
              <aside aria-label="Task list">
                <section className="panel">
                  {total === 0 ? (
                    <div className="first-task">
                      <h2>What’s one thing you want to get done?</h2>
                      <p>
                        Start with something small, like “Read 10 pages.” Once saved, your task will
                        appear here so you can mark it done.
                      </p>
                      <Link className="button primary" href="/dashboard/tasks/new">
                        Create your first task
                      </Link>
                    </div>
                  ) : (
                    <>
                      <header>
                        <h2>Your tasks</h2>
                        <Link className="button primary" href="/dashboard/tasks/new">
                          New task
                        </Link>
                      </header>
                      <p>
                        {done} of {total} completed
                        {data.summary.overdue > 0 && " · " + data.summary.overdue + " overdue"}
                      </p>
                      <details>
                        <summary>
                          {query ? "Search and filters (active)" : "Search and filter tasks"}
                        </summary>
                        <form
                          onSubmit={filters}
                          onReset={() => {
                            setQuery("");
                            setPage(0);
                          }}
                        >
                          <label>
                            Search titles
                            <input name="q" type="search" />
                          </label>

                          <Select name="type" values={data.options.types} all />
                          <Select name="status" values={data.options.statuses} all />
                          {category("", true)}
                          <label>
                            Due from
                            <input type="datetime-local" name="due_after" />
                          </label>
                          <label>
                            Due through
                            <input type="datetime-local" name="due_before" />
                          </label>
                          <label>
                            <input type="checkbox" name="overdue" value="true" /> Overdue only
                          </label>
                          <div className="controls">
                            <button>Apply</button>
                            <button type="reset">Clear</button>
                          </div>
                        </form>
                      </details>
                      {!data.tasks.length && (
                        <div className="empty">
                          <p>{query ? "No matching tasks." : "Create your first task."}</p>
                        </div>
                      )}
                      {data.tasks.slice(0, 20).map((task) => (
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
                      {(page > 0 || data.tasks.length > 20) && (
                        <div className="controls">
                          <button disabled={!page} onClick={() => setPage(page - 1)}>
                            Previous
                          </button>
                          <button
                            disabled={data.tasks.length <= 20}
                            onClick={() => setPage(page + 1)}
                          >
                            Next
                          </button>
                        </div>
                      )}
                    </>
                  )}
                </section>
                <details className="category-tools">
                  <summary>Manage categories</summary>
                  <header>
                    <h2>Categories</h2>
                    <button onClick={() => edit({ kind: "categories", row: {} })}>
                      New category
                    </button>
                  </header>
                  {!data.categories.length && (
                    <div className="empty">
                      <p>Group related tasks under a name like Work or Study.</p>
                    </div>
                  )}
                  {data.categories.map((c) => (
                    <article key={c.id}>
                      <h3 className="category-name">
                        <span className="swatch" style={{ background: c.color || "black" }} />
                        {c.name}
                      </h3>
                      {actions("categories", c)}
                    </article>
                  ))}
                </details>
              </aside>
              {selectedId ? (
                <TaskDetail
                  key={selectedId}
                  id={selectedId}
                  api={api}
                  version={version}
                  statuses={data.options.statuses}
                  actions={actions}
                  change={change}
                />
              ) : (
                total > 0 && (
                  <section className="viewer-prompt">
                    <h2>Choose a task</h2>
                    <p>Open a task to see its details or update its status.</p>
                  </section>
                )
              )}
            </div>
          </div>
        </fieldset>
      )}
    </main>
  );
}
