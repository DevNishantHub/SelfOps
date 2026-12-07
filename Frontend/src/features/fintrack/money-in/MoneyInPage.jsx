import { MONEY_IN_SOURCES } from "../constants.js";
import IncomeLedger from "../income/IncomeLedger.jsx";

export default function MoneyInPage({ token, signOut }) {
  return (
    <IncomeLedger
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/money-in"
      kind="other"
      title="Money in"
      noun="money in"
      blurb="Money that came in but is not earnings: gifts, refunds, cashback, reimbursements. It counts towards your total money."
      sourceLabel="From"
      sources={MONEY_IN_SOURCES}
    />
  );
}
