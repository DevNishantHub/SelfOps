import { motion, useReducedMotion } from "motion/react";

/** Reveals text word by word, fading each word in from a blur. */
export default function TextGenerate({ text, className }) {
  const calm = useReducedMotion();
  const words = text.split(" ");
  return (
    <span className={className} aria-label={text}>
      {words.map((word, i) => (
        <motion.span
          key={word + i}
          aria-hidden="true"
          className="inline-block"
          initial={calm ? false : { opacity: 0, filter: "blur(8px)", y: 6 }}
          animate={{ opacity: 1, filter: "blur(0px)", y: 0 }}
          transition={{ duration: 0.5, delay: 0.08 * i }}
        >
          {word}
          {i < words.length - 1 ? "\u00a0" : ""}
        </motion.span>
      ))}
    </span>
  );
}
