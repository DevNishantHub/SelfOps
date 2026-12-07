import { Link } from "../../../shared/router.jsx";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";
import { useOptions } from "../ledger/useOptions.js";

export default function SavingsPage({ token, signOut }) {
  const all = useOptions(token, signOut, "accounts");
  const vaults = all.items.filter((a) => a.kind === "savings").map((a) => [String(a.id), a.name]);
  const sources = all.items.filter((a) => a.kind !== "savings").map((a) => [String(a.id), a.name]);
  const none = all.ready && vaults.length === 0;

  const fields = [
    {
      name: "account_id",
      label: "Saved into",
      type: "select",
      required: true,
      numeric: true,
      options: vaults,
      hint: "A Savings account from the Accounts page.",
    },
    {
      name: "from_account_id",
      label: "Taken from",
      type: "select",
      numeric: true,
      options: sources,
      hint: "Optional. Pick where the money came from and both balances move; nothing is typed twice.",
    },
    { name: "amount_minor", label: "Amount saved (₹)", type: "money", required: true },
    { name: "saved_on", label: "Date", type: "date", required: true },
    NOTE_FIELD,
  ];
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/savings"
      title="Savings"
      blurb="Money moved into a savings account. It is a transfer: the savings account goes up and, if you say where it came from, that account goes down."
      resource="savings"
      noun="saving"
      fields={fields}
      ready={all.ready && !none}
      filter={{ param: "account_id", label: "Account", options: all.options }}
      notice={
        none && (
          <p className="m-0 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-neutral-300">
            Add an account of type Savings account first.{" "}
            <Link
              href="/dashboard/fintrack/accounts"
              className="font-semibold text-white underline underline-offset-4"
            >
              Open accounts
            </Link>
          </p>
        )
      }
      row={(s) => ({
        title: s.account_name ?? "No account: edit to pick one",
        sub: [dateAndNote(s.saved_on, s.note), s.from_account_name && "from " + s.from_account_name]
          .filter(Boolean)
          .join(" · "),
        amount: s.amount_minor,
      })}
    />
  );
}
