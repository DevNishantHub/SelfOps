// Small building blocks shared by the forms: a labelled field and a group of choices.

/** One labelled input with optional hint, character counter and error text. */
export function Field({ id, label, hint, error, count, max, children }) {
  return (
    <div className="field">
      <div className="field-top">
        <label htmlFor={id}>{label}</label>
        {max && (
          <span className={"count" + (count > max * 0.9 ? " near" : "")}>
            {count}/{max}
          </span>
        )}
      </div>
      {hint && (
        <p className="hint" id={id + "-hint"}>
          {hint}
        </p>
      )}
      {children}
      {error && (
        <p className="field-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

/** A set of radio choices (type, status, category...) under one legend. */
export function Group({ legend, hint, error, children }) {
  return (
    <fieldset className="field group">
      <legend>{legend}</legend>
      {hint && <p className="hint">{hint}</p>}
      {children}
      {error && (
        <p className="field-error" role="alert">
          {error}
        </p>
      )}
    </fieldset>
  );
}
