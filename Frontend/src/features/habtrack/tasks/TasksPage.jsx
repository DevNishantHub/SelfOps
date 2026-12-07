import { useEffect, useRef, useState } from "react";
import { Link, navigate, useSearchParams } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import Icon from "../../../shared/ui/Icon.jsx";
import { useApi } from "../api.js";
import CategoryPanel from "../categories/CategoryPanel.jsx";
import DeleteDialog from "./DeleteDialog.jsx";
import TaskDetail from "./TaskDetail.jsx";
import TaskFilters from "./TaskFilters.jsx";
import TaskList from "./TaskList.jsx";
import { PAGE_SIZE, activeFilterCount, buildTaskQuery } from "./taskQuery.js";

const get = (api, path) => (signal) => api(path, "GET", undefined, signal);

/**
 * The Tasks page: a filterable, paged list on the left, the selected task on the
 * right, and category management below the list. Filters and the page number live
 * in the URL.
 */
export default function TasksPage({ token, signOut, selectedId }) {
  const api = useApi(token, signOut);
  const [params, setParams] = useSearchParams();
  const page = Math.max(0, Number(params.get("page")) || 0);
  const taskQuery = buildTaskQuery(params, page);
  const filtered = activeFilterCount(params) > 0;

  const options = useQuery(get(api, "options"), [api]);
  const categories = useQuery(get(api, "categories"), [api]);
  const summary = useQuery(get(api, "summary"), [api]);
  const tasks = useQuery((signal) => api.paged("tasks?" + taskQuery, signal), [api, taskQuery]);

  const [version, setVersion] = useState(0); // bumped after a change so the detail pane reloads
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState(null);
  const lock = useRef(false);

  // After deleting the last task of the last page, step back one page.
  const total = tasks.data?.total ?? 0;
  const lastPage = Math.max(0, Math.ceil(total / PAGE_SIZE) - 1);
  useEffect(() => {
    if (tasks.data && !tasks.loading && page > lastPage) setParams({ page: lastPage || null });
  }, [tasks.data, tasks.loading, page, lastPage, setParams]);

  const reloadAll = () => {
    summary.reload();
    tasks.reload();
    categories.reload();
    setVersion((v) => v + 1);
  };

  /** Runs one change request at a time, then refreshes everything on screen. */
  async function change(path, method, body) {
    if (lock.current) return false;
    lock.current = true;
    setBusy(true);
    setError("");
    try {
      await api(path, method, body);
      reloadAll();
      return true;
    } catch (e) {
      setError(e.message);
      return false;
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }

  async function confirmDelete() {
    const { kind, row } = deleteTarget;
    setDeleteTarget(null);
    const ok = await change(kind + "/" + row.id, "DELETE");
    if (ok && kind === "tasks" && String(row.id) === selectedId) navigate("/dashboard/tasks");
  }

  const saveCategory = async (row, body) => {
    // Throw so the category form can show the server's message (e.g. a duplicate name).
    await api("categories" + (row.id ? "/" + row.id : ""), row.id ? "PATCH" : "POST", body);
    reloadAll();
  };

  const firstError = options.error || categories.error || summary.error || tasks.error || error;
  const everything = summary.data?.total ?? 0;
  const done = summary.data?.by_status.done || 0;
  const overdue = summary.data?.overdue || 0;
  const loaded = options.data && categories.data && summary.data;

  return (
    <main className="tasks-page">
      <DeleteDialog
        target={deleteTarget}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={confirmDelete}
      />
      <div className="page-heading w-fit rounded-2xl bg-neutral-900 px-5 py-3 text-white">
        <Icon name="tasks" className="size-7 text-candy" />
        <h1>
          Tasks<span>.</span>
        </h1>
      </div>
      {tasks.loading && !tasks.data && <p role="status">Loading tasks…</p>}
      {firstError && (
        <p role="alert">
          {firstError}{" "}
          <button
            onClick={() => {
              setError("");
              reloadAll();
              options.reload();
            }}
          >
            Reload data
          </button>
        </p>
      )}
      {loaded && tasks.data && (
        <div
          className={
            "task-workspace" +
            (everything || selectedId ? " viewer" : "") +
            (selectedId ? " viewing" : "")
          }
          aria-busy={busy || tasks.loading}
        >
          <aside aria-label="Task list">
            <section className="panel">
              {everything === 0 && !filtered ? (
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
                    {done} of {everything} completed{overdue > 0 && " · " + overdue + " overdue"}
                  </p>
                  <TaskFilters
                    params={params}
                    setParams={setParams}
                    options={options.data}
                    categories={categories.data}
                  />
                  <TaskList
                    tasks={tasks.data.items}
                    total={tasks.data.total}
                    page={page}
                    onPage={(p) => setParams({ page: p || null }, { replace: false })}
                    selectedId={selectedId}
                    filtered={filtered}
                  />
                </>
              )}
            </section>
            <CategoryPanel
              categories={categories.data}
              onSave={saveCategory}
              onDelete={(row) => setDeleteTarget({ kind: "categories", row })}
            />
          </aside>
          {selectedId ? (
            <TaskDetail
              key={selectedId}
              id={selectedId}
              api={api}
              version={version}
              statuses={options.data.statuses}
              onStatus={(status) => change("tasks/" + selectedId + "/status", "PATCH", { status })}
              onDelete={(row) => setDeleteTarget({ kind: "tasks", row })}
            />
          ) : (
            everything > 0 && (
              <section className="viewer-prompt">
                <h2>Choose a task</h2>
                <p>Open a task to see its details or update its status.</p>
              </section>
            )
          )}
        </div>
      )}
    </main>
  );
}
