import { SOURCE_KINDS, labelOf } from "../constants.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { useOptions } from "../ledger/useOptions.js";

const fields = [
  { name: "name", label: "Name", type: "text", required: true, max: 50, placeholder: "Salary" },
  { name: "kind", label: "Kind", type: "select", required: true, options: SOURCE_KINDS },
];

export default function SourcesPage({ token, signOut }) {
  const sources = useOptions(token, signOut, "income-sources");
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/sources"
      title="Income sources"
      blurb="Where income comes from. Pick from this list when you record income, so “Salary” and “salary” are never counted apart. Renaming one fixes every entry."
      resource="income-sources"
      noun="income source"
      fields={fields}
      dated={false}
      ready={sources.ready}
      row={(s) => ({ title: s.name, sub: labelOf(SOURCE_KINDS, s.kind) })}
      reassign={{
        label: "Move its income to another source of the same kind",
        options: (item) =>
          sources.items.filter((s) => s.kind === item.kind).map((s) => [String(s.id), s.name]),
      }}
      empty="No sources yet."
    />
  );
}
