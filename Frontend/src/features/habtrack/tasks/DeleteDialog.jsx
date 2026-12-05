import { useEffect, useRef } from "react";

/**
 * Confirmation dialog. `target` is { kind: "tasks" | "categories", row } or null (closed).
 */
export default function DeleteDialog({ target, onCancel, onConfirm }) {
  const dialog = useRef(null);

  useEffect(() => {
    const el = dialog.current;
    if (target && !el.open) el.showModal();
    if (!target && el.open) el.close();
  }, [target]);

  const isCategory = target?.kind === "categories";
  const row = target?.row;
  return (
    <dialog
      ref={dialog}
      className="delete-card"
      aria-labelledby="delete-title"
      aria-describedby="delete-description"
      onCancel={(event) => {
        event.preventDefault();
        onCancel();
      }}
    >
      <h2 id="delete-title">Delete {isCategory ? "category" : "task"}?</h2>
      <p id="delete-description">
        “{row?.title || row?.name}” will be permanently deleted.{" "}
        {isCategory
          ? "Tasks in this category are kept and become uncategorized."
          : row?.repeat_timezone
            ? "This task repeats, so deleting it also stops it repeating."
            : ""}
      </p>
      <div className="delete-actions">
        <button autoFocus onClick={onCancel}>
          Cancel
        </button>
        <button className="primary" onClick={onConfirm}>
          Delete
        </button>
      </div>
    </dialog>
  );
}
