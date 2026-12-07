import { topSlices } from "../charts/chartMath.js";
import { DIVISION_COLORS, FALLBACK_COLORS } from "../constants.js";

/**
 * How the money that came in was used: spending, investing and saving, plus
 * what is left. Refunds are already taken off spending, and selling a holding
 * counts as money in (it lowers net investing).
 *
 * When more went out than came in, the gap was paid from money you already had
 * (balances, savings). That is reported separately as `fromExisting` (the
 * dashboard words it as "came from money you already had") instead of an
 * "overspent" warning, so ordinary use of savings is not shown as a mistake, and
 * the chart slices still add up to everything that went out.
 */
export function incomeDivision(summary) {
  const spend = Math.max(summary.expense_minor, 0);
  const invest = Math.max(summary.investment_minor, 0);
  const inflow =
    summary.income_minor +
    Math.max(-summary.expense_minor, 0) +
    Math.max(-summary.investment_minor, 0);
  const out = spend + invest + summary.saving_minor;
  const left = inflow - out;
  const slices = [
    { key: "expense", label: "Spending", value: spend, color: DIVISION_COLORS.expense },
    { key: "investment", label: "Investments", value: invest, color: DIVISION_COLORS.investment },
    { key: "saving", label: "Savings", value: summary.saving_minor, color: DIVISION_COLORS.saving },
  ];
  if (left > 0)
    slices.push({ key: "left", label: "Left over", value: left, color: DIVISION_COLORS.left });
  return {
    slices,
    total: Math.max(inflow, out),
    fromExisting: left < 0 ? -left : 0,
    empty: inflow === 0 && out === 0,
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
