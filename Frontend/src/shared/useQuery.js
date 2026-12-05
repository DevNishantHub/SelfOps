import { useCallback, useEffect, useState } from "react";

/**
 * Runs `load(signal)` whenever `deps` change and tracks the result. The
 * previous data stays on screen while a new request is in flight, so lists do
 * not flash empty. Returns { data, error, loading, reload }.
 *
 * `load` should be stable (wrap it in useCallback) or list its inputs in `deps`.
 */
export function useQuery(load, deps) {
  const [state, setState] = useState({ data: null, error: "", loading: true });
  const [version, setVersion] = useState(0);
  const reload = useCallback(() => setVersion((v) => v + 1), []);

  useEffect(() => {
    const controller = new AbortController();
    setState((s) => ({ ...s, error: "", loading: true }));
    load(controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) setState({ data, error: "", loading: false });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          setState((s) => ({ ...s, error: e.message, loading: false }));
      });
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `deps` is the caller's list
  }, [...deps, version]);

  return { ...state, reload };
}
