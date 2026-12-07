import LedgerPage from "../ledger/LedgerPage.jsx";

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
  return (
    <LedgerPage
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/categories"
      title="Categories"
      blurb="The groups your expenses fall into. The spending chart on the dashboard is split by these."
      resource="categories"
      noun="category"
      fields={fields}
      dated={false}
      row={(c) => ({ title: c.name, color: c.color ?? "" })}
      deleteNote="Expenses in this category are kept and become uncategorized."
      empty="No categories yet. Add the ones you spend on, like Food or Rent."
    />
  );
}
