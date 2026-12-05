import { createRoot } from "react-dom/client";
import { useState, useEffect, useCallback } from "react";
import HomePage from "./other/HomePage.jsx";
import Login from "./other/Login.jsx";
import Dashboard from "./other/Dashboard.jsx";
import "./other/workspace.css";
import { clearSession, restoreSession, saveSession } from "./other/session.js";

function Workspace() {
  const [session, setSession] = useState(restoreSession);
  const login = useCallback((result) => setSession(saveSession(result)), []);
  useEffect(() => {
    function onPageShow(event) {
      if (event.persisted) location.reload();
    }
    window.addEventListener("pageshow", onPageShow);
    return () => window.removeEventListener("pageshow", onPageShow);
  }, []);
  const [message, setMessage] = useState("");
  const logout = useCallback((reason = "") => {
    clearSession();
    setSession(null);
    setMessage(reason);
    window.google?.accounts.id.disableAutoSelect();
  }, []);
  useEffect(() => {
    history.replaceState(null, "", session ? "/dashboard" : "/login");
    if (!session) return;
    const timer = setTimeout(
      () => logout("Session expired. Please sign in again."),
      session.expiresAt - Date.now(),
    );
    return () => clearTimeout(timer);
  }, [session, logout]);
  return (
    <div className="workspace">
      <header>
        <a href="/">
          <img src="/selfops-logo.svg" width="145" alt="SelfOps home" />
        </a>
        {session && <button onClick={() => logout()}>Sign out</button>}
      </header>
      {session ? (
        <Dashboard token={session.access_token} logout={logout} />
      ) : (
        <Login onLogin={login} message={message} />
      )}
    </div>
  );
}
createRoot(document.getElementById("root")).render(
  /^\/(dashboard|login)\/?$/.test(location.pathname) ? (
    <Workspace />
  ) : (
    <HomePage />
  ),
);
