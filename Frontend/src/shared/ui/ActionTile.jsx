import { cn } from "./cn.js";

export default function ActionTile({ as: Tag = "div", className, children, ...props }) {
  return (
    <Tag
      {...props}
      className={cn(
        "group block rounded-2xl border border-neutral-700 bg-neutral-900 p-5 text-left hover:border-candy focus-visible:outline-candy",
        className,
      )}
    >
      {children}
    </Tag>
  );
}
