import { useEffect, useState } from "react";

// Shows a number that counts up from 0 when it first appears and tweens to
// any later value. Jumps straight to the value if the user prefers less motion.
export default function CountUp({ value }) {
  const [shown, setShown] = useState(0);

  useEffect(() => {
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setShown(value);
      return;
    }
    const from = shown;
    const start = performance.now();
    let frame;
    function tick(now) {
      const t = Math.min(1, (now - start) / 700);
      const eased = 1 - (1 - t) ** 3; // ease-out
      setShown(Math.round(from + (value - from) * eased));
      if (t < 1) frame = requestAnimationFrame(tick);
    }
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
    // `shown` is intentionally left out: it is only the tween's starting point.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value]);

  return <>{shown}</>;
}
