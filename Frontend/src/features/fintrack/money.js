// Money helpers. The API sends and receives whole minor units (paise), so
// amounts are never rounded by floating point; these functions convert them
// to and from what a person types and reads.

/** The biggest amount the API accepts, in paise (100 billion rupees). */
export const MAX_MINOR = 10_000_000_000_000;

/**
 * Reads what a person typed ("1,250.5", "₹ 99") as paise. Returns null for
 * anything that is not a plain amount with at most two decimals, and for
 * amounts above MAX_MINOR.
 */
export function parseMoney(text) {
  const clean = String(text ?? "")
    .trim()
    .replace(/[₹,\s]/g, "");
  if (!/^\d+(\.\d{1,2})?$/.test(clean)) return null;
  const [whole, fraction = ""] = clean.split(".");
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
  return Number.isSafeInteger(minor) && minor <= MAX_MINOR ? minor : null;
}

/** Paise as the text for an input box: 125050 -> "1250.50", 100000 -> "1000". */
export function minorToInput(minor) {
  if (minor === null || minor === undefined) return "";
  const abs = Math.abs(minor);
  const whole = Math.trunc(abs / 100);
  const fraction = String(abs % 100).padStart(2, "0");
  return (minor < 0 ? "-" : "") + whole + (fraction === "00" ? "" : "." + fraction);
}

const formatters = new Map();
function formatter(fractionDigits) {
  if (!formatters.has(fractionDigits)) {
    formatters.set(
      fractionDigits,
      new Intl.NumberFormat("en-IN", {
        style: "currency",
        currency: "INR",
        minimumFractionDigits: fractionDigits,
        maximumFractionDigits: 2,
      }),
    );
  }
  return formatters.get(fractionDigits);
}

/** Paise as rupees for display: 12345600 -> "₹1,23,456"; 12345650 -> "₹1,23,456.50". */
export function formatMoney(minor) {
  const value = (minor ?? 0) / 100;
  return formatter(Number.isInteger(value) ? 0 : 2).format(value);
}

/** "25%" of a total; "0%" when there is no total. Values under 1% show as "<1%". */
export function formatPercent(part, total) {
  if (!total || part <= 0) return "0%";
  const percent = (part / total) * 100;
  return percent < 1 ? "<1%" : Math.round(percent) + "%";
}
