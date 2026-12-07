import { INVESTMENT_TYPES, labelOf } from "../constants.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";
import { formatMoney } from "../money.js";

const fields = [
  {
    name: "name",
    label: "Name",
    type: "text",
    required: true,
    max: 100,
    placeholder: "Nifty 50 index fund",
  },
  { name: "type", label: "Type", type: "select", required: true, options: INVESTMENT_TYPES },
  { name: "amount_minor", label: "Amount invested (₹)", type: "money", required: true },
  {
    name: "current_value_minor",
    label: "Current value (₹)",
    type: "money",
    allowZero: true,
    hint: "Optional. Update it later to see your gain or loss.",
  },
  { name: "invested_on", label: "Date invested", type: "date", required: true },
  NOTE_FIELD,
];

/** "Now ₹5,300 (+6%)" when a current value is known. */
function valueNote(i) {
  if (i.current_value_minor === null) return undefined;
  const change = ((i.current_value_minor - i.amount_minor) / i.amount_minor) * 100;
  const sign = change > 0 ? "+" : "";
  return `Now ${formatMoney(i.current_value_minor)} (${sign}${change.toFixed(1)}%)`;
}

export default function InvestmentsPage({ token, signOut }) {
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/investments"
      title="Investments"
      blurb="Money you put into stocks, funds, gold and more. Each entry is one amount invested."
      resource="investments"
      noun="investment"
      fields={fields}
      filter={{ param: "type", label: "Type", options: INVESTMENT_TYPES }}
      row={(i) => ({
        title: i.name,
        sub: `${labelOf(INVESTMENT_TYPES, i.type)} · ${dateAndNote(i.invested_on, i.note)}`,
        amount: i.amount_minor,
        amountNote: valueNote(i),
      })}
    />
  );
}
