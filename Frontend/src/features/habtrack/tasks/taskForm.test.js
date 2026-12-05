import { describe, expect, it } from "vitest";
import {
  blankForm,
  changedPayload,
  formFromTask,
  payloadFromForm,
  quickDeadlines,
  toLocalInput,
  validateForm,
} from "./taskForm.js";

const task = {
  title: "Run",
  description: "",
  type: "daily",
  status: "pending",
  category_id: 3,
  deadline: "2026-12-06T10:00:00Z",
  repeat_timezone: "Asia/Kolkata",
};

describe("form <-> payload", () => {
  it("round-trips a task without changes", () => {
    const form = formFromTask(task);
    expect(changedPayload(form, form)).toEqual({});
    expect(payloadFromForm(form)).toMatchObject({
      title: "Run",
      category_id: 3,
      repeat_timezone: "Asia/Kolkata",
    });
  });
  it("sends only what changed", () => {
    const before = formFromTask(task);
    const after = { ...before, title: " Run far ", category_id: "" };
    expect(changedPayload(before, after)).toEqual({ title: "Run far", category_id: null });
  });
  it("stops repeating when the type becomes long_term", () => {
    const before = formFromTask(task);
    expect(changedPayload(before, { ...before, type: "long_term" })).toEqual({
      type: "long_term",
      repeat_timezone: "",
    });
  });
  it("does not report the deadline as changed when only other fields change", () => {
    const before = formFromTask(task);
    expect(changedPayload(before, { ...before, status: "done" })).not.toHaveProperty("deadline");
  });
  it("sends null for an empty deadline", () => {
    expect(payloadFromForm({ ...blankForm, title: "x" }).deadline).toBeNull();
  });
});

describe("validateForm", () => {
  const now = new Date("2026-12-05T12:00:00");
  it("requires a title", () => {
    expect(validateForm({ ...blankForm }, blankForm, now).title).toBeTruthy();
  });
  it("requires a deadline for long term tasks", () => {
    expect(
      validateForm({ ...blankForm, title: "x", type: "long_term" }, blankForm, now).deadline,
    ).toBeTruthy();
  });
  it("rejects a new deadline in the past", () => {
    const form = { ...blankForm, title: "x", deadline: "2026-12-01T10:00" };
    expect(validateForm(form, blankForm, now).deadline).toBeTruthy();
  });
  it("lets an overdue task keep its old deadline while other fields change", () => {
    const initial = { ...blankForm, title: "x", deadline: "2026-12-01T10:00" };
    expect(validateForm({ ...initial, title: "y" }, initial, now)).toEqual({});
  });
  it("accepts a valid form", () => {
    expect(
      validateForm({ ...blankForm, title: "x", deadline: "2026-12-09T10:00" }, blankForm, now),
    ).toEqual({});
  });
});

describe("deadline helpers", () => {
  it("formats local datetime-local values", () => {
    expect(toLocalInput(new Date(2026, 11, 5, 9, 30))).toBe("2026-12-05T09:30");
  });
  it("offers Tonight, Tomorrow and Next week relative to now", () => {
    const [[tonight, t], [tomorrow, m], [week, w]] = quickDeadlines(new Date(2026, 11, 5, 10));
    expect([tonight, tomorrow, week]).toEqual(["Tonight", "Tomorrow", "Next week"]);
    expect(toLocalInput(t)).toBe("2026-12-05T21:00");
    expect(toLocalInput(m)).toBe("2026-12-06T18:00");
    expect(toLocalInput(w)).toBe("2026-12-12T18:00");
  });
});
