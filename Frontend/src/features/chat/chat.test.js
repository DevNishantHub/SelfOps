import { describe, expect, it } from "vitest";
import { loadMessages, makeMessage, saveMessages, toHistory } from "./chat.js";

/** A minimal Storage stand-in. */
const memory = (initial = {}) => {
  const data = { ...initial };
  return {
    getItem: (k) => data[k] ?? null,
    setItem: (k, v) => (data[k] = v),
    removeItem: (k) => delete data[k],
    data,
  };
};

describe("chat helpers", () => {
  it("sends only roles and text to the server", () => {
    const history = toHistory([makeMessage("user", "hi"), makeMessage("assistant", "hello", [{}])]);
    expect(history).toEqual([
      { role: "user", text: "hi" },
      { role: "assistant", text: "hello" },
    ]);
  });

  it("gives every message its own id", () => {
    expect(makeMessage("user", "a").id).not.toBe(makeMessage("user", "a").id);
  });

  it("round-trips a conversation and keeps only the latest 40 messages", () => {
    const storage = memory();
    const many = Array.from({ length: 50 }, (_, i) => makeMessage("user", "m" + i));
    saveMessages(storage, many);
    const loaded = loadMessages(storage);
    expect(loaded).toHaveLength(40);
    expect(loaded[0].text).toBe("m10");
  });

  it("clears storage for an empty chat and survives damaged data", () => {
    const storage = memory({ "selfops.chat": "{not json" });
    expect(loadMessages(storage)).toEqual([]);
    saveMessages(storage, [makeMessage("user", "x")]);
    saveMessages(storage, []);
    expect(storage.data["selfops.chat"]).toBeUndefined();
    storage.setItem(
      "selfops.chat",
      JSON.stringify([
        { role: "system", text: "x" },
        { role: "user", text: 5 },
      ]),
    );
    expect(loadMessages(storage)).toEqual([]);
  });
});
