import { useId, useState } from "react";
import { Field, Group } from "../../../shared/forms.jsx";
import Swatch from "../../../shared/ui/Swatch.jsx";
import { COLORS } from "../../habtrack/constants.js";
import { buildBody, initialValues } from "./entryForm.js";

/**
 * A form built from a field list (see entryForm.js). `onSubmit(body)` returns
 * a promise; if it rejects, the message is shown above the buttons.
 */
export default function EntryForm({ fields, item, fixed, today, submitLabel, onSubmit, onCancel }) {
  const prefix = useId();
  const [values, setValues] = useState(() => initialValues(fields, item, today));
  fields = fields.map((f) =>
    f.requiredWhen ? { ...f, required: f.required || f.requiredWhen(values) } : f,
  );
  const [errors, setErrors] = useState({});
  const [formError, setFormError] = useState("");
  const [saving, setSaving] = useState(false);

  const set = (name, value) => {
    setValues((v) => ({ ...v, [name]: value }));
    setErrors((e) => ({ ...e, [name]: undefined }));
  };

  async function submit(event) {
    event.preventDefault();
    if (saving) return;
    const result = buildBody(fields, values, fixed);
    if (result.errors) {
      setErrors(result.errors);
      setFormError("");
      return;
    }
    setSaving(true);
    setFormError("");
    try {
      await onSubmit(result.body);
    } catch (e) {
      setFormError(e.message);
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit} className="form" noValidate>
      {fields.map((f, i) => {
        const id = prefix + "-" + f.name;
        const error = errors[f.name];
        if (f.type === "color") {
          return (
            <Group key={f.name} legend={f.label} hint={f.hint} error={error}>
              <div className="choices colors">
                {[["", "None"], ...COLORS].map(([value, name]) => (
                  <label key={value} className="choice swatch-choice">
                    <input
                      type="radio"
                      name={id}
                      value={value}
                      checked={values[f.name].toLowerCase() === value}
                      onChange={() => set(f.name, value)}
                    />
                    <span title={name}>
                      <Swatch color={value} />
                      <b>{name}</b>
                    </span>
                  </label>
                ))}
              </div>
            </Group>
          );
        }
        const common = {
          id,
          value: values[f.name],
          "aria-invalid": !!error,
          onChange: (e) => set(f.name, e.target.value),
        };
        return (
          <Field
            key={f.name}
            id={id}
            label={f.label + (f.required ? "" : " (optional)")}
            hint={f.hint}
            error={error}
            count={f.max ? values[f.name].length : undefined}
            max={f.max}
          >
            {f.type === "textarea" ? (
              <textarea {...common} rows={2} maxLength={f.max} placeholder={f.placeholder} />
            ) : f.type === "select" ? (
              <select {...common}>
                <option value="">{f.required ? "Choose…" : "None"}</option>
                {f.options.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            ) : (
              <>
                <input
                  {...common}
                  type={f.type === "date" ? "date" : "text"}
                  inputMode={f.type === "money" || f.type === "percent" ? "decimal" : undefined}
                  autoComplete="off"
                  autoFocus={i === 0}
                  maxLength={f.max}
                  placeholder={
                    f.type === "money" ? "0.00" : f.type === "percent" ? "7.25" : f.placeholder
                  }
                  list={f.suggestions ? id + "-list" : undefined}
                />
                {f.suggestions && (
                  <datalist id={id + "-list"}>
                    {f.suggestions.map((s) => (
                      <option key={s} value={s} />
                    ))}
                  </datalist>
                )}
              </>
            )}
          </Field>
        );
      })}
      {formError && (
        <p role="alert" className="m-0">
          {formError}
        </p>
      )}
      <div className="form-actions">
        <button className="primary" disabled={saving}>
          {saving ? "Saving…" : submitLabel}
        </button>
        <button type="button" disabled={saving} onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
