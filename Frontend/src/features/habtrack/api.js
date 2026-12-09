import { useCallback, useMemo } from "react";

/** Thrown after a 401 so callers stop quietly; the app is already signing out. */
export const SIGNED_OUT = "SignedOut";

/**
 * Returns api(path, method?, body?, signal?) for the HabTrack API (a path that
 * starts with "/" is used as is, e.g. "/chat/messages"), with a
 * paged(path, signal) helper that also returns the total match count.
 *
 * It sends the access token, signs the user out on 401, and throws an Error
 * carrying the server's message when a request fails (or a friendly message
 * when the network is down).
 */
export function useApi(token, logout) {
  const request = useCallback(
    async (path, method = "GET", body, signal, headers) => {
      let res;
      try {
        res = await fetch(path.startsWith("/") ? path : "/habtrack/" + path, {
          method,
          signal,
          headers: {
            ...headers,
            Authorization: "Bearer " + token,
            ...(body !== undefined && { "Content-Type": "application/json" }),
          },
          body: body === undefined ? undefined : JSON.stringify(body),
        });
      } catch (e) {
        if (e.name === "AbortError") throw e;
        throw Error("Can’t reach SelfOps. Check your connection and try again.");
      }
      if (res.status === 401) {
        logout("Please sign in again.");
        throw new DOMException("Signed out", SIGNED_OUT);
      }
      if (!res.ok) {
        const failure = Error(
          (await res.json().catch(() => ({}))).error || "Request failed (" + res.status + ").",
        );
        failure.status = res.status;
        throw failure;
      }
      return res;
    },
    [token, logout],
  );

  return useMemo(() => {
    const parse = async (res) => {
      if (res.status === 204) return undefined;
      try {
        return await res.json();
      } catch {
        throw Error("The server sent an unreadable response.");
      }
    };
    const api = async (path, method, body, signal, headers) =>
      parse(await request(path, method, body, signal, headers));
    api.paged = async (path, signal) => {
      const res = await request(path, "GET", undefined, signal);
      const items = await parse(res);
      return { items, total: Number(res.headers.get("X-Total-Count")) || items.length };
    };
    return api;
  }, [request]);
}
