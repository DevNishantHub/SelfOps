import IncomeLedger from "./IncomeLedger.jsx";

export default function ReturnsPage({ token, signOut }) {
  return (
    <IncomeLedger
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/returns"
      kind="return"
      title="Returns"
      noun="return"
      blurb="Interest, dividends and rent paid by an investment. They count as income and add to that holding's gain."
    />
  );
}
