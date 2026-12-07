import { useQuery } from "../../../shared/useQuery.js";
import { useFinApi } from "../api.js";

/**
 * Loads a short list the forms need for dropdowns (categories, accounts...).
 * `path` is a list path such as "accounts" or "income-sources?kind=earned".
 * Returns { items, options, ready, reload }: options are [id, label] pairs, with
 * label(item) choosing the text (the name by default).
 */
export function useOptions(token, signOut, path, label = (x) => x.name) {
  const api = useFinApi(token, signOut);
  const sep = path.includes("?") ? "&" : "?";
  const q = useQuery(
    (signal) => api(path + sep + "limit=200", "GET", undefined, signal),
    [api, path],
  );
  const items = q.data ?? [];
  return {
    items,
    options: items.map((x) => [String(x.id), label(x)]),
    ready: !q.loading || !!q.data,
    reload: q.reload,
  };
}
