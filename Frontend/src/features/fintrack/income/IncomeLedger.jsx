import { Link } from "../../../shared/router.jsx";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";
import { useOptions } from "../ledger/useOptions.js";

const linkClass = "font-semibold text-white underline underline-offset-4";

/**
 * One page for each kind of money coming in. They share a table and differ in
 * what they link to:
 *   earned, other   a managed income source (so "Salary" is never split by spelling)
 *   return          the holding that paid it (interest, dividends, rent)
 *   refund          the spending category it reduces (also reimbursements, cashback)
 * Every kind can name the account the money landed in, which moves its balance.
 */
export default function IncomeLedger({ token, signOut, current, kind, title, blurb, noun }) {
  const sources = useOptions(token, signOut, "income-sources?kind=" + kind);
  const holdings = useOptions(token, signOut, "holdings");
  const categories = useOptions(token, signOut, "categories");
  const accounts = useOptions(token, signOut, "accounts");

  const link =
    kind === "return"
      ? {
          name: "holding_id",
          label: "Paid by (investment)",
          options: holdings.options,
          ready: holdings.ready,
          hint: "Returns are tied to an investment so its real return can be worked out.",
          empty: holdings.items.length === 0 && holdings.ready,
          emptyText: "Add the investment first on the Holdings page.",
          emptyHref: "/dashboard/fintrack/holdings",
        }
      : kind === "refund"
        ? {
            name: "category_id",
            label: "Reduces spending in",
            options: categories.options,
            ready: categories.ready,
            hint: "A refund, reimbursement or cashback lowers this category instead of counting as income.",
            empty: categories.items.length === 0 && categories.ready,
            emptyText: "Add a category first.",
            emptyHref: "/dashboard/fintrack/categories",
          }
        : {
            name: "source_id",
            label: "Source",
            options: sources.options,
            ready: sources.ready,
            hint: "Pick from your income sources, so the same source is never split by spelling.",
            empty: sources.items.length === 0 && sources.ready,
            emptyText: "Add a source first.",
            emptyHref: "/dashboard/fintrack/sources",
          };

  const fields = [
    {
      name: link.name,
      label: link.label,
      type: "select",
      required: true,
      numeric: true,
      options: link.options,
      hint: link.hint,
    },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    { name: "received_on", label: "Date received", type: "date", required: true },
    {
      name: "account_id",
      label: "Received into",
      type: "select",
      numeric: true,
      options: accounts.options,
      hint: "Optional. Pick an account and its balance goes up by this amount.",
    },
    NOTE_FIELD,
  ];
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current={current}
      title={title}
      blurb={blurb}
      resource="income"
      noun={noun}
      fields={fields}
      fixed={{ kind }}
      ready={link.ready && accounts.ready && !link.empty}
      notice={
        link.empty && (
          <p className="m-0 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-neutral-300">
            {link.emptyText}{" "}
            <Link href={link.emptyHref} className={linkClass}>
              Open it
            </Link>
          </p>
        )
      }
      row={(i) => ({
        title: i.source_name ?? i.holding_name ?? i.category_name ?? "Unlinked",
        sub: [dateAndNote(i.received_on, i.note), i.account_name && "into " + i.account_name]
          .filter(Boolean)
          .join(" · "),
        amount: i.amount_minor,
      })}
    />
  );
}
