import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "../../App.jsx";
import { saveSession } from "../auth/session.js";

const json = (body, status = 200, headers = {}) =>
  new Response(JSON.stringify(body), { status, headers });

const summary = {
  from: "",
  to: "",
  today: "2026-03-27",
  income_earned_minor: 9000000,
  income_other_minor: 100000,
  income_minor: 9100000,
  expense_minor: 3000000,
  investment_minor: 2000000,
  saving_minor: 1000000,
  unallocated_minor: 3100000,
  avg_monthly_expense_minor: 2500050,
  investment_value_minor: 2200000,
  bank_total_minor: 15000000,
  expense_by_category: [
    { category_id: 1, name: "Rent", color: "#1d4ed8", total_minor: 2000000 },
    { category_id: null, name: "Uncategorized", color: null, total_minor: 1000000 },
  ],
  accounts: [
    {
      id: 1,
      name: "HDFC Savings",
      kind: "bank",
      balance_minor: 15000000,
      updated_at: "2026-03-27T10:00:00Z",
    },
  ],
};

let calls;
let expenses;

function fakeApi(url, init = {}) {
  const method = init.method || "GET";
  calls.push({ url, method, body: init.body && JSON.parse(init.body) });
  if (url === "/auth/client-id") return new Response("test.apps.googleusercontent.com");
  if (url.startsWith("/fintrack/summary")) return json(summary);
  if (url.startsWith("/fintrack/categories"))
    return json([{ id: 1, name: "Rent", color: "#1d4ed8" }], 200, { "X-Total-Count": "1" });
  if (url.startsWith("/fintrack/expenses/") && method === "DELETE") {
    expenses = [];
    return new Response(null, { status: 204 });
  }
  if (url.startsWith("/fintrack/expenses") && method === "POST") {
    expenses = [
      {
        id: 5,
        category_id: 1,
        category_name: "Rent",
        category_color: "#1d4ed8",
        amount_minor: 125050,
        spent_on: "2026-03-27",
        note: "",
      },
    ];
    return json(expenses[0], 201);
  }
  if (url.startsWith("/fintrack/expenses"))
    return json(expenses, 200, { "X-Total-Count": String(expenses.length) });
  return json({ error: "not found" }, 404);
}

function visit(path) {
  history.replaceState(null, "", path);
  sessionStorage.clear();
  saveSession({ access_token: "tok", expires_in: 900 });
  return render(<App />);
}

beforeEach(() => {
  calls = [];
  expenses = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url, init) => fakeApi(url, init)),
  );
  window.scrollTo = () => {};
  HTMLDialogElement.prototype.showModal ??= function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close ??= function () {
    this.open = false;
  };
});
afterEach(() => vi.unstubAllGlobals());

