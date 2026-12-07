import { useMemo, useState } from "react";
import { Link, useSearchParams } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import ActionTile from "../../../shared/ui/ActionTile.jsx";
import Icon from "../../../shared/ui/Icon.jsx";
import { useFinApi } from "../api.js";
import DonutChart from "../charts/DonutChart.jsx";
import { ACCOUNT_KINDS, labelOf } from "../constants.js";
import { DEFAULT_PERIOD, PERIODS, isoDate, periodLabel, periodRange } from "../dates.js";
import FinLayout from "../layout/FinLayout.jsx";
import { formatMoney } from "../money.js";
import { categorySlices, incomeDivision } from "./division.js";
import PeriodPicker from "./PeriodPicker.jsx";

const card = "fintrack-dashboard-card rounded-2xl bg-neutral-900 p-6 sm:p-8";

/**
 * The FinTrack home page: only the dashboard. It shows where the money that
 * came in went (expenses, investments, savings), total money in, total
 * expense, a rough monthly expense, spending by category and the money in
 * bank accounts, for a period chosen above. The period lives in the address
 * bar (?period=week, or ?period=custom&from=...&to=...).
 */
export default function FinDashboard({ token, signOut }) {
  const api = useFinApi(token, signOut);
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
    (signal) => {
      if (rangeError) return Promise.resolve(null);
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
    <FinLayout title="Dashboard" current="/dashboard/fintrack">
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
          <DivisionCard summary={data} label={label} />

          <div className="grid gap-4 sm:grid-cols-3">
            <Stat
              title="Total money"
              value={formatMoney(data.income_minor)}
              note={`In ${label}. Earned ${formatMoney(data.income_earned_minor)}, other ${formatMoney(data.income_other_minor)}`}
            />
            <Stat
              title="Total expense"
              value={formatMoney(data.expense_minor)}
              note={`Spent ${label}`}
              accent
            />
            <Stat
              title="Average monthly expense"
              value={formatMoney(data.avg_monthly_expense_minor)}
              note="Rough estimate from the last 12 months"
            />
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <CategoryCard summary={data} label={label} />
            <BankCard summary={data} />
          </div>

          <QuickLinks />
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

/** The big chart: what the money that came in was used for. */
function DivisionCard({ summary, label }) {
  const division = incomeDivision(summary);
  return (
    <section aria-labelledby="division-title" className={card}>
      <h2 id="division-title" className="m-0">
        Where your money went
      </h2>
      <p className="mb-6 mt-1 text-sm text-neutral-400">
        Money in {label}, split into expenses, investments and savings.
      </p>
      {division.empty ? (
        <p className="m-0 py-8 text-center text-neutral-400">
          Nothing recorded {label}. Add{" "}
          <Link
            href="/dashboard/fintrack/income"
            className="font-semibold text-white underline underline-offset-4"
          >
            income
          </Link>{" "}
          and{" "}
          <Link
            href="/dashboard/fintrack/expenses"
            className="font-semibold text-white underline underline-offset-4"
          >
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
            center={{ label: "Money in", value: summary.income_minor }}
            ariaLabel={`Money in ${label} split into expenses, investments, savings and what is left`}
            className="lg:gap-12"
          />
          {division.overspent > 0 && (
            <p
              role="status"
              className="mb-0 mt-5 rounded-xl border border-candy/40 bg-candy/10 px-4 py-3 text-sm text-white"
            >
              You spent, invested or saved {formatMoney(division.overspent)} more than you received{" "}
              {label}.
            </p>
          )}
        </>
      )}
    </section>
  );
}

function CategoryCard({ summary, label }) {
  const slices = categorySlices(summary.expense_by_category);
  return (
    <section aria-labelledby="category-title" className={card}>
      <h2 id="category-title" className="m-0">
        Spending by category
      </h2>
      <p className="mb-6 mt-1 text-sm text-neutral-400">Expenses {label}.</p>
      {slices.length === 0 ? (
        <p className="m-0 py-6 text-center text-neutral-400">
          No expenses {label}.{" "}
          <Link
            href="/dashboard/fintrack/expenses"
            className="font-semibold text-white underline underline-offset-4"
          >
            Add one
          </Link>
        </p>
      ) : (
        <DonutChart
          slices={slices}
          total={summary.expense_minor}
          thickness={50}
          ariaLabel={`Expenses ${label} by category`}
          stacked
        />
      )}
    </section>
  );
}

function BankCard({ summary }) {
  const accounts = summary.accounts;
  const biggest = Math.max(1, ...accounts.map((a) => a.balance_minor));
  return (
    <section aria-labelledby="bank-title" className={card}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 id="bank-title" className="m-0">
            Money in the bank
          </h2>
          <p className="mb-0 mt-1 text-sm text-neutral-400">
            Balance of all your accounts, as of now.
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

      {accounts.length === 0 ? (
        <p className="mb-0 mt-4 text-neutral-400">
          No accounts yet.{" "}
          <Link
            href="/dashboard/fintrack/accounts"
            className="font-semibold text-white underline underline-offset-4"
          >
            Add your bank account
          </Link>{" "}
          to see its balance here.
        </p>
      ) : (
        <ul className="m-0 mt-5 grid list-none gap-4 p-0">
          {accounts.map((a) => (
            <li key={a.id}>
              <div className="flex items-baseline justify-between gap-3">
                <span className="truncate font-medium">{a.name}</span>
                <span className="tabular-nums">{formatMoney(a.balance_minor)}</span>
              </div>
              <div className="mt-1 flex items-center gap-3">
                <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-white/10">
                  <div
                    className="h-full rounded-full bg-emerald-400"
                    style={{ width: Math.round((a.balance_minor / biggest) * 100) + "%" }}
                  />
                </div>
                <span className="text-xs text-neutral-500">{labelOf(ACCOUNT_KINDS, a.kind)}</span>
              </div>
            </li>
          ))}
        </ul>
      )}

      <p className="mb-0 mt-6 flex items-baseline justify-between gap-3 border-t border-white/10 pt-4 text-sm">
        <span className="text-neutral-400">Investments, latest value</span>
        <span className="font-semibold tabular-nums">
          {formatMoney(summary.investment_value_minor)}
        </span>
      </p>
    </section>
  );
}

const LINKS = [
  ["income", "Income", "Salary, freelance and other earnings.", "trend"],
  ["money-in", "Money in", "Gifts, refunds, cashback and other one-offs.", "plus"],
  ["expenses", "Expenses", "What you spent, by category.", "wallet"],
  ["investments", "Investments", "Stocks, funds, gold and more.", "chart"],
  ["savings", "Savings", "Money you set aside.", "bank"],
  ["accounts", "Accounts", "Keep your bank balances up to date.", "bank"],
  ["categories", "Categories", "The groups your expenses fall into.", "tag"],
];

/** Shortcuts to the pages where everything is entered. */
function QuickLinks() {
  return (
    <section aria-label="Add and manage" className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {LINKS.map(([path, title, text, icon]) => (
        <ActionTile
          key={path}
          as={Link}
          href={"/dashboard/fintrack/" + path}
          className="fintrack-dashboard-card"
        >
          <span className="flex items-start gap-4">
            <span className="grid size-11 shrink-0 place-items-center rounded-xl border border-white/10 bg-white/5 text-candy transition-colors group-hover:bg-candy group-hover:text-white">
              <Icon name={icon} />
            </span>
            <span className="block">
              <span className="block text-lg font-semibold tracking-tight">{title}</span>
              <span className="mt-0.5 block text-sm text-neutral-400">{text}</span>
            </span>
          </span>
        </ActionTile>
      ))}
    </section>
  );
}

function Skeleton() {
  return (
    <div role="status" aria-label="Loading your finances" className="grid animate-pulse gap-4">
      <div className="h-80 rounded-2xl bg-neutral-900" />
      <div className="grid gap-4 sm:grid-cols-3">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-28 rounded-xl bg-neutral-800" />
        ))}
      </div>
    </div>
  );
}
