import { describe, expect, it } from "vitest";
import { buildBody, initialValues } from "./entryForm.js";

const options = [
  ["1", "Food"],
  ["2", "Rent"],
];
const fields = [
  { name: "category_id", label: "Category", type: "select", options, numeric: true },
  { name: "amount_minor", label: "Amount", type: "money", required: true },
  { name: "spent_on", label: "Date", type: "date", required: true },
  { name: "note", label: "Note", type: "textarea", max: 10 },
];

describe("initialValues", () => {
  it("starts new entries empty, with dates on today", () => {
    expect(initialValues(fields, undefined, "2026-03-27")).toEqual({
      category_id: "",
      amount_minor: "",
      spent_on: "2026-03-27",
      note: "",
    });
  });
  it("fills an edited item, turning paise into rupees", () => {
    const item = { category_id: 2, amount_minor: 125050, spent_on: "2026-03-01", note: null };
    expect(initialValues(fields, item, "2026-03-27")).toEqual({
      category_id: "2",
      amount_minor: "1250.50",
      spent_on: "2026-03-01",
      note: "",
    });
  });
  it("does not replace a missing date of an edited item with today", () => {
    expect(initialValues(fields, { amount_minor: 5 }, "2026-03-27").spent_on).toBe("");
  });
});

describe("buildBody", () => {
  const ok = {
    category_id: "2",
    amount_minor: "1,250.50",
    spent_on: "2026-03-27",
    note: " lunch ",
  };

  it("builds the API body: paise, numbers, trimmed text", () => {
    expect(buildBody(fields, ok)).toEqual({
      body: { category_id: 2, amount_minor: 125050, spent_on: "2026-03-27", note: "lunch" },
    });
  });
  it("sends null for a blank optional select and keeps blank text as empty", () => {
    const { body } = buildBody(fields, { ...ok, category_id: "", note: "" });
    expect(body.category_id).toBeNull();
    expect(body.note).toBe("");
  });
  it("adds the page's fixed values", () => {
    expect(buildBody(fields, ok, { kind: "earned" }).body.kind).toBe("earned");
  });
  it("reports every problem at once", () => {
    const { errors } = buildBody(fields, {
      category_id: "9",
      amount_minor: "",
      spent_on: "2026-02-31x",
      note: "x".repeat(11),
    });
    expect(Object.keys(errors).sort()).toEqual(["amount_minor", "category_id", "note", "spent_on"]);
  });
  it("rejects bad and zero amounts", () => {
    expect(buildBody(fields, { ...ok, amount_minor: "abc" }).errors.amount_minor).toMatch(
      /amount like/,
    );
    expect(buildBody(fields, { ...ok, amount_minor: "0" }).errors.amount_minor).toMatch(
      /more than zero/,
    );
  });
  it("allows zero where a field says so", () => {
    const f = [
      { name: "balance_minor", label: "Balance", type: "money", required: true, allowZero: true },
    ];
    expect(buildBody(f, { balance_minor: "0" }).body.balance_minor).toBe(0);
  });
  it("treats a blank optional money field as null", () => {
    const f = [{ name: "current_value_minor", label: "Current value", type: "money" }];
    expect(buildBody(f, { current_value_minor: "  " }).body.current_value_minor).toBeNull();
  });
  it("requires required selects, text and colors correctly", () => {
    const f = [
      { name: "kind", label: "Kind", type: "select", required: true, options: [["bank", "Bank"]] },
      { name: "name", label: "Name", type: "text", required: true, max: 5 },
      { name: "color", label: "Color", type: "color" },
    ];
    expect(buildBody(f, { kind: "", name: "  ", color: "" }).errors).toEqual({
      kind: "Choose kind.",
      name: "Enter name.",
    });
    expect(buildBody(f, { kind: "bank", name: "Tooooo long", color: "" }).errors.name).toMatch(
      /at most 5/,
    );
    expect(buildBody(f, { kind: "bank", name: "HDFC", color: "#DC1639" }).body).toEqual({
      kind: "bank",
      name: "HDFC",
      color: "#dc1639",
    });
    expect(buildBody(f, { kind: "bank", name: "HDFC", color: "red" }).errors.color).toMatch(/Pick/);
    expect(buildBody(f, { kind: "bank", name: "HDFC", color: "" }).body.color).toBeNull();
  });
});
