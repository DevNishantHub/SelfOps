import LedgerPage from "../ledger/LedgerPage.jsx";
import { NOTE_FIELD, dateAndNote } from "../ledger/shared.js";

/** Income and "money in" are the same records, told apart by `kind`. */
export default function IncomeLedger({
  token,
  signOut,
  current,
  kind,
  title,
  blurb,
  noun,
  sources,
  sourceLabel,
}) {
  const fields = [
    {
      name: "source",
      label: sourceLabel,
      type: "text",
      required: true,
      max: 100,
      suggestions: sources,
    },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    { name: "received_on", label: "Date received", type: "date", required: true },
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
      row={(i) => ({
        title: i.source,
        sub: dateAndNote(i.received_on, i.note),
        amount: i.amount_minor,
      })}
    />
  );
}
