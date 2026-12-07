import { useMemo, useState } from "react";
import { Link, useSearchParams } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import { useFinApi } from "../api.js";
import DonutChart from "../charts/DonutChart.jsx";
import { ACCOUNT_KINDS, INVESTMENT_TYPES, labelOf } from "../constants.js";
import {
  DEFAULT_PERIOD,
  PERIODS,
  formatDate,
  isoDate,
  periodLabel,
  periodRange,
} from "../dates.js";
import FinLayout from "../layout/FinLayout.jsx";
import { formatMoney } from "../money.js";
import { categorySlices, incomeDivision } from "./division.js";
import PeriodPicker from "./PeriodPicker.jsx";

const card = "fintrack-dashboard-card rounded-2xl bg-neutral-900 p-6 sm:p-8";
const linkClass = "font-semibold text-white underline underline-offset-4";

/** 2500 basis points as "25%"; "n/a" when there was no income to compare with. */
const rate = (bp) =>
  bp === null || bp === undefined ? "n/a" : (bp / 100).toFixed(bp % 100 === 0 ? 0 : 1) + "%";

/**
 * The FinTrack home page: only the dashboard. Figures for the chosen period
 * (income, spending, where the money went, spending by category, savings rate)
 * sit beside figures "as of now" (net worth, accounts, investments, budgets,
 * the six-month trend), and each card says which it is. The period lives in the
 * address bar (?period=week, or ?period=custom&from=...&to=...).
 *
 * Opening the dashboard also creates the entries of any recurring item that is
 * due, so rent, SIPs and salary are never missing.
 */
export default function FinDashboard({ token, signOut }) {
  const api = useFinApi(token, signOut);
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState("");
  async function exportSpreadsheet() {
    setExporting(true);
    setExportError("");
    try {
      const { buildWorkbook } = await import("./workbook.js");
      const bytes = await buildWorkbook(api);
      const url = URL.createObjectURL(
        new Blob([bytes], {
          type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        }),
      );
      const link = document.createElement("a");
      link.href = url;
      link.download = "FinTrack-" + isoDate(new Date()) + ".xlsx";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
    } catch (err) {
      setExportError(err.message || "Export failed. Please try again.");
    } finally {
      setExporting(false);
    }
  }
  const [params, setParams] = useSearchParams();
  const [now] = useState(() => new Date());
  const today = isoDate(now);

  const requested = params.get("period");
  const period = PERIODS.some(([key]) => key === requested) ? requested : DEFAULT_PERIOD;
  const custom = { from: params.get("from") || "", to: params.get("to") || "" };
  const { from: customFrom, to: customTo } = custom;
  const range = useMemo(
    () => periodRange(period, now, { from: customFrom, to: customTo }),
    [period, now, customFrom, customTo],
  );
  const rangeError =
    range.from && range.to && range.from > range.to ? "The start day is after the end day." : "";

  const { data, error, reload } = useQuery(
    async (signal) => {
      if (rangeError) return null;
      // Catch up recurring items first; a failure here must not hide the dashboard.
      await api("recurring/run?today=" + today, "POST", undefined, signal).catch(() => {});
      const query = new URLSearchParams({ today });
      if (range.from) query.set("from", range.from);
      if (range.to) query.set("to", range.to);
      return api("summary?" + query, "GET", undefined, signal);
    },
    [api, range.from, range.to, today, rangeError],
  );

  function changePeriod(next) {
    if (next.period) {
      // Custom days only stay in the address while "Custom" is chosen.
      setParams({
        period: next.period === DEFAULT_PERIOD ? "" : next.period,
        from: next.period === "custom" ? custom.from : "",
        to: next.period === "custom" ? custom.to : "",
      });
    } else {
      setParams(next);
    }
  }

  const label = periodLabel(period, range);
  return (
    <FinLayout
      title="Dashboard"
      current="/dashboard/fintrack"
      actions={
        <button
          className="ghost-button"
          type="button"
          disabled={exporting}
          onClick={exportSpreadsheet}
        >
          {exporting ? "Exporting…" : "Export all to Excel"}
        </button>
      }
    >
      {exportError && <p role="alert">{exportError}</p>}
      <PeriodPicker
        period={period}
        from={custom.from}
        to={custom.to}
        error={rangeError}
        onChange={changePeriod}
      />

      {error && (
        <p role="alert" className="rounded-xl border border-candy/40 bg-candy/10 px-4 py-3">
          {error}{" "}
          <button type="button" className="ghost-button ml-2" onClick={reload}>
            Try again
          </button>
        </p>
      )}

      {!data ? (
        !error && !rangeError && <Skeleton />
      ) : (
        <>
          <NetWorthCard summary={data} />

          <DivisionCard summary={data} label={label} />

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Stat
              title="Income"
              value={formatMoney(data.income_minor)}
              note={`${label}. Earned ${formatMoney(data.income_earned_minor)}, other ${formatMoney(data.income_other_minor)}, investment returns ${formatMoney(data.income_return_minor)}`}
            />
            <Stat
              title="Spending"
              value={formatMoney(data.expense_minor)}
              note={
                data.refund_minor > 0
                  ? `${label}, after ${formatMoney(data.refund_minor)} of refunds`
                  : `Spent ${label}`
              }
              accent
            />
            <Stat
              title="Savings rate"
              value={rate(data.savings_rate_bp)}
              note={
                data.savings_rate_bp === null
                  ? `No income ${label}`
                  : `Share of income not spent ${label}`
              }
            />
            <Stat
              title="Average monthly spending"
              value={formatMoney(data.avg_monthly_expense_minor)}
              note={
                data.avg_partial
                  ? "This month so far; no full month yet"
                  : `Over ${data.avg_months} full month${data.avg_months === 1 ? "" : "s"}, not counting this one`
              }
            />
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <CategoryCard summary={data} label={label} />
            <BudgetCard summary={data} />
          </div>

          <TrendCard summary={data} />

          <div className="grid gap-6 lg:grid-cols-2">
            <AccountsCard summary={data} />
            <InvestmentsCard summary={data} />
          </div>
        </>
      )}
    </FinLayout>
  );
}

