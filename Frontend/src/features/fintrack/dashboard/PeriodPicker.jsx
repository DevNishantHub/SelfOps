import { PERIODS } from "../dates.js";
import { cn } from "../../../shared/ui/cn.js";

/**
 * Chooses the period the dashboard covers: a preset or a custom pair of days.
 * `onChange({ period, from, to })` is called with only what changed.
 */
export default function PeriodPicker({ period, from, to, error, onChange }) {
  return (
    <section aria-label="Period" className="fintrack-dashboard-card grid gap-3 rounded-2xl bg-neutral-900 p-4">
      <div role="group" aria-label="Show figures for" className="flex flex-wrap gap-2">
        {PERIODS.map(([key, label]) => (
          <button
            key={key}
            type="button"
            aria-pressed={period === key}
            onClick={() => onChange({ period: key })}
            className={cn(
              "rounded-full px-4 py-1.5 text-sm",
              period === key
                ? "border-white bg-white text-black hover:bg-white"
                : "border-neutral-600 bg-neutral-900 text-neutral-100 hover:border-rose-400 hover:bg-neutral-800",
            )}
          >
            {label}
          </button>
        ))}
      </div>
      {period === "custom" && (
        <div className="flex flex-wrap items-end gap-3">
          <label className="grid gap-1 text-sm text-neutral-400">
            From
            <input
              type="date"
              value={from}
              max={to || undefined}
              onChange={(e) => onChange({ from: e.target.value })}
            />
          </label>
          <label className="grid gap-1 text-sm text-neutral-400">
            To
            <input
              type="date"
              value={to}
              min={from || undefined}
              onChange={(e) => onChange({ to: e.target.value })}
            />
          </label>
          {error && (
            <p role="alert" className="m-0 pb-2 text-sm">
              {error}
            </p>
          )}
        </div>
      )}
    </section>
  );
}
