// A tiny client-side router: it keeps the address bar and the page in step
// without a full reload, and the browser's back/forward buttons keep working.
import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";

const listeners = new Set();
const emit = () => listeners.forEach((listener) => listener());

function subscribe(listener) {
  listeners.add(listener);
  window.addEventListener("popstate", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("popstate", listener);
  };
}

const getSnapshot = () => location.pathname + location.search;

/**
 * Go to a path inside the app.
 * @param {string} to path plus optional query string
 * @param {{replace?: boolean}} [options] replace the current history entry instead of adding one
 */
export function navigate(to, { replace = false } = {}) {
  history[replace ? "replaceState" : "pushState"](null, "", to);
  emit();
  if (!replace) window.scrollTo(0, 0);
}

/** The current { pathname, search }; re-renders when either changes. */
export function useLocation() {
  const current = useSyncExternalStore(subscribe, getSnapshot);
  return useMemo(() => {
    const url = new URL(current, location.origin);
    return { pathname: url.pathname, search: url.search };
  }, [current]);
}

/**
 * Query-string state. Returns [URLSearchParams, setParams]; setParams takes an
 * object (null, undefined or "" removes a key) and replaces the history entry
 * unless { replace: false } is given.
 */
export function useSearchParams() {
  const { search } = useLocation();
  const params = useMemo(() => new URLSearchParams(search), [search]);
  const setParams = useCallback((next, { replace = true } = {}) => {
    const merged = new URLSearchParams(location.search);
    for (const [key, value] of Object.entries(next)) {
      if (value === null || value === undefined || value === "") merged.delete(key);
      else merged.set(key, String(value));
    }
    const query = merged.toString();
    navigate(location.pathname + (query ? "?" + query : ""), { replace });
  }, []);
  return [params, setParams];
}

/** A normal <a> that navigates in-app; ctrl/cmd-click still opens a new tab. */
export function Link({ href, ...props }) {
  function onClick(event) {
    const plain =
      event.button === 0 && !(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey);
    if (event.defaultPrevented || !plain || props.target === "_blank") return;
    event.preventDefault();
    navigate(href);
  }
  return <a href={href} onClick={onClick} {...props} />;
}

/** FinTrack pages under /dashboard/fintrack/, named "fin-<slug>". */
export const FIN_SLUGS = [
  "income",
  "other-income",
  "returns",
  "refunds",
  "expenses",
  "holdings",
  "investments",
  "savings",
  "transfers",
  "accounts",
  "budgets",
  "recurring",
  "categories",
  "sources",
];

/**
 * Which page a path belongs to: { name, params, private }. `private` pages need
 * a signed-in user. Unknown paths come back as "not-found".
 */
export function matchRoute(pathname) {
  const path = pathname.replace(/\/+$/, "") || "/";
  const open = (name) => ({ name, params: {}, private: false });
  const app = (name, params = {}) => ({ name, params, private: true });

  const fixed = {
    "/": open("home"),
    "/login": open("login"),
    "/privacy": open("privacy"),
    "/terms": open("terms"),
    "/dashboard": app("dashboard"),
    "/dashboard/calendar": app("calendar"),
    "/dashboard/chat": app("chat"),
    "/dashboard/profile": app("profile"),
    "/dashboard/settings": app("settings"),
    "/dashboard/admin": app("admin"),
    "/dashboard/tasks": app("tasks"),
    "/dashboard/tasks/new": app("task-new"),
    "/dashboard/fintrack": app("fintrack"),
    ...Object.fromEntries(
      FIN_SLUGS.map((slug) => [`/dashboard/fintrack/${slug}`, app("fin-" + slug)]),
    ),
  };
  if (fixed[path]) return fixed[path];
  const detail = path.match(/^\/dashboard\/tasks\/(\d+)$/);
  if (detail) return app("tasks", { id: detail[1] });
  const edit = path.match(/^\/dashboard\/tasks\/(\d+)\/edit$/);
  if (edit) return app("task-edit", { id: edit[1] });
  // Anything else: a 404 that keeps the shell only for /dashboard/... paths.
  return path.startsWith("/dashboard") ? app("not-found") : open("not-found");
}

/** Sets the browser tab title while the calling page is on screen. */
export function useDocumentTitle(title) {
  useEffect(() => {
    document.title = title ? title + " · SelfOps" : "SelfOps";
  }, [title]);
}
