import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { saveSession } from "./session.js";
import { useSession } from "./useSession.js";

const json = (status, body) => new Response(JSON.stringify(body), { status });

beforeEach(() => {
  vi.useFakeTimers();
  sessionStorage.clear();
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** Starts a session that expires in `seconds` and returns the hook. */
function start(seconds, fetchImpl) {
  vi.stubGlobal("fetch", vi.fn(fetchImpl));
  saveSession({ access_token: "old", expires_in: seconds });
  return renderHook(() => useSession());
}

describe("useSession", () => {
  it("renews the token shortly before it expires, without signing out", async () => {
    const { result } = start(900, async () => json(200, { access_token: "new", expires_in: 900 }));
    expect(result.current.session.access_token).toBe("old");

    await act(() => vi.advanceTimersByTimeAsync(900_000 - 60_000 + 1));
    expect(fetch).toHaveBeenCalledWith(
      "/auth/refresh",
      expect.objectContaining({ method: "POST" }),
    );
    expect(fetch.mock.calls[0][1].headers.Authorization).toBe("Bearer old");
    expect(result.current.session.access_token).toBe("new");
    expect(JSON.parse(sessionStorage.getItem("selfops.session")).access_token).toBe("new");
  });

  it("keeps renewing for as long as the server allows", async () => {
    let n = 0;
    const { result } = start(900, async () =>
      json(200, { access_token: "t" + ++n, expires_in: 900 }),
    );
    for (let i = 0; i < 3; i++) await act(() => vi.advanceTimersByTimeAsync(840_001));
    expect(n).toBe(3);
    expect(result.current.session.access_token).toBe("t3");
  });

  it("signs out with a message when the server refuses (session over or revoked)", async () => {
    const { result } = start(900, async (url) =>
      url === "/auth/refresh" ? json(401, {}) : new Response(null, { status: 204 }),
    );
    await act(() => vi.advanceTimersByTimeAsync(840_001));
    expect(result.current.session).toBeNull();
    expect(result.current.message).toMatch(/Session ended/);
    expect(sessionStorage.getItem("selfops.session")).toBeNull();
  });

  it("retries after a network error and stays signed in while the token is still valid", async () => {
    let calls = 0;
    const { result } = start(900, async () => {
      if (++calls === 1) throw new TypeError("offline");
      return json(200, { access_token: "new", expires_in: 900 });
    });
    await act(() => vi.advanceTimersByTimeAsync(840_001));
    expect(result.current.session.access_token).toBe("old"); // first attempt failed, still signed in
    await act(() => vi.advanceTimersByTimeAsync(15_001));
    expect(result.current.session.access_token).toBe("new");
  });

  it("signs out when the token runs out while offline", async () => {
    const { result } = start(120, async () => {
      throw new TypeError("offline");
    });
    await act(() => vi.advanceTimersByTimeAsync(130_000));
    expect(result.current.session).toBeNull();
    expect(result.current.message).toMatch(/expired/);
  });

  it("tells the server when the user signs out", async () => {
    const { result } = start(900, async () => new Response(null, { status: 204 }));
    act(() => result.current.signOut("bye"));
    expect(result.current.session).toBeNull();
    expect(result.current.message).toBe("bye");
    expect(fetch).toHaveBeenCalledWith("/auth/logout", expect.objectContaining({ method: "POST" }));
  });
});
