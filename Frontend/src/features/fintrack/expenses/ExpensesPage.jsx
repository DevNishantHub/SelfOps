import { Link } from "../../../shared/router.jsx";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";
import { useOptions } from "../ledger/useOptions.js";

export default function ExpensesPage({ token, signOut }) {
  const categories = useOptions(token, signOut, "categories");
  const accounts = useOptions(token, signOut, "accounts");

  const fields = [
    {
      name: "category_id",
      label: "Category",
      type: "select",
      required: true,
      numeric: true,
      options: categories.options,
    },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    { name: "spent_on", label: "Date", type: "date", required: true },
    {
      name: "account_id",
      label: "Paid from",
      type: "select",
      numeric: true,
      options: accounts.options,
      hint: "Optional. Pick an account (or a credit card) and its balance changes by this amount.",
    },
    NOTE_FIELD,
  ];
  const needCategories = categories.ready && categories.items.length === 0;
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/expenses"
      title="Expenses"
      blurb="Everything you spend. Every expense needs a category, so nothing falls into a grey slice."
      resource="expenses"
      noun="expense"
      fields={fields}
      ready={categories.ready && accounts.ready && !needCategories}
      filter={{ param: "category_id", label: "Category", options: categories.options }}
      notice={
        needCategories && (
          <p className="m-0 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-neutral-300">
            Create a category first (Food, Rent, Travel…).{" "}
            <Link
              href="/dashboard/fintrack/categories"
              className="font-semibold text-white underline underline-offset-4"
            >
              Open categories
            </Link>
          </p>
        )
      }
      row={(e) => ({
        title: e.category_name ?? "Uncategorized: edit to pick one",
        color: e.category_color ?? "",
        sub: [dateAndNote(e.spent_on, e.note), e.account_name && "from " + e.account_name]
          .filter(Boolean)
          .join(" · "),
        amount: e.amount_minor,
      })}
    />
  );
}
