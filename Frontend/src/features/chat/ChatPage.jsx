import { useCallback, useEffect, useRef, useState } from "react";
import { motion, useReducedMotion } from "motion/react";
import { Link } from "../../shared/router.jsx";
import Icon from "../../shared/ui/Icon.jsx";
import { cn } from "../../shared/ui/cn.js";
import { useQuery } from "../../shared/useQuery.js";
import { SIGNED_OUT, useApi } from "../habtrack/api.js";
import { label } from "../habtrack/constants.js";
import {
  loadMessages,
  makeMessage,
  saveMessages,
  timezone,
  toHistory,
  isCardStale,
} from "./chat.js";
import ChatMarkdown from "./ChatMarkdown.jsx";
import ChatWidget from "./ChatWidget.jsx";

import MoneyWidget, { MoneyConfirmation } from "./MoneyWidget.jsx";

const MAX_LENGTH = 4000; // matches the server's limit for one message
const SUGGESTIONS = [
  "Add a daily task: read 20 pages, repeat every day",
  "What’s overdue?",
  "Plan a reading task for tomorrow",
  "Summarize my tasks and list what’s overdue",
];

/**
 * Chat with the SelfOps assistant. The server runs the model and the task
 * changes; this page sends the recent conversation and shows the reply and
 * cards for anything that was created or changed.
 */
