import { describe, expect, it } from "vitest";
import { categorySlices, incomeDivision, tooDark } from "./division.js";

const base = { income_minor: 0, expense_minor: 0, investment_minor: 0, saving_minor: 0 };

describe("incomeDivision", () => {
  it("splits income and shows what is left", () => {
    const d = incomeDivision({
      ...base,
      income_minor: 1000,
      expense_minor: 500,
      investment_minor: 200,
      saving_minor: 100,
    });
    expect(d.slices.map((s) => [s.key, s.value])).toEqual([
      ["expense", 500],
      ["investment", 200],
      ["saving", 100],
      ["left", 200],
    ]);
    expect(d.total).toBe(1000);
    expect(d.fromExisting).toBe(0);
    expect(d.empty).toBe(false);
  });
  it("has no left-over slice when everything is used", () => {
    const d = incomeDivision({
      ...base,
      income_minor: 600,
      expense_minor: 300,
      investment_minor: 200,
      saving_minor: 100,
    });
    expect(d.slices.some((s) => s.key === "left")).toBe(false);
  });
  it("reports spending from existing money separately, not as overspending", () => {
    const d = incomeDivision({
      ...base,
      income_minor: 100,
      expense_minor: 250,
      investment_minor: 50,
    });
    expect(d.fromExisting).toBe(200);
    expect(d.total).toBe(300);
    expect(d.slices.find((s) => s.key === "existing")).toBeUndefined();
    expect(d.slices.reduce((sum, s) => sum + s.value, 0)).toBe(300);
  });
  it("treats selling a holding as money in, so it can fund spending", () => {
    const d = incomeDivision({ ...base, expense_minor: 400, investment_minor: -300 });
    expect(d.total).toBe(400);
    expect(d.fromExisting).toBe(100);
  });
  it("does not let a refund bigger than spending break the chart", () => {
    const d = incomeDivision({ ...base, income_minor: 100, expense_minor: -20 });
    expect(d.slices.find((s) => s.key === "expense").value).toBe(0);
    expect(d.slices.find((s) => s.key === "left").value).toBe(120);
  });
  it("is empty without any money", () => {
    expect(incomeDivision(base).empty).toBe(true);
    expect(incomeDivision({ ...base, expense_minor: 5 }).empty).toBe(false);
  });
});

describe("tooDark", () => {
  it("flags colors that vanish on the dark background", () => {
    expect(tooDark("#000000")).toBe(true);
    expect(tooDark("#1d4ed8")).toBe(false);
    expect(tooDark("#ffffff")).toBe(false);
  });
});

describe("categorySlices", () => {
  it("keeps category colors, swaps invisible ones, greys uncategorized", () => {
    const out = categorySlices([
      { category_id: 1, name: "Food", color: "#15803d", total_minor: 300 },
      { category_id: 2, name: "Dark", color: "#000000", total_minor: 200 },
      { category_id: null, name: "Uncategorized", color: null, total_minor: 100 },
    ]);
    expect(out[0].color).toBe("#15803d");
    expect(out[1].color).not.toBe("#000000");
    expect(out[2]).toMatchObject({ key: "none", color: "#737373" });
  });
  it("folds a long tail into Other", () => {
    const many = Array.from({ length: 12 }, (_, i) => ({
      category_id: i + 1,
      name: "C" + i,
      color: null,
      total_minor: 100 - i,
    }));
    const out = categorySlices(many);
    expect(out).toHaveLength(8);
    expect(out.at(-1).label).toBe("Other (5)");
  });
});
