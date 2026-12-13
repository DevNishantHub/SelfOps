import { useMemo } from "react";
import { SIGNED_OUT, useApi } from "../habtrack/api.js";

/**
 * The account API: the signed-in person's profile and, for the admin, the list
 * of people who may sign in. Errors and sign-out work as in HabTrack.
 */
export function useAccountApi(token, signOut) {
  const api = useApi(token, signOut);
  return useMemo(() => {
    const call = (path, method, body, signal) => api("/account/" + path, method, body, signal);
    return {
      me: (signal) => call("me", "GET", undefined, signal),
      saveName: (name) => call("me", "PATCH", { name }),
      removeAvatar: () => call("me/avatar", "DELETE"),
      /** Uploads an image Blob (PNG or JPEG) as the profile picture. */
      async setAvatar(blob) {
        let res;
        try {
          res = await fetch("/account/me/avatar", {
            method: "PUT",
            headers: { Authorization: "Bearer " + token, "Content-Type": blob.type },
            body: blob,
          });
        } catch {
          throw Error("Can’t reach SelfOps. Check your connection and try again.");
        }
        if (res.status === 401) {
          signOut("Please sign in again.");
          throw new DOMException("Signed out", SIGNED_OUT);
        }
        if (!res.ok) {
          throw Error((await res.json().catch(() => ({}))).error || "Could not save the picture.");
        }
        return res.json();
      },
      users: (signal) => call("users", "GET", undefined, signal),
      addUser: (email) => call("users", "POST", { email }),
      setActive: (id, active) => call("users/" + id, "PATCH", { active }),
      removeUser: (id) => call("users/" + id, "DELETE"),
    };
  }, [api, token, signOut]);
}
