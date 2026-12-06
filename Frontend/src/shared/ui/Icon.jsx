// Small line icons (24x24, stroke only) so the UI needs no icon library.
const PATHS = {
  home: "M3 11 12 4l9 7M5 10v10h14V10M10 20v-6h4v6",
  tasks: "M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2",
  calendar: "M4 6h16v14H4zM4 10h16M8 3v4M16 3v4",
  wallet: "M3 7h16a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM3 7l12-3v3M17 14h2",
  chat: "M4 5h16v11H9l-5 4z",
  plus: "M12 5v14M5 12h14",
  folder: "M3 6h6l2 2h10v11H3zM12 11v5M9.5 13.5h5",
  menu: "M4 7h16M4 12h16M4 17h16",
  close: "m6 6 12 12M18 6 6 18",
  logout: "M10 4H5v16h5M15 8l4 4-4 4M19 12H9",
  check: "m5 12 5 5 9-10",
  arrow: "M5 12h14M13 6l6 6-6 6",
  send: "M22 2 11 13M22 2l-7 20-4-9-9-4z",
  sparkles:
    "M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z",
  refresh: "M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7",
};

export default function Icon({ name, className = "size-5" }) {
  return (
    <svg
      viewBox="0 0 24 24"
      className={className}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={PATHS[name]} />
    </svg>
  );
}
