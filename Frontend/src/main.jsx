import Calendar from "./features/habtrack/calendar/Calendar.jsx";
import { createRoot } from "react-dom/client";
import { useState, useEffect, useCallback } from "react";
import HomePage from "./pages/home/HomePage.jsx";
import Login from "./features/auth/Login.jsx";
import Dashboard from "./features/habtrack/Dashboard.jsx";
import Overview from "./features/habtrack/Overview.jsx";
import AppShell from "./features/habtrack/layout/AppShell.jsx";
import TaskForm from "./features/habtrack/tasks/TaskForm.jsx";
import "./shared/workspace.css";

import { clearSession, restoreSession, saveSession } from "./features/auth/session.js";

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
  // The current URL path; changes on in-app navigation and browser back/forward.
  const [path, setPath] = useState(location.pathname);
  useEffect(() => {
    const onNavigate = () => setPath(location.pathname);
    window.addEventListener("popstate", onNavigate);
    return () => window.removeEventListener("popstate", onNavigate);
  }, []);
  const logout = useCallback((reason = "") => {
    clearSession();
    setSession(null);
    setMessage(reason);
    window.google?.accounts.id.disableAutoSelect();
  }, []);
  // Signed out -> /login. Signed in -> any /dashboard page, else /dashboard.
  useEffect(() => {
    const target = !session
      ? "/login"
      : /^\/dashboard(\/|$)/.test(path)
        ? path
        : "/dashboard";
    if (target !== location.pathname) history.replaceState(null, "", target);
    if (target !== path) setPath(target);
  }, [session, path]);
  // Sign the user out automatically when the session runs out.
  useEffect(() => {
    if (!session) return;
    const timer = setTimeout(
      () => logout("Session expired. Please sign in again."),
      session.expiresAt - Date.now(),
    );
    return () => clearTimeout(timer);
  }, [session, logout]);
  const taskPage = path.match(/^\/dashboard\/tasks\/(?:new|(\d+)\/edit)\/?$/);
  // Signed out: just the logo and the sign-in card.
  if (!session)
    return (
      <div className="workspace">
        <header>
          <a href="/">
            <img src="/selfops-logo.svg" width="145" alt="SelfOps home" />
          </a>
        </header>
        <Login onLogin={login} message={message} />
      </div>
    );

  // Signed in: every page lives inside the navbar + sidebar shell.
  const token = session.access_token;
  const selectedId = path.match(/^\/dashboard\/tasks\/(\d+)\/?$/)?.[1];
  return (
    <div className="workspace app">
      <AppShell path={path} logout={logout}>
        {taskPage ? (
          <TaskForm key={path} token={token} logout={logout} id={taskPage[1]} />
        ) : /^\/dashboard\/?$/.test(path) ? (
          <Overview token={token} logout={logout} />
        ) : /^\/dashboard\/calendar\/?$/.test(path) ? (
          <Calendar token={token} logout={logout} />
        ) : (
          <Dashboard selectedId={selectedId} token={token} logout={logout} />
        )}
      </AppShell>
    </div>
  );
}
createRoot(document.getElementById("root")).render(
  /^\/(dashboard(\/.*)?|login\/?)$/.test(location.pathname) ? (
    <Workspace />
  ) : (
    <HomePage />
  ),
);
