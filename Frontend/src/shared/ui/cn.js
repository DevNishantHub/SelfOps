/** Joins class names, skipping falsy values: cn("a", cond && "b"). */
export const cn = (...names) => names.filter(Boolean).join(" ");
