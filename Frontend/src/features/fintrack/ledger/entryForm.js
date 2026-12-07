import { MAX_MINOR, minorToInput, parseMoney } from "../money.js";

// Turns the field list of a FinTrack form into form values and, on submit,
// into the JSON body the API wants. A field is:
//
//   { name, label, type, required?, options?, numeric?, allowZero?, max?, ... }
//
// type: "money" (typed in rupees, sent as paise), "percent" (typed as 7.25,
// sent as basis points: 725), "date" (noToday: a new form starts blank), "text",
// "textarea", "select" (options are [value, label]; numeric sends a number,
// boolean sends true/false, a blank optional select sends null) or "color"
// (a #rrggbb value or none).

const DATE = /^\d{4}-\d{2}-\d{2}$/;
const COLOR = /^#[0-9a-f]{6}$/i;

/** The starting values of a form: the edited item's, or empty ones (dates start today). */
export function initialValues(fields, item, today) {
  const values = {};
  for (const f of fields) {
    const stored = item?.[f.name];
    if (stored === null || stored === undefined) {
      values[f.name] = !item && f.type === "date" && !f.noToday ? today : (f.defaultValue ?? "");
    } else if (f.type === "money" || f.type === "percent") {
      values[f.name] = minorToInput(stored);
    } else {
      values[f.name] = String(stored);
    }
  }
  return values;
}

/**
 * Checks the values and builds the request body. Returns { body } when every
 * field is fine, or { errors } mapping field names to messages. `fixed` holds
 * values the page always sends (for example { kind: "earned" }).
 */
export function buildBody(fields, values, fixed = {}) {
  const body = { ...fixed };
  const errors = {};
  for (const f of fields) {
    const raw = String(values[f.name] ?? "");
    const text = raw.trim();
    const what = f.label.toLowerCase();
    const blank = text === "";

    if (blank && f.type !== "textarea" && f.type !== "text") {
      if (f.required) {
        errors[f.name] = f.type === "select" ? "Choose " + what + "." : "Enter " + what + ".";
      } else {
        body[f.name] = null;
      }
      continue;
    }

    switch (f.type) {
      case "money": {
        const negative = f.signed && text.startsWith("-");
        const amount = parseMoney(negative ? text.slice(1) : text);
        const minor = negative && amount !== null ? -amount : amount;
        if (minor === null) {
          errors[f.name] =
            "Use an amount like 1250 or 1250.50 (up to " +
            (MAX_MINOR / 100).toLocaleString("en-IN") +
            ").";
        } else if (minor === 0 && !f.allowZero) {
          errors[f.name] = "The amount must be more than zero.";
        } else {
          body[f.name] = minor;
        }
        break;
      }
      case "percent": {
        const bp = parseMoney(text);
        if (bp === null || bp > 10000) errors[f.name] = "Use a rate like 7 or 7.25 (0 to 100).";
        else body[f.name] = bp;
        break;
      }
      case "date":
        if (!DATE.test(text) || Number.isNaN(Date.parse(text)))
          errors[f.name] = "Pick a valid date.";
        else body[f.name] = text;
        break;
      case "select":
        if (!f.options.some(([value]) => String(value) === text))
          errors[f.name] = "Choose " + what + ".";
        else body[f.name] = f.numeric ? Number(text) : f.boolean ? text === "true" : text;
        break;
      case "color":
        if (!COLOR.test(text)) errors[f.name] = "Pick one of the colors.";
        else body[f.name] = text.toLowerCase();
        break;
      default: {
        // text / textarea
        if (f.required && blank) errors[f.name] = "Enter " + what + ".";
        else if (f.max && text.length > f.max)
          errors[f.name] = f.label + " can be at most " + f.max + " characters.";
        else body[f.name] = text;
      }
    }
  }
  return Object.keys(errors).length ? { errors } : { body };
}
