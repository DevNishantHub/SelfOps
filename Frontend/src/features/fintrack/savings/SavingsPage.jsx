import { useQuery } from "../../../shared/useQuery.js";
import { useFinApi } from "../api.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote, optionsOf } from "../ledger/shared.js";

export default function SavingsPage({ token, signOut }) {
  const api = useFinApi(token, signOut);
  const accounts = useQuery((signal) => api("accounts?limit=200", "GET", undefined, signal), [api]);
  const options = optionsOf(accounts.data);

  const fields = [
    {
      name: "account_id",
      label: "Saved into",
      type: "select",
      options,
      numeric: true,
      hint: "Optional. Add accounts on the Accounts page.",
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
      blurb="Money you set aside. Each entry is one amount saved; keep the balance itself on the Accounts page."
      resource="savings"
      noun="saving"
      fields={fields}
      ready={!accounts.loading || !!accounts.data}
      filter={{ param: "account_id", label: "Account", options }}
      row={(s) => ({
        title: s.account_name ?? "No account",
        sub: dateAndNote(s.saved_on, s.note),
        amount: s.amount_minor,
      })}
    />
  );
}
