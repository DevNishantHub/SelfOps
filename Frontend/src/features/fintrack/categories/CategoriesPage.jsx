import LedgerPage from "../ledger/LedgerPage.jsx";
import { useOptions } from "../ledger/useOptions.js";

const fields = [
  {
    name: "name",
    label: "Name",
    type: "text",
    required: true,
    max: 50,
    placeholder: "Food, Rent, Travel…",
  },
  {
    name: "color",
    label: "Color",
    type: "color",
    hint: "Used for this category in the spending chart.",
  },
];

export default function CategoriesPage({ token, signOut }) {
  const categories = useOptions(token, signOut, "categories");
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/categories"
      title="Categories"
      blurb="The groups your expenses fall into. The spending chart, budgets and refunds all use these."
      resource="categories"
      noun="category"
      fields={fields}
      dated={false}
      ready={categories.ready}
      row={(c) => ({ title: c.name, color: c.color ?? "" })}
      reassign={{
        label: "Move its expenses, refunds, budget and recurring items to",
        options: () => categories.options,
        orphan: "Leave its expenses without a category (budget and recurring items are removed)",
      }}
      empty="No categories yet. Add the ones you spend on, like Food or Rent."
    />
  );
}
