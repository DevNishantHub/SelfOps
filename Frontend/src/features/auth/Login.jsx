import { useEffect, useRef, useState } from "react";
import { LegalLinks } from "../../pages/LegalPage.jsx";

import "./login.css";

const GSI_SRC = "https://accounts.google.com/gsi/client";

/** Loads Google's sign-in script once, however many times the page mounts. */
function loadGoogle() {
  if (window.google?.accounts?.id) return Promise.resolve();
  return new Promise((resolve, reject) => {
    let script = document.getElementById("gsi-client");
    if (!script) {
      script = document.createElement("script");
      script.id = "gsi-client";
      script.src = GSI_SRC;
      script.async = true;
      document.head.append(script);
    }
    script.addEventListener("load", resolve, { once: true });
    script.addEventListener(
      "error",
      () => {
        script.remove(); // so Retry can add it again
        reject(Error("Could not load Google sign-in."));
      },
      { once: true },
    );
  });
}

const EXCHANGE_ERRORS = {
  403: "This Google account doesn’t have access. Use your invited account or ask the SelfOps admin to check your access.",
  429: "Too many attempts. Wait a minute and try again.",
};

/**
 * The sign-in card. `message` is a reason to show (for example "Session expired");
 * `onLogin` receives the access token response from the API.
 */
export default function Login({ onLogin, message }) {
  const button = useRef(null);
  const onLoginRef = useRef(onLogin);
  useEffect(() => {
    onLoginRef.current = onLogin;
  }, [onLogin]);

  // "loading" -> "ready" (button shown) -> "checking" -> back to "ready" on error.
  const [phase, setPhase] = useState("loading");
  const [error, setError] = useState("");
  const [loadFailed, setLoadFailed] = useState(false);

  // Runs once: loads Google and draws the button. Message changes must not restart it.
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let busy = false;

    async function exchange({ credential }) {
      if (busy || signal.aborted) return;
      busy = true;
      setPhase("checking");
      setError("");
      try {
        const res = await fetch("/auth/google", {
          signal,
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ credential }),
        });
        if (!res.ok) throw Error(EXCHANGE_ERRORS[res.status] || "Sign-in failed. Try again.");
        const session = await res.json();
        if (!session.access_token || !(session.expires_in > 0)) {
          throw Error("Invalid sign-in response.");
        }
        if (!signal.aborted) onLoginRef.current(session);
      } catch (e) {
        if (signal.aborted) return;
        setError(
          e.name === "TypeError" ? "Can’t reach SelfOps. Check your connection." : e.message,
        );
        setPhase("ready");
      } finally {
        busy = false;
      }
    }

    async function start() {
      try {
        const res = await fetch("/auth/client-id", { signal });
        const id = (await res.text()).trim();
        if (!res.ok || !id.endsWith(".apps.googleusercontent.com")) {
          throw Error("Check the API and Google sign-in settings.");
        }
        await loadGoogle();
        if (signal.aborted) return;
        window.google.accounts.id.initialize({ client_id: id, callback: exchange });
        window.google.accounts.id.renderButton(button.current, { theme: "outline", size: "large" });
        setPhase("ready");
      } catch (e) {
        if (signal.aborted) return;
        setError(
          e.name === "TypeError" ? "Can’t reach SelfOps. Check your connection." : e.message,
        );
        setLoadFailed(true);
      }
    }

    start();
    return () => controller.abort();
  }, []);

  // A reason from the app ("Session expired…") stays visible while Google loads.
  const status =
    loadFailed || error
      ? error
      : phase === "checking"
        ? "Checking your account…"
        : message || (phase === "loading" ? "Loading Google sign-in…" : "");

  return (
    <div className="poster-home">
      <header className="poster-nav">
        <a href="/">
          <img width="132" src="/selfops-logo.svg" alt="SelfOps home" />
        </a>
        <a className="poster-login" href="/">
          <span aria-hidden="true">← </span>Home
        </a>
      </header>
      <main className="poster-layout login-layout">
        <section className="poster-cover login-cover" aria-labelledby="login-title">
          <div className="poster-copy login-copy">
            <h1 id="login-title">
              Welcome <br />
              <em>back.</em>
            </h1>
            <p>Sign in with the Google account you were invited to use.</p>
            <div className="login-provider" ref={button} />
            <p role="status">{status}</p>
            {loadFailed && (
              <button className="poster-cta" onClick={() => location.reload()}>
                Retry <span aria-hidden="true">→</span>
              </button>
            )}
          </div>
          <div className="poster-print login-print" aria-hidden="true">
            <div className="print-record" />
            <div className="print-check" />
          </div>
        </section>
      </main>
      <LegalLinks />
    </div>
  );
}
