import { useCallback, useEffect, useRef, useState } from "react";
import { clearSession, refreshDelay, restoreSession, saveSession } from "./session.js";

const RETRY_MS = 15_000;

/**
 * Owns the sign-in state. Returns { session, message, signIn, signOut }.
 *
 * The access token is renewed in the background shortly before it expires, so
 * the owner is not signed out mid-edit. If renewing is refused (the session hit
 * its maximum length, or was revoked) the user is sent back to sign in; if the
 * network is merely down it retries until the token really runs out.
 */
export function useSession() {
  const [session, setSession] = useState(restoreSession);
  const [message, setMessage] = useState("");
  const current = useRef(session);
  current.current = session;

  const signIn = useCallback((result) => {
    setMessage("");
    setSession(saveSession(result));
  }, []);

  const signOut = useCallback((reason = "") => {
    const token = current.current?.access_token;
    clearSession();
    current.current = null;
    setSession(null);
    setMessage(reason);
    window.google?.accounts?.id?.disableAutoSelect();
    // Tell the server so the session cannot be used again; failure is harmless.
    if (token) {
      fetch("/auth/logout", {
        method: "POST",
        headers: { Authorization: "Bearer " + token },
      }).catch(() => {});
    }
  }, []);

  useEffect(() => {
    if (!session) return;
    let timer;
    let busy = false;
    let stopped = false;

    async function renew() {
      if (busy || stopped) return;
      busy = true;
      try {
        const res = await fetch("/auth/refresh", {
          method: "POST",
          headers: { Authorization: "Bearer " + session.access_token },
        });
        if (stopped) return;
        if (res.status === 401 || res.status === 403) {
          signOut("Session ended. Please sign in again.");
          return;
        }
        if (!res.ok) throw Error("refresh failed");
        const next = await res.json();
        if (!stopped) setSession(saveSession(next));
      } catch {
        if (stopped) return;
        if (Date.now() >= session.expiresAt) signOut("Session expired. Please sign in again.");
        else timer = setTimeout(renew, RETRY_MS); // offline or server hiccup: try again
      } finally {
        busy = false;
      }
    }

    timer = setTimeout(renew, refreshDelay(session));

    // Timers are throttled in background tabs, so re-check when the tab wakes up.
    function wake() {
      if (document.visibilityState === "hidden") return;
      clearTimeout(timer);
      if (Date.now() >= session.expiresAt) signOut("Session expired. Please sign in again.");
      else timer = setTimeout(renew, refreshDelay(session));
    }
    document.addEventListener("visibilitychange", wake);
    window.addEventListener("online", wake);
    return () => {
      stopped = true;
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", wake);
      window.removeEventListener("online", wake);
    };
  }, [session, signOut]);

  // A page restored from the back/forward cache may hold a stale token.
  useEffect(() => {
    const onPageShow = (event) => event.persisted && location.reload();
    window.addEventListener("pageshow", onPageShow);
    return () => window.removeEventListener("pageshow", onPageShow);
  }, []);

  return { session, message, signIn, signOut };
}
