import { useLayoutEffect, useRef } from "react";
import "./homepage.css";

export default function HomePage() {
  const artwork = useRef(null);
  const welcome = useRef(null);
  useLayoutEffect(() => {
    const panel = welcome.current;
    const graphic = artwork.current;

    function positionWelcome() {
      const { left, top, width, height } = graphic.getBoundingClientRect();
      panel.style.setProperty("--art-left", `${left}px`);
      panel.style.setProperty("--art-top", `${top}px`);
      panel.style.setProperty("--art-width", `${width}px`);
      panel.style.setProperty("--art-height", `${height}px`);
    }

    positionWelcome();
    window.addEventListener("resize", positionWelcome);
    return () => window.removeEventListener("resize", positionWelcome);
  }, []);

  return (
    <div className="public-home min-h-screen bg-white text-black antialiased">
      <div ref={welcome} className="welcome-screen" aria-hidden="true">
        <span>Welcome to SelfOps</span>
      </div>
      <header className="border-b border-black/15">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-8 gap-y-4 px-6 py-5 sm:px-10">
          <a href="/" className="wordmark">
            <img src="/selfops-logo.svg" width="145" alt="SelfOps home" />
          </a>
          <nav aria-label="Features" className="flex gap-6 text-sm font-semibold sm:gap-8">
            <span aria-disabled="true" title="FinTrack is coming soon" className="opacity-50">
              FinTrack
            </span>
            <a href="/dashboard">HabTrack</a>
          </nav>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-6 pb-14 sm:px-10 sm:pb-20">
        <section aria-labelledby="home-title" className="hero">
          <div className="hero-copy">
            <h1 id="home-title">
              Track your money.
              <br />
              Plan your time<span className="text-candy">.</span>
            </h1>
            <p>Keep up with your finances and plan what needs to get done, all in SelfOps.</p>
            <div className="dashboard-invitation">
              <a href="/dashboard" className="dashboard-button">
                Go to dashboard
              </a>
            </div>
          </div>
          <div ref={artwork} className="hero-art" aria-hidden="true">
            <div className="chart-preview">
              <i></i>
              <i></i>
              <i></i>
              <i></i>
              <i></i>
            </div>
            <div className="task-preview">
              <span>✓</span>
              <span>✓</span>
              <span></span>
            </div>
          </div>
        </section>
      </main>
    </div>
  );
}
