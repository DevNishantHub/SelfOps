import { createRoot } from "react-dom/client";
import { useState, useEffect, useCallback } from "react";
import HomePage from "./other/HomePage.jsx";
import Login from "./other/Login.jsx";
import Dashboard from "./other/Dashboard.jsx";
import "./other/workspace.css";

function Workspace() {
  const [session, setSession] = useState(null);
  const [message, setMessage] = useState("");
  const logout = useCallback((reason = "") => {
    setSession(null);
    setMessage(reason);
    window.google?.accounts.id.disableAutoSelect();
  }, []);
  useEffect(() => {
    history.replaceState(null, "", session ? "/dashboard" : "/login");
    if (!session) return;
    const timer = setTimeout(
      () => logout("Session expired. Please sign in again."),
      session.expires_in * 1000,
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
        <Login onLogin={setSession} message={message} />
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
