// Values shared by several FinTrack screens.

/** Investment types, as [value, label]. They match the API's allowed values. */
export const INVESTMENT_TYPES = [
  ["stocks", "Stocks"],
  ["mutual_fund", "Mutual fund / SIP"],
  ["fixed_deposit", "Fixed deposit"],
  ["gold", "Gold"],
  ["crypto", "Crypto"],
  ["real_estate", "Real estate"],
  ["retirement", "Retirement (PPF, EPF, NPS)"],
  ["other", "Other"],
];

/**
 * Account kinds, as [value, label]. Credit cards and loans hold money you owe.
 * FDs are not accounts: record them as investments (they have a rate and a
 * maturity date there).
 */
export const ACCOUNT_KINDS = [
  ["bank", "Bank account"],
  ["savings", "Savings account"],
  ["cash", "Cash"],
  ["wallet", "Wallet / UPI"],
  ["credit_card", "Credit card"],
  ["loan", "Loan"],
  ["other", "Other"],
];

/** Whether an account kind holds money owed. */
export const isLiability = (kind) => kind === "credit_card" || kind === "loan";

export const TXN_KINDS = [
  ["buy", "Buy / invest"],
  ["sell", "Sell / withdraw"],
];

export const FREQUENCIES = [
  ["weekly", "Every week"],
  ["monthly", "Every month"],
  ["yearly", "Every year"],
];

export const RULE_KINDS = [
  ["expense", "Expense (rent, subscription...)"],
  ["income", "Income (salary...)"],
  ["investment", "Investment buy (SIP...)"],
];

export const SOURCE_KINDS = [
  ["earned", "Earned (salary, freelance...)"],
  ["other", "Other (gifts...)"],
];

/** Chart colors for the income split. */
export const DIVISION_COLORS = {
  expense: "#dc1639",
  investment: "#60a5fa",
  saving: "#34d399",
  left: "#525252",
};

/** Colors for categories that have none of their own, used in turn. */
export const FALLBACK_COLORS = [
  "#f59e0b",
  "#a78bfa",
  "#22d3ee",
  "#f472b6",
  "#84cc16",
  "#fb923c",
  "#94a3b8",
];

/** The label for a value in a [value, label] list (the value itself if unknown). */
export const labelOf = (list, value) => list.find(([v]) => v === value)?.[1] ?? value;
