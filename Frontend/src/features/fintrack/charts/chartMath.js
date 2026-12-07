// Pure maths for the donut and pie charts, kept apart from the JSX so it can be tested.

/**
 * Where each slice goes on a circle of the given circumference: its share of
 * the total, the length of its arc and where the arc starts. Negative values
 * count as zero. With `gap`, every arc is shortened a little so neighbouring
 * slices do not touch (not needed for a single slice).
 */
export function donutSegments(values, circumference, gap = 0) {
  const positive = values.map((v) => Math.max(0, v));
  const total = positive.reduce((sum, v) => sum + v, 0);
  const several = positive.filter((v) => v > 0).length > 1;
  let used = 0;
  return positive.map((v) => {
    const fraction = total ? v / total : 0;
    const offset = used * circumference;
    used += fraction;
    const length = Math.max(0, fraction * circumference - (several && fraction > 0 ? gap : 0));
    return { fraction, length, offset };
  });
}

/**
 * Keeps the biggest `max - 1` slices and folds the rest into one "Other"
 * slice, so a pie never has dozens of slivers. Slices keep their order by size.
 * Zero and negative slices are dropped.
 */
export function topSlices(slices, max, otherColor = "#737373") {
  const sorted = slices.filter((s) => s.value > 0).sort((a, b) => b.value - a.value);
  if (sorted.length <= max) return sorted;
  const kept = sorted.slice(0, max - 1);
  const rest = sorted.slice(max - 1);
  return [
    ...kept,
    {
      key: "other",
      label: "Other (" + rest.length + ")",
      value: rest.reduce((sum, s) => sum + s.value, 0),
      color: otherColor,
    },
  ];
}
