import { useState } from "react";
import Modal from "../../../shared/ui/Modal.jsx";
import { useFinApi } from "../api.js";
import { ACCOUNT_KINDS, isLiability, labelOf } from "../constants.js";
import { formatDate, isoDate } from "../dates.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { formatMoney, minorToInput, parseMoney } from "../money.js";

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
    name: "opening_balance_minor",
    label: "Starting balance, or amount owed (₹)",
    type: "money",
    required: true,
    allowZero: true,
    hint: "What the account held when you began tracking it. For a credit card or loan, the amount you owe. After that the balance follows your income, expenses, buys and sells, savings and transfers; you do not edit it.",
  },
];

/** The balance line: what is owed for cards and loans, and what the last check found. */
function balanceNote(a) {
  const parts = [];
  if (a.liability) parts.push(a.balance_minor > 0 ? "overpaid, in credit" : "owed");
  else if (a.balance_minor < 0) parts.push("overdrawn");
  if (a.last_checked_on) {
    parts.push(
      a.last_drift_minor
        ? `last check ${formatDate(a.last_checked_on)} was off by ${formatMoney(Math.abs(a.last_drift_minor))}`
        : `matched the real balance on ${formatDate(a.last_checked_on)}`,
    );
  }
  return parts.join(" · ") || undefined;
}

/** "Check" button: compare an account with the balance the bank really shows. */
function CheckButton({ account, token, signOut, reload, toast }) {
  const api = useFinApi(token, signOut);
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState("");
  const [error, setError] = useState("");
  const shown = account.liability ? -account.balance_minor : account.balance_minor;

  async function submit(event) {
    event.preventDefault();
    const minor = parseMoney(value.replace(/^-/, ""));
    if (minor === null) return setError("Enter the balance as an amount like 1250.50.");
    const entered = value.trim().startsWith("-") ? -minor : minor;
    try {
      const r = await api(`accounts/${account.id}/reconcile`, "POST", {
        balance_minor: entered,
        checked_on: isoDate(new Date()),
      });
      setOpen(false);
      toast(
        r.drift_minor === 0
          ? "Matches your records."
          : `Records were off by ${formatMoney(Math.abs(r.drift_minor))}. Balance corrected.`,
      );
      reload();
    } catch (e) {
      setError(e.message);
    }
  }
  return (
    <>
      <button
        type="button"
        className="ghost-button"
        onClick={() => {
          setValue(minorToInput(shown));
          setError("");
          setOpen(true);
        }}
      >
        Check
      </button>
      <Modal open={open} onClose={() => setOpen(false)} title={`Check ${account.name}`}>
        {open && (
          <form onSubmit={submit} className="form" noValidate>
            <h2 className="mt-0">Check {account.name}</h2>
            <p>
              Your records say {formatMoney(shown)}
              {account.liability ? " owed" : ""}. Type what the bank or card statement shows now. If
              it differs, the difference is recorded and the balance is corrected.
            </p>
            <label className="grid gap-1">
              {account.liability ? "Amount owed (₹)" : "Real balance (₹)"}
              <input
                value={value}
                onChange={(e) => setValue(e.target.value)}
                inputMode="decimal"
                autoFocus
              />
            </label>
            {error && <p role="alert">{error}</p>}
            <div className="form-actions">
              <button className="primary">Compare and fix</button>
              <button type="button" onClick={() => setOpen(false)}>
                Cancel
              </button>
            </div>
          </form>
        )}
      </Modal>
    </>
  );
}

export default function AccountsPage({ token, signOut }) {
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/accounts"
      title="Accounts"
      blurb="Bank accounts, savings, cash, wallets, credit cards and loans. Balances are worked out from the entries linked to each account. Use Check to compare with the real balance; any drift is shown."
      resource="accounts"
      noun="account"
      fields={fields}
      dated={false}
      rowActions={(item, { reload, toast }) => (
        <CheckButton account={item} token={token} signOut={signOut} reload={reload} toast={toast} />
      )}
      row={(a) => ({
        title: a.name,
        sub: `${labelOf(ACCOUNT_KINDS, a.kind)}${isLiability(a.kind) ? " · money you owe" : ""}`,
        amount: a.liability ? -a.balance_minor : a.balance_minor,
        amountNote: balanceNote(a),
      })}
      deleteNote="An account with transfers cannot be deleted. Entries linked to it are kept but lose the link."
      empty="No accounts yet. Add your bank account so income and expenses can move its balance."
    />
  );
}
