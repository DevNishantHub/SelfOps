import IncomeLedger from "./IncomeLedger.jsx";

export default function IncomePage({ token, signOut }) {
  return (
    <IncomeLedger
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/income"
      kind="earned"
      title="Income"
      noun="income"
      blurb="Money you earn: salary, freelance work, business. Interest and dividends go under Returns."
    />
  );
}
