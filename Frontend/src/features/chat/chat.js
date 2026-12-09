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
    createdAt: Date.now(),
  };
}

// The server forgets a request key after 7 days. A card that could still send
// its key then would be able to repeat a save whose reply was lost, so cards
// stop offering Save well before that.
const CARD_LIFETIME_MS = 5 * 24 * 60 * 60 * 1000;
export const isCardStale = (message, now = Date.now()) =>
  now - (message.createdAt ?? 0) > CARD_LIFETIME_MS;

// Only these fields of a saved record go back to the model as context. Free
// text such as notes is left out, so it cannot be replayed as instructions.
const CONTEXT_FIELDS = [
  "id",
  "name",
  "kind",
  "type",
  "frequency",
  "amount_minor",
  "spent_on",
  "received_on",
  "transferred_on",
  "txn_on",
  "saved_on",
  "next_due_on",
  "category_name",
  "account_name",
  "source_name",
  "holding_name",
];
const compactRecord = ({ collection, record }) => ({
  collection,
  ...Object.fromEntries(
    CONTEXT_FIELDS.filter((k) => record?.[k] != null).map((k) => [
      k,
      typeof record[k] === "string" ? record[k].slice(0, 60) : record[k],
    ]),
  ),
});

/** The part of the conversation the server needs: roles and text only. */
export const toHistory = (messages) =>
  messages.map(({ role, text, savedRecords }) => ({
    role,
    text: savedRecords?.length
      ? text.slice(0, 1400) +
        "\nSaved in chat (record data): " +
        JSON.stringify(savedRecords.slice(-3).map(compactRecord))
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
        id: m.id ? String(m.id) : makeMessage(m.role, "").id, // never share an empty id
        role: m.role,
        savedRecords: Array.isArray(m.savedRecords) ? m.savedRecords : [],
        text: m.text,
        createdAt: Number(m.createdAt) || 0, // unknown age counts as old
        actions: Array.isArray(m.actions) ? m.actions : [],
        widgets: m.widgets ?? (m.widget ? [m.widget] : []),
      }));
  } catch {
    return [];
  }
}

/** Rows of a record list are not worth storing: after a reload the card asks to be refreshed. */
const slim = (messages) =>
  messages.map((m) => ({
    ...m,
    widgets: (m.widgets ?? []).map((w) =>
      w.kind === "list_records" && w.money
        ? { ...w, money: { ...w.money, records: [], expired: true } }
        : w,
    ),
  }));

/**
 * Saves the latest messages for this tab (cleared when the tab closes). If the
 * browser's storage is full, the oldest half is dropped until it fits.
 */
export function saveMessages(storage, messages) {
  try {
    if (!messages.length) {
      storage.removeItem(KEY);
      return;
    }
    let keep = slim(messages.slice(-KEEP));
    while (keep.length) {
      try {
        storage.setItem(KEY, JSON.stringify(keep));
        return;
      } catch {
        keep = keep.slice(Math.ceil(keep.length / 2));
      }
    }
    storage.removeItem(KEY);
  } catch {
    // Storage can be blocked; the chat still works without it.
  }
}
