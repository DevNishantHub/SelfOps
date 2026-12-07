import { act, render, renderHook, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { Link, matchRoute, navigate, useSearchParams } from "./router.jsx";

describe("matchRoute", () => {
  it("recognises every page", () => {
    expect(matchRoute("/")).toMatchObject({ name: "home", private: false });
    expect(matchRoute("/login")).toMatchObject({ name: "login", private: false });
    expect(matchRoute("/dashboard")).toMatchObject({ name: "dashboard", private: true });
    expect(matchRoute("/dashboard/calendar/")).toMatchObject({ name: "calendar" });
    expect(matchRoute("/dashboard/tasks")).toMatchObject({ name: "tasks", params: {} });
    expect(matchRoute("/dashboard/tasks/12")).toMatchObject({
      name: "tasks",
      params: { id: "12" },
    });
    expect(matchRoute("/dashboard/tasks/new")).toMatchObject({ name: "task-new" });
    expect(matchRoute("/dashboard/tasks/12/edit")).toMatchObject({
      name: "task-edit",
      params: { id: "12" },
    });
  });
  it("knows every FinTrack page", () => {
    expect(matchRoute("/dashboard/fintrack")).toMatchObject({ name: "fintrack", private: true });
    for (const page of [
      "income",
      "other-income",
      "returns",
      "refunds",
      "expenses",
      "holdings",
      "investments",
      "savings",
      "transfers",
      "accounts",
      "budgets",
      "recurring",
      "categories",
      "sources",
    ]) {
      expect(matchRoute(`/dashboard/fintrack/${page}/`)).toMatchObject({
        name: "fin-" + page,
        private: true,
      });
    }
    expect(matchRoute("/dashboard/fintrack/nope")).toMatchObject({
      name: "not-found",
      private: true,
    });
  });
  it("knows the chat page", () => {
    expect(matchRoute("/dashboard/chat")).toMatchObject({ name: "chat", private: true });
  });
  it("sends unknown paths to not-found, keeping the shell only inside /dashboard", () => {
    expect(matchRoute("/nope")).toMatchObject({ name: "not-found", private: false });
    expect(matchRoute("/dashboard/nope")).toMatchObject({ name: "not-found", private: true });
    expect(matchRoute("/dashboard/tasks/abc")).toMatchObject({ name: "not-found", private: true });
  });
});

describe("navigation", () => {
  beforeEach(() => history.replaceState(null, "", "/"));

  it("useSearchParams reads and writes the URL, dropping empty values", () => {
    history.replaceState(null, "", "/dashboard/tasks?q=run&page=2");
    const { result } = renderHook(() => useSearchParams());
    expect(result.current[0].get("q")).toBe("run");
    act(() => result.current[1]({ q: "", page: null, status: "done" }));
    expect(location.pathname + location.search).toBe("/dashboard/tasks?status=done");
    expect(result.current[0].get("status")).toBe("done");
  });

  it("Link navigates without a reload, but leaves modified clicks alone", () => {
    render(<Link href="/dashboard/calendar">Calendar</Link>);
    const link = screen.getByText("Calendar");
    act(() =>
      link.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, button: 0 })),
    );
    expect(location.pathname).toBe("/dashboard/calendar");
    history.replaceState(null, "", "/");
    act(() =>
      link.dispatchEvent(
        new MouseEvent("click", { bubbles: true, cancelable: true, button: 0, ctrlKey: true }),
      ),
    );
    expect(location.pathname).toBe("/");
  });

  it("navigate with replace does not add a history entry", () => {
    const before = history.length;
    act(() => navigate("/login", { replace: true }));
    expect(history.length).toBe(before);
    expect(location.pathname).toBe("/login");
  });
});
