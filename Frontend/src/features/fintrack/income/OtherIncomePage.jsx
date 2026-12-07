import IncomeLedger from "./IncomeLedger.jsx";

export default function OtherIncomePage({ token, signOut }) {
  return (
    <IncomeLedger
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/other-income"
      kind="other"
      title="Other income"
      noun="other income"
      blurb="Money that came in but is not earnings: gifts, prizes. Not loans (use Transfers), sales (use Buy / sell) or refunds (use Refunds)."
    />
  );
}
