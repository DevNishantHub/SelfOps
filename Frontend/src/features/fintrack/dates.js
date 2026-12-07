// Calendar-day helpers. FinTrack works in plain "YYYY-MM-DD" days in the
// owner's own time zone, so "today" and "this month" never shift by a few
// hours between the browser and the server.

/** A local Date as "YYYY-MM-DD". */
export function isoDate(date) {
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return date.getFullYear() + "-" + month + "-" + day;
}

/** "2026-03-27" as a local Date (midnight). */
export function parseIso(iso) {
  const [year, month, day] = iso.split("-").map(Number);
  return new Date(year, month - 1, day);
}

/** "27 Mar 2026". */
export function formatDate(iso) {
  return parseIso(iso).toLocaleDateString("en-IN", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

/** The periods the dashboard can show, as [key, label]. */
export const PERIODS = [
  ["today", "Today"],
  ["week", "This week"],
  ["month", "This month"],
  ["year", "This year"],
  ["total", "All time"],
  ["custom", "Custom"],
];

export const DEFAULT_PERIOD = "month";

/**
 * The inclusive { from, to } days of a period around `now`. Weeks run Monday
 * to Sunday. "total" is { from: "", to: "" } (no limit) and "custom" uses the
 * given days. Unknown names fall back to the default period.
 */
export function periodRange(period, now = new Date(), custom = {}) {
  const y = now.getFullYear();
  const m = now.getMonth();
  const d = now.getDate();
  switch (period) {
    case "today":
      return { from: isoDate(now), to: isoDate(now) };
    case "week": {
      const sinceMonday = (now.getDay() + 6) % 7;
      return {
        from: isoDate(new Date(y, m, d - sinceMonday)),
        to: isoDate(new Date(y, m, d - sinceMonday + 6)),
      };
    }
    case "year":
      return { from: isoDate(new Date(y, 0, 1)), to: isoDate(new Date(y, 11, 31)) };
    case "total":
      return { from: "", to: "" };
    case "custom":
      return { from: custom.from || "", to: custom.to || "" };
    default:
      return { from: isoDate(new Date(y, m, 1)), to: isoDate(new Date(y, m + 1, 0)) };
  }
}

/** A short name for the period, used in card titles. */
export function periodLabel(period, range) {
  switch (period) {
    case "today":
      return "today";
    case "week":
      return "this week";
    case "year":
      return "this year";
    case "total":
      return "all time";
    case "custom":
      if (range.from && range.to) return formatDate(range.from) + " to " + formatDate(range.to);
      if (range.from) return "since " + formatDate(range.from);
      if (range.to) return "until " + formatDate(range.to);
      return "all time";
    default:
      return "this month";
  }
}
