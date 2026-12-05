import { useState } from "react";
import { Field, Group } from "../../../shared/forms.jsx";
import Swatch from "../../../shared/ui/Swatch.jsx";
import { COLORS } from "../constants.js";

/**
 * Name and color form for creating or editing a category.
 * `onSubmit({ name, color })` returns a promise; a rejection is shown as the error.
 */
export default function CategoryForm({
  idPrefix = "category",
  initial,
  submitLabel,
  onSubmit,
  onCancel,
}) {
  const [name, setName] = useState(initial?.name ?? "");
  const [color, setColor] = useState((initial?.color ?? "").toLowerCase());
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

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
      await onSubmit({ name: trimmed, color: color || null });
    } catch (e) {
      setError(e.message);
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit} className="form" noValidate>
      <Field id={idPrefix + "-name"} label="Name" error={error} count={name.length} max={50}>
        <input
          id={idPrefix + "-name"}
          autoFocus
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
                name={idPrefix + "-color"}
                value={value}
                checked={color === value}
                onChange={() => setColor(value)}
              />
              <span title={colorName}>
                <Swatch color={value} />
                <b>{colorName}</b>
              </span>
            </label>
          ))}
        </div>
      </Group>
      <div className="form-actions">
        <button className="primary" disabled={saving}>
          {saving ? "Saving…" : submitLabel}
        </button>
        <button type="button" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
