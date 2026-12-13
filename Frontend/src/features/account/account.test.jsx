import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "../../App.jsx";
import { saveSession } from "../auth/session.js";
import { matchRoute } from "../../shared/router.jsx";
import { initialsOf } from "./avatar.js";

const json = (body, status = 200) => new Response(JSON.stringify(body), { status });

const admin = {
  id: 1,
  email: "boss@example.com",
  name: "Boss Person",
  role: "admin",
  active: true,
  avatar: null,
  created_at: "2026-01-01T00:00:00Z",
  last_login: null,
};
const member = { ...admin, id: 2, email: "friend@gmail.com", name: "", role: "user" };

let me;
let people;
let calls;

function fakeApi(url, init = {}) {
  const method = init.method || "GET";
  calls.push(
    method + " " + url + (init.body && typeof init.body === "string" ? " " + init.body : ""),
  );
  if (url === "/account/me" && method === "GET") return json(me);
  if (url === "/account/me" && method === "PATCH") {
    me = { ...me, name: JSON.parse(init.body).name };
    return json(me);
  }
  if (url === "/account/users" && method === "GET") return json(people);
  if (url === "/account/users" && method === "POST") {
    const added = { ...member, id: 9, email: JSON.parse(init.body).email };
    people = [...people, added];
    return json(added, 201);
  }
  if (url === "/habtrack/summary")
    return json({ total: 0, overdue: 0, by_status: {}, by_type: {} });
  if (url.startsWith("/habtrack/tasks"))
    return new Response("[]", { headers: { "X-Total-Count": "0" } });
  if (url.startsWith("/habtrack/")) return json([]);
  return json({ error: "not found" }, 404);
}

function visit(path) {
  history.replaceState(null, "", path);
  sessionStorage.clear();
  saveSession({ access_token: "tok", expires_in: 900 });
  return render(<App />);
}

beforeEach(() => {
  me = admin;
  people = [admin, member];
  calls = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url, init) => fakeApi(url, init)),
  );
  window.scrollTo = () => {};
});
afterEach(() => vi.unstubAllGlobals());

describe("account helpers", () => {
  it("makes initials from a name, or from the email when there is no name", () => {
    expect(initialsOf({ name: "Nishant Kumar" })).toBe("NK");
    expect(initialsOf({ name: "Madonna" })).toBe("MA");
    expect(initialsOf({ name: "", email: "friend@gmail.com" })).toBe("FR");
    expect(initialsOf(null)).toBe("?");
  });

  it("routes the account pages inside the signed-in area", () => {
    for (const name of ["profile", "settings", "admin"]) {
      expect(matchRoute("/dashboard/" + name)).toMatchObject({ name, private: true });
    }
  });
});

describe("profile menu", () => {
  it("offers Manage users only to the admin", async () => {
    visit("/dashboard/settings");
    await userEvent.click(await screen.findByRole("button", { name: "Account menu" }));
    const menu = await screen.findByRole("menu");
    expect(within(menu).getByText("boss@example.com")).toBeTruthy();
    expect(within(menu).getByRole("menuitem", { name: /Profile/ })).toBeTruthy();
    expect(within(menu).getByRole("menuitem", { name: /Settings/ })).toBeTruthy();
    expect(within(menu).getByRole("menuitem", { name: /Manage users/ })).toBeTruthy();
    expect(within(menu).getByRole("menuitem", { name: /Sign out/ })).toBeTruthy();
  });

  it("hides Manage users from a normal member, in the menu and the sidebar", async () => {
    me = member;
    visit("/dashboard/settings");
    await userEvent.click(await screen.findByRole("button", { name: "Account menu" }));
    const menu = await screen.findByRole("menu");
    expect(within(menu).getByRole("menuitem", { name: /Profile/ })).toBeTruthy();
    expect(within(menu).queryByRole("menuitem", { name: /Manage users/ })).toBeNull();
    expect(screen.queryByRole("link", { name: /Manage users/ })).toBeNull();
  });

  it("signs out from the menu", async () => {
    visit("/dashboard/settings");
    await userEvent.click(await screen.findByRole("button", { name: "Account menu" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Sign out/ }));
    await waitFor(() => expect(location.pathname).toBe("/login"));
    expect(calls).toContain("POST /auth/logout");
  });
});

describe("profile page", () => {
  it("saves a new display name", async () => {
    visit("/dashboard/profile");
    const input = await screen.findByLabelText(/Display name/);
    await userEvent.clear(input);
    await userEvent.type(input, "Nishant");
    await userEvent.click(screen.getByRole("button", { name: "Save name" }));
    await screen.findByText("Name saved.");
    expect(calls).toContain('PATCH /account/me {"name":"Nishant"}');
  });
});

describe("manage users page", () => {
  it("lets the admin see and add people", async () => {
    visit("/dashboard/admin");
    const list = await screen.findByRole("list", { name: "People with access" });
    await within(list).findByText("friend@gmail.com", { exact: false });
    await userEvent.type(screen.getByLabelText(/Give access/), "new.person@gmail.com");
    await userEvent.click(screen.getByRole("button", { name: /Add user/ }));
    await waitFor(() =>
      expect(calls).toContain('POST /account/users {"email":"new.person@gmail.com"}'),
    );
    await within(list).findByText("new.person@gmail.com", { exact: false });
  });

  it("tells a member it is for the admin only, without asking the server for the list", async () => {
    me = member;
    visit("/dashboard/admin");
    await screen.findByText(/Only the admin can manage/);
    expect(calls.some((c) => c.startsWith("GET /account/users"))).toBe(false);
  });
});
