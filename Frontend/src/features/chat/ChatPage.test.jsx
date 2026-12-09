import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ChatPage from "./ChatPage.jsx";

const json = (body, status = 200) => new Response(JSON.stringify(body), { status });

let enabled;
let reply;
beforeEach(() => {
  sessionStorage.clear();
  window.HTMLElement.prototype.scrollIntoView = () => {};
  enabled = true;
  reply = () => json({ reply: "Added it.", actions: [] });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url) => {
      if (url === "/chat/status") return json({ enabled, model: "test-model" });
      if (url === "/chat/messages") return reply();
      return json({ error: "not found" }, 404);
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

const messagesCall = () => fetch.mock.calls.find(([url]) => url === "/chat/messages");

describe("ChatPage", () => {
  it("sends the message with the timezone and shows the reply and a task card", async () => {
    reply = () =>
      json({
        reply: "Created it.",
        actions: [
          {
            kind: "task_created",
            task: {
              id: 9,
              title: "Read 20 pages",
              type: "daily",
              status: "pending",
              deadline: null,
            },
          },
        ],
      });
    render(<ChatPage token="tok" signOut={() => {}} />);
    const user = userEvent.setup();
    await user.type(
      await screen.findByLabelText("Message the assistant"),
      "add reading daily{Enter}",
    );

    expect(await screen.findByText("Created it.")).toBeTruthy();
    const link = screen.getByRole("link", { name: /Read 20 pages/ });
    expect(link.getAttribute("href")).toBe("/dashboard/tasks/9");

    const [, init] = messagesCall();
    const body = JSON.parse(init.body);
    expect(body.messages).toEqual([{ role: "user", text: "add reading daily" }]);
    expect(body.timezone).toBeTruthy();
    expect(init.headers.Authorization).toBe("Bearer tok");
  });

  it("renders assistant Markdown and restores interactive results from the conversation", async () => {
    reply = () =>
      json({
        reply:
          "## Today\n\n- **Read**\n- Review\n\n| Status | Count |\n| --- | --- |\n| Open | 1 |",
        widget: {
          kind: "task_summary",
          total: 2,
          summary: { total: 2, overdue: 1, by_status: { done: 1 } },
        },
      });
    const view = render(<ChatPage token="tok" signOut={() => {}} />);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Message the assistant"), "**Summary**{Enter}");

    expect(await screen.findByRole("heading", { name: "Today" })).toBeTruthy();
    expect(screen.getByText("Read").tagName).toBe("STRONG");
    expect(screen.getByText("**Summary**").tagName).toBe("P");
    expect(screen.getByRole("table")).toBeTruthy();
    expect(screen.getByRole("link", { name: /Overdue/ }).getAttribute("href")).toBe(
      "/dashboard/tasks?overdue=true",
    );

    view.unmount();
    render(<ChatPage token="tok" signOut={() => {}} />);
    expect(await screen.findByRole("region", { name: "Task summary" })).toBeTruthy();
  });

  it("completes a listed task and saves an edited draft from the same reply", async () => {
    reply = () =>
      json({
        reply: "Review your tasks.",
        widgets: [
          {
            kind: "task_list",
            total: 1,
            tasks: [{ id: 4, title: "Read", type: "daily", status: "pending" }],
          },
          {
            kind: "task_draft",
            draft: { title: "Walk", type: "daily", status: "pending", description: "" },
          },
        ],
      });
    render(<ChatPage token="tok" signOut={() => {}} />);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Message the assistant"), "Plan my day{Enter}");
    const mark = await screen.findByRole("button", { name: "Mark Read done" });
    fetch.mockResolvedValueOnce(json({ error: "Please retry" }, 500));
    await user.click(mark);
    expect(await screen.findByText("Please retry")).toBeTruthy();
    fetch.mockResolvedValueOnce(json({ id: 4, status: "done" }));
    await user.click(mark);
    expect(await screen.findByText(/daily · done/i)).toBeTruthy();
    await user.type(screen.getByLabelText("Title"), " outside");
    fetch.mockResolvedValueOnce(json({ id: 5, title: "Walk outside" }));
    await user.click(screen.getByRole("button", { name: "Save task" }));
    expect(
      (await screen.findByRole("link", { name: /Created · Walk outside/ })).getAttribute("href"),
    ).toBe("/dashboard/tasks/5");
    expect(JSON.parse(fetch.mock.lastCall[1].body).title).toBe("Walk outside");
  });

  it("keeps the message and offers to retry when the server fails", async () => {
    reply = () => json({ error: "The AI service is busy." }, 429);
    render(<ChatPage token="tok" signOut={() => {}} />);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Message the assistant"), "hello{Enter}");
    expect(await screen.findByText("The AI service is busy.")).toBeTruthy();
    expect(screen.getByText("hello")).toBeTruthy();

    reply = () => json({ reply: "Hi!", actions: [] });
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Hi!")).toBeTruthy();
    // The first send and the retry share one key, so a lost reply is replayed, not repeated.
    const keys = fetch.mock.calls
      .filter(([u]) => u === "/chat/messages")
      .map(([, init]) => init.headers["Idempotency-Key"]);
    expect(keys[0]).toMatch(/^chat-/);
    expect(keys[1]).toBe(keys[0]);
    // The retry did not duplicate the user's message in the history.
    const sent = JSON.parse(fetch.mock.calls.filter(([u]) => u === "/chat/messages")[1][1].body);
    expect(sent.messages).toEqual([{ role: "user", text: "hello" }]);
  });

  it("uses a fresh key only after the server says the outcome is unknown (409)", async () => {
    reply = () => json({ error: "This request was already submitted. Check your records." }, 409);
    render(<ChatPage token="tok" signOut={() => {}} />);
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Message the assistant"), "lunch 200{Enter}");
    expect(await screen.findByText(/already submitted/)).toBeTruthy();

    reply = () => json({ reply: "Saved.", actions: [] });
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Saved.")).toBeTruthy();
    const keys = fetch.mock.calls
      .filter(([u]) => u === "/chat/messages")
      .map(([, init]) => init.headers["Idempotency-Key"]);
    expect(keys[1]).toBe(keys[0] + "-r1");
  });

  it("shows setup steps and disables the box when no Gemini key is configured", async () => {
    enabled = false;
    render(<ChatPage token="tok" signOut={() => {}} />);
    expect(await screen.findByText("Set up the chat agent")).toBeTruthy();
    await waitFor(() => expect(screen.getByLabelText("Message the assistant").disabled).toBe(true));
  });

  it("starts from a suggestion and clears with New chat", async () => {
    render(<ChatPage token="tok" signOut={() => {}} />);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "What’s overdue?" }));
    expect(await screen.findByText("Added it.")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: /New chat/ }));
    expect(await screen.findByText("What should we plan?")).toBeTruthy();
  });
});
