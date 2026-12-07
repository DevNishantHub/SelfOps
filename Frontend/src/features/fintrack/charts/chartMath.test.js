import { describe, expect, it } from "vitest";
import { donutSegments, topSlices } from "./chartMath.js";

describe("donutSegments", () => {
  it("splits the circle in proportion, each arc starting where the last ended", () => {
    const s = donutSegments([50, 25, 25], 100);
    expect(s.map((x) => x.fraction)).toEqual([0.5, 0.25, 0.25]);
    expect(s.map((x) => x.length)).toEqual([50, 25, 25]);
    expect(s.map((x) => x.offset)).toEqual([0, 50, 75]);
  });
  it("leaves a gap between several slices but not around a lone one", () => {
    expect(donutSegments([50, 50], 100, 2).map((x) => x.length)).toEqual([48, 48]);
    expect(donutSegments([80, 0], 100, 2)[0].length).toBe(100);
    expect(donutSegments([80], 100, 2)[0].length).toBe(100);
  });
  it("handles zero totals and negative values", () => {
    expect(donutSegments([0, 0], 100).every((x) => x.length === 0 && x.fraction === 0)).toBe(true);
    expect(donutSegments([-5, 10], 100).map((x) => x.fraction)).toEqual([0, 1]);
    expect(donutSegments([], 100)).toEqual([]);
  });
  it("never gives a negative length to a tiny slice", () => {
    expect(donutSegments([1, 100000], 100, 5)[0].length).toBe(0);
  });
});

describe("topSlices", () => {
  const slice = (label, value) => ({ key: label, label, value, color: "#fff" });
  it("sorts by size and drops empty slices", () => {
    const out = topSlices([slice("a", 1), slice("b", 3), slice("c", 0), slice("d", -2)], 5);
    expect(out.map((s) => s.label)).toEqual(["b", "a"]);
  });
  it("folds the smallest into Other", () => {
    const out = topSlices(
      [slice("a", 5), slice("b", 4), slice("c", 3), slice("d", 2), slice("e", 1)],
      3,
    );
    expect(out.map((s) => s.label)).toEqual(["a", "b", "Other (3)"]);
    expect(out[2].value).toBe(6);
  });
  it("keeps everything when it already fits", () => {
    expect(topSlices([slice("a", 1), slice("b", 2)], 2)).toHaveLength(2);
  });
});
