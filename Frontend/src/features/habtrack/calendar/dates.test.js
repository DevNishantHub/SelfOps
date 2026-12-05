import { describe, expect, it } from "vitest";
import {
  dayKey,
  firstDayOfWeek,
  leadingBlanks,
  monthTasks,
  parseDay,
  shiftMonth,
  weekdayLabels,
} from "./dates.js";

describe("dayKey / parseDay", () => {
  it("round-trips a local date", () => {
    expect(dayKey(new Date(2026, 11, 5))).toBe("2026-12-05");
    expect(dayKey(parseDay("2026-12-05"))).toBe("2026-12-05");
  });
  it("rejects things that are not real dates", () => {
    for (const bad of ["2026-02-30", "2026-13-01", "12/05/2026", "", null, undefined]) {
      expect(parseDay(bad)).toBeNull();
    }
  });
});

describe("shiftMonth", () => {
  it("keeps the day of month when it exists", () => {
    expect(dayKey(shiftMonth(new Date(2026, 4, 15), 1))).toBe("2026-06-15");
  });
  it("clamps to the end of a shorter month", () => {
    expect(dayKey(shiftMonth(new Date(2026, 0, 31), 1))).toBe("2026-02-28");
    expect(dayKey(shiftMonth(new Date(2026, 2, 31), -1))).toBe("2026-02-28");
  });
  it("crosses year boundaries", () => {
    expect(dayKey(shiftMonth(new Date(2026, 11, 10), 1))).toBe("2027-01-10");
    expect(dayKey(shiftMonth(new Date(2026, 0, 10), -1))).toBe("2025-12-10");
  });
});

describe("week layout", () => {
  // 1 Dec 2026 is a Tuesday.
  it("counts blanks before the 1st for Monday-, Sunday- and Saturday-first weeks", () => {
    expect(leadingBlanks(2026, 11, 1)).toBe(1);
    expect(leadingBlanks(2026, 11, 7)).toBe(2);
    expect(leadingBlanks(2026, 11, 6)).toBe(3);
  });
  it("orders weekday labels from the first day", () => {
    const monday = weekdayLabels(1, "en-US");
    expect(monday[0]).toBe("Mon");
    expect(monday[6]).toBe("Sun");
    expect(weekdayLabels(7, "en-US")[0]).toBe("Sun");
  });
  it("falls back to Monday for an unusable locale", () => {
    expect(firstDayOfWeek("not a locale!!")).toBe(1);
  });
});

describe("monthTasks", () => {
  const task = (id, deadline) => ({ id, deadline });
  it("groups by local day, drops out-of-range rows and fetches extra pages", async () => {
    const calls = [];
    const api = {
      paged: async (path) => {
        calls.push(path);
        const offset = Number(new URLSearchParams(path.split("?")[1]).get("offset"));
        const items =
          offset === 0
            ? [
                task(1, new Date(2026, 11, 5, 9).toISOString()),
                task(2, new Date(2026, 11, 5, 18).toISOString()),
              ]
            : [
                task(3, new Date(2026, 11, 20, 9).toISOString()),
                task(4, new Date(2027, 0, 1).toISOString()),
              ];
        return { items, total: 250 };
      },
    };
    const days = await monthTasks(api, 2026, 11);
    expect(calls).toHaveLength(2);
    expect(calls[0]).toContain("include_history=true");
    expect(days.get("2026-12-05").map((t) => t.id)).toEqual([1, 2]);
    expect(days.get("2026-12-20").map((t) => t.id)).toEqual([3]);
    expect(days.has("2027-01-01")).toBe(false);
  });
});
