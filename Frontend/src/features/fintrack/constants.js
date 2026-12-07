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

/** Account kinds, as [value, label]. */
export const ACCOUNT_KINDS = [
  ["bank", "Bank account"],
  ["cash", "Cash"],
  ["wallet", "Wallet / UPI"],
  ["other", "Other"],
];

/** Ideas offered while typing where money came from (any text is allowed). */
export const INCOME_SOURCES = ["Salary", "Freelance", "Business", "Interest", "Dividends", "Rent"];
export const MONEY_IN_SOURCES = [
  "Gift",
  "Refund",
  "Cashback",
  "Reimbursement",
  "Loan received",
  "Sale",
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