function Stat({ title, value, note, accent }) {
  return (
    <div className="fintrack-dashboard-card rounded-xl bg-neutral-800 p-5 text-white">
      <p className="m-0 flex items-center gap-2 text-sm text-neutral-300">
        <span className={"size-2 rounded-full " + (accent ? "bg-candy" : "bg-white")} />
        {title}
      </p>
      <p className="mb-0 mt-2 text-3xl font-semibold tabular-nums tracking-tight">{value}</p>
      <p className="mb-0 mt-1 text-xs text-neutral-300">{note}</p>
    </div>
  );
}

/** Net worth: accounts + investments - what you owe. As of now. */
function NetWorthCard({ summary }) {
  const rows = [
    ["Accounts (money you have)", summary.assets_minor],
    ["Investments, latest value", summary.investment_value_minor],
    ["Owed (cards, loans, overdrafts)", -summary.liabilities_minor],
  ];
  return (
    <section aria-labelledby="networth-title" className={card}>
      <h2 id="networth-title" className="m-0">
        Net worth
      </h2>
      <p className="mb-0 mt-1 text-sm text-neutral-400">As of now, whatever period is chosen.</p>
      <p className="mb-0 mt-4 text-4xl font-semibold tabular-nums tracking-tight">
        {formatMoney(summary.net_worth_minor)}
      </p>
      <ul className="m-0 mt-5 grid list-none gap-2 p-0 text-sm">
        {rows.map(([name, value]) => (
          <li key={name} className="flex items-baseline justify-between gap-3">
            <span className="text-neutral-400">{name}</span>
            <span className="font-medium tabular-nums">{formatMoney(value)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** The big chart: what the money that came in was used for. */
function DivisionCard({ summary, label }) {
  const division = incomeDivision(summary);
  return (
    <section aria-labelledby="division-title" className={card}>
      <h2 id="division-title" className="m-0">
        Where your money went
      </h2>
      <p className="mb-6 mt-1 text-sm text-neutral-400">
        Money in {label} (income and sold investments), split into spending, investments and
        savings. Refunds are taken off spending.
      </p>
      {division.empty ? (
        <p className="m-0 py-8 text-center text-neutral-400">
          Nothing recorded {label}. Add{" "}
          <Link href="/dashboard/fintrack/income" className={linkClass}>
            income
          </Link>{" "}
          and{" "}
          <Link href="/dashboard/fintrack/expenses" className={linkClass}>
            expenses
          </Link>{" "}
          to see this chart.
        </p>
      ) : (
        <>
          <DonutChart
            slices={division.slices}
            total={division.total}
            thickness={14}
            center={{ label: "Income", value: summary.income_minor }}
            ariaLabel={`Money in ${label} split into spending, investments, savings and what is left`}
            className="lg:gap-12"
          />
          {division.fromExisting > 0 && (
            <p
              role="status"
              className="mb-0 mt-5 rounded-xl border border-white/15 bg-white/5 px-4 py-3 text-sm text-white"
            >
              {formatMoney(division.fromExisting)} {label} came from money you already had
              (balances, savings or sold investments), not from new income.
            </p>
          )}
        </>
      )}
    </section>
  );
}

function CategoryCard({ summary, label }) {
  const slices = categorySlices(summary.expense_by_category);
  const uncategorized = summary.expense_by_category.find((c) => c.category_id === null);
  return (
    <section aria-labelledby="category-title" className={card}>
      <h2 id="category-title" className="m-0">
        Spending by category
      </h2>
      <p className="mb-6 mt-1 text-sm text-neutral-400">Spending {label}, after refunds.</p>
      {slices.length === 0 ? (
        <p className="m-0 py-6 text-center text-neutral-400">
          No spending {label}.{" "}
          <Link href="/dashboard/fintrack/expenses" className={linkClass}>
            Add an expense
          </Link>
        </p>
      ) : (
        <DonutChart
          slices={slices}
          total={slices.reduce((sum, s) => sum + s.value, 0)}
          thickness={50}
          ariaLabel={`Spending ${label} by category`}
          stacked
        />
      )}
      {uncategorized && (
        <p
          role="status"
          className="mb-0 mt-4 rounded-xl border border-candy/40 bg-candy/10 px-4 py-3 text-sm"
        >
          {formatMoney(uncategorized.total_minor)} has no category.{" "}
          <Link href="/dashboard/fintrack/expenses" className={linkClass}>
            Open expenses
          </Link>{" "}
          and edit those to pick one.
        </p>
      )}
    </section>
  );
}

/** This month's spending against each category budget. As of now. */
function BudgetCard({ summary }) {
  return (
    <section aria-labelledby="budget-title" className={card}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 id="budget-title" className="m-0">
            Budgets
          </h2>
          <p className="mb-0 mt-1 text-sm text-neutral-400">
            This month, whatever period is chosen.
          </p>
        </div>
        <Link
          href="/dashboard/fintrack/budgets"
          className="button ghost-button shrink-0 no-underline"
        >
          Manage
        </Link>
      </div>
      {summary.budgets.length === 0 ? (
        <p className="mb-0 mt-5 text-neutral-400">
          No budgets yet.{" "}
          <Link href="/dashboard/fintrack/budgets" className={linkClass}>
            Set a monthly limit
          </Link>{" "}
          for a category.
        </p>
      ) : (
        <ul className="m-0 mt-5 grid list-none gap-4 p-0">
          {summary.budgets.map((b) => {
            const over = b.spent_minor > b.budget_minor;
            const pct = Math.min(
              100,
              Math.round((Math.max(b.spent_minor, 0) / b.budget_minor) * 100),
            );
            return (
              <li key={b.category_id}>
                <div className="flex items-baseline justify-between gap-3">
                  <span className="truncate font-medium">{b.name}</span>
                  <span className="text-sm tabular-nums">
                    {formatMoney(b.spent_minor)} of {formatMoney(b.budget_minor)}
                  </span>
                </div>
                <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-white/10">
                  <div
                    className={"h-full rounded-full " + (over ? "bg-candy" : "bg-emerald-400")}
                    style={{ width: pct + "%" }}
                  />
                </div>
                <p className={"m-0 mt-1 text-xs " + (over ? "text-candy" : "text-neutral-400")}>
                  {over
                    ? `${formatMoney(b.spent_minor - b.budget_minor)} over budget`
                    : `${formatMoney(b.remaining_minor)} left`}
                </p>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

/** Income, spending and savings rate for the last six months. As of now. */
function TrendCard({ summary }) {
  const months = summary.trend;
  const biggest = Math.max(
    1,
    ...months.flatMap((m) => [m.income_minor, Math.max(m.expense_minor, 0)]),
  );
  return (
    <section aria-labelledby="trend-title" className={card}>
      <h2 id="trend-title" className="m-0">
        Month by month
      </h2>
      <p className="mb-6 mt-1 text-sm text-neutral-400">
        The last six months, whatever period is chosen.{" "}
        <span className="inline-flex items-center gap-1">
          <span className="size-2 rounded-full bg-emerald-400" /> income
        </span>{" "}
        <span className="inline-flex items-center gap-1">
          <span className="size-2 rounded-full bg-candy" /> spending
        </span>
      </p>
      <ol className="m-0 grid list-none grid-cols-6 gap-2 p-0">
        {months.map((m) => {
          const [y, mo] = m.month.split("-").map(Number);
          const name = new Date(y, mo - 1, 1).toLocaleDateString("en-IN", { month: "short" });
          return (
            <li key={m.month} className="grid gap-2 text-center">
              <div
                className="flex h-32 items-end justify-center gap-1"
                role="img"
                aria-label={`${name}: income ${formatMoney(m.income_minor)}, spending ${formatMoney(m.expense_minor)}`}
              >
                <div
                  className="w-3 rounded-t bg-emerald-400"
                  style={{ height: (m.income_minor / biggest) * 100 + "%" }}
                />
                <div
                  className="w-3 rounded-t bg-candy"
                  style={{ height: (Math.max(m.expense_minor, 0) / biggest) * 100 + "%" }}
                />
              </div>
              <div className="text-xs">
                <p className="m-0 font-medium">{name}</p>
                <p className="m-0 text-neutral-400">{rate(m.savings_rate_bp)} saved</p>
              </div>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

/** Account balances, worked out from linked entries. As of now. */
function AccountsCard({ summary }) {
  const accounts = summary.accounts;
  const biggest = Math.max(1, ...accounts.map((a) => Math.abs(a.balance_minor)));
  return (
    <section aria-labelledby="bank-title" className={card}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 id="bank-title" className="m-0">
            Accounts
          </h2>
          <p className="mb-0 mt-1 text-sm text-neutral-400">
            Worked out from income, spending and transfers linked to each account. As of now.
          </p>
        </div>
        <Link
          href="/dashboard/fintrack/accounts"
          className="button ghost-button shrink-0 no-underline"
        >
          Manage
        </Link>
      </div>
      <p className="mb-0 mt-5 text-4xl font-semibold tabular-nums tracking-tight">
        {formatMoney(summary.bank_total_minor)}
      </p>
      <p className="m-0 text-xs text-neutral-400">after what you owe</p>

      {accounts.length === 0 ? (
        <p className="mb-0 mt-4 text-neutral-400">
          No accounts yet.{" "}
          <Link href="/dashboard/fintrack/accounts" className={linkClass}>
            Add your bank account
          </Link>{" "}
          to see its balance here.
        </p>
      ) : (
        <ul className="m-0 mt-5 grid list-none gap-4 p-0">
          {accounts.map((a) => {
            const owed = a.balance_minor < 0;
            return (
              <li key={a.id}>
                <div className="flex items-baseline justify-between gap-3">
                  <span className="truncate font-medium">{a.name}</span>
                  <span className={"tabular-nums " + (owed ? "text-candy" : "")}>
                    {formatMoney(a.liability ? -a.balance_minor : a.balance_minor)}
                    {a.liability ? " owed" : owed ? " overdrawn" : ""}
                  </span>
                </div>
                <div className="mt-1 flex items-center gap-3">
                  <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-white/10">
                    <div
                      className={"h-full rounded-full " + (owed ? "bg-candy" : "bg-emerald-400")}
                      style={{
                        width: Math.round((Math.abs(a.balance_minor) / biggest) * 100) + "%",
                      }}
                    />
                  </div>
                  <span className="text-xs text-neutral-500">{labelOf(ACCOUNT_KINDS, a.kind)}</span>
                </div>
                {a.last_drift_minor ? (
                  <p className="m-0 mt-1 text-xs text-amber-300">
                    Last check ({formatDate(a.last_checked_on)}) found{" "}
                    {formatMoney(Math.abs(a.last_drift_minor))} unrecorded. Link more entries to
                    this account.
                  </p>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

/** Holdings in one place, with total gain or loss. As of now. */
function InvestmentsCard({ summary }) {
  const gain = summary.investment_gain_minor;
  const sign = gain > 0 ? "+" : "";
  return (
    <section aria-labelledby="invest-title" className={card}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 id="invest-title" className="m-0">
            Investments
          </h2>
          <p className="mb-0 mt-1 text-sm text-neutral-400">All holdings, as of now.</p>
        </div>
        <Link
          href="/dashboard/fintrack/holdings"
          className="button ghost-button shrink-0 no-underline"
        >
          Manage
        </Link>
      </div>
      <p className="mb-0 mt-5 text-4xl font-semibold tabular-nums tracking-tight">
        {formatMoney(summary.investment_value_minor)}
      </p>
      <p className="m-0 text-xs text-neutral-400">latest value</p>
      <ul className="m-0 mt-5 grid list-none gap-2 p-0 text-sm">
        <li className="flex items-baseline justify-between gap-3">
          <span className="text-neutral-400">Still invested (put in minus taken out)</span>
          <span className="tabular-nums">{formatMoney(summary.investment_cost_minor)}</span>
        </li>
        <li className="flex items-baseline justify-between gap-3">
          <span className="text-neutral-400">Interest, dividends and rent received</span>
          <span className="tabular-nums">{formatMoney(summary.investment_returns_minor)}</span>
        </li>
        <li className="flex items-baseline justify-between gap-3 border-t border-white/10 pt-2">
          <span className="text-neutral-300">Total gain or loss</span>
          <span
            className={
              "font-semibold tabular-nums " + (gain < 0 ? "text-candy" : "text-emerald-400")
            }
          >
            {sign}
            {formatMoney(gain)}
          </span>
        </li>
      </ul>
      {summary.investment_value_minor === 0 && summary.investment_cost_minor === 0 && (
        <p className="mb-0 mt-4 text-neutral-400">
          Nothing yet.{" "}
          <Link href="/dashboard/fintrack/holdings" className={linkClass}>
            Add a holding
          </Link>{" "}
          (
          {INVESTMENT_TYPES.slice(0, 3)
            .map(([, l]) => l.toLowerCase())
            .join(", ")}
          …).
        </p>
      )}
    </section>
  );
}

function Skeleton() {
  return (
    <div role="status" aria-label="Loading your finances" className="grid animate-pulse gap-4">
      <div className="h-40 rounded-2xl bg-neutral-900" />
      <div className="h-80 rounded-2xl bg-neutral-900" />
      <div className="grid gap-4 sm:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="h-28 rounded-xl bg-neutral-800" />
        ))}
      </div>
    </div>
  );
}
