// Values shared by several HabTrack screens.

// Category colors: the app palette plus a few neutrals (stored as #rrggbb).
export const COLORS = [
  ["#dc1639", "Red"],
  ["#000000", "Black"],
  ["#ee7a8d", "Pink"],
  ["#777777", "Gray"],
  ["#1d4ed8", "Blue"],
  ["#15803d", "Green"],
];

/** "partially_done" -> "partially done" */
export const label = (value) => value.replaceAll("_", " ");
