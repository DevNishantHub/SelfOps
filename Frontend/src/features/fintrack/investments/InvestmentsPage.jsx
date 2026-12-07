import { Link } from "../../../shared/router.jsx";
import { TXN_KINDS, labelOf } from "../constants.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";
import { useOptions } from "../ledger/useOptions.js";

export default function InvestmentsPage({ token, signOut }) {
  const holdings = useOptions(token, signOut, "holdings");
  const accounts = useOptions(token, signOut, "accounts");
  const none = holdings.ready && holdings.items.length === 0;

  const fields = [
    {
      name: "holding_id",
      label: "Investment",
      type: "select",
      required: true,
      numeric: true,
      options: holdings.options,
    },
    {
      name: "kind",
      label: "Type",
      type: "select",
      required: true,
      options: TXN_KINDS,
      defaultValue: "buy",
    },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    { name: "txn_on", label: "Date", type: "date", required: true },
    {
      name: "account_id",
      label: "Account",
      type: "select",
      numeric: true,
      options: accounts.options,
      hint: "Optional. A buy takes the money out of this account; a sell puts it in.",
    },
    NOTE_FIELD,
  ];
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/investments"
      title="Buy / sell"
      blurb="Every time you put money into a holding (each SIP instalment) or take it out. Selling is recorded here, not as income."
      resource="investments"
      noun="transaction"
      fields={fields}
      ready={holdings.ready && accounts.ready && !none}
      filter={{ param: "holding_id", label: "Investment", options: holdings.options }}
      notice={
        none && (
          <p className="m-0 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-neutral-300">
            Add the investment first on the{" "}
            <Link
              href="/dashboard/fintrack/holdings"
              className="font-semibold text-white underline underline-offset-4"
            >
              Holdings page
            </Link>
            .
          </p>
        )
      }
      row={(t) => ({
        title: `${labelOf(TXN_KINDS, t.kind)} · ${t.holding_name}`,
        sub: [
          dateAndNote(t.txn_on, t.note),
          t.account_name && (t.kind === "buy" ? "from " : "into ") + t.account_name,
        ]
          .filter(Boolean)
          .join(" · "),
        amount: t.amount_minor,
      })}
    />
  );
}
