import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";
import { useOptions } from "../ledger/useOptions.js";

export default function TransfersPage({ token, signOut }) {
  const accounts = useOptions(token, signOut, "accounts");
  const none = accounts.ready && accounts.items.length < 2;
  const fields = [
    {
      name: "from_account_id",
      label: "From",
      type: "select",
      required: true,
      numeric: true,
      options: accounts.options,
    },
    {
      name: "to_account_id",
      label: "To",
      type: "select",
      required: true,
      numeric: true,
      options: accounts.options,
    },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    { name: "transferred_on", label: "Date", type: "date", required: true },
    NOTE_FIELD,
  ];
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/transfers"
      title="Transfers"
      blurb="Money moving between your own accounts: bank to wallet, an ATM withdrawal (bank to cash), a credit card payment (bank to card), a loan received (loan to bank) or repaid (bank to loan). Not income, not an expense."
      resource="transfers"
      noun="transfer"
      fields={fields}
      ready={accounts.ready && !none}
      filter={{ param: "account_id", label: "Account", options: accounts.options }}
      notice={
        none && (
          <p className="m-0 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-neutral-300">
            You need at least two accounts to record a transfer. Add them on the Accounts page.
          </p>
        )
      }
      row={(t) => ({
        title: `${t.from_account_name} → ${t.to_account_name}`,
        sub: dateAndNote(t.transferred_on, t.note),
        amount: t.amount_minor,
      })}
    />
  );
}
