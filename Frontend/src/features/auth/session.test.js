import { beforeEach, describe, expect, it } from "vitest";
import {
  REFRESH_LEAD_MS,
  clearSession,
  refreshDelay,
  restoreSession,
  saveSession,
} from "./session.js";

beforeEach(() => sessionStorage.clear());

describe("session storage", () => {
  it("saves and restores a live session", () => {
    const saved = saveSession({ access_token: "abc", expires_in: 900 }, Date.now());
    expect(restoreSession()).toEqual(saved);
  });
  it("discards expired, malformed and incomplete sessions", () => {
    saveSession({ access_token: "abc", expires_in: 900 }, Date.now() - 1_000_000);
    expect(restoreSession()).toBeNull();
    sessionStorage.setItem("selfops.session", "{not json");
    expect(restoreSession()).toBeNull();
    sessionStorage.setItem(
      "selfops.session",
      JSON.stringify({ access_token: "", expiresAt: Date.now() + 5000 }),
    );
    expect(restoreSession()).toBeNull();
  });
  it("clears", () => {
    saveSession({ access_token: "abc", expires_in: 900 });
    sessionStorage.setItem("selfops.chat", "saved financial records");
    clearSession();
    expect(sessionStorage.getItem("selfops.chat")).toBeNull();
    expect(restoreSession()).toBeNull();
  });
});

describe("refreshDelay", () => {
  it("renews shortly before expiry, or at once when that time has passed", () => {
    const now = 1_000_000;
    expect(refreshDelay({ expiresAt: now + 900_000 }, now)).toBe(900_000 - REFRESH_LEAD_MS);
    expect(refreshDelay({ expiresAt: now + 10_000 }, now)).toBe(0);
    expect(refreshDelay({ expiresAt: now - 10_000 }, now)).toBe(0);
  });
});
