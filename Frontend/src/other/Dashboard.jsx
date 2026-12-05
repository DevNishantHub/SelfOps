import { useState, useEffect, useCallback, useRef } from "react";

const label = (value) => value.replaceAll("_", " ");
const local = (value) => {
  if (!value) return "";
  const d = new Date(value);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
};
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
export default function Dashboard({ token, logout }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const [version, refresh] = useState(0);
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(0);
  const [editor, edit] = useState(null);
  const api = useCallback(
    async (path, method = "GET", body, signal) => {
      const res = await fetch("/habtrack/" + path, {
        method,
        signal,
        headers: {
          Authorization: "Bearer " + token,
          "Content-Type": "application/json",
        },
        body: JSON.stringify(body),
      });
      if (res.status === 401) logout("Please sign in again.");
      if (!res.ok)
        throw Error(
          (await res.json().catch(() => ({}))).error ||
            "Request failed (" + res.status + ").",
        );
      if (res.status !== 204) return res.json();
    },
    [token, logout],
  );
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    Promise.all(
      [
        "options",
        "summary",
        "categories",
        "tasks?limit=21&offset=" + page * 20 + "&" + query,
      ].map((p) => api(p, "GET", undefined, controller.signal)),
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
      edit(null);
      refresh((v) => v + 1);
    } catch (e) {
      setError(e.message);
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  function save(event) {
    event.preventDefault();
    const { kind, row } = editor;
    const body = Object.fromEntries(new FormData(event.currentTarget));
    if (kind === "tasks") {
      body.category_id = Number(body.category_id) || null;
      body.deadline =
        body.deadline === local(row.deadline)
          ? (row.deadline ?? null)
          : body.deadline
            ? new Date(body.deadline).toISOString()
            : null;
    } else body.color = body.color || null;
    if (row.id)
      for (const k of Object.keys(body)) if (body[k] === row[k]) delete body[k];
    change(
      kind + (row.id ? "/" + row.id : ""),
      row.id ? "PATCH" : "POST",
      body,
    );
  }
  function filters(event) {
    event.preventDefault();
    const params = new URLSearchParams();
    for (const [k, v] of new FormData(event.currentTarget)) {
      if (!v) continue;
      if (k === "category_id" && v === "none")
        params.set("uncategorized", "true");
      else params.set(k, k.startsWith("due_") ? new Date(v).toISOString() : v);
    }
    setPage(0);
    setQuery(params.toString());
  }
  const actions = (kind, row) => (
    <div className="controls">
      <button onClick={() => edit({ kind, row })}>Edit</button>
      <button
        onClick={() => {
          if (confirm("Delete " + (row.title || row.name) + "?"))
            change(kind + "/" + row.id, "DELETE");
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
  return (
    <main>
      <small>Personal workspace</small>
      <h1>
        HabTrack<span>.</span>
      </h1>
      {loading && <p role="status">Updating workspace…</p>}
      {error && (
        <p role="alert">
          {error}{" "}
          <button onClick={() => refresh((v) => v + 1)}>Reload data</button>
        </p>
      )}
      {data && (
        <fieldset disabled={busy || loading}>
          <div className="metrics">
            {Object.entries({
              "All tasks": data.summary.total,
              Completed: data.summary.by_status.done || 0,
              Overdue: data.summary.overdue,
            }).map(([key, value]) => (
              <div key={key}>
                {key}
                <strong>{value}</strong>
              </div>
            ))}
          </div>
          {editor ? (
            <form key={editor.kind + row.id} onSubmit={save} className="panel">
              <h2>
                {row.id ? "Edit" : "New"}{" "}
                {editor.kind === "tasks" ? "task" : "category"}
              </h2>
              {editor.kind === "tasks" ? (
                <>
                  <label>
                    Title
                    <input
                      autoFocus
                      required
                      name="title"
                      defaultValue={row.title}
                    />
                  </label>
                  <label>
                    Description
                    <textarea
                      name="description"
                      defaultValue={row.description}
                    />
                  </label>
                  <Select
                    name="type"
                    values={data.options.types}
                    value={row.type}
                  />
                  <Select
                    name="status"
                    values={data.options.statuses}
                    value={row.status}
                  />
                  {category(row.category_id)}
                  <label>
                    Deadline (required for long term)
                    <input
                      type="datetime-local"
                      name="deadline"
                      defaultValue={local(row.deadline)}
                    />
                  </label>
                </>
              ) : (
                <>
                  <label>
                    Name
                    <input
                      required
                      autoFocus
                      name="name"
                      defaultValue={row.name}
                    />
                  </label>
                  <label>
                    Color (optional)
                    <input
                      name="color"
                      pattern="#[0-9a-fA-F]{6}"
                      placeholder="#DC1639"
                      defaultValue={row.color}
                    />
                  </label>
                </>
              )}
              <div className="controls">
                <button className="primary">Save</button>
                <button type="button" onClick={() => edit(null)}>
                  Cancel
                </button>
              </div>
            </form>
          ) : null}
          <div hidden={!!editor}>
            <div className="columns">
              <section className="panel">
                <header>
                  <h2>Tasks</h2>
                  <button
                    className="primary"
                    onClick={() => edit({ kind: "tasks", row: {} })}
                  >
                    New task
                  </button>
                </header>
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
                  <details>
                    <summary>Filters</summary>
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
                      <input type="checkbox" name="overdue" value="true" />{" "}
                      Overdue only
                    </label>
                  </details>
                  <div className="controls">
                    <button>Apply</button>
                    <button type="reset">Clear</button>
                  </div>
                </form>
                {!data.tasks.length && (
                  <p>
                    {query ? "No matching tasks." : "Create your first task."}
                  </p>
                )}
                {data.tasks.slice(0, 20).map((t) => (
                  <article key={t.id}>
                    <small>
                      {label(t.type)} · {t.category_name || "Uncategorized"}
                    </small>
                    <h3>{t.title}</h3>
                    {t.description && <p>{t.description}</p>}
                    {t.deadline && (
                      <p>
                        {t.is_overdue ? "Overdue" : "Due"} ·{" "}
                        {new Date(t.deadline).toLocaleString()}
                      </p>
                    )}
                    <select
                      aria-label={"Status for " + t.title}
                      value={t.status}
                      onChange={(e) =>
                        change("tasks/" + t.id + "/status", "PATCH", {
                          status: e.target.value,
                        })
                      }
                    >
                      {data.options.statuses.map((s) => (
                        <option key={s} value={s}>
                          {label(s)}
                        </option>
                      ))}
                    </select>
                    {actions("tasks", t)}
                  </article>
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
              </section>
              <section className="panel">
                <header>
                  <h2>Categories</h2>
                  <button onClick={() => edit({ kind: "categories", row: {} })}>
                    Add
                  </button>
                </header>
                {!data.categories.length && (
                  <p>Add a category to organize tasks.</p>
                )}
                {data.categories.map((c) => (
                  <article key={c.id}>
                    <h3
                      style={{
                        borderLeft: "4px solid " + (c.color || "black"),
                        paddingLeft: 10,
                      }}
                    >
                      {c.name}
                    </h3>
                    {actions("categories", c)}
                  </article>
                ))}
              </section>
            </div>
          </div>
        </fieldset>
      )}
    </main>
  );
}
