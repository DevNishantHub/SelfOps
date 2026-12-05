import { describe, expect, it } from "vitest";
import { PAGE_SIZE, activeFilterCount, buildTaskQuery } from "./taskQuery.js";

const q = (search, page) =>
  Object.fromEntries(new URLSearchParams(buildTaskQuery(new URLSearchParams(search), page)));

describe("buildTaskQuery", () => {
  it("always pages", () => {
    expect(q("", 2)).toEqual({ limit: String(PAGE_SIZE), offset: String(2 * PAGE_SIZE) });
  });
  it("maps filters to API parameters", () => {
    expect(q("q=%20run%20&type=daily&status=done&category=7&overdue=true")).toMatchObject({
      q: "run",
      type: "daily",
      status: "done",
      category_id: "7",
      overdue: "true",
    });
    expect(q("category=none").uncategorized).toBe("true");
  });
  it("converts datetime-local values to ISO and skips invalid ones", () => {
    const out = q("due_after=2026-12-05T10:00&due_before=garbage");
    expect(out.due_after).toBe(new Date("2026-12-05T10:00").toISOString());
    expect(out).not.toHaveProperty("due_before");
  });
  it("ignores unknown or malformed values", () => {
    expect(q("category=abc&overdue=nope&bogus=1")).toEqual({
      limit: String(PAGE_SIZE),
      offset: "0",
    });
  });
});

describe("activeFilterCount", () => {
  it("counts filters but not the page", () => {
    expect(activeFilterCount(new URLSearchParams("page=3"))).toBe(0);
    expect(activeFilterCount(new URLSearchParams("q=a&status=done&page=3"))).toBe(2);
  });
});
