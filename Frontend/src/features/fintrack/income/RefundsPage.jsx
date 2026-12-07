import IncomeLedger from "./IncomeLedger.jsx";

export default function RefundsPage({ token, signOut }) {
  return (
    <IncomeLedger
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/refunds"
      kind="refund"
      title="Refunds"
      noun="refund"
      blurb="Refunds, reimbursements and cashback. They reduce spending in a category; they are not income."
    />
  );
}
