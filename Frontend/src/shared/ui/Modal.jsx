import { useEffect, useRef } from "react";

export default function Modal({ open, onClose, title, children }) {
  const box = useRef(null);
  useEffect(() => {
    const dialog = box.current;
    if (!open) return;
    const opener = document.activeElement;
    dialog.showModal();
    return () => {
      dialog.close();
      opener?.focus();
    };
  }, [open]);

  return (
    <dialog
      ref={box}
      aria-label={title}
      className="modal fixed inset-0 m-auto w-[calc(100%-2rem)] max-w-md rounded-2xl border border-white/15 bg-neutral-950 p-6 text-white backdrop:bg-black/70"
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onClick={(event) => {
        if (event.target !== box.current) return;
        const rect = box.current.getBoundingClientRect();
        if (
          event.clientX < rect.left ||
          event.clientX > rect.right ||
          event.clientY < rect.top ||
          event.clientY > rect.bottom
        )
          onClose();
      }}
    >
      {open && children}
    </dialog>
  );
}
