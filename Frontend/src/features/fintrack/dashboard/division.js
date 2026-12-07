import { topSlices } from "../charts/chartMath.js";
import { DIVISION_COLORS, FALLBACK_COLORS } from "../constants.js";

/**
 * How the money that came in was used: expenses, investments and savings, plus
 * what is left over. When more went out than came in, `total` is the money
 * that went out and `overspent` says by how much, so the chart still adds up.
 */
export function incomeDivision(summary) {
  const out = summary.expense_minor + summary.investment_minor + summary.saving_minor;
  const left = summary.income_minor - out;
  const slices = [
    {
      key: "expense",
      label: "Expenses",
      value: summary.expense_minor,
      color: DIVISION_COLORS.expense,
    },
    {
      key: "investment",
      label: "Investments",
      value: summary.investment_minor,
      color: DIVISION_COLORS.investment,
    },
    { key: "saving", label: "Savings", value: summary.saving_minor, color: DIVISION_COLORS.saving },
  ];
  if (left > 0)
    slices.push({ key: "left", label: "Left over", value: left, color: DIVISION_COLORS.left });
  return {
    slices,
    total: Math.max(summary.income_minor, out),
    overspent: left < 0 ? -left : 0,
    empty: summary.income_minor === 0 && out === 0,
  };
}

/** Whether a #rrggbb color would vanish against the dark background. */
export function tooDark(color) {
  const n = parseInt(color.slice(1), 16);
  const [r, g, b] = [(n >> 16) & 255, (n >> 8) & 255, n & 255];
  return (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255 < 0.25;
}

/**
 * The expense pie: one slice per category (the biggest seven, the rest folded
 * into "Other"). A category's own color is used unless it is too dark to see;
 * expenses without a category are grey.
 */
export function categorySlices(categories) {
  return topSlices(
    categories.map((c, i) => ({
      key: c.category_id === null ? "none" : "c" + c.category_id,
      label: c.name,
      value: c.total_minor,
      color:
        c.category_id === null
          ? "#737373"
          : c.color && !tooDark(c.color)
            ? c.color
            : FALLBACK_COLORS[i % FALLBACK_COLORS.length],
    })),
    8,
  );
}
