import { useState } from "react";
import Swatch from "../../../shared/ui/Swatch.jsx";
import CategoryForm from "./CategoryForm.jsx";

/**
 * The "Manage categories" section of the Tasks page: list, create, edit.
 * `onSave(row, body)` / `onDelete(row)` do the work; the page reloads afterwards.
 */
export default function CategoryPanel({ categories, onSave, onDelete }) {
  const [editing, setEditing] = useState(null); // null, {} for a new one, or a category

  async function save(body) {
    const changes = editing.id
      ? Object.fromEntries(
          Object.entries(body).filter(([key, value]) => value !== (editing[key] ?? null)),
        )
      : body;
    if (Object.keys(changes).length) await onSave(editing, changes);
    setEditing(null);
  }

  return (
    <details className="category-tools" open={editing ? true : undefined}>
      <summary>Manage categories</summary>
      <header>
        <h2>Categories</h2>
        {!editing && <button onClick={() => setEditing({})}>New category</button>}
      </header>
      {editing && (
        <div className="panel">
          <h3>{editing.id ? "Edit category" : "New category"}</h3>
          <CategoryForm
            key={editing.id || "new"}
            idPrefix="manage-category"
            initial={editing}
            submitLabel="Save category"
            onSubmit={save}
            onCancel={() => setEditing(null)}
          />
        </div>
      )}
      {!categories.length && !editing && (
        <div className="empty">
          <p>Group related tasks under a name like Work or Study.</p>
        </div>
      )}
      {categories.map((c) => (
        <article key={c.id}>
          <h3 className="category-name">
            <Swatch color={c.color} />
            {c.name}
          </h3>
          <div className="controls">
            <button onClick={() => setEditing(c)}>Edit</button>
            <button onClick={() => onDelete(c)}>Delete</button>
          </div>
        </article>
      ))}
    </details>
  );
}