export default function ChatPage({ token, signOut }) {
  const api = useApi(token, signOut);
  const status = useQuery((signal) => api("/chat/status", "GET", undefined, signal), [api]);
  const calm = useReducedMotion();

  const [messages, setMessages] = useState(() => loadMessages(sessionStorage));
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const endRef = useRef(null);
  const inputRef = useRef(null);
  const request = useRef(null);
  const attempts = useRef({}); // retries per message after an "outcome unknown" (409) answer
  const sending = useRef(false); // true while a message is in flight (state would be stale on a fast double submit)

  useEffect(() => saveMessages(sessionStorage, messages), [messages]);
  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: calm ? "auto" : "smooth", block: "end" });
  }, [messages, busy, calm]);
  useEffect(() => () => request.current?.abort(), []); // stop waiting when leaving the page

  // Grow the text box with its content, up to a limit.
  useEffect(() => {
    const box = inputRef.current;
    if (!box) return;
    box.style.height = "auto";
    box.style.height = Math.min(box.scrollHeight, 160) + "px";
  }, [draft]);

  /** Adds the user's message to `base`, asks the server, and shows the reply. */
  const send = useCallback(
    async (text, base, previous) => {
      const clean = text.trim();
      if (!clean || sending.current) return;
      sending.current = true;
      const next = [...base, previous ?? makeMessage("user", clean)];
      setMessages(next);
      setDraft("");
      setError("");
      setBusy(true);
      const controller = new AbortController();
      request.current = controller;
      const sent = next.at(-1);
      try {
        // One key per message: the first send and every "Try again" share it, so
        // a save whose reply got lost is replayed by the server, not repeated.
        const retries = attempts.current[sent.id] ?? 0;
        const res = await api(
          "/chat/messages",
          "POST",
          { messages: toHistory(next), timezone: timezone() },
          controller.signal,
          { "Idempotency-Key": "chat-" + sent.id + (retries ? "-r" + retries : "") },
        );
        const reply = makeMessage(
          "assistant",
          res.reply,
          res.actions,
          res.widgets ?? (res.widget ? [res.widget] : []),
        );
        setMessages((current) => [...current, reply]);
      } catch (e) {
        if (e.name === "AbortError" || e.name === SIGNED_OUT) return;
        // 409: the server cannot tell whether the first try saved anything. The
        // message tells the user to check; the next try then uses a new key.
        if (e.status === 409) attempts.current[sent.id] = (attempts.current[sent.id] ?? 0) + 1;
        setError(e.message);
      } finally {
        sending.current = false;
        setBusy(false);
        inputRef.current?.focus();
      }
    },
    [api],
  );

  async function completeTask(id) {
    const task = await api("tasks/" + id, "PATCH", { status: "done" });
    setMessages((current) =>
      current.map((message) => ({
        ...message,
        widgets: message.widgets.map((widget) =>
          widget.kind === "task_list"
            ? {
                ...widget,
                tasks: (widget.tasks ?? []).map((row) =>
                  row.id === id ? { ...row, status: task.status, is_overdue: false } : row,
                ),
              }
            : widget,
        ),
      })),
    );
  }

  async function saveDraft(messageId, index, payload) {
    const task = await api("tasks", "POST", payload);
    setMessages((current) =>
      current.map((message) =>
        message.id === messageId
          ? {
              ...message,
              widgets: message.widgets.map((widget, i) =>
                i === index ? { kind: "saved_draft", task } : widget,
              ),
            }
          : message,
      ),
    );
  }

  function saveMoney(messageId, index, money) {
    setMessages((current) =>
      current.map((m) =>
        m.id !== messageId
          ? m
          : {
              ...m,
              savedRecords: [
                ...(m.savedRecords ?? []),
                { collection: money.collection, record: money.record },
              ],
              widgets: m.widgets.map((w, i) => {
                if (i !== index) return w;
                if (w.kind === "list_records")
                  return {
                    ...w,
                    money: {
                      ...w.money,
                      records: w.money.records.map((r) =>
                        r.id === money.record.id ? money.record : r,
                      ),
                      confirmation: money,
                    },
                  };
                return { kind: "money_saved", money };
              }),
            },
      ),
    );
  }
  const retry = () =>
    send(messages[messages.length - 1].text, messages.slice(0, -1), messages.at(-1));
  const disabled = status.data?.enabled === false;
  const last = messages[messages.length - 1];

  return (
    <div className="flex h-[calc(100dvh-8.5rem)] min-h-[26rem] flex-col gap-4">
      <div className="chat-heading flex flex-wrap items-center justify-between gap-3 rounded-2xl border-2 border-white bg-neutral-900 p-4 text-white sm:p-6">
        <div>
          <h1>Chat Agent</h1>
          <p className="mt-1 text-sm text-neutral-300">
            Manage tasks and FinTrack entries, or ask for a summary.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            className="ghost-button !border-neutral-500 !bg-neutral-200 !text-neutral-900 disabled:!text-neutral-600 disabled:!opacity-100"
            disabled={busy || !messages.length}
            onClick={() => {
              attempts.current = {};
              setMessages([]);
              setError("");
            }}
          >
            <Icon name="refresh" className="size-4" />
            New chat
          </button>
        </div>
      </div>

      <div className="flex min-h-0 flex-1 flex-col rounded-2xl border-2 border-white bg-neutral-950 text-white">
        {status.error ? (
          <p role="alert" className="m-6">
            {status.error}
          </p>
        ) : disabled ? (
          <SetupCard onCheck={status.reload} />
        ) : (
          <div
            role="log"
            aria-live="polite"
            aria-label="Conversation"
            className="flex-1 overflow-y-auto px-4 py-5 sm:px-6"
          >
            {!messages.length ? (
              <Welcome
                moneyEnabled={status.data?.money_enabled}
                onPick={(text) => send(text, [])}
                disabled={busy}
              />
            ) : (
              <ul className="mx-auto grid max-w-3xl gap-5">
                {messages.map((m) => (
                  <MessageRow
                    api={api}
                    onMoneySave={saveMoney}
                    key={m.id}
                    message={m}
                    onComplete={completeTask}
                    onSaveDraft={saveDraft}
                  />
                ))}
                {busy && <Typing />}
              </ul>
            )}
            {error && (
              <div
                role="alert"
                className="mx-auto mt-5 flex max-w-3xl flex-wrap items-center gap-3"
              >
                <span>{error}</span>
                {last?.role === "user" && (
                  <button type="button" className="ghost-button" onClick={retry} disabled={busy}>
                    Try again
                  </button>
                )}
              </div>
            )}
            <div ref={endRef} />
          </div>
        )}

        <form
          className="border-t border-neutral-700 p-3 sm:p-4"
          onSubmit={(e) => {
            e.preventDefault();
            send(draft, messages);
          }}
        >
          <div className="mx-auto flex max-w-3xl items-end gap-2">
            <label htmlFor="chat-input" className="sr-only">
              Message the assistant
            </label>
            <textarea
              id="chat-input"
              ref={inputRef}
              rows={1}
              maxLength={MAX_LENGTH}
              value={draft}
              disabled={disabled || !!status.error}
              placeholder={disabled ? "Chat is not set up yet" : "Message the assistant…"}
              className="max-h-40 min-h-11 flex-1 resize-none"
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                // Enter sends; Shift+Enter adds a line. Ignore Enter while an IME is composing.
                if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  send(draft, messages);
                }
              }}
            />
            <button
              className="primary size-11 shrink-0 !p-0"
              aria-label="Send message"
              disabled={busy || !draft.trim() || disabled}
            >
              <Icon name="send" className="size-5" />
            </button>
          </div>
          <p className="mx-auto mt-2 max-w-3xl text-xs text-neutral-500">
            Your messages and task details are sent to Google Gemini to answer. The assistant can’t
            delete anything.
          </p>
        </form>
      </div>
    </div>
  );
}

