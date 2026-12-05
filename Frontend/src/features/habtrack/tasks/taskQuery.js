// Turns the Tasks page's URL query string into an API query, and back.

export const PAGE_SIZE = 20;

/** Filter keys that appear in the page URL (page number excluded). */
export const FILTER_KEYS = [
  "q",
  "type",
  "status",
  "category",
  "due_after",
  "due_before",
  "overdue",
];

/** A datetime-local value ("2026-12-05T10:00") as an ISO string, or null if it is not a valid date. */
export function toIso(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date.toISOString();
}

/** How many filters are switched on. */
export function activeFilterCount(params) {
  return FILTER_KEYS.filter((key) => params.get(key)).length;
}

/**
 * The API query for the tasks list.
 * @param {URLSearchParams} params the page URL's query
 * @param {number} page zero-based page number
 */
export function buildTaskQuery(params, page = 0) {
  const query = new URLSearchParams({
    limit: String(PAGE_SIZE),
    offset: String(page * PAGE_SIZE),
  });
  for (const key of ["q", "type", "status"]) {
    const value = params.get(key)?.trim();
    if (value) query.set(key, value);
  }
  const category = params.get("category");
  if (category === "none") query.set("uncategorized", "true");
  else if (/^\d+$/.test(category ?? "")) query.set("category_id", category);
  for (const key of ["due_after", "due_before"]) {
    const iso = params.get(key) && toIso(params.get(key));
    if (iso) query.set(key, iso);
  }
  if (params.get("overdue") === "true") query.set("overdue", "true");
  return query.toString();
}
