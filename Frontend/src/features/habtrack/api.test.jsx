import { renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SIGNED_OUT, useApi } from "./api.js";

const respond = (status, body, headers = {}) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers });

afterEach(() => vi.restoreAllMocks());

function setup(fetchImpl) {
  vi.stubGlobal("fetch", vi.fn(fetchImpl));
  const logout = vi.fn();
  const { result } = renderHook(() => useApi("tok", logout));
  return { api: result.current, logout };
}

describe("useApi", () => {
  it("sends the token and a JSON body, and parses the answer", async () => {
    const { api } = setup(async () => respond(200, { ok: 1 }));
    expect(await api("tasks", "POST", { title: "x" })).toEqual({ ok: 1 });
    const [url, init] = fetch.mock.calls[0];
    expect(url).toBe("/habtrack/tasks");
    expect(init.headers.Authorization).toBe("Bearer tok");
    expect(init.headers["Content-Type"]).toBe("application/json");
    expect(init.body).toBe('{"title":"x"}');
  });

  it("returns undefined for 204", async () => {
    const { api } = setup(async () => respond(204));
    expect(await api("tasks/1", "DELETE")).toBeUndefined();
  });

  it("signs out on 401 and throws a quiet error", async () => {
    const { api, logout } = setup(async () => respond(401, { error: "authentication required" }));
    await expect(api("tasks")).rejects.toMatchObject({ name: SIGNED_OUT });
    expect(logout).toHaveBeenCalledWith("Please sign in again.");
  });

  it("surfaces the server's message", async () => {
    const { api } = setup(async () => respond(400, { error: "title is required" }));
    await expect(api("tasks", "POST", {})).rejects.toThrow("title is required");
  });

  it("falls back to a generic message for non-JSON errors", async () => {
    const { api } = setup(async () => new Response("<html>", { status: 502 }));
    await expect(api("tasks")).rejects.toThrow("Request failed (502).");
  });

  it("explains a network failure in plain words", async () => {
    const { api } = setup(async () => {
      throw new TypeError("Failed to fetch");
    });
    await expect(api("tasks")).rejects.toThrow(/Can’t reach SelfOps/);
  });

  it("rejects an unreadable success response", async () => {
    const { api } = setup(async () => new Response("not json", { status: 200 }));
    await expect(api("tasks")).rejects.toThrow("unreadable");
  });

  it("paged() returns rows and the total from X-Total-Count", async () => {
    const { api } = setup(async () => respond(200, [{ id: 1 }], { "X-Total-Count": "41" }));
    expect(await api.paged("tasks?limit=1")).toEqual({ items: [{ id: 1 }], total: 41 });
  });
});
