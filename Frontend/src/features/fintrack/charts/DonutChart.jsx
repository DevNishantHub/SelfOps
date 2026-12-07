import { useState } from "react";
import { formatMoney, formatPercent } from "../money.js";
import { donutSegments } from "./chartMath.js";

const VIEW = 100; // the SVG is drawn on a 100 x 100 canvas and scaled by CSS
const GAP = 1.2; // space between slices, in canvas units

/**
 * A donut (thin ring) or pie (thickness 50) chart with a legend.
 *
 * slices: [{ key, label, value, color }] with values in paise.
 * center: { label, value } shown in the hole of a donut (ignored for a pie).
 * Pointing at or focusing a legend row highlights its slice.
 */
export default function DonutChart({
  slices,
  total = slices.reduce((sum, s) => sum + Math.max(0, s.value), 0),
  thickness = 16,
  center,
  ariaLabel,
  stacked = false,
  className = "",
}) {
  const [active, setActive] = useState(null);
  const radius = VIEW / 2 - thickness / 2;
  const circumference = 2 * Math.PI * radius;
  const segments = donutSegments(
    slices.map((s) => s.value),
    circumference,
    GAP,
  );
  const hasHole = thickness < VIEW / 2;
  const shown = slices.find((s) => s.key === active);

  return (
    <div
      className={
        "flex min-w-0 flex-col items-center gap-6 " + (stacked ? "" : "sm:flex-row ") + className
      }
    >
      <div className="relative aspect-square w-full max-w-[17rem] shrink-0 sm:max-w-[19rem]">
        <svg
          viewBox={`0 0 ${VIEW} ${VIEW}`}
          role="img"
          aria-label={ariaLabel}
          className="size-full -rotate-90"
        >
          <circle
            cx="50"
            cy="50"
            r={radius}
            fill="none"
            stroke="rgb(255 255 255 / 0.06)"
            strokeWidth={thickness}
          />
          {slices.map((slice, i) => {
            const { length, offset } = segments[i];
            if (length <= 0) return null;
            return (
              <circle
                key={slice.key}
                cx="50"
                cy="50"
                r={radius}
                fill="none"
                stroke={slice.color}
                strokeWidth={thickness}
                strokeDasharray={`${length} ${circumference - length}`}
                strokeDashoffset={-offset}
                opacity={active && active !== slice.key ? 0.35 : 1}
                style={{ transition: "opacity 150ms, stroke-dasharray 600ms ease-out" }}
                onMouseEnter={() => setActive(slice.key)}
                onMouseLeave={() => setActive(null)}
              />
            );
          })}
        </svg>
        {hasHole && center && (
          <div className="pointer-events-none absolute inset-0 grid place-items-center text-center">
            <div className="max-w-[60%]">
              <p className="m-0 text-xs uppercase tracking-wider text-neutral-400">
                {shown ? shown.label : center.label}
              </p>
              <p className="m-0 mt-1 text-xl font-semibold tabular-nums tracking-tight sm:text-2xl">
                {formatMoney(shown ? shown.value : center.value)}
              </p>
              {shown && (
                <p className="m-0 text-xs tabular-nums text-neutral-400">
                  {formatPercent(shown.value, total)}
                </p>
              )}
            </div>
          </div>
        )}
      </div>

      <ul className="m-0 grid w-full min-w-0 flex-1 list-none gap-1 p-0">
        {slices.map((slice) => (
          <li key={slice.key} className="min-w-0">
            <button
              type="button"
              className="flex w-full min-w-0 flex-wrap justify-start gap-x-3 gap-y-1 rounded-lg border-transparent bg-transparent px-2 py-2 text-left hover:bg-white/5"
              aria-label={`${slice.label}: ${formatMoney(slice.value)}, ${formatPercent(slice.value, total)}`}
              onMouseEnter={() => setActive(slice.key)}
              onMouseLeave={() => setActive(null)}
              onFocus={() => setActive(slice.key)}
              onBlur={() => setActive(null)}
            >
              <span
                className="size-3 shrink-0 rounded-full"
                style={{ background: slice.color }}
                aria-hidden="true"
              />
              <span className="min-w-0 flex-[1_1_6rem] break-words font-medium">{slice.label}</span>
              <span className="max-w-full break-words tabular-nums text-neutral-200">
                {formatMoney(slice.value)}
              </span>
              <span className="ml-auto shrink-0 text-right text-sm tabular-nums text-neutral-400">
                {formatPercent(slice.value, total)}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
