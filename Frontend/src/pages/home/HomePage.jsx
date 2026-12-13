import { LegalLinks } from "../LegalPage.jsx";
import "./homepage.css";

export default function HomePage() {
  return (
    <div className="poster-home">
      <header className="poster-nav">
        <a href="/">
          <img width="132" src="/selfops-logo.svg" alt="SelfOps home" />
        </a>
        <nav aria-label="Features">
          <a href="/dashboard/fintrack">FinTrack</a>
          <a href="/dashboard">HabTrack</a>
          <a className="poster-login" href="/login">
            Sign in <span aria-hidden="true">↗</span>
          </a>
        </nav>
      </header>
      <main className="poster-layout">
        <section className="poster-cover" aria-labelledby="home-title">
          <div className="poster-copy">
            <h1 id="home-title">
              Track your
              <br />
              <em>money.</em>
              <br />
              Plan your
              <br />
              <em>time.</em>
            </h1>
            <a className="poster-cta" href="/dashboard">
              Go to dashboard <span aria-hidden="true">→</span>
            </a>
          </div>
          <div className="poster-print" aria-hidden="true">
            <div className="print-record" />
            <div className="print-check" />
            <div className="print-steps" />
            <div className="print-clock" />
          </div>
        </section>
        <nav aria-label="Explore your workspace" className="poster-index">
          <a href="/dashboard/fintrack">
            <strong>FinTrack</strong>
            <span>Accounts, spending &amp; savings</span>
            <b aria-hidden="true">↗</b>
          </a>
          <a href="/dashboard">
            <strong>HabTrack</strong>
            <span>Tasks, habits &amp; calendar</span>
            <b aria-hidden="true">↗</b>
          </a>
        </nav>
      </main>
      <LegalLinks />
    </div>
  );
}
