import { ACCOUNT_KINDS, labelOf } from "../constants.js";
import LedgerPage from "../ledger/LedgerPage.jsx";

const fields = [
  {
    name: "name",
    label: "Account name",
    type: "text",
    required: true,
    max: 80,
    placeholder: "HDFC Savings",
  },
  { name: "kind", label: "Type", type: "select", required: true, options: ACCOUNT_KINDS },
  {
    name: "balance_minor",
    label: "Current balance (₹)",
    type: "money",
    required: true,
    allowZero: true,
    hint: "Edit this whenever the balance changes. The dashboard adds up all accounts.",
  },
];

export default function AccountsPage({ token, signOut }) {
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/accounts"
      title="Accounts"
      blurb="Your bank accounts, cash and wallets with their balances. Their total is the money in the bank on the dashboard."
      resource="accounts"
      noun="account"
      fields={fields}
      dated={false}
      row={(a) => ({
        title: a.name,
        sub: `${labelOf(ACCOUNT_KINDS, a.kind)} · updated ${new Date(a.updated_at).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" })}`,
        amount: a.balance_minor,
      })}
      deleteNote="Savings entries linked to it are kept."
      empty="No accounts yet. Add your bank account to see its balance on the dashboard."
    />
  );
}
