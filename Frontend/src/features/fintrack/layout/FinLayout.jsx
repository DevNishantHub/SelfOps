import { Link } from "../../../shared/router.jsx";
import { cn } from "../../../shared/ui/cn.js";

/** The FinTrack pages, in the order of the sub-navigation. */
export const FIN_PAGES = [
  { label: "Dashboard", href: "/dashboard/fintrack", exact: true },
  { label: "Income", href: "/dashboard/fintrack/income" },
  { label: "Other income", href: "/dashboard/fintrack/other-income" },
  { label: "Returns", href: "/dashboard/fintrack/returns" },
  { label: "Refunds", href: "/dashboard/fintrack/refunds" },
  { label: "Expenses", href: "/dashboard/fintrack/expenses" },
  { label: "Holdings", href: "/dashboard/fintrack/holdings" },
  { label: "Buy / sell", href: "/dashboard/fintrack/investments" },
  { label: "Savings", href: "/dashboard/fintrack/savings" },
  { label: "Transfers", href: "/dashboard/fintrack/transfers" },
  { label: "Accounts", href: "/dashboard/fintrack/accounts" },
  { label: "Budgets", href: "/dashboard/fintrack/budgets" },
  { label: "Recurring", href: "/dashboard/fintrack/recurring" },
  { label: "Categories", href: "/dashboard/fintrack/categories" },
  { label: "Income sources", href: "/dashboard/fintrack/sources" },
];

/**
 * Frame shared by every FinTrack page: the title block and links to
 * the other FinTrack pages. `actions` sits on the right of the title.
 */
export default function FinLayout({ title, current, actions, children }) {
  const dashboard = current === "/dashboard/fintrack";
  return (
    <div
      className={cn(
        "fintrack-page grid min-w-0 gap-6 text-white",
        !dashboard && "fintrack-panel rounded-2xl bg-neutral-950 p-4 sm:p-6",
      )}
    >
      <div
        className={
          dashboard
            ? "fintrack-dashboard-card grid gap-4 rounded-2xl bg-neutral-900 p-4 sm:p-6"
            : "contents"
        }
      >
        <div className="finance-heading flex flex-wrap items-end justify-between gap-4">
          <header className="min-w-0">
            <p className="m-0 text-sm font-medium uppercase tracking-widest text-rose-300">
              FinTrack
            </p>
            <h1 className="mt-1 text-3xl font-semibold tracking-tight sm:text-4xl">{title}</h1>
          </header>
          {actions}
        </div>

        <nav
          aria-label="FinTrack pages"
          className={cn("flex flex-wrap gap-2", !dashboard && "border-b border-neutral-700 pb-4")}
        >
          {FIN_PAGES.map((page) => {
            const active = page.href === current;
            return (
              <Link
                key={page.href}
                href={page.href}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "shrink-0 rounded-full border px-4 py-1.5 text-sm font-semibold no-underline transition-colors",
                  active
                    ? "border-white bg-white text-black"
                    : "border-neutral-600 bg-neutral-900 text-neutral-100 hover:border-rose-400 hover:bg-neutral-800",
                )}
              >
                {page.label}
              </Link>
            );
          })}
        </nav>
      </div>

      {children}
    </div>
  );
}
