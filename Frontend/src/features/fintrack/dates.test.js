import { describe, expect, it } from "vitest";
import { formatDate, isoDate, parseIso, periodLabel, periodRange } from "./dates.js";

// Friday 27 March 2026, late evening: local time must not slip to another day.
const now = new Date(2026, 2, 27, 23, 59);

describe("isoDate / parseIso", () => {
  it("round-trips local days", () => {
    expect(isoDate(now)).toBe("2026-03-27");
    expect(isoDate(parseIso("2026-01-05"))).toBe("2026-01-05");
    expect(formatDate("2026-03-27")).toMatch(/27/);
    expect(formatDate("2026-03-27")).toMatch(/2026/);
  });
});

describe("periodRange", () => {
  it("today", () => {
    expect(periodRange("today", now)).toEqual({ from: "2026-03-27", to: "2026-03-27" });
  });
  it("week runs Monday to Sunday", () => {
    expect(periodRange("week", now)).toEqual({ from: "2026-03-23", to: "2026-03-29" });
    // A Sunday belongs to the week that started the Monday before.
    expect(periodRange("week", new Date(2026, 2, 29))).toEqual({
      from: "2026-03-23",
      to: "2026-03-29",
    });
    // A Monday starts a new week; weeks can cross month and year ends.
    expect(periodRange("week", new Date(2026, 2, 30))).toEqual({
      from: "2026-03-30",
      to: "2026-04-05",
    });
    expect(periodRange("week", new Date(2026, 11, 31))).toEqual({
      from: "2026-12-28",
      to: "2027-01-03",
    });
  });
  it("month covers the whole calendar month", () => {
    expect(periodRange("month", now)).toEqual({ from: "2026-03-01", to: "2026-03-31" });
    expect(periodRange("month", new Date(2026, 1, 10))).toEqual({
      from: "2026-02-01",
      to: "2026-02-28",
    });
    expect(periodRange("month", new Date(2028, 1, 10))).toEqual({
      from: "2028-02-01",
      to: "2028-02-29",
    });
  });
  it("year covers the whole calendar year", () => {
    expect(periodRange("year", now)).toEqual({ from: "2026-01-01", to: "2026-12-31" });
  });
  it("total has no limits", () => {
    expect(periodRange("total", now)).toEqual({ from: "", to: "" });
  });
  it("custom passes the chosen days through", () => {
    expect(periodRange("custom", now, { from: "2026-01-01", to: "2026-02-01" })).toEqual({
      from: "2026-01-01",
      to: "2026-02-01",
    });
    expect(periodRange("custom", now, {})).toEqual({ from: "", to: "" });
  });
  it("unknown names fall back to the month", () => {
    expect(periodRange("nonsense", now)).toEqual({ from: "2026-03-01", to: "2026-03-31" });
  });
});

describe("periodLabel", () => {
  it("names each period", () => {
    expect(periodLabel("month", {})).toBe("this month");
    expect(periodLabel("total", {})).toBe("all time");
    expect(periodLabel("custom", { from: "2026-01-01", to: "" })).toMatch(/^since /);
    expect(periodLabel("custom", { from: "", to: "2026-01-01" })).toMatch(/^until /);
    expect(periodLabel("custom", { from: "2026-01-01", to: "2026-02-01" })).toMatch(/ to /);
    expect(periodLabel("custom", { from: "", to: "" })).toBe("all time");
  });
});
