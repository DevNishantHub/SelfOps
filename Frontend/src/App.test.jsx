import { act, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App.jsx";
import { saveSession } from "./features/auth/session.js";

const json = (body, status = 200, headers = {}) =>
  new Response(JSON.stringify(body), { status, headers });

/** A fake API: just enough for the pages under test. */
function fakeApi(url) {
  if (url === "/auth/client-id") return new Response("test.apps.googleusercontent.com");
  if (url === "/habtrack/options")
    return json({ types: ["daily", "weekly", "long_term"], statuses: ["pending", "done"] });
  if (url === "/habtrack/categories") return json([]);
  if (url === "/habtrack/summary") {
    return json({ total: 0, overdue: 0, by_status: {}, by_type: {} });
  }
  if (url.startsWith("/habtrack/tasks")) return json([], 200, { "X-Total-Count": "0" });
  return json({ error: "not found" }, 404);
}

function visit(path, signedIn) {
  history.replaceState(null, "", path);
  sessionStorage.clear();
  if (signedIn) saveSession({ access_token: "tok", expires_in: 900 });
  return render(<App />);
}

beforeEach(() => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url) => fakeApi(url)),
  );
  window.scrollTo = () => {};
});
afterEach(() => vi.unstubAllGlobals());

describe("App routing", () => {
  it("shows a 404 page for unknown public addresses", () => {
    visit("/nope", false);
    expect(screen.getByRole("heading", { name: /Page not found/ })).toBeTruthy();
    expect(document.title).toBe("Page not found · SelfOps");
  });

  it("sends signed-out visitors from /dashboard to /login", async () => {
    visit("/dashboard/tasks", false);
    await waitFor(() => expect(location.pathname).toBe("/login"));
    expect(screen.getByRole("heading", { name: /Welcome back/ })).toBeTruthy();
  });

  it("sends signed-in users away from /login", async () => {
    visit("/login", true);
    await waitFor(() => expect(location.pathname).toBe("/dashboard"));
  });

  it("keeps the app shell around a 404 inside /dashboard", async () => {
    visit("/dashboard/unknown", true);
    expect(await screen.findByRole("heading", { name: /Page not found/ })).toBeTruthy();
    expect(screen.getByLabelText("Main navigation")).toBeTruthy();
  });

  it("renders the tasks page and sets the title", async () => {
    visit("/dashboard/tasks", true);
    expect(await screen.findByRole("heading", { name: /Tasks/ })).toBeTruthy();
    expect(await screen.findByText(/What’s one thing you want to get done/)).toBeTruthy();
    expect(document.title).toBe("Tasks · SelfOps");
  });

  it("goes back to the login page when the API rejects the token", async () => {
    fetch.mockImplementation(async (url) =>
      url === "/auth/client-id" || url === "/auth/logout"
        ? fakeApi(url)
        : json({ error: "no" }, 401),
    );
    visit("/dashboard", true);
    await waitFor(() => expect(location.pathname).toBe("/login"));
    expect(await screen.findByText("Please sign in again.")).toBeTruthy();
  });

  it("shows a recovery screen instead of a blank page when a page crashes", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    fetch.mockImplementation(async (url) => {
      if (url === "/habtrack/summary")
        return json({ total: 1, overdue: 0, by_status: null, by_type: null });
      return fakeApi(url);
    });
    visit("/dashboard", true);
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByText(/Something went wrong/)).toBeTruthy();
    await act(async () => {});
  });
});
