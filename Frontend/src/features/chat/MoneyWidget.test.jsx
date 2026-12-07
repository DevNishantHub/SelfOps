import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { it, expect, vi } from "vitest";
import MoneyWidget, { MoneyConfirmation } from "./MoneyWidget.jsx";
it("saves an edited expense draft in paise and refreshes the balance", async () => {
  const record = {
    amount_minor: 1234,
    category_id: 1,
    account_id: 4,
    spent_on: "2026-12-07",
    note: "Lunch",
  };
  const api = vi.fn(async (path, method, body) => {
    if (path.includes("categories?")) return [{ id: 1, name: "Food" }];
    if (path.includes("accounts?")) return [{ id: 4, name: "HDFC" }];
    if (path === "/fintrack/expenses" && method === "POST") return { ...body, id: 9 };
    if (path === "/fintrack/accounts/4") return { id: 4, name: "HDFC", balance_minor: 9000 };
    throw Error("Unexpected request " + path);
  });
  const onSaved = vi.fn();
  render(
    <MoneyWidget
      api={api}
      onSaved={onSaved}
      widget={{ kind: "draft_entry", money: { collection: "expenses", record } }}
    />,
  );
  const input = await screen.findByLabelText(/Amount/);
  const user = userEvent.setup();
  await user.clear(input);
  await user.type(input, "20.01");
  await user.click(screen.getByRole("button", { name: "Save" }));
  expect(api).toHaveBeenCalledWith("/fintrack/expenses", "POST", { ...record, amount_minor: 2001 });
  expect(onSaved.mock.calls[0][0].balances[0].balance_minor).toBe(9000);
});

it("shows summary bars, liability balances and reconciliation differences", () => {
  const view = render(
    <MoneyWidget
      widget={{
        kind: "finance_summary",
        money: {
          period: "all time",
          income: 400,
          spending: 25,
          net_worth: 375,
          savings_rate_percent: 10,
          spending_by_category: [{ category: "Food", spent: 25 }],
          budgets_this_month: [{ category: "Food", spent_this_month: 25, budget: 50 }],
        },
      }}
    />,
  );
  expect(screen.getByRole("progressbar", { name: "Food budget" }).value).toBe(25);
  expect(screen.getByRole("progressbar", { name: "Food spending" })).toBeTruthy();
  view.rerender(
    <MoneyConfirmation
      money={{
        collection: "accounts",
        record: { name: "Visa" },
        balances: [{ id: 1, name: "Visa", liability: true, balance_minor: -50000 }],
        drift_minor: 125,
      }}
    />,
  );
  expect(screen.getByText(/Visa owed.*₹500/)).toBeTruthy();
  expect(screen.getByText(/Reconciliation difference.*1.25/)).toBeTruthy();
});
it("upserts a budget and keeps its form open on a failed save", async () => {
  let fail;
  const api = vi.fn(async (path, method) => {
    if (method === "GET") return [{ id: 1, name: "Food" }];
    return new Promise((_, reject) => {
      fail = reject;
    });
  });
  render(
    <MoneyWidget
      requestKey="draft-test"
      api={api}
      widget={{
        kind: "draft_entry",
        money: { collection: "budgets", record: { amount_minor: 50000, category_id: 1 } },
      }}
    />,
  );
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Save" }));
  expect(api).toHaveBeenLastCalledWith(
    "/fintrack/budgets",
    "PUT",
    { category_id: 1, amount_minor: 50000 },
    undefined,
    { "Idempotency-Key": "draft-test" },
  );
  expect(screen.getByRole("button", { name: "Cancel" }).disabled).toBe(true);
  fail(Error("Try again"));
  expect((await screen.findByRole("alert")).textContent).toBe("Try again");
  expect(screen.getByRole("button", { name: "Cancel" }).disabled).toBe(false);
});
it("submits the original record with an inline edit", async () => {
  const record = { id: 1, name: "Lunch", color: null };
  const api = vi.fn(async (path, method, body) =>
    method === "GET" ? record : { ...body.changes, id: 1 },
  );
  const onSaved = vi.fn();
  render(
    <MoneyWidget
      api={api}
      onSaved={onSaved}
      widget={{
        kind: "list_records",
        money: { collection: "categories", total: 1, records: [record] },
      }}
    />,
  );
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Edit" }));
  const input = await screen.findByLabelText("Name");
  await user.type(input, " out");
  await user.click(screen.getByRole("button", { name: "Save" }));
  expect(api).toHaveBeenLastCalledWith("/fintrack/categories/1", "PATCH", {
    original: record,
    changes: { name: "Lunch out", color: null },
  });
  expect(onSaved.mock.calls[0][0].record.name).toBe("Lunch out");
});
