import { useEffect, useLayoutEffect, useRef } from 'react';
import './homepage.css';

export default function HomePage() {
  const artwork = useRef(null);
  const welcome = useRef(null);
  const ball = useRef(null);

  useEffect(() => {
    const face = ball.current;
    let pointer;
    let frame;

    function lookAtPointer() {
      const { left, top, width, height } = face.getBoundingClientRect();
      const dx = pointer.x - left - width / 2;
      const dy = pointer.y - top - height / 2;
      const distance = Math.max(28, Math.hypot(dx, dy));
      face.style.setProperty('--gaze-x', `${6 * dx / distance}px`);
      face.style.setProperty('--gaze-y', `${6 * dy / distance}px`);
      frame = window.requestAnimationFrame(lookAtPointer);
    }

    function trackPointer(event) {
      if (event.pointerType === 'touch') return;
      pointer = { x: event.clientX, y: event.clientY };
      frame ??= window.requestAnimationFrame(lookAtPointer);
    }

    function resetGaze() {
      window.cancelAnimationFrame(frame);
      frame = undefined;
      face.style.removeProperty('--gaze-x');
      face.style.removeProperty('--gaze-y');
    }

    window.addEventListener('pointermove', trackPointer, { passive: true });
    document.documentElement.addEventListener('pointerleave', resetGaze);
    window.addEventListener('blur', resetGaze);
    return () => {
      resetGaze();
      window.removeEventListener('pointermove', trackPointer);
      document.documentElement.removeEventListener('pointerleave', resetGaze);
      window.removeEventListener('blur', resetGaze);
    };
  }, []);

  useLayoutEffect(() => {
    const panel = welcome.current;
    const graphic = artwork.current;

    function positionWelcome() {
      const { left, top, width, height } = graphic.getBoundingClientRect();
      panel.style.setProperty('--art-left', `${left}px`);
      panel.style.setProperty('--art-top', `${top}px`);
      panel.style.setProperty('--art-width', `${width}px`);
      panel.style.setProperty('--art-height', `${height}px`);
    }

    positionWelcome();
    window.addEventListener('resize', positionWelcome);
    return () => window.removeEventListener('resize', positionWelcome);
  }, []);

  return (
    <div className="min-h-screen bg-white text-black antialiased">
    <div ref={welcome} className="welcome-screen" aria-hidden="true">
      <span>Welcome to SelfOps</span>
    </div>
    <header className="border-b border-black/15">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-8 gap-y-4 px-6 py-5 sm:px-10">
        <a href="/" className="wordmark">
          <span className="brand-mark" aria-hidden="true"></span>
          SelfOps
        </a>
        <nav aria-label="Features" className="flex gap-6 text-sm font-semibold sm:gap-8">
          <span>FinTrack</span>
          <span>HabTrack</span>
        </nav>
      </div>
    </header>

    <main className="mx-auto max-w-6xl px-6 pb-14 sm:px-10 sm:pb-20">
      <section aria-labelledby="home-title" className="hero">
        <div className="hero-copy">
          <h1 id="home-title">Track your money.<br />Plan your time<span className="text-candy">.</span></h1>
          <p>Keep up with your finances and plan what needs to get done, all in SelfOps.</p>
        </div>
        <div ref={artwork} className="hero-art" aria-hidden="true">
          <div className="chart-preview"><i></i><i></i><i></i><i></i><i></i></div>
          <div className="task-preview">
            <span>✓</span><span>✓</span><span></span>
          </div>
        </div>
      </section>
      <div className="dashboard-invitation">
        <a href="/dashboard" className="dashboard-button">
          <span className="dashboard-ball-track" aria-hidden="true">
            <span ref={ball} className="dashboard-ball">
              <span className="dashboard-ball-stripe"></span>
              <span className="dashboard-ball-eyes"><i></i><i></i></span>
            </span>
          </span>
          Go to dashboard
        </a>
      </div>
    </main>
    </div>
  );
}
