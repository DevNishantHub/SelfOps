import { useQuery } from "../../../shared/useQuery.js";
import { Link } from "../../../shared/router.jsx";
import { useFinApi } from "../api.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote, optionsOf } from "../ledger/shared.js";

export default function ExpensesPage({ token, signOut }) {
  const api = useFinApi(token, signOut);
  const categories = useQuery(
    (signal) => api("categories?limit=200", "GET", undefined, signal),
    [api],
  );
  const options = optionsOf(categories.data);

  const fields = [
    { name: "category_id", label: "Category", type: "select", options, numeric: true },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    { name: "spent_on", label: "Date", type: "date", required: true },
    NOTE_FIELD,
  ];
  const needCategories = categories.data && categories.data.length === 0;
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/expenses"
      title="Expenses"
      blurb="Everything you spend. Give each one a category and it shows up in the spending chart."
      resource="expenses"
      noun="expense"
      fields={fields}
      ready={!categories.loading || !!categories.data}
      filter={{ param: "category_id", label: "Category", options }}
      notice={
        needCategories && (
          <p className="m-0 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-neutral-300">
            You have no categories yet.{" "}
            <Link
              href="/dashboard/fintrack/categories"
              className="font-semibold text-white underline underline-offset-4"
            >
              Create some
            </Link>{" "}
            (Food, Rent, Travel…) to see where your money goes.
          </p>
        )
      }
      row={(e) => ({
        title: e.category_name ?? "Uncategorized",
        color: e.category_color ?? "",
        sub: dateAndNote(e.spent_on, e.note),
        amount: e.amount_minor,
      })}
    />
  );
}
