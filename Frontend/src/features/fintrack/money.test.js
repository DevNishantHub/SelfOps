import { describe, expect, it } from "vitest";
import { MAX_MINOR, formatMoney, formatPercent, minorToInput, parseMoney } from "./money.js";

describe("parseMoney", () => {
  it("reads plain amounts as paise", () => {
    expect(parseMoney("1250")).toBe(125000);
    expect(parseMoney("1250.5")).toBe(125050);
    expect(parseMoney("1250.50")).toBe(125050);
    expect(parseMoney("0.07")).toBe(7);
    expect(parseMoney("0")).toBe(0);
  });
  it("ignores rupee signs, commas and spaces", () => {
    expect(parseMoney("₹ 1,23,456.78")).toBe(12345678);
  });
  it("has no floating point surprises", () => {
    expect(parseMoney("19.99")).toBe(1999);
    expect(parseMoney("1.15")).toBe(115);
    expect(parseMoney("0.29")).toBe(29);
  });
  it("rejects everything else", () => {
    for (const bad of [
      "",
      "  ",
      "abc",
      "-5",
      "1.234",
      "1..2",
      ".5",
      "5.",
      "1e3",
      "12 34 x",
      null,
      undefined,
    ]) {
      expect(parseMoney(bad), String(bad)).toBeNull();
    }
  });
  it("rejects amounts above the API limit", () => {
    expect(parseMoney(String(MAX_MINOR / 100))).toBe(MAX_MINOR);
    expect(parseMoney(String(MAX_MINOR / 100 + 1))).toBeNull();
  });
});

describe("minorToInput", () => {
  it("writes paise the way a person types them", () => {
    expect(minorToInput(125050)).toBe("1250.50");
    expect(minorToInput(125000)).toBe("1250");
    expect(minorToInput(5)).toBe("0.05");
    expect(minorToInput(0)).toBe("0");
    expect(minorToInput(null)).toBe("");
    expect(minorToInput(undefined)).toBe("");
  });
  it("round-trips through parseMoney", () => {
    for (const minor of [1, 99, 100, 12345, 99999999]) {
      expect(parseMoney(minorToInput(minor))).toBe(minor);
    }
  });
});

describe("formatMoney", () => {
  it("uses Indian grouping and hides .00", () => {
    expect(formatMoney(12345600)).toBe("₹1,23,456");
    expect(formatMoney(12345650)).toBe("₹1,23,456.50");
    expect(formatMoney(0)).toBe("₹0");
    expect(formatMoney(undefined)).toBe("₹0");
  });
  it("shows negative amounts", () => {
    expect(formatMoney(-250000)).toContain("2,500");
    expect(formatMoney(-250000)).toMatch(/^-|−/);
  });
});

describe("formatPercent", () => {
  it("rounds and handles tiny and empty values", () => {
    expect(formatPercent(1, 3)).toBe("33%");
    expect(formatPercent(1, 1000)).toBe("<1%");
    expect(formatPercent(0, 100)).toBe("0%");
    expect(formatPercent(5, 0)).toBe("0%");
  });
});
