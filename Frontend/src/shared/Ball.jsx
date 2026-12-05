import { useEffect, useRef } from "react";

// The SelfOps mascot: a red ball whose eyes follow the pointer.
// Size and position come from the parent's CSS; this only draws the face.
export default function Ball({ className = "" }) {
  const ball = useRef(null);

  useEffect(() => {
    const el = ball.current;
    let frame;
    function look(event) {
      if (event.pointerType === "touch") return;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const { left, top, width, height } = el.getBoundingClientRect();
        const dx = event.clientX - left - width / 2;
        const dy = event.clientY - top - height / 2;
        const distance = Math.max(28, Math.hypot(dx, dy));
        el.style.setProperty("--gaze-x", `${(4 * dx) / distance}px`);
        el.style.setProperty("--gaze-y", `${(4 * dy) / distance}px`);
      });
    }
    window.addEventListener("pointermove", look, { passive: true });
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("pointermove", look);
    };
  }, []);

  return (
    <span ref={ball} className={"mascot " + className} aria-hidden="true">
      <span className="mascot-stripe" />
      <span className="mascot-eyes">
        <i />
        <i />
      </span>
    </span>
  );
}
