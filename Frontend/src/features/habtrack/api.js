import { useCallback } from "react";

/**
 * Returns api(path, method?, body?, signal?) for the HabTrack API.
 * Sends the sign-in token, signs the user out on 401, and throws an Error
 * carrying the server's message when a request fails.
 */
export function useApi(token, logout) {
  return useCallback(
    async (path, method = "GET", body, signal) => {
      const res = await fetch("/habtrack/" + path, {
        method,
        signal,
        headers: {
          Authorization: "Bearer " + token,
          "Content-Type": "application/json",
        },
        body: JSON.stringify(body),
      });
      if (res.status === 401) logout("Please sign in again.");
      if (!res.ok)
        throw Error(
          (await res.json().catch(() => ({}))).error ||
            "Request failed (" + res.status + ").",
        );
      if (res.status !== 204) return res.json();
    },
    [token, logout],
  );
}
