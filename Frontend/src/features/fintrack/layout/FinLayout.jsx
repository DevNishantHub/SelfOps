import { Link } from "../../../shared/router.jsx";
import { cn } from "../../../shared/ui/cn.js";

/** The FinTrack pages, in the order of the sub-navigation. */
export const FIN_PAGES = [
  { label: "Dashboard", href: "/dashboard/fintrack", exact: true },
  { label: "Income", href: "/dashboard/fintrack/income" },
  { label: "Money in", href: "/dashboard/fintrack/money-in" },
  { label: "Expenses", href: "/dashboard/fintrack/expenses" },
  { label: "Investments", href: "/dashboard/fintrack/investments" },
  { label: "Savings", href: "/dashboard/fintrack/savings" },
  { label: "Accounts", href: "/dashboard/fintrack/accounts" },
  { label: "Categories", href: "/dashboard/fintrack/categories" },
];

/**
 * Frame shared by every FinTrack page: the title block and a row of links to
 * the other FinTrack pages. `actions` sits on the right of the title.
 */
export default function FinLayout({ title, current, actions, children }) {
  return (
    <div className="grid gap-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <header className="w-fit rounded-2xl bg-neutral-900 px-5 py-3 text-white">
          <p className="m-0 text-sm font-medium uppercase tracking-widest text-rose-300">
            FinTrack
          </p>
          <h1 className="mt-1 text-3xl font-semibold tracking-tight sm:text-4xl">{title}</h1>
        </header>
        {actions}
      </div>

      <nav aria-label="FinTrack pages" className="-mx-1 flex gap-2 overflow-x-auto px-1 pb-1">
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

      {children}
    </div>
  );
}