/** One chat bubble, plus cards for anything the assistant changed. */
function MessageRow({ api, onMoneySave, message, onComplete, onSaveDraft }) {
  const mine = message.role === "user";
  return (
    <motion.li
      initial={{ opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.2 }}
      className={cn("flex flex-col gap-2", mine ? "items-end" : "items-start")}
    >
      {mine ? (
        <p className="m-0 max-w-[85%] whitespace-pre-wrap break-words rounded-2xl rounded-br-md bg-candy px-4 py-2.5 leading-relaxed text-white">
          {message.text}
        </p>
      ) : (
        <ChatMarkdown text={message.text} />
      )}
      {message.actions?.map((action, i) => (
        <ActionCard key={i} action={action} />
      ))}
      {!mine &&
        message.widgets.map((widget, i) =>
          widget.money ? (
            <MoneyWidget
              requestKey={"draft-" + message.id + "-" + i}
              expired={isCardStale(message)}
              key={i}
              widget={widget}
              api={api}
              onSaved={(money) => onMoneySave(message.id, i, money)}
            />
          ) : (
            <ChatWidget
              onSave={(payload) => onSaveDraft(message.id, i, payload)}
              key={i}
              widget={widget}
              onComplete={onComplete}
            />
          ),
        )}
    </motion.li>
  );
}

/** A small card for a task or category the assistant created or changed. */
function ActionCard({ action }) {
  if (action.money) return <MoneyConfirmation money={action.money} />;
  const { task, category } = action;
  const base = "flex max-w-[85%] items-center gap-3 raised-card rounded-xl bg-black px-4 py-3";
  if (category) {
    return (
      <div className={base}>
        <span
          className="size-3 shrink-0 rounded-full border border-white/40"
          style={{ background: category.color || "transparent" }}
        />
        <span>
          <span className="block text-xs uppercase tracking-wide text-neutral-500">
            Category created
          </span>
          <span className="font-semibold">{category.name}</span>
        </span>
      </div>
    );
  }
  if (!task) return null;
  const due = task.deadline
    ? new Date(task.deadline).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })
    : "";
  return (
    <Link href={"/dashboard/tasks/" + task.id} className={cn(base, "hover:border-candy")}>
      <Icon name="check" className="size-4 shrink-0 text-candy" />
      <span className="min-w-0">
        <span className="block text-xs uppercase tracking-wide text-neutral-500">
          {action.kind === "task_created" ? "Task created" : "Task updated"}
        </span>
        <span className="block truncate font-semibold">{task.title}</span>
        <span className="block text-xs capitalize text-neutral-400">
          {label(task.type)} · {label(task.status)}
          {due && " · Due " + due}
          {task.repeat_timezone && " · Repeats"}
        </span>
      </span>
      <Icon name="arrow" className="ml-auto size-4 shrink-0 text-neutral-500" />
    </Link>
  );
}

function Typing() {
  return (
    <li role="status" aria-label="The assistant is typing" className="flex gap-1.5 px-2 py-3">
      {[0, 1, 2].map((i) => (
        <motion.span
          key={i}
          className="size-2 rounded-full bg-neutral-500"
          animate={{ opacity: [0.3, 1, 0.3] }}
          transition={{ duration: 1.1, repeat: Infinity, delay: i * 0.18 }}
        />
      ))}
    </li>
  );
}

function Welcome({ onPick, disabled, moneyEnabled }) {
  return (
    <div className="mx-auto flex h-full max-w-3xl flex-col justify-center gap-6 py-6">
      <div className="flex items-center gap-3">
        <span className="grid size-11 place-items-center rounded-xl border border-neutral-700 bg-neutral-900 text-candy">
          <Icon name="sparkles" />
        </span>
        <h2>What should we plan?</h2>
      </div>
      <p className="m-0 text-neutral-400">
        Describe a task or a money entry. Ask for a draft to review it before saving.
      </p>
      <div className="grid gap-2 sm:grid-cols-2">
        {(moneyEnabled
          ? [...SUGGESTIONS, "Draft a ₹250 food expense", "Show my spending this month"]
          : SUGGESTIONS
        ).map((text) => (
          <button
            key={text}
            type="button"
            disabled={disabled}
            className="!justify-start !rounded-xl !px-4 !py-3 text-left font-medium"
            onClick={() => onPick(text)}
          >
            {text}
          </button>
        ))}
      </div>
    </div>
  );
}

/** Shown while the server has no Gemini key. */
function SetupCard({ onCheck }) {
  return (
    <div className="m-6 grid max-w-2xl gap-3">
      <h2>Set up the chat agent</h2>
      <ol className="m-0 grid list-decimal gap-2 pl-5 text-neutral-300">
        <li>
          Create a free key at{" "}
          <a
            className="underline underline-offset-4"
            href="https://aistudio.google.com/apikey"
            target="_blank"
            rel="noreferrer"
          >
            aistudio.google.com/apikey
          </a>
          .
        </li>
        <li>
          Add it to <code>Backend/.env</code> as <code>GEMINI_API_KEY=your-key</code>.
        </li>
        <li>Restart the API, then check again.</li>
      </ol>
      <div>
        <button type="button" onClick={onCheck}>
          Check again
        </button>
      </div>
    </div>
  );
}
