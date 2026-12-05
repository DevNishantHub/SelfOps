import { useEffect, useRef, useState } from "react";

export default function Login({ onLogin, message }) {
  const button = useRef(null);
  const [status, setStatus] = useState("Loading Google sign-in…");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    const signal = controller.signal;
    let script;
    let busy = false;
    function fail(text) {
      if (!signal.aborted) {
        setStatus(text);
        setFailed(true);
      }
    }
    async function exchange({ credential }) {
      if (busy || signal.aborted) return;
      busy = true;
      setStatus("Checking your account…");
      try {
        const res = await fetch("/auth/google", {
          signal,
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ credential }),
        });
        if (!res.ok)
          throw Error(
            res.status === 403
              ? "Use the Gmail account configured for this workspace."
              : "Sign-in failed. Try again.",
          );
        const session = await res.json();
        if (!session.access_token || !(session.expires_in > 0))
          throw Error("Invalid sign-in response.");
        if (!signal.aborted) onLogin(session);
      } catch (e) {
        fail(e.message);
      } finally {
        busy = false;
      }
    }
    async function start() {
      try {
        const res = await fetch("/auth/client-id", { signal });
        const id = (await res.text()).trim();
        if (!res.ok || !id.endsWith(".apps.googleusercontent.com"))
          throw Error("Check the API and Google sign-in settings.");
        if (!window.google?.accounts?.id)
          await new Promise((resolve, reject) => {
            script = document.createElement("script");
            script.src = "https://accounts.google.com/gsi/client";
            script.onload = resolve;
            script.onerror = () =>
              reject(Error("Could not load Google sign-in."));
            document.head.append(script);
          });
        if (signal.aborted) return;
        window.google.accounts.id.initialize({
          client_id: id,
          callback: exchange,
        });
        window.google.accounts.id.renderButton(button.current, {
          theme: "outline",
          size: "large",
        });
        setStatus(message);
      } catch (e) {
        fail(e.message);
      }
    }
    start();
    return () => {
      controller.abort();
      script?.remove();
    };
  }, [onLogin, message]);
  return (
    <main className="signin">
      <section>
        <small>HabTrack</small>
        <h1>
          Plan your
          <br />
          next move.
        </h1>
      </section>
      <article>
        <h2>Welcome back.</h2>
        <p>Sign in with your workspace Gmail account.</p>
        <div ref={button} />
        <p role="status">{status}</p>
        {failed && <button onClick={() => location.reload()}>Retry</button>}
      </article>
    </main>
  );
}
