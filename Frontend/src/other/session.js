const key = "selfops.session";

export function clearSession() {
  try {
    sessionStorage.removeItem(key);
  } catch {
    // Storage may be disabled in this browser.
  }
}

export function restoreSession() {
  try {
    const session = JSON.parse(sessionStorage.getItem(key));
    if (typeof session?.access_token === "string" && session.access_token &&
        Number.isFinite(session.expiresAt) && session.expiresAt > Date.now()) {
      return session;
    }
  } catch {
    // Discard unreadable sessions.
  }
  clearSession();
  return null;
}

export function saveSession({ access_token, expires_in }) {
  const session = { access_token, expiresAt: Date.now() + expires_in * 1000 };
  try {
    sessionStorage.setItem(key, JSON.stringify(session));
  } catch {
    // Fall back to the current page's in-memory session.
  }
  return session;
}
