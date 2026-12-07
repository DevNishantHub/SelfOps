import { INVESTMENT_TYPES, labelOf } from "../constants.js";
import { formatDate } from "../dates.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD } from "../ledger/shared.js";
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
  {
    name: "current_value_minor",
    label: "Current value (₹)",
    type: "money",
    allowZero: true,
    hint: "Update this one number when the value changes, however many times you bought. Leave blank to use what is still invested.",
  },
  {
    name: "interest_rate_bp",
    label: "Interest rate (% a year)",
    type: "percent",
    hint: "Optional. For fixed deposits and similar.",
  },
  {
    name: "maturity_date",
    label: "Maturity date",
    type: "date",
    noToday: true,
    hint: "Optional. For fixed deposits.",
  },
  NOTE_FIELD,
];

/** "+₹4,500 (15%)" style text for a gain or loss against what was put in. */
function gainText(h) {
  if (!h.bought_minor) return undefined;
  const sign = h.gain_minor > 0 ? "+" : "";
  const pct = ((h.gain_minor / h.bought_minor) * 100).toFixed(1);
  return `Gain ${sign}${formatMoney(h.gain_minor)} (${sign}${pct}%)`;
}

export default function HoldingsPage({ token, signOut }) {
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/holdings"
      title="Holdings"
      blurb="Each fund, stock, FD or gold you own, once. Record every buy and sell on Buy / sell; keep the current value here. Rule: anything whose value you track here is an investment (FDs, gold, PPF too); Savings is only money moved into a savings account."
      resource="holdings"
      noun="holding"
      fields={fields}
      dated={false}
      filter={{ param: "type", label: "Type", options: INVESTMENT_TYPES }}
      deleteNote="A holding with buys or sells cannot be deleted until those are removed."
      empty="No holdings yet. Add one, then record what you put in on Buy / sell."
      row={(h) => ({
        title: h.name,
        sub: [
          labelOf(INVESTMENT_TYPES, h.type),
          h.interest_rate_bp !== null && `${(h.interest_rate_bp / 100).toFixed(2)}% a year`,
          h.maturity_date && "matures " + formatDate(h.maturity_date),
          h.value_updated_on
            ? "value as of " + formatDate(h.value_updated_on)
            : "value = still invested",
          `put in ${formatMoney(h.bought_minor)}`,
          h.sold_minor > 0 && `taken out ${formatMoney(h.sold_minor)}`,
          h.returns_minor > 0 && `returns ${formatMoney(h.returns_minor)}`,
        ]
          .filter(Boolean)
          .join(" · "),
        amount: h.value_minor,
        amountNote: gainText(h),
      })}
    />
  );
}
