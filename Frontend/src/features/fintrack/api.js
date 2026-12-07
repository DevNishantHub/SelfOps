import { useMemo } from "react";
import { useApi } from "../habtrack/api.js";

/**
 * The FinTrack flavour of useApi: api("expenses?limit=20") calls
 * /fintrack/expenses?limit=20 with the access token, and api.paged(...) also
 * returns the total match count. Errors and sign-out work as in HabTrack.
 */
export function useFinApi(token, signOut) {
  const api = useApi(token, signOut);
  return useMemo(() => {
    const call = (path, method, body, signal) => api("/fintrack/" + path, method, body, signal);
    call.paged = (path, signal) => api.paged("/fintrack/" + path, signal);
    return call;
  }, [api]);
}
