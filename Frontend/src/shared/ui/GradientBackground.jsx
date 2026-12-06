import { useEffect, useRef } from "react";
import { Gradient } from "./Gradient.js";

export default function GradientBackground() {
  const canvas = useRef(null);

  useEffect(() => {
    if (!window.WebGLRenderingContext || !canvas.current.getContext("webgl", { antialias: true })) {
      return;
    }
    const gradient = new Gradient();
    gradient.isStatic = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    gradient.initGradient("#gradient-canvas");
    return () => {
      gradient.pause();
      gradient.disconnect();
      gradient.el = null;
    };
  }, []);

  return <canvas ref={canvas} id="gradient-canvas" data-transition-in="" aria-hidden="true" />;
}