describe("FinTrack dashboard", () => {
  it("shows the money figures, the charts and the bank balance", async () => {
    visit("/dashboard/fintrack?period=total");
    expect(await screen.findByRole("heading", { name: "Where your money went" })).toBeTruthy();
    expect(screen.getByText("Total money").nextElementSibling.textContent).toBe("₹91,000");
    expect(screen.getByText("Total expense").nextElementSibling.textContent).toBe("₹30,000");
    expect(screen.getByText("Average monthly expense").nextElementSibling.textContent).toBe(
      "₹25,000.50",
    );
    expect(screen.getByRole("heading", { name: "Spending by category" })).toBeTruthy();
    expect(screen.getByLabelText(/Rent: ₹20,000/)).toBeTruthy();
    expect(screen.getByLabelText(/Expenses: ₹30,000/)).toBeTruthy();
    expect(screen.getByLabelText(/Left over: ₹31,000/)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Money in the bank" })).toBeTruthy();
    expect(screen.getByText("HDFC Savings")).toBeTruthy();
    // All time sends no dates, but always the browser's today.
    const url = calls.find((c) => c.url.startsWith("/fintrack/summary")).url;
    expect(url).toMatch(/^\/fintrack\/summary\?today=\d{4}-\d{2}-\d{2}$/);
  });

  it("defaults to this month and re-queries when the period changes", async () => {
    const user = userEvent.setup();
    visit("/dashboard/fintrack");
    await screen.findByRole("heading", { name: "Where your money went" });
    const first = calls.find((c) => c.url.startsWith("/fintrack/summary")).url;
    expect(first).toMatch(/from=\d{4}-\d{2}-01/);
    expect(screen.getByRole("button", { name: "This month" }).getAttribute("aria-pressed")).toBe(
      "true",
    );

    await user.click(screen.getByRole("button", { name: "Today" }));
    await waitFor(() => expect(location.search).toBe("?period=today"));
    await waitFor(() => {
      const urls = calls.filter((c) => c.url.startsWith("/fintrack/summary")).map((c) => c.url);
      expect(urls.some((u) => /from=(\d{4}-\d{2}-\d{2})&to=\1/.test(u))).toBe(true);
    });
  });

  it("explains when the start day is after the end day", async () => {
    visit("/dashboard/fintrack?period=custom&from=2026-03-10&to=2026-03-01");
    expect(await screen.findByText("The start day is after the end day.")).toBeTruthy();
    expect(calls.some((c) => c.url.startsWith("/fintrack/summary"))).toBe(false);
  });

  it("links to every entry page and keeps the app shell", async () => {
    visit("/dashboard/fintrack?period=total");
    await screen.findByRole("heading", { name: "Where your money went" });
    const nav = screen.getByRole("navigation", { name: "FinTrack pages" });
    for (const name of [
      "Income",
      "Money in",
      "Expenses",
      "Investments",
      "Savings",
      "Accounts",
      "Categories",
    ]) {
      expect(within(nav).getByRole("link", { name })).toBeTruthy();
    }
    expect(screen.getByLabelText("Main navigation")).toBeTruthy();
    expect(document.title).toBe("FinTrack · SelfOps");
  });
});

describe("FinTrack expenses page", () => {
  it("adds an expense, sending paise, then deletes it", async () => {
    const user = userEvent.setup();
    visit("/dashboard/fintrack/expenses");
    expect(await screen.findByText("No expense entries yet.")).toBeTruthy();

    await user.click(screen.getAllByRole("button", { name: "Add expense" })[0]);
    const dialog = await screen.findByRole("dialog", { name: "Add expense" });

    // Submitting empty shows what is missing and sends nothing.
    await user.click(within(dialog).getByRole("button", { name: "Add expense" }));
    expect(within(dialog).getByText("Enter amount (₹).")).toBeTruthy();
    expect(calls.some((c) => c.method === "POST")).toBe(false);

    await user.selectOptions(within(dialog).getByLabelText(/Category/), "Rent");
    await user.type(within(dialog).getByLabelText(/Amount/), "1,250.50");
    await user.click(within(dialog).getByRole("button", { name: "Add expense" }));

    await waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
    const post = calls.find((c) => c.method === "POST");
    expect(post.url).toBe("/fintrack/expenses");
    expect(post.body).toMatchObject({ category_id: 1, amount_minor: 125050, note: "" });
    expect(post.body.spent_on).toMatch(/^\d{4}-\d{2}-\d{2}$/);

    expect(await screen.findByText("₹1,250.50")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Delete Rent" }));
    const confirm = await screen.findByRole("dialog", { name: "Delete expense?" });
    await user.click(within(confirm).getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(calls.some((c) => c.method === "DELETE")).toBe(true));
    expect(calls.find((c) => c.method === "DELETE").url).toBe("/fintrack/expenses/5");
    expect(await screen.findByText("No expense entries yet.")).toBeTruthy();
  });

  it("income and money-in pages filter by kind", async () => {
    visit("/dashboard/fintrack/money-in");
    await screen.findByRole("heading", { name: "Money in" });
    await waitFor(() => expect(calls.some((c) => c.url.startsWith("/fintrack/income"))).toBe(true));
    expect(calls.find((c) => c.url.startsWith("/fintrack/income")).url).toContain("kind=other");
  });
});
