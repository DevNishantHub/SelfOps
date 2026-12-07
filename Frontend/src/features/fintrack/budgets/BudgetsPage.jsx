import LedgerPage from "../ledger/LedgerPage.jsx";
import { useOptions } from "../ledger/useOptions.js";

export default function BudgetsPage({ token, signOut }) {
  const categories = useOptions(token, signOut, "categories");
  const fields = [
    {
      name: "category_id",
      label: "Category",
      type: "select",
      required: true,
      numeric: true,
      options: categories.options,
    },
    { name: "amount_minor", label: "Budget per month (₹)", type: "money", required: true },
  ];
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/budgets"
      title="Budgets"
      blurb="The most you plan to spend in a category each month. The dashboard shows this month's spending, after refunds, against each budget."
      resource="budgets"
      noun="budget"
      fields={fields}
      dated={false}
      ready={categories.ready && categories.items.length > 0}
      row={(b) => ({
        title: b.category_name,
        color: b.category_color ?? "",
        sub: "per month",
        amount: b.amount_minor,
      })}
      empty="No budgets yet. Pick a category and set a monthly limit."
    />
  );
}
