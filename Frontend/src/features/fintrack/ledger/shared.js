import { formatDate } from "../dates.js";

/** "27 Mar 2026 · lunch": a date and, when there is one, the note. */
export const dateAndNote = (iso, note) => [formatDate(iso), note].filter(Boolean).join(" · ");

/** The note field every record has. */
export const NOTE_FIELD = { name: "note", label: "Note", type: "textarea", max: 500 };

/** Category or account options for a select: [[id, name]]. */
export const optionsOf = (items) => (items ?? []).map((x) => [String(x.id), x.name]);
