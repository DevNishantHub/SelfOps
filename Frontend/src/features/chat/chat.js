// Chat helpers with no JSX, so they can be unit-tested.

const KEY = "selfops.chat";
const KEEP = 40; // messages remembered for this browser tab

/** The user's IANA timezone, e.g. "Asia/Kolkata" (sent so "tomorrow 6pm" means their 6pm). */
export const timezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

let counter = 0;
/** A chat message: role is "user" or "assistant"; actions are changes the agent made. */
export function makeMessage(role, text, actions = [], widgets = []) {
  counter += 1;
  return {
    id: globalThis.crypto?.randomUUID?.() ?? Date.now().toString(36) + counter,
    role,
    text,
    actions,
    widgets,
  };
}

/** The part of the conversation the server needs: roles and text only. */
export const toHistory = (messages) =>
  messages.map(({ role, text, savedRecords }) => ({
    role,
    text: savedRecords?.length
      ? text.slice(0, 1400) +
        "\nSaved in chat (record data): " +
        JSON.stringify(savedRecords.slice(-3)).slice(0, 2400)
      : text,
  }));

/** Reads the saved conversation (or [] when there is none or it is damaged). */
export function loadMessages(storage) {
  try {
    const saved = JSON.parse(storage.getItem(KEY) || "[]");
    if (!Array.isArray(saved)) return [];
    return saved
      .filter((m) => (m?.role === "user" || m?.role === "assistant") && typeof m.text === "string")
      .map((m) => ({
        id: String(m.id ?? ""),
        role: m.role,
        savedRecords: Array.isArray(m.savedRecords) ? m.savedRecords : [],
        text: m.text,
        actions: Array.isArray(m.actions) ? m.actions : [],
        widgets: m.widgets ?? (m.widget ? [m.widget] : []),
      }));
  } catch {
    return [];
  }
}

/** Saves the latest messages for this tab (cleared when the tab closes). */
export function saveMessages(storage, messages) {
  try {
    if (messages.length) storage.setItem(KEY, JSON.stringify(messages.slice(-KEEP)));
    else storage.removeItem(KEY);
  } catch {
    // Storage can be full or blocked; the chat still works without it.
  }
}
