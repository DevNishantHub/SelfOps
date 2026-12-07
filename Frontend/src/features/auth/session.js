const key = "selfops.session";

/** How long before expiry the access token is renewed (ms). */
export const REFRESH_LEAD_MS = 60_000;

export function clearSession() {
  try {
    sessionStorage.removeItem(key);
    sessionStorage.removeItem("selfops.chat");
  } catch {
    // Storage may be disabled in this browser.
  }
}

export function restoreSession() {
  try {
    const session = JSON.parse(sessionStorage.getItem(key));
    if (
      typeof session?.access_token === "string" &&
      session.access_token &&
      Number.isFinite(session.expiresAt) &&
      session.expiresAt > Date.now()
    ) {
      return session;
    }
  } catch {
    // Discard unreadable sessions.
  }
  clearSession();
  return null;
}

export function saveSession({ access_token, expires_in }, now = Date.now()) {
  const session = { access_token, expiresAt: now + expires_in * 1000 };
  try {
    sessionStorage.setItem(key, JSON.stringify(session));
  } catch {
    // Fall back to the current page's in-memory session.
  }
  return session;
}

/** Milliseconds until the token should be renewed (0 = right now). */
export function refreshDelay(session, now = Date.now()) {
  return Math.max(0, session.expiresAt - now - REFRESH_LEAD_MS);
}
