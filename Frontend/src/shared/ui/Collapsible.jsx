import { useId, useState } from "react";
import { AnimatePresence, motion } from "motion/react";

/** A section with a clickable header that smoothly opens and closes its content. */
export default function Collapsible({ title, count, hint, defaultOpen = false, children }) {
  const [open, setOpen] = useState(defaultOpen);
  const panelId = useId();
  return (
    <section className="border-t border-white/10 first:border-t-0">
      <button
        type="button"
        className="collapsible-head"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen(!open)}
      >
        <svg
          viewBox="0 0 20 20"
          className={
            "size-4 shrink-0 text-neutral-400 transition-transform duration-300 " +
            (open ? "rotate-90" : "")
          }
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <path d="m7 4 6 6-6 6" />
        </svg>
        <span className="text-lg font-semibold tracking-tight">{title}</span>
        {hint && <span className="hidden text-sm text-neutral-500 sm:inline">{hint}</span>}
        <span className="ml-auto rounded-full border border-white/15 bg-white/5 px-2.5 py-0.5 text-xs font-semibold tabular-nums text-neutral-300">
          {count}
        </span>
      </button>
      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            id={panelId}
            key="content"
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.28, ease: "easeInOut" }}
            className="overflow-hidden"
          >
            <div className="pb-3">{children}</div>
          </motion.div>
        )}
      </AnimatePresence>
    </section>
  );
}
