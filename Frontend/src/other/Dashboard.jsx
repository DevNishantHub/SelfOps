import './homepage.css';

export default function Dashboard() {
  return (
    <main className="mx-auto max-w-6xl px-6 py-12 sm:px-10">
      <a href="/" className="wordmark">
        <span className="brand-mark" aria-hidden="true"></span>
        SelfOps
      </a>
      <h1 className="mt-12 text-5xl font-extrabold tracking-tight">Dashboard<span className="text-candy">.</span></h1>
      <p className="mt-4">FinTrack and HabTrack are coming soon.</p>
    </main>
  );
}
