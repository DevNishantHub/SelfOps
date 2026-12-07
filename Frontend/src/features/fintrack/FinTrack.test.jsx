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
  income_return_minor: 0,
  income_minor: 9100000,
  refund_minor: 0,
  expense_gross_minor: 3000000,
  expense_minor: 3000000,
  investment_buy_minor: 2000000,
  investment_sell_minor: 0,
  investment_minor: 2000000,
  saving_minor: 1000000,
  unallocated_minor: 3100000,
  from_existing_minor: 0,
  savings_rate_bp: 6700,
  avg_monthly_expense_minor: 2500050,
  avg_months: 3,
  avg_partial: false,
  assets_minor: 15000000,
  liabilities_minor: 0,
  bank_total_minor: 15000000,
  net_worth_minor: 17200000,
  investment_value_minor: 2200000,
  investment_cost_minor: 2000000,
  investment_returns_minor: 0,
  investment_gain_minor: 200000,
  expense_by_category: [
    { category_id: 1, name: "Rent", color: "#1d4ed8", total_minor: 2000000 },
    { category_id: null, name: "Uncategorized", color: null, total_minor: 1000000 },
  ],
  accounts: [
    {
      id: 1,
      name: "HDFC Savings",
      kind: "bank",
      liability: false,
      balance_minor: 15000000,
      last_checked_on: null,
      last_drift_minor: null,
      updated_at: "2026-03-27T10:00:00Z",
    },
  ],
  budgets: [
    {
      category_id: 1,
      name: "Rent",
      color: "#1d4ed8",
      budget_minor: 2500000,
      spent_minor: 2000000,
      remaining_minor: 500000,
    },
  ],
  trend: [
    { month: "2026-02", income_minor: 9000000, expense_minor: 2500000, savings_rate_bp: 7200 },
    { month: "2026-03", income_minor: 9100000, expense_minor: 3000000, savings_rate_bp: 6700 },
  ],
};

let calls;
let expenses;

function fakeApi(url, init = {}) {
  const method = init.method || "GET";
  calls.push({ url, method, body: init.body && JSON.parse(init.body) });
  if (url === "/auth/client-id") return new Response("test.apps.googleusercontent.com");
  if (url.startsWith("/fintrack/recurring/run")) return json({ created: 0 });
  if (url.startsWith("/fintrack/summary")) return json(summary);
  if (url.startsWith("/fintrack/accounts"))
    return json(
      [{ id: 1, name: "HDFC Savings", kind: "bank", liability: false, balance_minor: 100 }],
      200,
      {
        "X-Total-Count": "1",
      },
    );
  if (url.startsWith("/fintrack/income-sources"))
    return json([{ id: 1, name: "Salary", kind: "earned" }], 200, { "X-Total-Count": "1" });
  if (url.startsWith("/fintrack/holdings")) return json([], 200, { "X-Total-Count": "0" });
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
  it("shows the money figures, the charts, net worth and the accounts", async () => {
    visit("/dashboard/fintrack?period=total");
    expect(await screen.findByRole("heading", { name: "Where your money went" })).toBeTruthy();
    // A stat card is a title with its value right below it.
    const stat = (title) =>
      screen
        .getAllByText(title)
        .find((el) => el.nextElementSibling?.tagName === "P" && el.closest("div.rounded-xl"))
        ?.nextElementSibling.textContent;
    expect(stat("Income")).toBe("₹91,000");
    expect(stat("Spending")).toBe("₹30,000");
    expect(stat("Savings rate")).toBe("67%");
    expect(stat("Average monthly spending")).toBe("₹25,000.50");
    expect(screen.getByRole("heading", { name: "Net worth" })).toBeTruthy();
    expect(screen.getByText("₹1,72,000")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Spending by category" })).toBeTruthy();
    expect(screen.getByLabelText(/Rent: ₹20,000/)).toBeTruthy();
    expect(screen.getByLabelText(/Spending: ₹30,000/)).toBeTruthy();
    expect(screen.getByLabelText(/Left over: ₹31,000/)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Budgets" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Month by month" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Accounts" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Investments" })).toBeTruthy();
    expect(screen.getByText("HDFC Savings")).toBeTruthy();
    // Uncategorized spending is flagged, not left as a silent grey slice.
    expect(screen.getByText(/has no category/)).toBeTruthy();
    // Recurring items are caught up before the totals are read.
    expect(
      calls.some((c) => c.url.startsWith("/fintrack/recurring/run") && c.method === "POST"),
    ).toBe(true);
    // The repeated quick links are gone: the top navigation is the only set.
    expect(screen.queryByRole("region", { name: "Add and manage" })).toBeNull();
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
      "Other income",
      "Returns",
      "Refunds",
      "Expenses",
      "Holdings",
      "Buy / sell",
      "Savings",
      "Transfers",
      "Accounts",
      "Budgets",
      "Recurring",
      "Categories",
      "Income sources",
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
    await user.selectOptions(within(dialog).getByLabelText(/Paid from/), "HDFC Savings");
    await user.click(within(dialog).getByRole("button", { name: "Add expense" }));

    await waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
    const post = calls.find((c) => c.method === "POST");
    expect(post.url).toBe("/fintrack/expenses");
    expect(post.body).toMatchObject({
      category_id: 1,
      account_id: 1,
      amount_minor: 125050,
      note: "",
    });
    expect(post.body.spent_on).toMatch(/^\d{4}-\d{2}-\d{2}$/);

    expect(await screen.findByText("₹1,250.50")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Delete Rent" }));
    const confirm = await screen.findByRole("dialog", { name: "Delete expense?" });
    await user.click(within(confirm).getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(calls.some((c) => c.method === "DELETE")).toBe(true));
    expect(calls.find((c) => c.method === "DELETE").url).toBe("/fintrack/expenses/5");
    expect(await screen.findByText("No expense entries yet.")).toBeTruthy();
  });

  it("requires a category", async () => {
    const user = userEvent.setup();
    visit("/dashboard/fintrack/expenses");
    await screen.findByText("No expense entries yet.");
    await user.click(screen.getAllByRole("button", { name: "Add expense" })[0]);
    const dialog = await screen.findByRole("dialog", { name: "Add expense" });
    await user.type(within(dialog).getByLabelText(/Amount/), "10");
    await user.click(within(dialog).getByRole("button", { name: "Add expense" }));
    expect(within(dialog).getByText("Choose category.")).toBeTruthy();
    expect(calls.some((c) => c.method === "POST")).toBe(false);
  });

  it("income pages are separate kinds of the same records", async () => {
    for (const [path, kind] of [
      ["income", "earned"],
      ["other-income", "other"],
      ["returns", "return"],
      ["refunds", "refund"],
    ]) {
      calls = [];
      const { unmount } = visit("/dashboard/fintrack/" + path);
      await waitFor(() =>
        expect(calls.some((c) => c.url.startsWith("/fintrack/income?"))).toBe(true),
      );
      expect(calls.find((c) => c.url.startsWith("/fintrack/income?")).url).toContain(
        "kind=" + kind,
      );
      unmount();
    }
  });
});
